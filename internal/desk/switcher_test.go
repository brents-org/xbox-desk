package desk

import (
	"context"
	"errors"
	"testing"

	"github.com/brents-org/xbox-desk/internal/config"
	"github.com/brents-org/xbox-desk/internal/xbox"
)

type switched struct {
	model string
	input uint32
}

type fakeMonitor struct {
	err      error
	switches []switched
	detached []string
}

func (f *fakeMonitor) SwitchInput(modelID string, input uint32) error {
	f.switches = append(f.switches, switched{modelID, input})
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
	lookups  int
	commands []sentCommand
}

func (f *fakeXbox) Consoles(context.Context) ([]xbox.Console, error) {
	f.lookups++
	return f.consoles, f.err
}

func (f *fakeXbox) SendPower(_ context.Context, consoleID string, command xbox.PowerCommand) error {
	f.commands = append(f.commands, sentCommand{consoleID, command})
	return nil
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
