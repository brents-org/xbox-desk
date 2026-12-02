package monitor

import (
	"fmt"
	"time"
)

const (
	VCPInputSource = 0x60
	VCPPowerMode   = 0xD6
	PowerOn        = 1

	defaultAttempts     = 15
	defaultReads        = 6
	defaultWakeAttempts = 3
	defaultGap          = 250 * time.Millisecond
	defaultWake         = 1500 * time.Millisecond
)

type Bus interface {
	Set(code byte, value uint32) error
	Get(code byte) (uint32, error)
}

type Timing struct {
	Attempts     int
	Reads        int
	WakeAttempts int
	Gap          time.Duration
	Wake         time.Duration
	Sleep        func(time.Duration)
}

func DefaultTiming() Timing {
	return Timing{
		Attempts:     defaultAttempts,
		Reads:        defaultReads,
		WakeAttempts: defaultWakeAttempts,
		Gap:          defaultGap,
		Wake:         defaultWake,
		Sleep:        time.Sleep,
	}
}

func SelectInput(bus Bus, input uint32, timing Timing) error {
	wake(bus, timing)
	var last error
	for attempt := 0; attempt < timing.Attempts; attempt++ {
		if attempt > 0 {
			timing.Sleep(timing.Gap)
		}
		if err := bus.Set(VCPInputSource, input); err != nil {
			last = fmt.Errorf("the monitor refused input %d: %w", input, err)
			continue
		}
		current, known := read(bus, VCPInputSource, timing)
		if !known || current == input || current == 0 {
			return nil
		}
		last = fmt.Errorf("the monitor stayed on input %d after selecting %d", current, input)
	}
	return last
}

func wake(bus Bus, timing Timing) {
	for attempt := 0; attempt < timing.WakeAttempts; attempt++ {
		timing.Sleep(timing.Gap)
		power, err := bus.Get(VCPPowerMode)
		if err == nil && power == PowerOn {
			return
		}
		if err == nil {
			break
		}
	}
	for attempt := 0; attempt < timing.WakeAttempts; attempt++ {
		timing.Sleep(timing.Gap)
		if bus.Set(VCPPowerMode, PowerOn) == nil {
			timing.Sleep(timing.Wake)
			return
		}
	}
}

func read(bus Bus, code byte, timing Timing) (uint32, bool) {
	for attempt := 0; attempt < timing.Reads; attempt++ {
		timing.Sleep(timing.Gap)
		if value, err := bus.Get(code); err == nil {
			return value, true
		}
	}
	return 0, false
}
