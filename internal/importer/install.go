package importer

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/gofrs/flock"
	"github.com/guillechuma/taxogo/internal/storage"
)

var (
	ErrBusy     = errors.New("another import is in progress")
	ErrConflict = errors.New("different snapshot already active; choose a fresh --db directory")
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

// Install never replaces an active snapshot. All intermediate files are private
// to the writer until the complete index and then the pointer are renamed.
func Install(ctx context.Context, dir, source string) (string, error) {
	dir, err := storage.Directory(dir)
	if err != nil {
		return "", err
	}
	in, err := os.Open(source)
	if err != nil {
		return "", err
	}
	defer in.Close()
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
	archive, err := os.Create(filepath.Join(stage, "archive"))
	if err != nil {
		return "", err
	}
	defer archive.Close()
	const maxCompressed = 2 << 30
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(hash, archive), io.LimitReader(cancellable{ctx, in}, maxCompressed+1))
	if err != nil {
		return "", err
	}
	if n > maxCompressed {
		return "", invalid("compressed archive exceeds 2 GiB")
	}
	pin := fmt.Sprintf("sha256:%x", hash.Sum(nil))
	current, err := storage.Open(ctx, dir, "")
	if err == nil {
		defer current.Close()
		if current.Snapshot != pin {
			return "", ErrConflict
		}
		return pin, nil
	}
	if !errors.Is(err, storage.ErrMissing) {
		return "", err
	}
	if _, err = archive.Seek(0, 0); err != nil {
		return "", err
	}
	target := filepath.Join(dir, "snapshots", strings.TrimPrefix(pin, "sha256:"), storage.Format)
	if err = ctx.Err(); err != nil {
		return "", err
	}
	final := filepath.Join(target, "index.sqlite")
	if _, err = os.Stat(final); errors.Is(err, os.ErrNotExist) {
		file := filepath.Join(stage, "index.sqlite")
		if err = build(ctx, file, filepath.Base(source), pin, archive); err != nil {
			return "", err
		}
		if err = os.MkdirAll(target, 0700); err != nil {
			return "", err
		}
		if err = os.Rename(file, final); err != nil {
			return "", err
		}
	} else if err != nil {
		return "", err
	}
	index, err := storage.Open(ctx, dir, pin)
	if err != nil {
		return "", err
	}
	_, err = index.Info(ctx)
	index.Close()
	if err != nil {
		return "", err
	}
	for path := target; path != dir; path = filepath.Dir(path) {
		if err = syncPath(path, true); err != nil {
			return "", err
		}
	}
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
