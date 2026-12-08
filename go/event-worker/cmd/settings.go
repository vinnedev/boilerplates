package main

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/vinnedev/boilerplates/go/event-worker/config"
)

var errInvalidSettings = errors.New("invalid process settings")

const (
	modeActive  = "active"
	modeStandby = "standby"
)

var modes = map[bool]string{
	true:  modeActive,
	false: modeStandby,
}

type settings struct {
	Service       string
	Driver        string
	HTTPPort      int
	WorkerEnabled bool
	ShutdownGrace time.Duration
}

func loadSettings() (settings, error) {
	port, err := config.Int("HTTP_PORT", 8080)
	if err != nil {
		return settings{}, err
	}

	enabled, err := config.Bool("WORKER_ENABLED", true)
	if err != nil {
		return settings{}, err
	}

	if port < 1 || port > 65535 {
		return settings{}, fmt.Errorf("%w: HTTP_PORT must be between 1 and 65535", errInvalidSettings)
	}

	driver := config.String("BROKER_DRIVER", "")
	if _, ok := drivers[driver]; !ok {
		return settings{}, fmt.Errorf("%w: BROKER_DRIVER is %q, want one of %v", errInvalidSettings, driver, slices.Sorted(maps.Keys(drivers)))
	}

	return settings{
		Service:       config.String("SERVICE_NAME", "event-worker"),
		Driver:        driver,
		HTTPPort:      port,
		WorkerEnabled: enabled,
	}, nil
}

func (s settings) mode() string {
	return modes[s.WorkerEnabled]
}
