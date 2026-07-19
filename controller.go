package main

import (
	"context"
	"time"

	"emperror.dev/errors"
	"github.com/rs/zerolog"
)

// controllerState carries what the regulator needs across iterations: the
// rolling average, when the current session started (for the dwell window), and
// the power we last commanded (to detect an in-progress ramp).
type controllerState struct {
	history        chargeHistory
	chargingSince  time.Time
	commandedWatts float64
}

func runOnce(ctx context.Context, cfg config, state *controllerState, tessie *tessieClient) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	excess, err := fetchExcessPower(ctx, cfg.ModbusHostPort)
	if err != nil {
		return errors.Wrap(err, "fetch excess solar power")
	}

	car, err := tessie.fetchCarState(ctx, cfg.TeslaVIN)
	if err != nil {
		return errors.Wrap(err, "fetch car state")
	}

	l := zerolog.Ctx(ctx).With().
		Float64("excess_power_w", excess).
		Logger()

	atLocation, distance := carAtLocation(car, cfg)
	if !atLocation {
		l.Info().
			Float64("distance_m", distance).
			Msg("car is not at home location")
		return nil
	}

	if car.IsValetModeEnabled {
		l.Info().
			Msg("valet mode is enabled")
		return nil
	}

	if !car.IsConnected {
		l.Info().
			Msg("charger is disconnected")
		return nil
	}

	now := time.Now()
	target := calculateTargetPower(car, excess, cfg, state.commandedWatts, state.chargingSince, now)
	avg := state.history.addSample(now, target)

	l = l.With().
		Float64("avg_power_w", avg).
		Float64("target_power_w", target).
		Logger()

	l.Info().
		Float64("battery_percent", car.BatteryPercent).
		Float64("charge_limit_percent", car.ChargeLimitPercent).
		Bool("is_charging", car.IsCharging).
		Float64("charge_power_w", car.ChargePowerWatts).
		Float64("charge_voltage_v", car.ChargeVoltageV).
		Float64("max_charge_power_w", car.MaxChargePowerWatts).
		Msg("control charging")

	started, stopped := false, false

	if shouldStartCharging(avg, car, cfg) {
		l.Info().Msg("start charging")
		if err := tessie.startCharging(ctx, cfg.TeslaVIN); err != nil {
			return errors.Wrap(err, "start charging")
		}
		state.chargingSince = now
		started = true
		l.Info().Msg("charging started")
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(3 * time.Second):
		}
	} else if shouldStopCharging(avg, car, cfg, state.chargingSince, now) {
		l.Info().Msg("stop charging")
		if err := tessie.stopCharging(ctx, cfg.TeslaVIN); err != nil {
			return errors.Wrap(err, "stop charging")
		}
		state.chargingSince = time.Time{}
		stopped = true
		l.Info().Msg("charging stopped")
	}

	// Commanding a parked, sleeping car wakes it for nothing and times out, so
	// only push the current when a session is actually running.
	if !chargeSessionActive(car, started, stopped) {
		state.commandedWatts = 0
		return nil
	}

	clamped := max(0, target)

	l.Info().Msg("set charge power")
	if err := tessie.setChargePower(ctx, cfg.TeslaVIN, clamped, voltageSinglePhaseAU); err != nil {
		return errors.Wrap(err, "set charge power")
	}
	state.commandedWatts = clamped
	l.Info().Msg("charge power set")

	return nil
}

func run(ctx context.Context, cfg config) error {
	state := &controllerState{}
	tessie := newTessieClient(cfg.TessieAuthToken)

	l := zerolog.Ctx(ctx)

	for {
		if err := runOnce(ctx, cfg, state, tessie); err != nil {
			if errors.Is(err, context.Canceled) {
				return err
			}
			l.Error().Err(err).Msg("control iteration failed; retry later")
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(cfg.PollInterval):
		}
	}
}
