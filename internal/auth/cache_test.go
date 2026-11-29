package auth

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/AzureAD/microsoft-authentication-library-for-go/apps/cache"
)

type xorProtector struct{ fail bool }

func (x xorProtector) Protect(plain []byte) ([]byte, error) {
	return x.flip(plain)
}

func (x xorProtector) Unprotect(sealed []byte) ([]byte, error) {
	if x.fail {
		return nil, errors.New("wrong user")
	}
	return x.flip(sealed)
}

func (xorProtector) flip(in []byte) ([]byte, error) {
	out := make([]byte, len(in))
	for i, b := range in {
		out[i] = b ^ 0x5a
	}
	return out, nil
}

type blob struct{ data []byte }

func (b *blob) Marshal() ([]byte, error) { return b.data, nil }

func (b *blob) Unmarshal(data []byte) error {
	b.data = append([]byte(nil), data...)
	return nil
}

func TestRoundTripsThroughTheProtector(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "msal.cache")
	store := &FileCache{Path: path, Protect: xorProtector{}}

	if err := store.Export(context.Background(), &blob{data: []byte(`{"tokens":1}`)}, cache.ExportHints{}); err != nil {
		t.Fatal(err)
	}
	onDisk, _ := os.ReadFile(path)
	if bytes.Contains(onDisk, []byte("tokens")) {
		t.Error("the cache was written in the clear")
	}

	var read blob
	if err := store.Replace(context.Background(), &read, cache.ReplaceHints{}); err != nil {
		t.Fatal(err)
	}
	if string(read.data) != `{"tokens":1}` {
		t.Errorf("read %q", read.data)
	}
}

func TestAMissingOrUnreadableCacheStartsEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "msal.cache")
	var read blob

	if err := (&FileCache{Path: path, Protect: xorProtector{}}).Replace(context.Background(), &read, cache.ReplaceHints{}); err != nil || read.data != nil {
		t.Fatalf("missing: %v %q", err, read.data)
	}

	_ = os.WriteFile(path, []byte("sealed by someone else"), 0o600)
	if err := (&FileCache{Path: path, Protect: xorProtector{fail: true}}).Replace(context.Background(), &read, cache.ReplaceHints{}); err != nil || read.data != nil {
		t.Fatalf("unreadable: %v %q", err, read.data)
	}
}
