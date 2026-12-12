package importer

import (
	"context"
	"database/sql"
	"io"
	"net/url"
	"path/filepath"
	"time"

	"github.com/guillechuma/taxogo/internal/storage"
)

const staging = `
PRAGMA user_version=1;
CREATE TABLE nodes(taxid INTEGER PRIMARY KEY,parent INTEGER,rank TEXT,extra TEXT);
CREATE TABLE redirects(old_id INTEGER PRIMARY KEY,target INTEGER);
CREATE TABLE deleted(taxid INTEGER PRIMARY KEY);
CREATE TABLE names(taxid INTEGER REFERENCES taxa(taxid),spelling TEXT,unique_name TEXT,class TEXT,normalized TEXT);
CREATE TABLE taxa(taxid INTEGER PRIMARY KEY,name TEXT NOT NULL,rank TEXT,parent INTEGER REFERENCES taxa(taxid),depth INTEGER,child_count INTEGER,extra TEXT);
CREATE TABLE merged(old_id INTEGER PRIMARY KEY,target INTEGER,current_id INTEGER REFERENCES taxa(taxid));
CREATE TABLE metadata(snapshot TEXT,format TEXT,source TEXT,imported_at TEXT,current_count INTEGER,merged_count INTEGER,deleted_count INTEGER);
`

// Visit from the unique root, so a cycle or dangling parent leaves unreachable rows.
// Walk redirects backwards from current IDs for the same reason.
const derive = `
CREATE INDEX node_edges ON nodes(parent);
CREATE INDEX redirect_edges ON redirects(target);
CREATE INDEX spellings ON names(taxid);
CREATE INDEX normalized_names ON names(normalized,taxid);
WITH RECURSIVE tree(id,depth) AS (
 SELECT taxid,0 FROM nodes WHERE taxid=parent
 UNION ALL
 SELECT n.taxid,t.depth+1 FROM tree t JOIN nodes n ON n.parent=t.id WHERE n.taxid!=n.parent
)
INSERT INTO taxa
 SELECT n.taxid,s.spelling,n.rank,nullif(n.parent,n.taxid),t.depth,
 (SELECT count(*) FROM nodes c WHERE c.parent=n.taxid AND c.taxid!=c.parent),n.extra
 FROM tree t JOIN nodes n ON n.taxid=t.id JOIN names s ON s.taxid=n.taxid AND s.class='scientific name';
CREATE INDEX children ON taxa(parent,taxid);
CREATE INDEX taxa_by_rank ON taxa(rank,taxid);
WITH RECURSIVE chain(old_id,target,current_id) AS (
 SELECT r.old_id,r.target,r.target FROM redirects r JOIN taxa t ON t.taxid=r.target
 UNION ALL
 SELECT r.old_id,r.target,c.current_id FROM chain c JOIN redirects r ON r.target=c.old_id
)
INSERT INTO merged SELECT * FROM chain;
`

func build(ctx context.Context, file, source, pin string, r io.Reader) error {
	uri := url.URL{Scheme: "file", Path: filepath.ToSlash(file)}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err = db.ExecContext(ctx, "PRAGMA cache_size=-131072; PRAGMA foreign_keys=OFF;"); err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, staging); err != nil {
		return err
	}
	if err = load(ctx, tx, r); err != nil {
		return err
	}

	checks := []struct{ query, reason string }{
		{"SELECT count(*)!=1 FROM nodes WHERE taxid=parent", "expected one root"},
		{"SELECT EXISTS(SELECT 1 FROM nodes JOIN deleted USING(taxid)) OR EXISTS(SELECT 1 FROM redirects r JOIN nodes n ON r.old_id=n.taxid) OR EXISTS(SELECT 1 FROM redirects r JOIN deleted d ON r.old_id=d.taxid)", "overlapping ID states"},
		{"SELECT EXISTS(SELECT taxid FROM names WHERE class='scientific name' GROUP BY taxid HAVING count(*)>1)", "duplicate scientific name"},
	}
	for _, check := range checks {
		var bad bool
		if err = tx.QueryRowContext(ctx, check.query).Scan(&bad); err != nil {
			return err
		}
		if bad {
			return invalid("%s", check.reason)
		}
	}
	if _, err = tx.ExecContext(ctx, derive); err != nil {
		return err
	}
	var bad bool
	if err = tx.QueryRowContext(ctx, `SELECT
 (SELECT count(*) FROM nodes)!=(SELECT count(*) FROM taxa)
 OR (SELECT count(*) FROM redirects)!=(SELECT count(*) FROM merged)
 OR EXISTS(SELECT 1 FROM pragma_foreign_key_check)`).Scan(&bad); err != nil {
		return err
	}
	if bad {
		return invalid("unreachable node, missing scientific name, orphan name or unresolved redirect")
	}
	if _, err = tx.ExecContext(ctx, "DROP TABLE nodes; DROP TABLE redirects;"); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO metadata SELECT ?,?,?,?,
 (SELECT count(*) FROM taxa),(SELECT count(*) FROM merged),(SELECT count(*) FROM deleted)`,
		pin, storage.Format, source, time.Now().UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	if err = buildCheckpoints(ctx, tx); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	var status string
	if err = db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&status); err != nil {
		return err
	}
	if status != "ok" {
		return storage.ErrCorrupt
	}
	return db.Close()
}
