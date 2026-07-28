package main

import (
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	emperror "emperror.dev/errors"
)

type config struct {
	TeslaVIN              string
	TessieAuthToken       string
	HomeLatitude          float64
	HomeLongitude         float64
	ModbusHostPort        string
	PollInterval          time.Duration
	PowerBufferWatts      float64
	MaxClimbWatts         float64
	MaxDropWatts          float64
	MinAvgPowerToStart    float64
	MinAvgPowerToContinue float64
	MinChargeDwell        time.Duration
}

var defaultConfig = config{
	ModbusHostPort:        "127.0.0.1:502",
	PollInterval:          30 * time.Second,
	PowerBufferWatts:      300.0,
	MaxClimbWatts:         5000.0,
	MaxDropWatts:          5000.0,
	MinAvgPowerToStart:    800.0,
	MinAvgPowerToContinue: 700.0,
	MinChargeDwell:        2 * time.Minute,
}

func loadConfig() (config, error) {
	cfg := defaultConfig

	if v := strings.TrimSpace(os.Getenv("TESLA_VIN")); v != "" {
		cfg.TeslaVIN = v
	}
	if cfg.TeslaVIN == "" {
		return cfg, emperror.New("TESLA_VIN is required")
	}

	if v := strings.TrimSpace(os.Getenv("TESSIE_AUTH_TOKEN")); v != "" {
		cfg.TessieAuthToken = v
	}
	if cfg.TessieAuthToken == "" {
		return cfg, emperror.New("TESSIE_AUTH_TOKEN is required")
	}

	if v := strings.TrimSpace(os.Getenv("HOME_LATITUDE")); v != "" {
		parsed, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return cfg, emperror.Wrap(err, "parse HOME_LATITUDE")
		}
		cfg.HomeLatitude = parsed
	}

	if v := strings.TrimSpace(os.Getenv("HOME_LONGITUDE")); v != "" {
		parsed, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return cfg, emperror.Wrap(err, "parse HOME_LONGITUDE")
		}
		cfg.HomeLongitude = parsed
	}

	if v := strings.TrimSpace(os.Getenv("MODBUS_HOSTPORT")); v != "" {
		cfg.ModbusHostPort = v
	}
	if cfg.ModbusHostPort == "" {
		return cfg, emperror.New("MODBUS_HOSTPORT is required")
	}
	if _, _, err := net.SplitHostPort(cfg.ModbusHostPort); err != nil {
		return cfg, emperror.Wrap(err, "parse MODBUS_HOSTPORT")
	}

	return cfg, nil
}
