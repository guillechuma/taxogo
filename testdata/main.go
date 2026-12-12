package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/guillechuma/taxogo/internal/importer"
	"github.com/guillechuma/taxogo/internal/testfixture"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: go run ./testdata NEW_DIRECTORY")
		os.Exit(2)
	}
	id, err := create(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(id)
}

func create(dir string) (string, error) {
	if err := os.Mkdir(dir, 0700); err != nil {
		return "", err
	}
	archive := filepath.Join(dir, "fixture.tar.gz")
	if err := testfixture.Archive(archive, testfixture.Members()); err != nil {
		return "", err
	}
	return importer.Install(context.Background(), dir, archive)
}
