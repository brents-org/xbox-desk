package auth

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/AzureAD/microsoft-authentication-library-for-go/apps/cache"
)

const (
	cacheDirMode  = 0o700
	cacheFileMode = 0o600
	stagingSuffix = ".tmp"
)

type Protector interface {
	Protect(plain []byte) ([]byte, error)
	Unprotect(sealed []byte) ([]byte, error)
}

type FileCache struct {
	Path    string
	Protect Protector

	mu sync.Mutex
}

func (c *FileCache) Replace(_ context.Context, into cache.Unmarshaler, _ cache.ReplaceHints) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	sealed, err := os.ReadFile(c.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	plain, err := c.Protect.Unprotect(sealed)
	if err != nil {
		return nil
	}
	return into.Unmarshal(plain)
}

func (c *FileCache) Export(_ context.Context, from cache.Marshaler, _ cache.ExportHints) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	plain, err := from.Marshal()
	if err != nil {
		return err
	}
	sealed, err := c.Protect.Protect(plain)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(c.Path), cacheDirMode); err != nil {
		return err
	}
	staging := c.Path + stagingSuffix
	if err := os.WriteFile(staging, sealed, cacheFileMode); err != nil {
		return err
	}
	return os.Rename(staging, c.Path)
}
