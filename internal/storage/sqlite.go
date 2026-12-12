package storage

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/guillechuma/taxogo/internal/taxonomy"
	_ "modernc.org/sqlite"
)

const Format = "1"

var (
	ErrMissing      = errors.New("no active taxonomy database; check --db or TAXOGO_DB")
	ErrSnapshot     = errors.New("snapshot is not installed")
	ErrIncompatible = errors.New("unsupported index version")
	ErrCorrupt      = errors.New("invalid taxonomy index; rebuild the snapshot")
	digest          = regexp.MustCompile("^sha256:[a-f0-9]{64}$")
)

func ValidSnapshot(s string) bool { return digest.MatchString(s) }

type Index struct {
	db       *sql.DB
	Snapshot string
}

func (i *Index) Close() error { return i.db.Close() }

func Directory(dir string) (string, error) {
	if dir == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(cache, "taxogo")
	}
	return filepath.Abs(dir)
}

func Open(ctx context.Context, dir, pin string) (*Index, error) {
	dir, err := Directory(dir)
	if err != nil {
		return nil, err
	}
	if pin == "" {
		data, err := os.ReadFile(filepath.Join(dir, "active"))
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrMissing
		}
		if err != nil {
			return nil, err
		}
		pin = strings.TrimSpace(string(data))
	}
	if !ValidSnapshot(pin) {
		return nil, ErrCorrupt
	}
	path, err := filepath.Abs(filepath.Join(dir, "snapshots", strings.TrimPrefix(pin, "sha256:"), Format, "index.sqlite"))
	if err != nil {
		return nil, err
	}
	if _, err = os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil, ErrSnapshot
	} else if err != nil {
		return nil, err
	}
	uri := url.URL{Scheme: "file", Path: filepath.ToSlash(path), RawQuery: "mode=ro"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, err
	}
	var id, format string
	err = db.QueryRowContext(ctx, "SELECT snapshot, format FROM metadata").Scan(&id, &format)
	if err != nil || id != pin || format != Format {
		db.Close()
		if err == nil && id == pin {
			return nil, ErrIncompatible
		}
		return nil, ErrCorrupt
	}
	return &Index{db: db, Snapshot: id}, nil
}

// Redirects are flattened at import so the number of reads is bounded.
func (i *Index) Lookup(ctx context.Context, id taxonomy.ID) (taxonomy.Taxon, error) {
	var t taxonomy.Taxon
	err := i.db.QueryRowContext(ctx, `
 SELECT taxid,name,rank,parent,depth,child_count FROM taxa
 WHERE taxid=coalesce((SELECT current_id FROM merged WHERE old_id=?1),?1)`, id).
		Scan(&t.ID, &t.Name, &t.Rank, &t.Parent, &t.Depth, &t.ChildCount)
	if err == nil {
		return t, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return t, ErrCorrupt
	}
	var deleted, merged bool
	err = i.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM deleted WHERE taxid=?1),
 EXISTS(SELECT 1 FROM merged WHERE old_id=?1)`, id).Scan(&deleted, &merged)
	if err != nil || merged {
		return t, ErrCorrupt
	}
	if deleted {
		return t, taxonomy.ErrDeleted
	}
	return t, taxonomy.ErrUnknown
}

type Info struct {
	Source     string `json:"source"`
	ImportedAt string `json:"imported_at"`
	Format     string `json:"index_format"`
	Current    int64  `json:"current_count"`
	Merged     int64  `json:"merged_count"`
	Deleted    int64  `json:"deleted_count"`
}

func (i *Index) Info(ctx context.Context) (Info, error) {
	var info Info
	err := i.db.QueryRowContext(ctx, "SELECT source,imported_at,format,current_count,merged_count,deleted_count FROM metadata").
		Scan(&info.Source, &info.ImportedAt, &info.Format, &info.Current, &info.Merged, &info.Deleted)
	if err != nil {
		return info, ErrCorrupt
	}
	return info, nil
}
