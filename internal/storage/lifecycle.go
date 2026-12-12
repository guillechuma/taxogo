package storage

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func Active(dir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "active"))
	if errors.Is(err, os.ErrNotExist) {
		return "", ErrMissing
	}
	if err != nil {
		return "", err
	}
	pin := strings.TrimSpace(string(data))
	if !ValidSnapshot(pin) {
		return "", ErrCorrupt
	}
	return pin, nil
}

type Installed struct {
	Snapshot string `json:"snapshot"`
	Active   bool   `json:"active"`
	Info
}

// List reads the pointer once so a concurrent switch cannot mark two entries active.
func List(ctx context.Context, dir string) ([]Installed, error) {
	dir, err := Directory(dir)
	if err != nil {
		return nil, err
	}
	active, err := Active(dir)
	if err != nil && !errors.Is(err, ErrMissing) {
		return nil, err
	}
	entries, err := os.ReadDir(filepath.Join(dir, "snapshots"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	result := []Installed{}
	found := active == ""
	for _, entry := range entries {
		pin := "sha256:" + entry.Name()
		if !entry.IsDir() || !ValidSnapshot(pin) {
			continue
		}
		index, err := Open(ctx, dir, pin)
		if errors.Is(err, ErrSnapshot) {
			continue
		}
		if err != nil {
			return nil, err
		}
		info, err := index.Info(ctx)
		index.Close()
		if err != nil {
			return nil, err
		}
		result = append(result, Installed{pin, pin == active, info})
		found = found || pin == active
	}
	if !found {
		return nil, ErrSnapshot
	}
	return result, nil
}

// IndexDigest hashes the published SQLite bytes, distinct from the archive ID.
func IndexDigest(ctx context.Context, path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	buf := make([]byte, 256<<10)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, err := f.Read(buf)
		h.Write(buf[:n])
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
	}
	return fmt.Sprintf("sha256:%x", h.Sum(nil)), nil
}

// CheckDigest returns an empty digest for legacy indexes without a checksum.
func (i *Index) CheckDigest(ctx context.Context) (string, error) {
	var version int
	if err := i.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return "", ErrCorrupt
	}
	expected, err := os.ReadFile(i.path + ".sha256")
	if errors.Is(err, os.ErrNotExist) && version == 0 {
		return "", nil
	}
	if err != nil {
		return "", ErrCorrupt
	}
	actual, err := IndexDigest(ctx, i.path)
	if err != nil {
		return "", err
	}
	if actual != strings.TrimSpace(string(expected)) {
		return "", ErrCorrupt
	}
	return actual, nil
}

// Verify also works for indexes created before file digests were recorded.
func (i *Index) Verify(ctx context.Context) (string, error) {
	digest, err := i.CheckDigest(ctx)
	if err != nil {
		return "", err
	}
	var status string
	if err = i.db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&status); err != nil || status != "ok" {
		return "", ErrCorrupt
	}
	var ok bool
	err = i.db.QueryRowContext(ctx, `SELECT
 (SELECT count(*) FROM metadata)=1 AND
 (SELECT count(*) FROM taxa)=current_count AND
 (SELECT count(*) FROM merged)=merged_count AND
 (SELECT count(*) FROM deleted)=deleted_count AND
 (SELECT count(*) FROM taxa WHERE parent IS NULL)=1 AND
 NOT EXISTS(SELECT 1 FROM pragma_foreign_key_check) AND
 NOT EXISTS(SELECT 1 FROM taxa t LEFT JOIN taxa p ON p.taxid=t.parent
 WHERE t.depth!=coalesce(p.depth+1,0) OR
 t.child_count!=(SELECT count(*) FROM taxa c WHERE c.parent=t.taxid)) AND
 NOT EXISTS(SELECT 1 FROM names n JOIN taxa t USING(taxid)
 WHERE n.class='scientific name' AND t.name!=n.spelling) AND
 (SELECT count(*) FROM names WHERE class='scientific name')=current_count
 FROM metadata`).Scan(&ok)
	if err != nil || !ok {
		return "", ErrCorrupt
	}
	return digest, nil
}
