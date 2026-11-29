package tray

import (
	"errors"

	"github.com/brents-org/xbox-desk/internal/hotkey"
)

type Level uint32

const (
	Info Level = iota + 1
	Warning
	Error
)

type Item struct {
	ID        int
	Label     string
	Disabled  bool
	Separator bool
}

type Handlers struct {
	Menu     func() []Item
	OnMenu   func(id int)
	OnHotkey func(id int)
}

type Tray struct{}

func Run(string, string, Handlers, func(*Tray)) error {
	return errors.ErrUnsupported
}

func (*Tray) RegisterHotkey(int, hotkey.Chord) error {
	return errors.ErrUnsupported
}

func (*Tray) Notify(string, string, Level) {}

func (*Tray) Quit() {}

func CloseRunning(string) bool {
	return false
}

func Alert(string, string) {}
