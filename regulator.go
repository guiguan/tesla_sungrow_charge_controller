package main

import (
	"math"
	"time"
)

const (
	locationRadiusMeters = 50.0
	earthRadiusMeters    = 6_371_000.0
)

func clamp(value, lo, hi float64) float64 {
	if value < lo {
		return lo
	}
	if value > hi {
		return hi
	}
	return value
}

// isRamping reports whether the car has yet to reach the current we last asked
// for. Tesla takes tens of seconds to slew, so during that window its reported
// power reflects the old current, not the commanded one.
func isRamping(car carState, commandedWatts float64) bool {
	if commandedWatts <= 0 || car.ChargeVoltageV <= 0 {
		return false
	}
	// setChargePower truncates to whole amps, so compare against what the car
	// can actually settle at rather than the raw watt figure.
	commandedAmps := math.Trunc(wattsToAmpsSinglePhase(commandedWatts, voltageSinglePhaseAU))
	return car.ChargePowerWatts < ampsToWattsSinglePhase(commandedAmps, car.ChargeVoltageV)
}

func calculateTargetPower(car carState, excess float64, cfg config, commandedWatts float64, chargingSince, now time.Time) float64 {
	current := 0.0
	if car.IsCharging {
		// Hold the setpoint until the car reaches it. Applying feedback mid-ramp
		// reads our own command as a failure and winds the target down instead.
		// Bounded by the dwell window so a car that never ramps still falls back
		// to feedback control rather than drawing on indefinitely.
		if isRamping(car, commandedWatts) && now.Sub(chargingSince) < cfg.MinChargeDwell {
			return commandedWatts
		}
		current = car.ChargePowerWatts
	}
	available := excess - cfg.PowerBufferWatts
	adjustment := clamp(available, -cfg.MaxDropWatts, cfg.MaxClimbWatts)
	return current + adjustment
}

func shouldStopCharging(avg float64, car carState, cfg config, chargingSince, now time.Time) bool {
	if !car.IsCharging {
		return false
	}
	// Give a freshly started session time to ramp before judging it. A zero
	// chargingSince (controller restarted mid-charge) reads as long elapsed.
	if now.Sub(chargingSince) < cfg.MinChargeDwell {
		return false
	}
	return avg <= cfg.MinAvgPowerToContinue
}

// chargeSessionActive reports whether a session is running once this
// iteration's start/stop decisions are applied. The car state was fetched
// before those commands were issued, so it cannot be trusted on its own.
func chargeSessionActive(car carState, started, stopped bool) bool {
	if started {
		return true
	}
	if stopped {
		return false
	}
	return car.IsCharging
}

func shouldStartCharging(avg float64, car carState, cfg config) bool {
	if car.IsCharging || avg <= cfg.MinAvgPowerToStart {
		return false
	}
	return car.BatteryPercent < car.ChargeLimitPercent
}

func carAtLocation(car carState, cfg config) (bool, float64) {
	if cfg.HomeLatitude == 0 && cfg.HomeLongitude == 0 {
		return true, 0
	}
	if car.Latitude == 0 && car.Longitude == 0 {
		return false, -1
	}
	dist := distanceMeters(car.Latitude, car.Longitude, cfg.HomeLatitude, cfg.HomeLongitude)
	return dist < locationRadiusMeters, dist
}

func distanceMeters(lat1, lon1, lat2, lon2 float64) float64 {
	const degToRad = math.Pi / 180.0
	latRad1 := lat1 * degToRad
	latRad2 := lat2 * degToRad
	deltaLat := (lat2 - lat1) * degToRad
	deltaLon := (lon2 - lon1) * degToRad

	a := math.Sin(deltaLat/2)*math.Sin(deltaLat/2) +
		math.Cos(latRad1)*math.Cos(latRad2)*
			math.Sin(deltaLon/2)*math.Sin(deltaLon/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return earthRadiusMeters * c
}
