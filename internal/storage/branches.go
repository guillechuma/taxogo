package storage

import (
	"context"

	"github.com/guillechuma/taxogo/internal/taxonomy"
)

// Branch describes a set below a parent. Depth is relative to the parent;
// zero visits every generation. Exclude is used for sibling queries.
type Branch struct {
	Parent  taxonomy.ID
	Depth   int
	Exclude taxonomy.ID
	Rank    string
}

// SQLite's recursive ORDER BY controls the traversal queue. Read it directly
// so a small page can stop early, even when starting at the root. Rank is
// filtered only after expansion. A valid edge always increases stored depth.
func (b Branch) query(count bool) (string, []any) {
	const fields = "taxid,name,rank,parent,depth,child_count"
	selectList := fields
	if count {
		selectList = "count(*)"
	}
	args := []any{b.Parent}
	var query string
	if b.Depth == 1 {
		query = "SELECT " + selectList + " FROM taxa WHERE parent=?"
	} else {
		query = `WITH RECURSIVE walk(taxid,name,rank,parent,depth,child_count,level) AS (
 SELECT taxid,name,rank,parent,depth,child_count,1 FROM taxa WHERE parent=?
 UNION ALL
 SELECT t.taxid,t.name,t.rank,t.parent,t.depth,t.child_count,w.level+1
 FROM walk w JOIN taxa t ON t.parent=w.taxid
 WHERE w.child_count>0 AND t.depth=w.depth+1`
		if b.Depth > 0 {
			query += " AND w.level<?"
			args = append(args, b.Depth)
		}
		if !count {
			query += " ORDER BY 7,1"
		}
		query += ") SELECT " + selectList + " FROM walk WHERE 1"
	}
	if b.Exclude != 0 {
		query += " AND taxid!=?"
		args = append(args, b.Exclude)
	}
	if b.Rank != "" {
		query += " AND rank=?"
		args = append(args, b.Rank)
	}
	if !count && b.Depth == 1 {
		query += " ORDER BY taxid"
	}
	return query, args
}

func (i *Index) CountBranch(ctx context.Context, b Branch) (int64, error) {
	// Each descendant contributes exactly one incoming edge. Sum the
	// outgoing edges of internal nodes above the depth limit, keeping
	// leaves and their names out of the recursive queue.
	if b.Rank == "" && b.Exclude == 0 && b.Depth != 1 {
		const edges = `WITH RECURSIVE parents(taxid,depth,child_count,level) AS (
 SELECT taxid,depth,child_count,0 FROM taxa WHERE taxid=?1 AND child_count>0
 UNION ALL
 SELECT t.taxid,t.depth,t.child_count,p.level+1
 FROM parents p JOIN taxa t ON t.parent=p.taxid
 WHERE t.child_count>0 AND t.depth=p.depth+1 AND (?2=0 OR p.level+1<?2)
 ) SELECT coalesce(sum(child_count),0) FROM parents`
		var n int64
		err := i.db.QueryRowContext(ctx, edges, b.Parent, b.Depth).Scan(&n)
		return n, err
	}
	query, args := b.query(true)
	var n int64
	err := i.db.QueryRowContext(ctx, query, args...).Scan(&n)
	return n, err
}

func (i *Index) BranchPage(ctx context.Context, b Branch, limit, offset int) ([]taxonomy.Taxon, bool, error) {
	query, args := b.query(false)
	rows, err := i.db.QueryContext(ctx, query+" LIMIT ? OFFSET ?", append(args, limit+1, offset)...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var items []taxonomy.Taxon
	for rows.Next() {
		if len(items) == limit {
			return items, true, nil
		}
		var t taxonomy.Taxon
		if err := rows.Scan(&t.ID, &t.Name, &t.Rank, &t.Parent, &t.Depth, &t.ChildCount); err != nil {
			return nil, false, err
		}
		items = append(items, t)
	}
	return items, false, rows.Err()
}

// Children satisfies taxonomy.ChildReader using the indexed direct-child path.
func (i *Index) Children(ctx context.Context, parent taxonomy.ID, limit int) ([]taxonomy.Taxon, error) {
	children, _, err := i.BranchPage(ctx, Branch{Parent: parent, Depth: 1}, limit, 0)
	return children, err
}
