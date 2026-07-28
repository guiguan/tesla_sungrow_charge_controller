package main

import (
	"testing"
	"time"
)

// Values below are taken from production logs on 2026-07-17/19 (sky cluster).
// The car reports charger voltage around 238 V and only ever sustained 3-5 A;
// every aborted charge cycle sat at exactly 1 A while still ramping up.

func testConfig() config {
	cfg := defaultConfig
	cfg.MinAvgPowerToStart = 800.0
	cfg.MinAvgPowerToContinue = 700.0
	cfg.MinChargeDwell = 2 * time.Minute
	// The expected values below were captured from the 2026-07-17/19 logs when
	// the household buffer was 500 W. Pin it here so those regression numbers
	// stay faithful to the real logs regardless of the production default.
	cfg.PowerBufferWatts = 500.0
	return cfg
}

func chargingCar(amps, voltage float64) carState {
	return carState{
		IsCharging:         true,
		IsConnected:        true,
		BatteryPercent:     59,
		ChargeLimitPercent: 80,
		ChargePowerWatts:   ampsToWattsSinglePhase(amps, voltage),
		ChargeVoltageV:     voltage,
	}
}

func TestShouldNotStopWhileStillWithinDwellWindow(t *testing.T) {
	cfg := testConfig()
	now := time.Date(2026, 7, 19, 0, 38, 7, 0, time.UTC)
	chargingSince := now.Add(-37 * time.Second) // real flap: stopped 37s after start

	// Average has been dragged down by ramp samples, below the continue threshold.
	if shouldStopCharging(336.0, chargingCar(1, 218), cfg, chargingSince, now) {
		t.Fatal("stopped charging inside the dwell window; the car was still ramping")
	}
}

func TestShouldStopOnceDwellElapsedAndPowerIsGone(t *testing.T) {
	cfg := testConfig()
	now := time.Date(2026, 7, 17, 1, 0, 52, 0, time.UTC)
	chargingSince := now.Add(-21 * time.Minute) // healthy session, sun genuinely gone

	if !shouldStopCharging(-6.0, chargingCar(4, 236), cfg, chargingSince, now) {
		t.Fatal("kept charging after dwell elapsed with no surplus left")
	}
}

func TestShouldNotStopAtObservedFlapAverages(t *testing.T) {
	cfg := testConfig()
	now := time.Date(2026, 7, 19, 0, 38, 7, 0, time.UTC)
	chargingSince := now.Add(-30 * time.Minute) // dwell long past; threshold alone must hold

	// Every stop observed during the 2026-07-19 flapping episode.
	flapAverages := []float64{736.9, 749.7, 728.5, 748.6, 751.1, 758.0, 744.8, 745.9, 746.2}

	for _, avg := range flapAverages {
		if shouldStopCharging(avg, chargingCar(3, 238), cfg, chargingSince, now) {
			t.Errorf("stopped charging at avg=%.1f W, which is above the %.0f W continue threshold",
				avg, cfg.MinAvgPowerToContinue)
		}
	}
}

func TestShouldStopBelowContinueThreshold(t *testing.T) {
	cfg := testConfig()
	now := time.Date(2026, 7, 19, 0, 38, 7, 0, time.UTC)
	chargingSince := now.Add(-30 * time.Minute)

	// 699 W is below 3 A at 238 V, the lowest current the car ever sustained.
	if !shouldStopCharging(699.0, chargingCar(3, 238), cfg, chargingSince, now) {
		t.Fatal("kept charging below the continue threshold")
	}
}

func TestCalculateTargetPowerHoldsSetpointWhileRamping(t *testing.T) {
	cfg := testConfig()
	commanded := 770.0 // trunc(770/230) = 3 A
	now := time.Date(2026, 7, 19, 0, 38, 4, 0, time.UTC)
	chargingSince := now.Add(-34 * time.Second) // mid-ramp, inside the dwell window

	// Real sample from the flap: car still at 1 A, excess already collapsed.
	car := chargingCar(1, 218)
	got := calculateTargetPower(car, 618.0, cfg, commanded, chargingSince, now)

	if got != commanded {
		t.Fatalf("target = %.1f W while ramping; want the commanded %.1f W held steady "+
			"(recomputing here is what collapsed the average and killed the session)", got, commanded)
	}
}

func TestCalculateTargetPowerResumesControlOnceRamped(t *testing.T) {
	cfg := testConfig()
	commanded := 770.0 // 3 A
	now := time.Date(2026, 7, 17, 0, 43, 50, 0, time.UTC)
	chargingSince := now.Add(-20 * time.Second) // still inside dwell, but already ramped

	// Car has reached 3 A at 238 V = 714 W, so feedback control applies again.
	car := chargingCar(3, 238)
	got := calculateTargetPower(car, 656.0, cfg, commanded, chargingSince, now)

	want := 714.0 + (656.0 - cfg.PowerBufferWatts) // 870 W, matches the healthy 2026-07-17 log
	if got != want {
		t.Fatalf("target = %.1f W once ramped; want %.1f W", got, want)
	}
}

func TestCalculateTargetPowerStopsHoldingAfterDwellExpires(t *testing.T) {
	cfg := testConfig()
	now := time.Date(2026, 7, 19, 0, 44, 0, 0, time.UTC)
	chargingSince := now.Add(-6 * time.Minute) // dwell has elapsed

	// Car claims to be charging but is stuck at 1 A and never ramped. Holding
	// the setpoint indefinitely would keep drawing after sunset, importing from
	// the grid, so feedback control must resume once the dwell window closes.
	car := chargingCar(1, 218)
	got := calculateTargetPower(car, 618.0, cfg, 770.0, chargingSince, now)

	want := 218.0 + (618.0 - cfg.PowerBufferWatts)
	if got != want {
		t.Fatalf("target = %.1f W after dwell expired; want %.1f W (setpoint must not be held forever)",
			got, want)
	}
}

func TestCalculateTargetPowerIgnoresCommandedWhenNotCharging(t *testing.T) {
	cfg := testConfig()
	car := carState{IsConnected: true, ChargeVoltageV: 238}
	now := time.Date(2026, 7, 19, 0, 37, 27, 0, time.UTC)

	got := calculateTargetPower(car, 1270.0, cfg, 770.0, time.Time{}, now)

	want := 1270.0 - cfg.PowerBufferWatts // 770 W
	if got != want {
		t.Fatalf("target = %.1f W while idle; want %.1f W", got, want)
	}
}

func TestChargeSessionActiveAfterStartingThisIteration(t *testing.T) {
	// The car state was fetched before we issued the start, so it still reads
	// idle. We must still push the charge current, or the car sits at whatever
	// it was last told.
	idle := carState{IsConnected: true, ChargeVoltageV: 238}

	if !chargeSessionActive(idle, true, false) {
		t.Fatal("session reported inactive right after starting; charge current would never be set")
	}
}

func TestChargeSessionInactiveAfterStoppingThisIteration(t *testing.T) {
	// Mirror case: the fetched state still says charging, but we just stopped.
	if chargeSessionActive(chargingCar(3, 238), false, true) {
		t.Fatal("session reported active right after stopping")
	}
}

func TestChargeSessionFollowsCarWhenNothingChanged(t *testing.T) {
	if !chargeSessionActive(chargingCar(3, 238), false, false) {
		t.Fatal("session should track a car that is already charging")
	}

	// An idle car is the case that was waking a sleeping Tesla every 30s and
	// producing 408 timeouts from set_charging_amps.
	idle := carState{IsConnected: true, ChargeVoltageV: 1}
	if chargeSessionActive(idle, false, false) {
		t.Fatal("session should be inactive for an idle car; commanding it wakes the car for nothing")
	}
}

func TestDefaultConfigLeavesDeadbandBetweenStartAndContinue(t *testing.T) {
	if defaultConfig.MinAvgPowerToContinue >= defaultConfig.MinAvgPowerToStart {
		t.Fatalf("continue threshold %.0f W must sit below start threshold %.0f W, "+
			"otherwise a single crossover point makes the controller flap",
			defaultConfig.MinAvgPowerToContinue, defaultConfig.MinAvgPowerToStart)
	}
}
