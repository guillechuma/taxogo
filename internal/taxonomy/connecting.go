package taxonomy

import (
	"cmp"
	"context"
	"errors"
	"slices"
)

var ErrConnectionLimit = errors.New("connecting tree exceeds the node limit; increase the limit or select fewer taxa")

// ConnectingTree includes exactly the paths from the lowest common ancestor
// to the selected taxa. A node limit is a hard failure, never a partial answer.
func (s Selection) ConnectingTree(ctx context.Context, r Reader, limit int) (Tree, error) {
	if len(s.Taxa) == 0 {
		return Tree{}, ErrEmptySelection
	}
	if limit < 1 || limit > MaxTreeNodes {
		return Tree{}, ErrTreeBounds
	}
	if err := ctx.Err(); err != nil {
		return Tree{}, err
	}
	if len(s.Taxa) > limit {
		return Tree{}, ErrConnectionLimit
	}

	nodes := make(map[ID]*TreeNode)
	levels := make(map[int][]*TreeNode)
	add := func(t Taxon, selected bool) *TreeNode {
		n := &TreeNode{Taxon: t, Selected: selected}
		nodes[t.ID] = n
		levels[t.Depth] = append(levels[t.Depth], n)
		return n
	}
	var root *TreeNode
	depth := 0
	for _, t := range s.Taxa {
		if t.Depth < 0 || t.ChildCount < 0 || nodes[t.ID] != nil {
			return Tree{}, ErrHierarchy
		}
		root = add(t, true)
		depth = max(depth, t.Depth)
	}

	// Process the deepest outstanding nodes together. Reaching an existing
	// parent merges two paths, including when that parent was itself selected.
	active := len(nodes)
	for ; active > 1; depth-- {
		if depth <= 0 {
			return Tree{}, ErrHierarchy
		}
		for _, child := range levels[depth] {
			if err := ctx.Err(); err != nil {
				return Tree{}, err
			}
			if child.Parent == nil {
				return Tree{}, ErrHierarchy
			}
			parent := nodes[*child.Parent]
			if parent == nil {
				if len(nodes) == limit {
					return Tree{}, ErrConnectionLimit
				}
				t, err := Parent(ctx, r, child.Taxon)
				if err != nil {
					return Tree{}, err
				}
				parent = add(*t, false)
			} else {
				if parent.Depth != depth-1 {
					return Tree{}, ErrHierarchy
				}
				active--
			}
			if len(parent.Children) >= parent.ChildCount {
				return Tree{}, ErrHierarchy
			}
			parent.Children = append(parent.Children, child)
			root = parent
		}
	}
	// Validate the shared ancestry once without charging it to the result.
	for ancestor := &root.Taxon; ancestor != nil; {
		if err := ctx.Err(); err != nil {
			return Tree{}, err
		}
		next, err := Parent(ctx, r, *ancestor)
		if err != nil {
			return Tree{}, err
		}
		ancestor = next
	}
	for _, n := range nodes {
		n.Level = n.Depth - root.Depth
		slices.SortFunc(n.Children, func(a, b *TreeNode) int { return cmp.Compare(a.ID, b.ID) })
	}
	return Tree{Root: root, Size: len(nodes)}, nil
}

// Simplify returns a compact view of a connecting tree. Preserve the actual
// Taxon.Parent and Depth, even when the displayed edge spans several ranks.
func (t Tree) Simplify() Tree {
	if t.Root == nil || t.Truncated || t.Simplified {
		return t
	}
	out := Tree{Simplified: true}
	var retain func(*TreeNode, int) *TreeNode
	retain = func(n *TreeNode, level int) *TreeNode {
		out.Size++
		kept := &TreeNode{Taxon: n.Taxon, Selected: n.Selected, Level: level}
		// Keep the full tree's branch order even if endpoints have different IDs.
		for _, child := range n.Children {
			var path []Taxon
			for !child.Selected && len(child.Children) == 1 {
				path = append(path, child.Taxon)
				child = child.Children[0]
			}
			next := retain(child, level+1)
			next.Collapsed = path
			kept.Children = append(kept.Children, next)
		}
		return kept
	}
	out.Root = retain(t.Root, 0)
	return out
}

// ViewParent returns the parent in this tree, which can differ from the
// immediate classification parent for a root or a collapsed path.
func (n *TreeNode) ViewParent() *ID {
	if n.Level == 0 {
		return nil
	}
	if len(n.Collapsed) > 0 {
		return n.Collapsed[0].Parent
	}
	return n.Parent
}
