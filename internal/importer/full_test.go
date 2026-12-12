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
