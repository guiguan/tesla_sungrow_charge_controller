package main

import (
	"math"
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

func calculateTargetPower(car carState, excess float64, cfg config) float64 {
	current := 0.0
	if car.IsCharging {
		current = car.ChargePowerWatts
	}
	available := excess - cfg.PowerBufferWatts
	adjustment := clamp(available, -cfg.MaxDropWatts, cfg.MaxClimbWatts)
	return current + adjustment
}

func shouldStopCharging(avg float64, car carState, cfg config) bool {
	return car.IsCharging && avg <= cfg.MinAvgPowerToContinue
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
