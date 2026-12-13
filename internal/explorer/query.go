package explorer

import (
	"context"
	"errors"
	"io"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/guillechuma/taxogo/internal/output"
	"github.com/guillechuma/taxogo/internal/storage"
	"github.com/guillechuma/taxogo/internal/taxonomy"
)

type result struct {
	envelope output.Object
	newick   string
	bundle   func(io.Writer) error
}

var invalid = errors.New("invalid explorer parameters")
var invalidName = errors.New("expected a nonempty UTF-8 name")

var params = map[string]string{
	"session":  "",
	"get":      "id",
	"lineage":  "id offset limit",
	"children": "id offset limit",
	"names":    "id offset limit",
	"search":   "q rank class exact offset limit",
	"tree":     "id depth limit format",
	"subtree":  "ids simplify format",
	"compare":  "id to",
	"path":     "id to limit offset",
}

func number(q url.Values, key string, fallback, min, max int) (int, error) {
	if !q.Has(key) {
		return fallback, nil
	}
	n, err := strconv.Atoi(q.Get(key))
	if err != nil || n < min || n > max || strconv.Itoa(n) != q.Get(key) {
		return 0, invalid
	}
	return n, nil
}

func (s *Server) query(ctx context.Context, op string, q url.Values) (result, error) {
	var res result
	keys, ok := params[op]
	if !ok {
		return res, invalid
	}
	for k, values := range q {
		if !slices.Contains(strings.Fields(keys), k) || len(values) != 1 || values[0] == "" || !utf8.ValidString(values[0]) || strings.ContainsRune(values[0], 0) {
			return res, invalid
		}
	}
	limit, err := number(q, "limit", 50, 1, 1000)
	if err != nil {
		return res, err
	}
	offset, err := number(q, "offset", 0, 0, 1<<31-1)
	if err != nil {
		return res, err
	}
	db := s.Index
	obj := output.Envelope(db.Snapshot)
	res.envelope = obj
	switch op {
	case "subtree":
		return s.connection(ctx, q)
	case "session":
		info, err := db.Info(ctx)
		if err != nil {
			return res, err
		}
		obj["data"] = output.Object{"version": s.Version, "info": info, "taxid": s.Start}
		return res, nil
	case "search":
		key := taxonomy.NormalizeName(q.Get("q"))
		if key == "" {
			return res, invalidName
		}
		if q.Has("exact") && q.Get("exact") != "true" {
			return res, invalid
		}
		query := taxonomy.NameQuery{Key: key, Class: q.Get("class"), Rank: q.Get("rank"), Exact: q.Has("exact")}
		matches, err := db.Search(ctx, query, limit, offset)
		if err != nil {
			return res, err
		}
		fields, err := output.MatchFields.Select(output.MatchDefaults)
		if err != nil {
			return res, err
		}
		output.Page(obj, fields, matches.Items, matches.More, limit, offset)
		return res, nil
	}
	id, err := taxonomy.ParseID(q.Get("id"))
	if err != nil {
		return res, err
	}
	ids := []taxonomy.ID{id}
	if op == "compare" || op == "path" {
		to, err := taxonomy.ParseID(q.Get("to"))
		if err != nil {
			return res, err
		}
		ids = append(ids, to)
	}
	selection, err := taxonomy.Select(ctx, db, ids)
	if err != nil {
		var input *taxonomy.InputError
		if errors.As(err, &input) {
			return res, input.Err
		}
		return res, err
	}
	t := selection.At(0)
	if len(ids) == 1 {
		if id != t.ID {
			obj["redirect"] = output.Object{"from": id, "to": t.ID}
		}
	} else if redirects := output.Redirects(selection); len(redirects) > 0 {
		obj["redirects"] = redirects
	}
	var rows []taxonomy.Taxon
	var more bool
	switch op {
	case "get":
		obj["data"] = output.TaxonFields.Record(taxonomy.Match{Taxon: t})
		return res, nil
	case "tree":
		depth, err := number(q, "depth", 2, 0, 64)
		if err != nil {
			return res, err
		}
		if q.Has("format") && q.Get("format") != "newick" {
			return res, invalid
		}
		tree, err := taxonomy.Subtree(ctx, db, t, depth, limit)
		if err != nil {
			return res, err
		}
		if q.Has("format") {
			res.newick = output.Newick(tree, db.Snapshot)
		} else {
			obj["data"] = output.TreeRecord(tree, depth, limit, output.TreeFields)
		}
		return res, nil
	case "names":
		names, more, err := db.Names(ctx, t.ID, "", limit, offset)
		if err != nil {
			return res, err
		}
		output.Page(obj, output.NameFields, names, more, limit, offset)
		return res, nil
	case "children":
		rows, more, err = db.BranchPage(ctx, storage.Branch{Parent: t.ID, Depth: 1}, limit, offset)
	case "lineage":
		rows, err = taxonomy.Lineage(ctx, db, t)
	case "compare", "path":
		rel, err := taxonomy.Compare(ctx, db, t, selection.At(1))
		if err != nil {
			return res, err
		}
		if op == "compare" {
			obj["data"] = output.ComparisonFields.Record(rel)
			return res, nil
		}
		rows = rel.Path()
	}
	if err != nil {
		return res, err
	}
	if op != "children" {
		rows = rows[min(offset, len(rows)):]
		more = len(rows) > limit
		rows = rows[:min(limit, len(rows))]
	}
	matches := make([]taxonomy.Match, len(rows))
	for i, t := range rows {
		matches[i].Taxon = t
	}
	output.Page(obj, output.TaxonFields, matches, more, limit, offset)
	return res, nil
}

func (s *Server) connection(ctx context.Context, q url.Values) (result, error) {
	if !q.Has("ids") || strings.Count(q.Get("ids"), ",") >= taxonomy.MaxSelectionInputs ||
		q.Has("simplify") && q.Get("simplify") != "true" || q.Has("format") && q.Get("format") != "bundle" {
		return result{}, invalid
	}
	var ids []taxonomy.ID
	for raw := range strings.SplitSeq(q.Get("ids"), ",") {
		id, err := taxonomy.ParseID(raw)
		if err != nil {
			return result{}, err
		}
		ids = append(ids, id)
	}
	sel, err := taxonomy.Select(ctx, s.Index, ids)
	if err != nil {
		var input *taxonomy.InputError
		if errors.As(err, &input) {
			return result{}, input.Err
		}
		return result{}, err
	}
	tree, err := sel.ConnectingTree(ctx, s.Index, taxonomy.MaxTreeNodes)
	if err != nil {
		return result{}, err
	}
	fields := output.ConnectionFields
	if q.Has("simplify") {
		tree = tree.Simplify()
		fields = output.SimplifiedFields
	}
	obj := output.Envelope(s.Index.Snapshot)
	if redirects := output.Redirects(sel); len(redirects) > 0 {
		obj["redirects"] = redirects
	}
	res := result{envelope: obj}
	if q.Has("format") {
		fields = output.ExportFields(output.SimplifiedFields)
		res.bundle = func(w io.Writer) error { return output.TreeBundle(w, tree, obj, fields) }
	}
	obj["data"] = output.ConnectionRecord(tree, ids, taxonomy.MaxTreeNodes, fields)
	return res, nil
}
