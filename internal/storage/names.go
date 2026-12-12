package storage

import (
	"context"

	"github.com/guillechuma/taxogo/internal/taxonomy"
)

// Under SQLite BINARY collation the byte immediately after the final
// prefix byte gives an exclusive upper bound, even for multibyte names.
func nameFilter(q taxonomy.NameQuery, excludeExact bool) (string, []any) {
	const base = " WHERE n.normalized "
	where := base + "= ?"
	args := []any{q.Key}
	if !q.Exact {
		end := []byte(q.Key)
		end[len(end)-1]++
		op := ">= ?"
		if excludeExact {
			op = "> ?"
		}
		where = base + op + " AND n.normalized < ?"
		args = append(args, string(end))
	}
	if q.Class != "" {
		where += " AND n.class=?"
		args = append(args, q.Class)
	}
	if q.Rank != "" {
		where += " AND t.rank=?"
		args = append(args, q.Rank)
	}
	return where, args
}

func (i *Index) CountNames(ctx context.Context, q taxonomy.NameQuery) (int64, error) {
	where, args := nameFilter(q, false)
	// Every name references a current TaxID. Only rank needs the taxa table.
	// Without a class filter the normalized_names index covers the entire count.
	from := " FROM names n"
	if q.Rank != "" {
		from += " JOIN taxa t ON t.taxid=n.taxid"
	}
	var n int64
	err := i.db.QueryRowContext(ctx, "SELECT count(DISTINCT n.taxid)"+from+where, args...).Scan(&n)
	return n, err
}

// Separate scans preserve index order within each priority group. This lets
// the common first-page case stop before sorting a whole subtree of names.
func (i *Index) Search(ctx context.Context, q taxonomy.NameQuery, limit, offset int) (taxonomy.Matches, error) {
	var result taxonomy.Matches
	seen := map[taxonomy.ID]bool{}
	for _, exact := range []bool{true, false} {
		if !exact && q.Exact {
			break
		}
		group := q
		group.Exact = exact
		where, args := nameFilter(group, !exact)
		kind := "exact"
		if !exact {
			kind = "prefix"
		}
		for _, scientific := range []bool{true, false} {
			if q.Class != "" && (q.Class == "scientific name") != scientific {
				continue
			}
			class := " AND n.class='scientific name'"
			if !scientific {
				class = " AND n.class!='scientific name'"
			}
			rows, err := i.db.QueryContext(ctx, `SELECT t.taxid,t.name,t.rank,t.parent,t.depth,t.child_count,n.spelling,n.class FROM names n JOIN taxa t ON t.taxid=n.taxid`+
				where+class+" ORDER BY n.normalized,n.class,n.spelling,n.taxid", args...)
			if err != nil {
				return result, err
			}
			for rows.Next() {
				m := taxonomy.Match{Type: kind}
				if err = rows.Scan(&m.ID, &m.Name, &m.Rank, &m.Parent, &m.Depth, &m.ChildCount, &m.Spelling, &m.Class); err != nil {
					rows.Close()
					return result, err
				}
				if seen[m.ID] {
					continue
				}
				seen[m.ID] = true
				if len(seen) <= offset {
					continue
				}
				if len(result.Items) == limit {
					result.More = true
					return result, rows.Close()
				}
				result.Items = append(result.Items, m)
			}
			if err = rows.Err(); err != nil {
				return result, err
			}
		}
	}
	return result, nil
}
