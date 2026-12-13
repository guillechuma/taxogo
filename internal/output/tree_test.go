package output

import (
	"testing"

	"github.com/guillechuma/taxogo/internal/taxonomy"
)

func TestTreeLabelsAndCutoffs(t *testing.T) {
	node := func(id taxonomy.ID, name string, count int) *taxonomy.TreeNode {
		return &taxonomy.TreeNode{Taxon: taxonomy.Taxon{ID: id, Name: name, Rank: "no rank", ChildCount: count}}
	}
	root := node(1, "root", 3)
	left := node(2, "O'Brien, (α):x", 1)
	left.Children = []*taxonomy.TreeNode{node(4, "tip", 0)}
	root.Children = []*taxonomy.TreeNode{left, node(3, "line\n\x1b", 2)}
	tree := taxonomy.Tree{Root: root, Truncated: true, Size: 4}
	want := "root [1, no rank] … (+1)\n├── O'Brien, (α):x [2, no rank]\n│   └── tip [4, no rank]\n└── line   [3, no rank] … (+2)\n"
	if got := TerminalTree(tree); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := PortableNewick(tree); got != "((taxid4)taxid2,taxid3)taxid1;\n" {
		t.Fatal(got)
	}
	want = "(('tip|4')'O''Brien, (α):x|2','line  |3'[omitted_children=2])'root|1'[snapshot=sha256:abc,truncated=true,omitted_children=1];\n"
	if got := Newick(tree, "sha256:abc"); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
