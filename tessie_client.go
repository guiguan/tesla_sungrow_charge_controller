package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"emperror.dev/errors"
)

type tessieClient struct {
	baseURL string
	token   string
	http    *http.Client
}

func newTessieClient(token string) *tessieClient {
	return &tessieClient{
		baseURL: "https://api.tessie.com",
		token:   token,
		http: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

type tessieStateResponse struct {
	DriveState struct {
		Timestamp int64   `json:"timestamp"`
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
	} `json:"drive_state"`
	ChargeState struct {
		Timestamp               int64   `json:"timestamp"`
		ChargingState           string  `json:"charging_state"`
		ChargeLimitSOC          float64 `json:"charge_limit_soc"`
		BatteryLevel            float64 `json:"battery_level"`
		MinutesToFullCharge     float64 `json:"minutes_to_full_charge"`
		ChargeCurrentRequestMax float64 `json:"charge_current_request_max"`
		ChargerVoltage          float64 `json:"charger_voltage"`
		ChargerActualCurrent    float64 `json:"charger_actual_current"`
	} `json:"charge_state"`
	VehicleState struct {
		Timestamp int64 `json:"timestamp"`
		ValetMode bool  `json:"valet_mode"`
	} `json:"vehicle_state"`
}

type carState struct {
	IsCharging          bool
	IsConnected         bool
	IsValetModeEnabled  bool
	BatteryPercent      float64
	ChargeLimitPercent  float64
	ChargePowerWatts    float64
	ChargeVoltageV      float64
	MaxChargePowerWatts float64
	Latitude            float64
	Longitude           float64
}

func (c *tessieClient) fetchCarState(ctx context.Context, vin string) (carState, error) {
	var state carState

	url := fmt.Sprintf("%s/%s/state", c.baseURL, url.PathEscape(vin))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return state, errors.Wrap(err, "build tessie state request")
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return state, errors.Wrap(err, "call tessie state")
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return state, errors.Errorf("tessie state request returns %s", resp.Status)
	}

	var decoded tessieStateResponse
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		return state, errors.Wrap(err, "decode tessie state response")
	}

	state = carState{
		IsCharging:         strings.EqualFold(decoded.ChargeState.ChargingState, "Charging"),
		IsConnected:        !strings.EqualFold(decoded.ChargeState.ChargingState, "Disconnected"),
		IsValetModeEnabled: decoded.VehicleState.ValetMode,
		BatteryPercent:     decoded.ChargeState.BatteryLevel,
		ChargeLimitPercent: decoded.ChargeState.ChargeLimitSOC,
		Latitude:           decoded.DriveState.Latitude,
		Longitude:          decoded.DriveState.Longitude,
	}

	state.ChargeVoltageV = decoded.ChargeState.ChargerVoltage
	state.ChargePowerWatts = ampsToWattsSinglePhase(decoded.ChargeState.ChargerActualCurrent, decoded.ChargeState.ChargerVoltage)
	state.MaxChargePowerWatts = ampsToWattsSinglePhase(decoded.ChargeState.ChargeCurrentRequestMax, voltageSinglePhaseAU)

	return state, nil
}

func (c *tessieClient) startCharging(ctx context.Context, vin string) error {
	query := url.Values{
		"wait_for_completion": []string{"true"},
	}
	return c.invokeCommand(ctx, vin, "start_charging", query)
}

func (c *tessieClient) stopCharging(ctx context.Context, vin string) error {
	query := url.Values{
		"wait_for_completion": []string{"true"},
	}
	return c.invokeCommand(ctx, vin, "stop_charging", query)
}

func (c *tessieClient) setChargePower(ctx context.Context, vin string, watts float64, voltage float64) error {
	amps := wattsToAmpsSinglePhase(watts, voltage)
	if amps < 0 {
		amps = 0
	}
	query := url.Values{
		"amps":                []string{strconv.Itoa(int(math.Trunc(amps)))},
		"wait_for_completion": []string{"true"},
	}
	return c.invokeCommand(ctx, vin, "set_charging_amps", query)
}

func (c *tessieClient) invokeCommand(ctx context.Context, vin, command string, query url.Values) error {
	url := fmt.Sprintf("%s/%s/command/%s", c.baseURL, url.PathEscape(vin), command)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return errors.Wrapf(err, "build tessie command %s", command)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	if query != nil {
		req.URL.RawQuery = query.Encode()
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return errors.Wrapf(err, "call tessie command %s", command)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return errors.Errorf("tessie command %s returns %s: %s", command, resp.Status, strings.TrimSpace(string(body)))
	}

	return nil
}
