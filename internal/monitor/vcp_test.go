package monitor

import (
	"errors"
	"testing"
	"time"
)

var errI2C = errors.New("An error occurred while transmitting data to the device on the I2C bus.")

type fakeBus struct {
	power        uint32
	input        uint32
	reportsInput bool
	failures     map[byte]int
	ignoreInputs int
	writes       []byte
}

func (b *fakeBus) fail(code byte) bool {
	if b.failures[code] > 0 {
		b.failures[code]--
		return true
	}
	return false
}

func (b *fakeBus) Set(code byte, value uint32) error {
	if b.fail(code) {
		return errI2C
	}
	b.writes = append(b.writes, code)
	switch code {
	case VCPPowerMode:
		b.power = value
	case VCPInputSource:
		if b.power != PowerOn || b.ignoreInputs > 0 {
			b.ignoreInputs--
			return nil
		}
		b.input = value
	}
	return nil
}

func (b *fakeBus) Get(code byte) (uint32, error) {
	if b.fail(code) {
		return 0, errI2C
	}
	if code == VCPPowerMode {
		return b.power, nil
	}
	if !b.reportsInput {
		return 0, nil
	}
	return b.input, nil
}

func instant() Timing {
	timing := DefaultTiming()
	timing.Sleep = func(time.Duration) {}
	return timing
}

func TestWakesAMonitorInStandbyBeforeSwitching(t *testing.T) {
	bus := &fakeBus{power: 4, input: 17, reportsInput: true}
	if err := SelectInput(bus, 15, instant()); err != nil {
		t.Fatal(err)
	}
	if bus.power != PowerOn || bus.input != 15 {
		t.Fatalf("power %d input %d; want 1 and 15", bus.power, bus.input)
	}
}

func TestRetriesTransientI2CErrors(t *testing.T) {
	bus := &fakeBus{power: PowerOn, input: 15, reportsInput: true, failures: map[byte]int{VCPPowerMode: 2, VCPInputSource: 3}}
	if err := SelectInput(bus, 17, instant()); err != nil {
		t.Fatal(err)
	}
	if bus.input != 17 {
		t.Fatalf("input %d; want 17", bus.input)
	}
}

func TestRewritesAnInputTheMonitorAcknowledgedAndIgnored(t *testing.T) {
	bus := &fakeBus{power: PowerOn, input: 17, reportsInput: true, ignoreInputs: 2}
	if err := SelectInput(bus, 15, instant()); err != nil {
		t.Fatal(err)
	}
	if bus.input != 15 {
		t.Fatalf("input %d; want 15", bus.input)
	}
}

func TestTakesTheFirstAcknowledgedWriteWhenTheMonitorDoesNotReportItsInput(t *testing.T) {
	bus := &fakeBus{power: PowerOn}
	if err := SelectInput(bus, 17, instant()); err != nil {
		t.Fatal(err)
	}
	inputs := 0
	for _, code := range bus.writes {
		if code == VCPInputSource {
			inputs++
		}
	}
	if inputs != 1 {
		t.Fatalf("%d input writes; want 1", inputs)
	}
}

func TestStillSwitchesWhenThePowerCodeIsUnsupported(t *testing.T) {
	bus := &fakeBus{power: PowerOn, reportsInput: true, failures: map[byte]int{VCPPowerMode: 100}}
	if err := SelectInput(bus, 17, instant()); err != nil {
		t.Fatal(err)
	}
	if bus.input != 17 {
		t.Fatalf("input %d; want 17", bus.input)
	}
}

func TestGivesUpWithTheBusError(t *testing.T) {
	bus := &fakeBus{power: PowerOn, failures: map[byte]int{VCPInputSource: 100}}
	err := SelectInput(bus, 17, instant())
	if !errors.Is(err, errI2C) {
		t.Fatalf("err %v; want the I2C error", err)
	}
}
