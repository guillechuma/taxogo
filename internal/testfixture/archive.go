package testfixture

import (
	"archive/tar"
	"compress/gzip"
	"maps"
	"os"
	"slices"
	"strings"
)

func row(values ...string) string { return strings.Join(values, "\t|\t") + "\t|\n" }
func Node(id, parent, rank string) string {
	return row(id, parent, rank, "", "0", "0", "1", "0", "0", "0", "0", "0", "")
}

func Members() map[string]string {
	return map[string]string{
		"nodes.dmp":    Node("9606", "9605", "species") + Node("1", "1", "no rank") + Node("9605", "1", "genus"),
		"names.dmp":    row("9606", "Homo sapiens", "", "scientific name") + row("1", "root", "", "scientific name") + row("9605", "Homo", "", "scientific name") + row("9606", "human", "", "common name"),
		"merged.dmp":   row("101", "100") + row("100", "9606"),
		"delnodes.dmp": row("102"),
	}
}

func Archive(file string, members map[string]string) error {
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for _, name := range slices.Sorted(maps.Keys(members)) {
		data := members[name]
		if err = tw.WriteHeader(&tar.Header{Name: name, Mode: 0600, Size: int64(len(data))}); err != nil {
			return err
		}
		if _, err = tw.Write([]byte(data)); err != nil {
			return err
		}
	}
	if err = tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}
