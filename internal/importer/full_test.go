package importer

import (
	"os"
	"testing"

	"github.com/guillechuma/taxogo/internal/storage"
)

func TestFullArchive(t *testing.T) {
	source := os.Getenv("TAXOGO_TEST_ARCHIVE")
	if source == "" {
		t.Skip("set TAXOGO_TEST_ARCHIVE to run the full NCBI import")
	}
	dir := t.TempDir()
	pin, err := Install(t.Context(), dir, source)
	if err != nil {
		t.Fatal(err)
	}
	db, err := storage.Open(t.Context(), dir, pin)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	info, err := db.Info(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Log(pin, info)
	human, err := db.Lookup(t.Context(), 9606)
	if err != nil || human.Name != "Homo sapiens" {
		t.Fatal(human, err)
	}
}

func TestNCBIDownload(t *testing.T) {
	if os.Getenv("TAXOGO_TEST_DOWNLOAD") != "1" {
		t.Skip("set TAXOGO_TEST_DOWNLOAD=1 for the live NCBI import")
	}
	dir := t.TempDir()
	pin, err := Install(t.Context(), dir, "")
	if err != nil {
		t.Fatal(err)
	}
	db, err := storage.Open(t.Context(), dir, pin)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	info, err := db.Info(t.Context())
	if err != nil || info.Source != archiveURL {
		t.Fatal(info, err)
	}
	t.Log(pin, info)
	digest, err := db.Verify(t.Context())
	if err != nil || !storage.ValidSnapshot(digest) {
		t.Fatal(digest, err)
	}
	t.Log("verified", digest)
}
