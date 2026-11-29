package monitor

import (
	"slices"
	"testing"
)

const (
	g3Path = `\\?\DISPLAY#SAM71DC#5&24f7e6bf&1&UID4357#{e6f07b5f-ee97-4a90-b076-33f57bf4eaa7}`
	hpPath = `\\?\DISPLAY#HPN3621#4&2ce9aed6&0&UID20530#{e6f07b5f-ee97-4a90-b076-33f57bf4eaa7}`
)

func TestReattachAddsTheDetachedMonitorToTheActivePaths(t *testing.T) {
	paths := []Path{
		{Adapter: 1, Source: 0, Target: 20530, Active: true, Available: true, Device: hpPath},
		{Adapter: 2, Source: 0, Target: 4353, Available: false},
		{Adapter: 2, Source: 0, Target: 4357, Available: true, Device: g3Path},
		{Adapter: 2, Source: 1, Target: 4357, Available: true, Device: g3Path},
	}
	got, ok := Reattach(paths, "SAM71DC")
	if !ok || !slices.Equal(got, []int{0, 2}) {
		t.Fatalf("Reattach = %v, %v; want [0 2], true", got, ok)
	}
}

func TestReattachSkipsASourceAlreadyDrivingAnotherMonitor(t *testing.T) {
	paths := []Path{
		{Adapter: 2, Source: 0, Target: 4161, Active: true, Available: true, Device: hpPath},
		{Adapter: 2, Source: 0, Target: 4357, Available: true, Device: g3Path},
		{Adapter: 2, Source: 1, Target: 4357, Available: true, Device: g3Path},
	}
	got, ok := Reattach(paths, "SAM71DC")
	if !ok || !slices.Equal(got, []int{0, 2}) {
		t.Fatalf("Reattach = %v, %v; want [0 2], true", got, ok)
	}
}

func TestReattachDoesNothingWhenTheMonitorIsActiveOrUnplugged(t *testing.T) {
	active := []Path{{Adapter: 2, Target: 4357, Active: true, Available: true, Device: g3Path}}
	if _, ok := Reattach(active, "SAM71DC"); ok {
		t.Error("an active monitor needs no reattach")
	}
	unplugged := []Path{
		{Adapter: 1, Target: 20530, Active: true, Available: true, Device: hpPath},
		{Adapter: 2, Target: 4357, Available: false, Device: g3Path},
	}
	if _, ok := Reattach(unplugged, "SAM71DC"); ok {
		t.Error("an unplugged monitor cannot be reattached")
	}
}

func TestDetachKeepsEveryOtherActivePath(t *testing.T) {
	paths := []Path{
		{Adapter: 1, Source: 0, Target: 20530, Active: true, Available: true, Device: hpPath},
		{Adapter: 2, Source: 1, Target: 4357, Active: true, Available: true, Device: g3Path},
		{Adapter: 2, Source: 0, Target: 4161, Active: true, Available: true, Device: hpPath},
		{Adapter: 2, Source: 2, Target: 4357, Available: true, Device: g3Path},
	}
	got, ok := Detach(paths, "SAM71DC")
	if !ok || !slices.Equal(got, []int{0, 2}) {
		t.Fatalf("Detach = %v, %v; want [0 2], true", got, ok)
	}
}

func TestDetachNeverBlanksTheLastDisplayOrRepeats(t *testing.T) {
	alone := []Path{{Adapter: 2, Target: 4357, Active: true, Available: true, Device: g3Path}}
	if _, ok := Detach(alone, "SAM71DC"); ok {
		t.Error("detaching the only active display would leave no desktop")
	}
	gone := []Path{
		{Adapter: 1, Target: 20530, Active: true, Available: true, Device: hpPath},
		{Adapter: 2, Target: 4357, Available: true, Device: g3Path},
	}
	if _, ok := Detach(gone, "SAM71DC"); ok {
		t.Error("an inactive monitor needs no detach")
	}
}
