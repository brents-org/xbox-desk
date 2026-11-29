package hotkey

import "testing"

func TestParsesValidChords(t *testing.T) {
	cases := map[string]Chord{
		"Ctrl+Alt+F9":      {Control | Alt, 0x78},
		"ctrl + alt + f10": {Control | Alt, 0x79},
		"Win+Shift+x":      {Windows | Shift, 'X'},
		"Control+1":        {Control, '1'},
		"Alt+F24":          {Alt, 0x87},
	}
	for text, want := range cases {
		got, err := Parse(text)
		if err != nil || got != want {
			t.Errorf("Parse(%q) = %+v, %v; want %+v", text, got, err, want)
		}
	}
}

func TestRejectsInvalidChords(t *testing.T) {
	for _, text := range []string{"", "F9", "Ctrl+Ctrl+F9", "Ctrl+Hyper+F9", "Ctrl+F25", "Ctrl+F0", "Ctrl+Enter", "Ctrl+", "Ctrl+F+1"} {
		if got, err := Parse(text); err == nil {
			t.Errorf("Parse(%q) = %+v; want an error", text, got)
		}
	}
}
