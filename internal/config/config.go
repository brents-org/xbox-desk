package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"
)

type Duration struct {
	time.Duration
}

func (d Duration) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.String())
}

func (d *Duration) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err != nil {
		return err
	}
	parsed, err := time.ParseDuration(text)
	if err != nil {
		return err
	}
	d.Duration = parsed
	return nil
}

type Monitor struct {
	ModelID      string `json:"modelId"`
	ConsoleInput uint32 `json:"consoleInput"`
	PCInput      uint32 `json:"pcInput"`
}

type Hotkeys struct {
	Console string `json:"console"`
	PC      string `json:"pc"`
}

type Xbox struct {
	ClientID    string `json:"clientId"`
	Authority   string `json:"authority"`
	RedirectURI string `json:"redirectUri"`
	ConsoleID   string `json:"consoleId"`
}

type Updates struct {
	Repository      string   `json:"repository"`
	CheckEvery      Duration `json:"checkEvery"`
	FirstCheckAfter Duration `json:"firstCheckAfter"`
}

type Errors struct {
	Command     []string `json:"command"`
	RepeatAfter Duration `json:"repeatAfter"`
}

type Config struct {
	Monitor Monitor `json:"monitor"`
	Hotkeys Hotkeys `json:"hotkeys"`
	Xbox    Xbox    `json:"xbox"`
	Updates Updates `json:"updates"`
	Errors  Errors  `json:"errors"`
}

const (
	defaultModelID         = "SAM71DC"
	defaultConsoleInput    = 17
	defaultPCInput         = 15
	defaultConsoleHotkey   = "Ctrl+Alt+F9"
	defaultPCHotkey        = "Ctrl+Alt+F10"
	defaultClientID        = "784a4c6b-0157-481d-a3cc-0969c8118d15"
	defaultAuthority       = "https://login.microsoftonline.com/consumers"
	defaultRedirectURI     = "http://localhost"
	defaultRepository      = "brents-org/xbox-desk"
	defaultCheckEvery      = 4 * time.Hour
	defaultFirstCheckAfter = time.Minute
	defaultRepeatAfter     = 24 * time.Hour
)

func Defaults() Config {
	return Config{
		Monitor: Monitor{ModelID: defaultModelID, ConsoleInput: defaultConsoleInput, PCInput: defaultPCInput},
		Hotkeys: Hotkeys{Console: defaultConsoleHotkey, PC: defaultPCHotkey},
		Xbox:    Xbox{ClientID: defaultClientID, Authority: defaultAuthority, RedirectURI: defaultRedirectURI},
		Updates: Updates{
			Repository:      defaultRepository,
			CheckEvery:      Duration{defaultCheckEvery},
			FirstCheckAfter: Duration{defaultFirstCheckAfter},
		},
		Errors: Errors{RepeatAfter: Duration{defaultRepeatAfter}},
	}
}

func Load(path string) (Config, error) {
	cfg := Defaults()
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Defaults(), fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}
