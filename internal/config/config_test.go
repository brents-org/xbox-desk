package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestMissingFileGivesDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "absent.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cfg, Defaults()) {
		t.Fatalf("got %+v", cfg)
	}
}

func TestOverridesMergeOntoDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	body := `{"monitor":{"consoleInput":5},"xbox":{"consoleId":"F4000ABC"},"updates":{"checkEvery":"30m"},"errors":{"command":["hook.exe","xbox-desk"]}}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Monitor.ConsoleInput != 5 || cfg.Monitor.PCInput != 15 || cfg.Monitor.ModelID != "SAM71DC" {
		t.Fatalf("monitor %+v", cfg.Monitor)
	}
	if cfg.Xbox.ConsoleID != "F4000ABC" || cfg.Xbox.ClientID == "" {
		t.Fatalf("xbox %+v", cfg.Xbox)
	}
	if cfg.Updates.CheckEvery.Duration != 30*time.Minute || cfg.Updates.FirstCheckAfter.Duration != time.Minute {
		t.Fatalf("updates %+v", cfg.Updates)
	}
	if !reflect.DeepEqual(cfg.Errors.Command, []string{"hook.exe", "xbox-desk"}) || cfg.Errors.RepeatAfter.Duration != 24*time.Hour {
		t.Fatalf("errors %+v", cfg.Errors)
	}
}

func TestBadFileFallsBackToDefaultsWithAnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"updates":{"checkEvery":"soon"}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err == nil {
		t.Fatal("expected an error")
	}
	if !reflect.DeepEqual(cfg, Defaults()) {
		t.Fatalf("got %+v", cfg)
	}
}
