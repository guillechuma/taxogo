package output

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/guillechuma/taxogo/internal/taxonomy"
)

var commonTreeFields = Columns[*taxonomy.TreeNode]{
	{"taxid", "integer", func(n *taxonomy.TreeNode) any { return n.ID }},
	{"parent", "integer", func(n *taxonomy.TreeNode) any {
		if n.Level == 0 {
			return nil
		}
		return *n.Parent
	}},
	{"level", "integer", func(n *taxonomy.TreeNode) any { return n.Level }},
	{"name", "string", func(n *taxonomy.TreeNode) any { return n.Name }},
	{"rank", "string", func(n *taxonomy.TreeNode) any { return n.Rank }},
	{"child_count", "integer", func(n *taxonomy.TreeNode) any { return n.ChildCount }},
}

var TreeFields = append(commonTreeFields, field[*taxonomy.TreeNode]{"omitted_children", "integer", func(n *taxonomy.TreeNode) any { return n.Omitted() }})
var ConnectionFields = append(commonTreeFields, field[*taxonomy.TreeNode]{"selected", "boolean", func(n *taxonomy.TreeNode) any { return n.Selected }})

// Keep terminal and Newick labels on one line even for local archives.
func label(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

func TerminalTree(t taxonomy.Tree) string {
	var b strings.Builder
	var visit func(*taxonomy.TreeNode, string, string)
	visit = func(n *taxonomy.TreeNode, prefix, edge string) {
		fmt.Fprintf(&b, "%s%s%s [%d, %s]", prefix, edge, label(n.Name), n.ID, label(n.Rank))
		if t.Truncated && n.Omitted() > 0 {
			fmt.Fprintf(&b, " … (+%d)", n.Omitted())
		}
		if n.Selected {
			b.WriteString(" *")
		}
		b.WriteByte('\n')
		switch edge {
		case "├── ":
			prefix += "│   "
		case "└── ":
			prefix += "    "
		}
		for i, c := range n.Children {
			branch := "├── "
			if i == len(n.Children)-1 {
				branch = "└── "
			}
			visit(c, prefix, branch)
		}
	}
	visit(t.Root, "", "")
	return b.String()
}

// Newick uses quoted labels for both internal and terminal taxa. Comments
// preserve provenance and cut points without inventing branches or lengths.
func Newick(t taxonomy.Tree, snapshot string) string {
	var b strings.Builder
	var visit func(*taxonomy.TreeNode)
	visit = func(n *taxonomy.TreeNode) {
		if len(n.Children) > 0 {
			b.WriteByte('(')
			for i, c := range n.Children {
				if i > 0 {
					b.WriteByte(',')
				}
				visit(c)
			}
			b.WriteByte(')')
		}
		fmt.Fprintf(&b, "'%s|%d'", strings.ReplaceAll(label(n.Name), "'", "''"), n.ID)
		// Some readers keep just one comment per node.
		if n == t.Root {
			fmt.Fprintf(&b, "[snapshot=%s,truncated=%t", snapshot, t.Truncated)
			if t.Truncated && n.Omitted() > 0 {
				fmt.Fprintf(&b, ",omitted_children=%d", n.Omitted())
			}
			if n.Selected {
				b.WriteString(",selected=true")
			}
			b.WriteByte(']')
		} else if n.Selected {
			b.WriteString("[selected=true]")
		} else if t.Truncated && n.Omitted() > 0 {
			fmt.Fprintf(&b, "[omitted_children=%d]", n.Omitted())
		}
	}
	visit(t.Root)
	b.WriteString(";\n")
	return b.String()
}

func TreeNodes(tree taxonomy.Tree, fields Columns[*taxonomy.TreeNode]) []Object {
	nodes := make([]Object, 0, tree.Size)
	for node := range tree.Preorder() {
		nodes = append(nodes, fields.Record(node))
	}
	return nodes
}

func TreeRecord(tree taxonomy.Tree, depth, limit int, fields Columns[*taxonomy.TreeNode]) Object {
	return Object{"root": tree.Root.ID, "depth": depth, "limit": limit, "truncated": tree.Truncated, "nodes": TreeNodes(tree, fields)}
}
