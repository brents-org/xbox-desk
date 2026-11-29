package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewerComparesNumerically(t *testing.T) {
	cases := []struct {
		candidate, current string
		want               bool
	}{
		{"2026.0.10", "2026.0.9", true},
		{"v2026.1.0", "2026.0.9", true},
		{"2027.0.0", "2026.9.9", true},
		{"2026.0.9", "2026.0.9", false},
		{"2026.0.8", "2026.0.9", false},
		{"2026.0.9", "dev", false},
		{"2026.0", "2026.0.1", false},
		{"2026.0.1-rc1", "2026.0.0", false},
		{"2026.0.01", "2026.0.0", false},
	}
	for _, c := range cases {
		if got := Newer(c.candidate, c.current); got != c.want {
			t.Errorf("Newer(%q, %q) = %v", c.candidate, c.current, got)
		}
	}
}

func TestChecksumFor(t *testing.T) {
	sum := strings.Repeat("ab", sha256.Size)
	sums := fmt.Sprintf("%s  other.exe\n%s *xbox-desk-2026.0.1.exe\n", strings.Repeat("cd", sha256.Size), strings.ToUpper(sum))

	got, err := ChecksumFor(sums, "xbox-desk-2026.0.1.exe")
	if err != nil || got != sum {
		t.Fatalf("%q %v", got, err)
	}
	if _, err := ChecksumFor(sums, "missing.exe"); err == nil {
		t.Error("expected an error for a missing asset")
	}
	if _, err := ChecksumFor("zz  a.exe\n", "a.exe"); err == nil {
		t.Error("expected an error for a malformed checksum")
	}
}

type fakeGitHub struct {
	tag      string
	exe      []byte
	checksum string
	server   *httptest.Server
}

func (f *fakeGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/repos/brents-org/xbox-desk/releases/latest":
		version := strings.TrimPrefix(f.tag, "v")
		fmt.Fprintf(w, `{"tag_name":%q,"assets":[{"name":"xbox-desk-%s.exe","browser_download_url":"%s/exe"},{"name":"SHA256SUMS.txt","browser_download_url":"%s/sums"}]}`,
			f.tag, version, f.server.URL, f.server.URL)
	case "/exe":
		_, _ = w.Write(f.exe)
	case "/sums":
		fmt.Fprintf(w, "%s  xbox-desk-%s.exe\n", f.checksum, strings.TrimPrefix(f.tag, "v"))
	default:
		http.NotFound(w, r)
	}
}

func newGitHub(t *testing.T, tag string, exe []byte) (*fakeGitHub, *Updater) {
	t.Helper()
	sum := sha256.Sum256(exe)
	fake := &fakeGitHub{tag: tag, exe: exe, checksum: hex.EncodeToString(sum[:])}
	fake.server = httptest.NewServer(fake)
	t.Cleanup(fake.server.Close)
	updater := New(fake.server.Client(), "brents-org/xbox-desk", "2026.0.1")
	updater.API = fake.server.URL
	return fake, updater
}

func TestStagesAVerifiedNewerRelease(t *testing.T) {
	_, updater := newGitHub(t, "v2026.0.2", []byte("new build"))
	exe := filepath.Join(t.TempDir(), "xbox-desk.exe")

	release, err := updater.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	staged, err := updater.Stage(context.Background(), release, exe)
	if err != nil {
		t.Fatal(err)
	}

	if staged != exe+StagedSuffix {
		t.Errorf("staged at %s", staged)
	}
	if body, _ := os.ReadFile(staged); string(body) != "new build" {
		t.Errorf("staged %q", body)
	}
}

func TestIgnoresTheSameOrOlderRelease(t *testing.T) {
	_, updater := newGitHub(t, "v2026.0.1", []byte("same"))

	if _, err := updater.Latest(context.Background()); !errors.Is(err, ErrNotNewer) {
		t.Fatalf("err %v", err)
	}
}

func TestRefusesATamperedDownload(t *testing.T) {
	fake, updater := newGitHub(t, "v2026.0.2", []byte("new build"))
	fake.exe = []byte("tampered")
	exe := filepath.Join(t.TempDir(), "xbox-desk.exe")

	release, _ := updater.Latest(context.Background())
	if _, err := updater.Stage(context.Background(), release, exe); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("err %v", err)
	}
	if _, err := os.Stat(exe + StagedSuffix); !errors.Is(err, os.ErrNotExist) {
		t.Error("a failed download left a staged file")
	}
}

func TestSwapReplacesTheExeAndKeepsTheOldOneAside(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "xbox-desk.exe")
	_ = os.WriteFile(exe, []byte("old"), 0o755)
	_ = os.WriteFile(exe+StagedSuffix, []byte("new"), 0o755)

	if err := Swap(exe, exe+StagedSuffix); err != nil {
		t.Fatal(err)
	}

	if body, _ := os.ReadFile(exe); string(body) != "new" {
		t.Errorf("exe %q", body)
	}
	if body, _ := os.ReadFile(exe + OldSuffix); string(body) != "old" {
		t.Errorf("old %q", body)
	}
	Cleanup(exe)
	if _, err := os.Stat(exe + OldSuffix); !errors.Is(err, os.ErrNotExist) {
		t.Error("cleanup left the old exe")
	}
}
