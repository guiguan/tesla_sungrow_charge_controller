package main

import (
	"context"
	"time"

	"emperror.dev/errors"
	"github.com/simonvetter/modbus"
)

const modbusRegisterExcessPower = 5600

func fetchExcessPower(_ context.Context, hostPort string) (float64, error) {
	cfg := &modbus.ClientConfiguration{
		URL:     "tcp://" + hostPort,
		Timeout: 5 * time.Second,
	}

	client, err := modbus.NewClient(cfg)
	if err != nil {
		return 0, errors.Wrap(err, "create modbus client")
	}
	defer client.Close()

	if err := client.Open(); err != nil {
		return 0, errors.Wrap(err, "open modbus connection")
	}

	regs, err := client.ReadRegisters(modbusRegisterExcessPower, 1, modbus.INPUT_REGISTER)
	if err != nil {
		return 0, errors.Wrapf(err, "read modbus register %d", modbusRegisterExcessPower)
	}

	return -float64(int16(regs[0])), nil
}
