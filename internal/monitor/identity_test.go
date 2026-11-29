package monitor

import "testing"

func TestReadsTheModelID(t *testing.T) {
	cases := map[string]string{
		`\\?\DISPLAY#SAM71DC#5&24f7e6bf&1&UID4357#{e6f07b5f-ee97-4a90-b076-33f57bf4eaa7}`: "SAM71DC",
		`MONITOR\HPN3621\{4d36e96e-e325-11ce-bfc1-08002be10318}\0004`:                     "HPN3621",
		`DISPLAY\HPN36F3\4&2ce9aed6&0&UID4161_0`:                                          "HPN36F3",
		`PCI\VEN_10DE&DEV_2208`:                                                           "",
		`DISPLAY`:                                                                         "",
		``:                                                                                "",
	}
	for path, want := range cases {
		if got := ModelID(path); got != want {
			t.Errorf("ModelID(%q) = %q; want %q", path, got, want)
		}
	}
}

func TestMatchesCaseInsensitively(t *testing.T) {
	if !Matches(`\\?\DISPLAY#SAM71DC#x`, "sam71dc") {
		t.Error("expected a match")
	}
	if Matches(`\\?\DISPLAY#SAM71DD#x`, "SAM71DC") || Matches(``, "") {
		t.Error("expected no match")
	}
}
