package importer

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/guillechuma/taxogo/internal/taxonomy"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

var ErrInvalid = errors.New("invalid taxdump")

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

const maxExpanded = 16 << 30

func load(ctx context.Context, tx *sql.Tx, archive io.Reader) error {
	gz, err := gzip.NewReader(archive)
	if err != nil {
		return invalid("%v", err)
	}
	defer gz.Close()
	limited := &io.LimitedReader{R: gz, N: maxExpanded + 1}
	tr := tar.NewReader(limited)
	seen := map[string]bool{}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return invalid("%v", err)
		}
		name := strings.TrimPrefix(h.Name, "./")
		if h.Typeflag != tar.TypeReg || name != path.Base(name) || strings.ContainsAny(name, "\\:") || name == ".." || h.Size > 4<<30 {
			return invalid("unsafe archive entry %q", h.Name)
		}
		spec, ok := members[name]
		if !ok {
			continue
		}
		if seen[name] {
			return invalid("duplicate %s", name)
		}
		seen[name] = true
		if err := loadRows(ctx, tx, tr, name, spec); err != nil {
			return err
		}
	}
	// Read through the gzip trailer, including its checksum.
	if _, err := io.Copy(io.Discard, limited); err != nil {
		return invalid("%v", err)
	}
	if limited.N == 0 {
		return invalid("expanded archive exceeds 16 GiB")
	}
	for name := range members {
		if !seen[name] {
			return invalid("missing %s", name)
		}
	}
	return nil
}

type member struct {
	columns int
	insert  string
	values  func([]string) ([]any, error)
}

var members = map[string]member{
	"nodes.dmp": {13, "INSERT INTO nodes VALUES (?,?,?,?)", node},
	"names.dmp": {4, "INSERT INTO names VALUES (?,?,?,?,?)", nameRow},
	"merged.dmp": {2, "INSERT INTO redirects VALUES (?,?)", func(f []string) ([]any, error) {
		a, err := taxonomy.ParseID(f[0])
		if err != nil {
			return nil, err
		}
		b, err := taxonomy.ParseID(f[1])
		return []any{a, b}, err
	}},
	"delnodes.dmp": {1, "INSERT INTO deleted VALUES (?)", func(f []string) ([]any, error) {
		id, err := taxonomy.ParseID(f[0])
		return []any{id}, err
	}},
}

func node(f []string) ([]any, error) {
	id, err := taxonomy.ParseID(f[0])
	if err != nil {
		return nil, err
	}
	parent, err := taxonomy.ParseID(f[1])
	if err != nil {
		return nil, err
	}
	if f[2] == "" {
		return nil, errors.New("missing rank")
	}
	return []any{id, parent, f[2], strings.Join(f[3:], "\t|\t")}, nil
}

func nameRow(f []string) ([]any, error) {
	id, err := taxonomy.ParseID(f[0])
	if err != nil {
		return nil, err
	}
	key := strings.Join(strings.Fields(cases.Fold().String(norm.NFC.String(f[1]))), " ")
	if key == "" || f[3] == "" {
		return nil, errors.New("missing name or class")
	}
	return []any{id, f[1], f[2], f[3], key}, nil
}

func loadRows(ctx context.Context, tx *sql.Tx, r io.Reader, name string, spec member) error {
	stmt, err := tx.PrepareContext(ctx, spec.insert)
	if err != nil {
		return err
	}
	defer stmt.Close()
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64<<10), 1<<20)
	line := 0
	for scanner.Scan() {
		line++
		if err := ctx.Err(); err != nil {
			return err
		}
		raw, ok := strings.CutSuffix(scanner.Text(), "\t|")
		fields := strings.Split(raw, "\t|\t")
		if !ok || !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) || len(fields) != spec.columns {
			return invalid("%s:%d: malformed record", name, line)
		}
		values, err := spec.values(fields)
		if err != nil {
			return invalid("%s:%d: %v", name, line, err)
		}
		if _, err = stmt.Exec(values...); err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint") {
				return invalid("%s:%d: duplicate ID", name, line)
			}
			return err
		}
	}
	if err := scanner.Err(); err != nil {
		return invalid("%s:%d: %v", name, line+1, err)
	}
	return nil
}
