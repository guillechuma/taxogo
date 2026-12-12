package importer

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/gofrs/flock"
	"github.com/guillechuma/taxogo/internal/storage"
)

var (
	ErrBusy     = errors.New("another database writer is active")
	ErrConflict = errors.New("different snapshot already active; use update --from to switch")
)

type cancellable struct {
	ctx context.Context
	r   io.Reader
}

func (c cancellable) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// Install reuses an active snapshot unless an explicit different archive is supplied.
func Install(ctx context.Context, dir, source string) (string, error) {
	return install(ctx, dir, source, false, downloadClient())
}

func Update(ctx context.Context, dir, source string) (string, error) {
	return install(ctx, dir, source, true, downloadClient())
}

func withWriter(ctx context.Context, dir string, fn func(dir, stage string) (string, error)) (string, error) {
	dir, err := storage.Directory(dir)
	if err != nil {
		return "", err
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	lock := flock.New(filepath.Join(dir, "writer.lock"))
	ok, err := lock.TryLock()
	if err != nil {
		return "", err
	}
	if !ok {
		return "", ErrBusy
	}
	defer lock.Unlock()
	stage, err := os.MkdirTemp(dir, ".import-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	return fn(dir, stage)
}

func install(ctx context.Context, dir, source string, update bool, client *http.Client) (string, error) {
	return withWriter(ctx, dir, func(dir, stage string) (string, error) {
		active, err := storage.Active(dir)
		if err != nil && !errors.Is(err, storage.ErrMissing) {
			return "", err
		}
		if !update && active != "" && source == "" {
			return active, nil
		}
		archive, err := os.Create(filepath.Join(stage, "archive"))
		if err != nil {
			return "", err
		}
		defer archive.Close()
		pin, err := stageSource(ctx, client, source, archive)
		if err != nil {
			return "", err
		}
		if active != "" && !update && pin != active {
			return "", ErrConflict
		}
		if _, err = archive.Seek(0, 0); err != nil {
			return "", err
		}
		target := filepath.Join(dir, "snapshots", strings.TrimPrefix(pin, "sha256:"), storage.Format)
		if _, err = os.Stat(filepath.Join(target, "index.sqlite")); err == nil {
			if err = checkExisting(ctx, dir, pin); err != nil {
				return "", err
			}
		} else if errors.Is(err, os.ErrNotExist) {
			name := filepath.Base(source)
			if source == "" {
				name = archiveURL
			}
			if err = publish(ctx, stage, target, name, pin, archive); err != nil {
				return "", err
			}
		} else {
			return "", err
		}
		if active == pin {
			return pin, nil
		}
		return activate(ctx, dir, stage, pin)
	})
}

// Publish the index and its digest as a unit before the active pointer changes.
func publish(ctx context.Context, stage, target, source, pin string, archive io.Reader) error {
	pending := filepath.Join(stage, "index")
	if err := os.Mkdir(pending, 0700); err != nil {
		return err
	}
	file := filepath.Join(pending, "index.sqlite")
	if err := build(ctx, file, source, pin, archive); err != nil {
		return err
	}
	digest, err := storage.IndexDigest(ctx, file)
	if err != nil {
		return err
	}
	if err = os.WriteFile(file+".sha256", []byte(digest+"\n"), 0600); err != nil {
		return err
	}
	if err = syncPath(file+".sha256", false); err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = os.Rename(pending, target); err != nil {
		return err
	}
	for path := target; path != filepath.Dir(stage); path = filepath.Dir(path) {
		if err = syncPath(path, true); err != nil {
			return err
		}
	}
	return nil
}

func checkExisting(ctx context.Context, dir, pin string) error {
	index, err := storage.Open(ctx, dir, pin)
	if err != nil {
		return err
	}
	defer index.Close()
	if _, err = index.Info(ctx); err != nil {
		return err
	}
	digest, err := index.CheckDigest(ctx)
	if err != nil {
		return err
	}
	if digest == "" {
		_, err = index.Verify(ctx)
	}
	return err
}

func Use(ctx context.Context, dir, pin string) (string, error) {
	if !storage.ValidSnapshot(pin) {
		return "", storage.ErrSnapshot
	}
	return withWriter(ctx, dir, func(dir, stage string) (string, error) {
		if err := checkExisting(ctx, dir, pin); err != nil {
			return "", err
		}
		return activate(ctx, dir, stage, pin)
	})
}

func activate(ctx context.Context, dir, stage, pin string) (string, error) {
	var err error
	pointer := filepath.Join(stage, "active")
	if err = os.WriteFile(pointer, []byte(pin+"\n"), 0600); err != nil {
		return "", err
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	if err = syncPath(pointer, false); err != nil {
		return "", err
	}
	if err = os.Rename(pointer, filepath.Join(dir, "active")); err != nil {
		return "", err
	}
	return pin, syncPath(dir, true)
}

func syncPath(path string, directory bool) error {
	if directory && runtime.GOOS == "windows" {
		return nil
	}
	flags := os.O_RDONLY
	if !directory {
		flags = os.O_RDWR
	}
	f, err := os.OpenFile(path, flags, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}
