package desk

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/brents-org/xbox-desk/internal/config"
	"github.com/brents-org/xbox-desk/internal/xbox"
)

type Mode int

const (
	Console Mode = iota + 1
	PC
)

func (m Mode) String() string {
	if m == Console {
		return "Xbox"
	}
	return "PC"
}

type MonitorSwitcher interface {
	SwitchInput(modelID string, input uint32) error
	Detach(modelID string) error
}

type XboxControl interface {
	Consoles(ctx context.Context) ([]xbox.Console, error)
	SendPower(ctx context.Context, consoleID string, command xbox.PowerCommand) error
}

var ErrNoConsole = errors.New("no Xbox is linked to this Microsoft account")

type Result struct {
	Mode       Mode
	MonitorErr error
	ConsoleErr error
}

func (r Result) Err() error {
	return errors.Join(r.MonitorErr, r.ConsoleErr)
}

type Switcher struct {
	monitor MonitorSwitcher
	xbox    XboxControl
	config  config.Config

	mu        sync.Mutex
	consoleID string
}

func NewSwitcher(monitor MonitorSwitcher, control XboxControl, cfg config.Config) *Switcher {
	return &Switcher{monitor: monitor, xbox: control, config: cfg}
}

func (s *Switcher) Switch(ctx context.Context, mode Mode) Result {
	input, command := s.config.Monitor.PCInput, xbox.TurnOff
	if mode == Console {
		input, command = s.config.Monitor.ConsoleInput, xbox.WakeUp
	}
	result := Result{Mode: mode}
	if err := s.switchMonitor(mode, input); err != nil {
		result.MonitorErr = fmt.Errorf("monitor: %w", err)
	}
	if err := s.sendPower(ctx, command); err != nil {
		result.ConsoleErr = fmt.Errorf("xbox %s: %w", command, err)
	}
	return result
}

func (s *Switcher) switchMonitor(mode Mode, input uint32) error {
	modelID := s.config.Monitor.ModelID
	if err := s.monitor.SwitchInput(modelID, input); err != nil {
		return err
	}
	if mode != Console {
		return nil
	}
	return s.monitor.Detach(modelID)
}

func (s *Switcher) sendPower(ctx context.Context, command xbox.PowerCommand) error {
	consoleID, err := s.resolveConsole(ctx)
	if err != nil {
		return err
	}
	return s.xbox.SendPower(ctx, consoleID, command)
}

func (s *Switcher) resolveConsole(ctx context.Context) (string, error) {
	if s.config.Xbox.ConsoleID != "" {
		return s.config.Xbox.ConsoleID, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.consoleID == "" {
		consoles, err := s.xbox.Consoles(ctx)
		if err != nil {
			return "", err
		}
		if len(consoles) == 0 {
			return "", ErrNoConsole
		}
		s.consoleID = consoles[0].ID
	}
	return s.consoleID, nil
}

func (s *Switcher) Forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.consoleID = ""
}
