package hotkey

import (
	"fmt"
	"strconv"
	"strings"
)

type Modifiers uint32

const (
	Alt     Modifiers = 0x0001
	Control Modifiers = 0x0002
	Shift   Modifiers = 0x0004
	Windows Modifiers = 0x0008
)

type Chord struct {
	Modifiers  Modifiers
	VirtualKey uint32
}

const (
	separator            = "+"
	functionKeyPrefix    = "F"
	maxFunctionKey       = 24
	firstFunctionKeyCode = 0x70
	minParts             = 2
	firstLetter          = 'A'
	lastLetter           = 'Z'
	firstDigit           = '0'
	lastDigit            = '9'
)

var modifierNames = map[string]Modifiers{
	"ctrl":    Control,
	"control": Control,
	"alt":     Alt,
	"shift":   Shift,
	"win":     Windows,
	"windows": Windows,
}

func Parse(text string) (Chord, error) {
	parts := strings.Split(text, separator)
	if len(parts) < minParts {
		return Chord{}, fmt.Errorf("hotkey %q needs at least one modifier and a key", text)
	}
	var modifiers Modifiers
	for _, part := range parts[:len(parts)-1] {
		modifier, ok := modifierNames[strings.ToLower(strings.TrimSpace(part))]
		if !ok || modifiers&modifier != 0 {
			return Chord{}, fmt.Errorf("hotkey %q: %q is not a modifier, or repeats one", text, part)
		}
		modifiers |= modifier
	}
	key, err := virtualKey(strings.TrimSpace(parts[len(parts)-1]))
	if err != nil {
		return Chord{}, fmt.Errorf("hotkey %q: %w", text, err)
	}
	return Chord{Modifiers: modifiers, VirtualKey: key}, nil
}

func virtualKey(key string) (uint32, error) {
	upper := strings.ToUpper(key)
	if len(upper) == 1 && (upper[0] >= firstLetter && upper[0] <= lastLetter || upper[0] >= firstDigit && upper[0] <= lastDigit) {
		return uint32(upper[0]), nil
	}
	if number, found := strings.CutPrefix(upper, functionKeyPrefix); found {
		n, err := strconv.Atoi(number)
		if err == nil && n >= 1 && n <= maxFunctionKey {
			return firstFunctionKeyCode + uint32(n-1), nil
		}
	}
	return 0, fmt.Errorf("%q is not F1-F24, A-Z or 0-9", key)
}
