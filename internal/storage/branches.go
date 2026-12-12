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
