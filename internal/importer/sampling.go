package importer

import (
	"context"
	"database/sql"
)

// Store one checkpoint per 1024 IDs in both the complete stream (empty
// rank) and each rank's subsequence. The offset is absolute within its
// stream, so readers do not depend on the block size.
func buildCheckpoints(ctx context.Context, tx *sql.Tx) error {
	type block struct {
		rank                                 string
		start, first, size, leaves, maxDepth int64
	}
	var blocks []*block
	current := map[string]*block{}
	add := func(rank string, id, children, depth int64) {
		b := current[rank]
		if b == nil || b.size == 1024 {
			var start int64
			if b != nil {
				start = b.start + b.size
			}
			b = &block{rank: rank, start: start, first: id}
			current[rank] = b
			blocks = append(blocks, b)
		}
		b.size++
		if children == 0 {
			b.leaves++
		}
		b.maxDepth = max(b.maxDepth, depth)
	}
	rows, err := tx.QueryContext(ctx, "SELECT taxid,rank,child_count,depth FROM taxa ORDER BY taxid")
	if err != nil {
		return err
	}
	defer rows.Close()
	var id, children, depth int64
	var rank string
	for rows.Next() {
		if err = rows.Scan(&id, &rank, &children, &depth); err != nil {
			return err
		}
		add("", id, children, depth)
		add(rank, id, children, depth)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `CREATE TABLE checkpoints(
 rank TEXT, start INTEGER, first_id INTEGER, size INTEGER, leaves INTEGER, max_depth INTEGER,
 PRIMARY KEY(rank,start)) WITHOUT ROWID`); err != nil {
		return err
	}
	insert, err := tx.PrepareContext(ctx, "INSERT INTO checkpoints VALUES(?,?,?,?,?,?)")
	if err != nil {
		return err
	}
	defer insert.Close()
	for _, b := range blocks {
		if _, err = insert.ExecContext(ctx, b.rank, b.start, b.first, b.size, b.leaves, b.maxDepth); err != nil {
			return err
		}
	}
	return nil
}
