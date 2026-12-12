package storage

import (
	"context"
	"math/rand/v2"

	"github.com/guillechuma/taxogo/internal/taxonomy"
)

func nameScope(id taxonomy.ID, class string) (string, []any) {
	where := " FROM names WHERE taxid=?"
	args := []any{id}
	if class != "" {
		where += " AND class=?"
		args = append(args, class)
	}
	return where, args
}

func (i *Index) NameCount(ctx context.Context, id taxonomy.ID, class string) (int64, error) {
	where, args := nameScope(id, class)
	var count int64
	err := i.db.QueryRowContext(ctx, "SELECT count(*)"+where, args...).Scan(&count)
	return count, err
}

func (i *Index) Names(ctx context.Context, id taxonomy.ID, class string, limit, offset int) ([]taxonomy.Name, bool, error) {
	where, args := nameScope(id, class)
	rows, err := i.db.QueryContext(ctx, "SELECT spelling,class,unique_name"+where+
		` ORDER BY class!='scientific name',class,normalized,spelling,unique_name LIMIT ? OFFSET ?`, append(args, limit+1, offset)...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var items []taxonomy.Name
	for rows.Next() {
		if len(items) == limit {
			return items, true, nil
		}
		n := taxonomy.Name{ID: id}
		if err = rows.Scan(&n.Spelling, &n.Class, &n.Unique); err != nil {
			return nil, false, err
		}
		items = append(items, n)
	}
	return items, false, rows.Err()
}

// Stats aggregates one row per rank. At the root the validated tree spans
// the entire table, so no recursive walk is needed.
func (i *Index) Stats(ctx context.Context, root taxonomy.Taxon) (taxonomy.Stats, error) {
	stats := taxonomy.Stats{Root: root}
	const aggregate = `SELECT rank,count(*),sum(child_count=0),max(depth) FROM `
	const group = ` GROUP BY rank ORDER BY count(*) DESC,rank`
	query := aggregate + "taxa NOT INDEXED" + group
	var args []any
	if root.Parent != nil {
		query = `WITH RECURSIVE subtree(taxid,rank,child_count,depth) AS (
 SELECT taxid,rank,child_count,depth FROM taxa WHERE taxid=?
 UNION ALL
 SELECT t.taxid,t.rank,t.child_count,t.depth FROM subtree s JOIN taxa t ON t.parent=s.taxid
 WHERE s.child_count>0 AND t.depth=s.depth+1
 ) ` + aggregate + "subtree" + group
		args = []any{root.ID}
	}
	rows, err := i.db.QueryContext(ctx, query, args...)
	if err != nil {
		return stats, err
	}
	defer rows.Close()
	for rows.Next() {
		var r taxonomy.RankCount
		var leaves int64
		var depth int
		if err := rows.Scan(&r.Rank, &r.Count, &leaves, &depth); err != nil {
			return stats, err
		}
		stats.Total += r.Count
		stats.Leaves += leaves
		stats.Height = max(stats.Height, depth-root.Depth)
		if r.Rank == "species" {
			stats.Species = r.Count
		}
		stats.Ranks = append(stats.Ranks, r)
	}
	return stats, rows.Err()
}

const SamplingAlgorithm = "pcg-taxid-v1"

// Random samples an ordinal in a stable ordering. Drawing a numeric TaxID
// and rounding up to the nearest record would favor IDs after large gaps.
func (i *Index) Random(ctx context.Context, rank string, seed uint64) (taxonomy.Taxon, error) {
	var n int64
	var args []any
	query := "SELECT taxid FROM taxa"
	if rank == "" {
		info, err := i.Info(ctx)
		if err != nil {
			return taxonomy.Taxon{}, err
		}
		n = info.Current
	} else {
		query += " WHERE rank=?"
		args = append(args, rank)
		if err := i.db.QueryRowContext(ctx, "SELECT count(*) FROM taxa WHERE rank=?", rank).Scan(&n); err != nil {
			return taxonomy.Taxon{}, err
		}
	}
	if n == 0 {
		return taxonomy.Taxon{}, taxonomy.ErrNoMatch
	}
	rng := rand.New(rand.NewPCG(seed, 0))
	offset := rng.Int64N(n)
	var id taxonomy.ID
	if err := i.db.QueryRowContext(ctx, query+" ORDER BY taxid LIMIT 1 OFFSET ?", append(args, offset)...).Scan(&id); err != nil {
		return taxonomy.Taxon{}, err
	}
	return i.Lookup(ctx, id)
}
