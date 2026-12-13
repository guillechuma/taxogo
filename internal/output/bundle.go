package output

import (
	"archive/zip"
	"errors"
	"io"
	"slices"

	"github.com/guillechuma/taxogo/internal/taxonomy"
)

// TreeBundle emits a fixed set of files in a stable order. Store entries
// verbatim with a constant DOS date, independent of clock, host and compressor.
func TreeBundle(w io.Writer, tree taxonomy.Tree, envelope Object, fields Columns[*taxonomy.TreeNode]) error {
	snapshot, ok := envelope["snapshot"].(string)
	if !ok || snapshot == "" {
		return errors.New("tree bundle requires a snapshot")
	}
	z := zip.NewWriter(w)
	write := func(name string, encode func(io.Writer) error) error {
		entry, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store, ModifiedDate: 33}) // 1980-01-01
		if err != nil {
			return err
		}
		return encode(entry)
	}
	if err := write("tree.json", func(w io.Writer) error { return JSON(w, envelope) }); err != nil {
		return err
	}
	if err := write("nodes.tsv", func(w io.Writer) error {
		return fields.TSV(w, slices.Collect(tree.Preorder()))
	}); err != nil {
		return err
	}
	if err := write("tree.nwk", func(w io.Writer) error {
		_, err := io.WriteString(w, Newick(tree, snapshot))
		return err
	}); err != nil {
		return err
	}
	if err := write("portable.nwk", func(w io.Writer) error {
		_, err := io.WriteString(w, PortableNewick(tree))
		return err
	}); err != nil {
		return err
	}
	return z.Close()
}
