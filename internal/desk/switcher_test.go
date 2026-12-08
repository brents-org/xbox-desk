package desk

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/brents-org/xbox-desk/internal/config"
	"github.com/brents-org/xbox-desk/internal/xbox"
)

type switched struct {
	model string
	input uint32
}

type fakeMonitor struct {
	err      error
	asleep   bool
	wakesIn  int
	switches []switched
	detached []string
}

func (f *fakeMonitor) SwitchInput(modelID string, input uint32) error {
	f.switches = append(f.switches, switched{modelID, input})
	if f.asleep {
		return errI2C
	}
	if f.wakesIn > 0 {
		f.wakesIn--
		return errI2C
	}
	return f.err
}

func (f *fakeMonitor) Detach(modelID string) error {
	f.detached = append(f.detached, modelID)
	return nil
}

type sentCommand struct {
	console string
	command xbox.PowerCommand
}

type fakeXbox struct {
	consoles []xbox.Console
	err      error
	powerErr error
	lookups  int
	commands []sentCommand
	onWake   func()
}

func (f *fakeXbox) Consoles(context.Context) ([]xbox.Console, error) {
	f.lookups++
	return f.consoles, f.err
}

func (f *fakeXbox) SendPower(_ context.Context, consoleID string, command xbox.PowerCommand) error {
	f.commands = append(f.commands, sentCommand{consoleID, command})
	if command == xbox.WakeUp && f.onWake != nil {
		f.onWake()
	}
	return f.powerErr
}

var errI2C = errors.New("the monitor refused input 15: An error occurred while transmitting data to the device on the I2C bus.")

type fakeClock struct {
	now    time.Time
	sleeps int
}

func (c *fakeClock) wake() MonitorWake {
	return MonitorWake{
		Timeout: 30 * time.Second,
		Gap:     time.Second,
		Sleep:   func(d time.Duration) { c.sleeps++; c.now = c.now.Add(d) },
		Now:     func() time.Time { return c.now },
	}
}

func asleepSwitcher(monitor *fakeMonitor, control *fakeXbox, clock *fakeClock) *Switcher {
	switcher := NewSwitcher(monitor, control, config.Defaults())
	switcher.wake = clock.wake()
	return switcher
}

func commandsOf(control *fakeXbox) []xbox.PowerCommand {
	var commands []xbox.PowerCommand
	for _, sent := range control.commands {
		commands = append(commands, sent.command)
	}
	return commands
}

var livingRoom = xbox.Console{ID: "F4000ABC", Name: "Living Room"}

func TestConsoleModeSwitchesTheMonitorAndWakesTheXbox(t *testing.T) {
	monitor, control := &fakeMonitor{}, &fakeXbox{consoles: []xbox.Console{livingRoom}}

	result := NewSwitcher(monitor, control, config.Defaults()).Switch(context.Background(), Console)

	if result.Err() != nil {
		t.Fatal(result.Err())
	}
	if len(monitor.switches) != 1 || monitor.switches[0] != (switched{"SAM71DC", 17}) {
		t.Errorf("switches %v", monitor.switches)
	}
	if len(control.commands) != 1 || control.commands[0] != (sentCommand{"F4000ABC", xbox.WakeUp}) {
		t.Errorf("commands %v", control.commands)
	}
	if len(monitor.detached) != 1 || monitor.detached[0] != "SAM71DC" {
		t.Errorf("detached %v", monitor.detached)
	}
}

func TestOnlyConsoleModeRemovesTheMonitorFromTheDesktop(t *testing.T) {
	pc, failed := &fakeMonitor{}, &fakeMonitor{err: errors.New("no DDC/CI handle")}
	control := &fakeXbox{consoles: []xbox.Console{livingRoom}}

	NewSwitcher(pc, control, config.Defaults()).Switch(context.Background(), PC)
	NewSwitcher(failed, control, config.Defaults()).Switch(context.Background(), Console)

	if len(pc.detached) != 0 || len(failed.detached) != 0 {
		t.Errorf("pc detached %v, failed switch detached %v", pc.detached, failed.detached)
	}
}

func TestPCModeSwitchesTheMonitorAndTurnsTheXboxOff(t *testing.T) {
	monitor, control := &fakeMonitor{}, &fakeXbox{consoles: []xbox.Console{livingRoom}}

	NewSwitcher(monitor, control, config.Defaults()).Switch(context.Background(), PC)

	if monitor.switches[0] != (switched{"SAM71DC", 15}) || control.commands[0] != (sentCommand{"F4000ABC", xbox.TurnOff}) {
		t.Errorf("switches %v commands %v", monitor.switches, control.commands)
	}
}

func TestAConfiguredConsoleSkipsTheLookup(t *testing.T) {
	cfg := config.Defaults()
	cfg.Xbox.ConsoleID = "F4000XYZ"
	control := &fakeXbox{consoles: []xbox.Console{livingRoom}}

	NewSwitcher(&fakeMonitor{}, control, cfg).Switch(context.Background(), Console)

	if control.lookups != 0 || control.commands[0].console != "F4000XYZ" {
		t.Errorf("lookups %d commands %v", control.lookups, control.commands)
	}
}

func TestTheConsoleLookupIsCachedUntilForgotten(t *testing.T) {
	control := &fakeXbox{consoles: []xbox.Console{livingRoom}}
	switcher := NewSwitcher(&fakeMonitor{}, control, config.Defaults())

	switcher.Switch(context.Background(), Console)
	switcher.Switch(context.Background(), PC)
	switcher.Forget()
	switcher.Switch(context.Background(), PC)

	if control.lookups != 2 {
		t.Errorf("lookups %d", control.lookups)
	}
}

func TestAMonitorFailureStillSendsTheConsoleCommand(t *testing.T) {
	control := &fakeXbox{consoles: []xbox.Console{livingRoom}}

	result := NewSwitcher(&fakeMonitor{err: errors.New("no attached monitor")}, control, config.Defaults()).Switch(context.Background(), Console)

	if result.MonitorErr == nil || result.ConsoleErr != nil || len(control.commands) != 1 {
		t.Errorf("result %+v commands %v", result, control.commands)
	}
}

func TestReportsConsoleFailures(t *testing.T) {
	none := NewSwitcher(&fakeMonitor{}, &fakeXbox{}, config.Defaults()).Switch(context.Background(), Console)
	signedOut := NewSwitcher(&fakeMonitor{}, &fakeXbox{err: xbox.ErrNotSignedIn}, config.Defaults()).Switch(context.Background(), PC)

	if !errors.Is(none.ConsoleErr, ErrNoConsole) || none.MonitorErr != nil {
		t.Errorf("none %+v", none)
	}
	if !errors.Is(signedOut.Err(), xbox.ErrNotSignedIn) {
		t.Errorf("signed out %+v", signedOut)
	}
}

func TestPCModeWakesTheXboxToWakeAMonitorAsleepOnItsInput(t *testing.T) {
	monitor, clock := &fakeMonitor{asleep: true}, &fakeClock{}
	control := &fakeXbox{consoles: []xbox.Console{livingRoom}}
	control.onWake = func() { monitor.asleep, monitor.wakesIn = false, 9 }

	result := asleepSwitcher(monitor, control, clock).Switch(context.Background(), PC)

	if result.Err() != nil {
		t.Fatal(result.Err())
	}
	if got := commandsOf(control); len(got) != 2 || got[0] != xbox.WakeUp || got[1] != xbox.TurnOff {
		t.Errorf("commands %v", got)
	}
	if len(monitor.switches) != 11 || clock.sleeps != 10 {
		t.Errorf("switches %d sleeps %d", len(monitor.switches), clock.sleeps)
	}
}

func TestPCModeGivesUpOnAMonitorTheXboxCannotWake(t *testing.T) {
	monitor, clock := &fakeMonitor{asleep: true}, &fakeClock{}
	control := &fakeXbox{consoles: []xbox.Console{livingRoom}}

	result := asleepSwitcher(monitor, control, clock).Switch(context.Background(), PC)

	if !errors.Is(result.MonitorErr, errI2C) || !strings.Contains(result.MonitorErr.Error(), "after waking the Xbox") {
		t.Errorf("monitor err %v", result.MonitorErr)
	}
	if len(monitor.switches) != 31 {
		t.Errorf("switches %d", len(monitor.switches))
	}
	if got := commandsOf(control); len(got) != 2 || got[1] != xbox.TurnOff {
		t.Errorf("commands %v", got)
	}
}

func TestPCModeReportsBothWhenTheXboxCannotBeWoken(t *testing.T) {
	monitor, clock := &fakeMonitor{asleep: true}, &fakeClock{}
	control := &fakeXbox{consoles: []xbox.Console{livingRoom}, powerErr: xbox.ErrConsoleUnreachable}

	result := asleepSwitcher(monitor, control, clock).Switch(context.Background(), PC)

	if !errors.Is(result.MonitorErr, errI2C) || !errors.Is(result.MonitorErr, xbox.ErrConsoleUnreachable) {
		t.Errorf("monitor err %v", result.MonitorErr)
	}
	if len(monitor.switches) != 1 || clock.sleeps != 0 {
		t.Errorf("switches %d sleeps %d", len(monitor.switches), clock.sleeps)
	}
}

func TestPCModeStopsWakingTheMonitorWhenTheSwitchTimesOut(t *testing.T) {
	monitor, clock := &fakeMonitor{asleep: true}, &fakeClock{}
	control := &fakeXbox{consoles: []xbox.Console{livingRoom}}
	ctx, cancel := context.WithCancel(context.Background())
	control.onWake = cancel

	result := asleepSwitcher(monitor, control, clock).Switch(ctx, PC)

	if result.MonitorErr == nil || len(monitor.switches) != 1 {
		t.Errorf("monitor err %v switches %d", result.MonitorErr, len(monitor.switches))
	}
}

func TestConsoleModeNeverWakesTheXboxTwice(t *testing.T) {
	monitor, clock := &fakeMonitor{asleep: true}, &fakeClock{}
	control := &fakeXbox{consoles: []xbox.Console{livingRoom}}

	asleepSwitcher(monitor, control, clock).Switch(context.Background(), Console)

	if len(monitor.switches) != 1 || len(control.commands) != 1 {
		t.Errorf("switches %d commands %v", len(monitor.switches), control.commands)
	}
}
