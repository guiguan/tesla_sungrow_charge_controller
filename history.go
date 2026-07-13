package main

import "time"

const historyWindow = 5 * time.Minute

type chargeSample struct {
	Time  time.Time
	Power float64
}

type chargeHistory struct {
	samples []chargeSample
}

func (h *chargeHistory) addSample(ts time.Time, power float64) float64 {
	cutoff := ts.Add(-historyWindow)
	h.samples = append(h.samples, chargeSample{Time: ts, Power: power})

	filtered := h.samples[:0]
	for _, sample := range h.samples {
		if !sample.Time.Before(cutoff) {
			filtered = append(filtered, sample)
		}
	}
	h.samples = filtered

	total := 0.0
	for _, sample := range h.samples {
		total += sample.Power
	}
	if len(h.samples) == 0 {
		return 0.0
	}
	return total / float64(len(h.samples))
}
