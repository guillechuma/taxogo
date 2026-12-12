// Package testfixture builds a disposable synthetic taxonomy for CLI tests.
package testfixture

import (
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"

	"github.com/guillechuma/taxogo/internal/storage"
)

//go:embed fixture.sql
var script string

func Create(dir string) (string, error) {
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(script)))
	snapshot := "sha256:" + hash
	// Require a new directory so a demo cannot replace an existing database.
	if err := os.Mkdir(dir, 0700); err != nil {
		return "", err
	}
	index := filepath.Join(dir, "snapshots", hash, storage.Format)
	if err := os.MkdirAll(index, 0700); err != nil {
		return "", err
	}
	db, err := sql.Open("sqlite", filepath.Join(index, "index.sqlite"))
	if err != nil {
		return "", err
	}
	if _, err = db.Exec(script); err == nil {
		_, err = db.Exec("INSERT INTO metadata VALUES (?,?)", snapshot, storage.Format)
	}
	closeErr := db.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	return snapshot, os.WriteFile(filepath.Join(dir, "active"), []byte(snapshot+"\n"), 0600)
}
