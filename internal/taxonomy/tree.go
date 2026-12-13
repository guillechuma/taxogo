package taxonomy

import (
	"context"
	"errors"
	"iter"
)

const (
	MaxTreeDepth = 64
	MaxTreeNodes = 1000
)

var ErrTreeBounds = errors.New("tree depth must be 0–64 and limit must be 1–1000")

func ValidateTreeBounds(depth, limit int) error {
	if depth < 0 || depth > MaxTreeDepth || limit < 1 || limit > MaxTreeNodes {
		return ErrTreeBounds
	}
	return nil
}

// ChildReader returns the first direct children in ascending TaxID order.
type ChildReader interface {
	Children(context.Context, ID, int) ([]Taxon, error)
}

type TreeNode struct {
	Selected bool
	Taxon
	Level     int
	Children  []*TreeNode
	Collapsed []Taxon // hidden ancestors on the incoming edge, parent to child
}

func (n *TreeNode) Omitted() int { return n.ChildCount - len(n.Children) }

type Tree struct {
	Root       *TreeNode
	Size       int
	Truncated  bool
	Simplified bool
}

// Preorder visits parents before their children and keeps each branch contiguous.
func (t Tree) Preorder() iter.Seq[*TreeNode] {
	return func(yield func(*TreeNode) bool) {
		var visit func(*TreeNode) bool
		visit = func(n *TreeNode) bool {
			if !yield(n) {
				return false
			}
			for _, child := range n.Children {
				if !visit(child) {
					return false
				}
			}
			return true
		}
		visit(t.Root)
	}
}

// Subtree allocates the node budget breadth first, so a deep first branch
// cannot crowd out the root's other children. Never fetch an entire wide level.
func Subtree(ctx context.Context, r ChildReader, root Taxon, depth, limit int) (Tree, error) {
	if err := ValidateTreeBounds(depth, limit); err != nil {
		return Tree{}, err
	}
	tree := Tree{Root: &TreeNode{Taxon: root}}
	queue := []*TreeNode{tree.Root}
	seen := map[ID]bool{root.ID: true}
	for i := 0; i < len(queue); i++ {
		if err := ctx.Err(); err != nil {
			return Tree{}, err
		}
		n := queue[i]
		if n.ChildCount < 0 {
			return Tree{}, ErrHierarchy
		}
		take := min(n.ChildCount, limit-len(queue))
		if n.Level == depth {
			take = 0
		}
		if take < n.ChildCount {
			tree.Truncated = true
		}
		if take == 0 {
			continue
		}
		children, err := r.Children(ctx, n.ID, take)
		if err != nil {
			return Tree{}, err
		}
		if len(children) != take {
			return Tree{}, ErrHierarchy
		}
		var previous ID
		for _, c := range children {
			if c.Parent == nil || *c.Parent != n.ID || c.Depth != n.Depth+1 || c.ID <= previous || seen[c.ID] {
				return Tree{}, ErrHierarchy
			}
			previous = c.ID
			seen[c.ID] = true
			child := &TreeNode{Taxon: c, Level: n.Level + 1}
			n.Children = append(n.Children, child)
			queue = append(queue, child)
		}
	}
	tree.Size = len(queue)
	return tree, nil
}
