package main

const (
	voltageSinglePhaseAU = 230.0
)

func ampsToWattsSinglePhase(amps float64, voltage float64) float64 {
	return amps * voltage
}

func wattsToAmpsSinglePhase(watts float64, voltage float64) float64 {
	return watts / voltage
}
