package cli

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/guillechuma/taxogo/internal/output"
	"github.com/guillechuma/taxogo/internal/storage"
	"github.com/guillechuma/taxogo/internal/taxonomy"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func available(root *cobra.Command) []*cobra.Command {
	var result []*cobra.Command
	for _, c := range root.Commands() {
		if !c.IsAvailableCommand() {
			continue
		}
		if c.Runnable() {
			result = append(result, c)
		}
		result = append(result, available(c)...)
	}
	return result
}

func commandPath(c *cobra.Command) string { return strings.TrimPrefix(c.CommandPath(), "taxogo ") }

func summary(c *cobra.Command) output.Object {
	formats := []string{"text", "json"}
	if c.Flags().Lookup("jsonl") != nil {
		formats = append(formats, "jsonl", "tsv")
	}
	if c.Flags().Lookup("newick") != nil {
		formats = append(formats, "newick", "bundle")
	}
	return output.Object{"path": strings.Fields(commandPath(c)), "summary": c.Short, "formats": formats}
}

func (s *session) commands(cmd *cobra.Command, args []string) error {
	var list []output.Object
	var text strings.Builder
	for _, c := range available(cmd.Root()) {
		list = append(list, summary(c))
		fmt.Fprintf(&text, "%s\t%s\n", commandPath(c), c.Short)
	}
	return s.respond(cmd, list, text.String())
}

func (s *session) schema(cmd *cobra.Command, args []string) error {
	for _, c := range available(cmd.Root()) {
		if commandPath(c) != strings.Join(args, " ") {
			continue
		}
		d := summary(c)
		d["arguments"] = strings.Fields(c.Use)[1:]
		d["requires_db"] = c.Flags().Lookup("snapshot") != nil || commandPath(c) == "db use"
		d["supports_stdin"] = c.Flags().Lookup("stdin") != nil
		d["error_schema"] = errorSchema()
		options := output.Object{}
		describe := func(f *pflag.Flag) {
			if f.Name == "help" {
				return
			}
			opt := output.Object{"type": f.Value.Type(), "description": f.Usage}
			switch f.Value.Type() {
			case "int":
				opt["type"] = "integer"
				opt["default"], _ = strconv.Atoi(f.DefValue)
				opt["minimum"] = 0
				if f.Name == "limit" {
					opt["minimum"] = 1
					opt["maximum"] = 1000
				}
			case "bool":
				opt["type"] = "boolean"
				opt["default"] = false
			default:
				if f.Name == "db" {
					opt["default"] = "TAXOGO_DB or user cache"
				} else {
					opt["default"] = f.DefValue
				}
			}
			options["--"+f.Name] = opt
		}
		c.LocalNonPersistentFlags().VisitAll(describe)
		c.InheritedFlags().VisitAll(describe)
		d["options"] = options
		switch c.Name() {
		case "commands", "schema", "version":
			describeDiscovery(c.Name(), d)
		case "serve":
			describeServe(d, options)
		}
		if c.Flags().Lookup("jsonl") != nil {
			d["mutually_exclusive"] = [][]string{{"--json", "--jsonl", "--tsv"}}
		}
		if c.Parent().Name() == "db" || c.Name() == "init" || c.Name() == "update" {
			describeDatabase(c, d)
		}
		if c.Name() == "search" || c.Name() == "resolve" {
			search := c.Name() == "search"
			d["fields"] = output.MatchFields.Schema()
			d["default_fields"] = strings.Split(output.MatchDefaults, ",")
			d["success_schema"] = nameSchema(search)
			codes := []string{"USAGE", "INVALID_FIELD", "INVALID_NAME", "DB_MISSING", "SNAPSHOT_NOT_FOUND", "INDEX_INCOMPATIBLE", "INDEX_CORRUPT", "IO_ERROR"}
			if search {
				options["--count"].(output.Object)["excludes"] = []string{"--limit", "--offset", "--fields"}
				d["ordering"] = "exact before prefix, scientific names first within each group, then normalized name, class, spelling and TaxID"
			} else {
				codes = append(codes, "NAME_NOT_FOUND", "AMBIGUOUS_NAME")
			}
			d["error_codes"] = codes
		}
		if c.Flags().Lookup("jsonl") != nil && c.Name() != "search" && c.Name() != "resolve" {
			describeTaxonQuery(c, d, options)
		}
		if c.Name() == "subtree" || c.Name() == "serve" {
			d["stdin"] = output.Object{"encoding": "UTF-8", "operand_per_line": true, "max_operand_bytes": maxOperand, "positional_arguments": 0, "min_operands": 1, "max_operands": maxSelectionInputs, "atomic": true}
		} else if c.Flags().Lookup("stdin") != nil {
			options["--stdin"].(output.Object)["requires"] = []string{"--jsonl"}
			d["stdin"] = output.Object{
				"encoding": "UTF-8", "operand_per_line": true, "max_operand_bytes": maxOperand,
				"positional_arguments": 0, "partial_failure_exit": 6,
				"line_schema": output.Object{
					"$schema": "https://json-schema.org/draft/2020-12/schema",
					"type":    "object", "required": []string{"line"},
					"properties": output.Object{"line": output.Object{"type": "integer", "minimum": 1}},
					"oneOf":      []any{d["success_schema"], d["error_schema"]},
				},
			}
			d["error_codes"] = append(d["error_codes"].([]string), "INPUT_TOO_LONG")
		}
		if s.json {
			return s.respond(cmd, d, "")
		}
		text, err := json.MarshalIndent(d, "", "  ")
		if err != nil {
			return err
		}
		return s.respond(cmd, d, string(text)+"\n")
	}
	return fmt.Errorf("unknown command %q", strings.Join(args, " "))
}

func describeDiscovery(name string, d output.Object) {
	str := output.Object{"type": "string"}
	stringsList := output.Object{"type": "array", "items": str}
	summaryFields := output.Object{
		"path":    output.Object{"type": "array", "minItems": 1, "items": str},
		"summary": str,
		"formats": output.Object{"type": "array", "minItems": 1, "items": str},
	}
	required := []string{"path", "summary", "formats"}
	var data output.Object
	d["min_arguments"], d["max_arguments"] = 0, 0
	switch name {
	case "commands":
		d["ordering"] = "command path ascending"
		data = output.Object{"type": "array", "items": output.Object{
			"type": "object", "required": required, "properties": summaryFields,
		}}
	case "schema":
		d["min_arguments"], d["max_arguments"] = 1, 2
		required = append(required, "arguments", "options", "requires_db", "supports_stdin", "success_schema", "error_schema", "error_codes")
		summaryFields["arguments"] = stringsList
		summaryFields["options"] = output.Object{"type": "object", "additionalProperties": output.Object{
			"type": "object", "required": []string{"type", "description", "default"},
			"properties": output.Object{"type": str, "description": str},
		}}
		for _, k := range []string{"requires_db", "supports_stdin"} {
			summaryFields[k] = output.Object{"type": "boolean"}
		}
		for _, k := range []string{"success_schema", "error_schema"} {
			summaryFields[k] = output.Object{"type": "object", "required": []string{"$schema", "type", "properties"}}
		}
		summaryFields["error_codes"] = output.Object{"type": "array", "minItems": 1, "items": str}
		data = output.Object{"type": "object", "required": required, "properties": summaryFields}
	case "version":
		data = output.Object{
			"type": "object", "required": []string{"version", "schema_versions"},
			"properties": output.Object{
				"version": str,
				"schema_versions": output.Object{"type": "array", "minItems": 1, "uniqueItems": true,
					"items": output.Object{"type": "integer", "minimum": 1}},
			},
		}
	}
	d["success_schema"] = output.Object{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"type":    "object", "required": []string{"schema_version", "snapshot", "data"},
		"properties": output.Object{"schema_version": output.Object{"const": 1}, "snapshot": output.Object{"type": "null"}, "data": data},
	}
	d["error_codes"] = []string{"USAGE", "IO_ERROR"}
}

func getSchema() output.Object {
	return output.Object{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"type":    "object", "required": []string{"schema_version", "snapshot", "data"},
		"properties": output.Object{
			"schema_version": output.Object{"const": 1},
			"snapshot":       output.Object{"type": "string", "pattern": "^sha256:[a-f0-9]{64}$"},
			"data":           output.Object{"type": "object", "minProperties": 1, "additionalProperties": false, "properties": output.TaxonFields.Schema()},
			"redirect":       output.Object{"type": "object", "required": []string{"from", "to"}, "properties": output.Object{"from": output.Object{"type": "integer"}, "to": output.Object{"type": "integer"}}},
		},
	}
}

func errorSchema() output.Object {
	candidate := output.Object{"type": "object", "required": []string{"taxid", "name"},
		"properties": output.Object{"taxid": output.Object{"type": "integer"}, "name": output.Object{"type": "string"}}}
	ambiguity := output.Object{"type": "object", "required": []string{"candidates", "has_more"},
		"properties": output.Object{
			"candidates": output.Object{"type": "array", "minItems": 2, "maxItems": 5, "items": candidate},
			"has_more":   output.Object{"type": "boolean"},
		}}

	return output.Object{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"type":    "object", "required": []string{"schema_version", "snapshot", "error"},
		"properties": output.Object{
			"schema_version": output.Object{"const": 1},
			"snapshot":       output.Object{"type": []string{"string", "null"}},
			"error": output.Object{"type": "object", "required": []string{"code", "message", "retryable"},
				"if":   output.Object{"properties": output.Object{"code": output.Object{"const": "AMBIGUOUS_NAME"}}},
				"then": output.Object{"required": []string{"details"}, "properties": output.Object{"details": ambiguity}},
				"properties": output.Object{
					"code":      output.Object{"type": "string"},
					"message":   output.Object{"type": "string"},
					"retryable": output.Object{"type": "boolean"},
				}},
		},
	}
}

func infoSchema() output.Object {
	keys := []string{"source", "imported_at", "index_format", "current_count", "merged_count", "deleted_count"}
	fields := output.Object{}
	for _, key := range keys {
		if strings.HasSuffix(key, "_count") {
			fields[key] = output.Object{"type": "integer", "minimum": 0}
		} else {
			fields[key] = output.Object{"type": "string"}
		}
	}
	return output.Object{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"type":    "object", "required": []string{"schema_version", "snapshot", "data"},
		"properties": output.Object{
			"schema_version": output.Object{"const": 1},
			"snapshot":       output.Object{"type": "string", "pattern": "^sha256:[a-f0-9]{64}$"},
			"data":           output.Object{"type": "object", "required": keys, "properties": fields},
		},
	}
}

func nameSchema(search bool) output.Object {
	match := output.Object{"type": "object", "minProperties": 1, "additionalProperties": false, "properties": output.MatchFields.Schema()}
	schema := output.Object{
		"$schema": "https://json-schema.org/draft/2020-12/schema", "type": "object",
		"required":   []string{"schema_version", "snapshot", "data"},
		"properties": output.Object{"schema_version": output.Object{"const": 1}, "snapshot": output.Object{"type": "string", "pattern": "^sha256:[a-f0-9]{64}$"}, "data": match},
	}
	if search {
		collectionSchema(schema)
	}
	return schema
}

func collectionSchema(schema output.Object) {
	props := schema["properties"].(output.Object)
	match := props["data"]
	nonnegative := output.Object{"type": "integer", "minimum": 0}
	page := output.Object{"type": "object", "required": []string{"limit", "offset", "returned", "next_offset"},
		"properties": output.Object{"limit": output.Object{"type": "integer", "minimum": 1, "maximum": 1000}, "offset": nonnegative, "returned": nonnegative, "next_offset": output.Object{"type": []string{"integer", "null"}, "minimum": 0}}}
	props["data"] = output.Object{"oneOf": []output.Object{
		{"type": "array", "maxItems": 1000, "items": match},
		{"type": "object", "required": []string{"count"}, "properties": output.Object{"count": nonnegative}},
	}}
	schema["if"] = output.Object{"properties": output.Object{"data": output.Object{"type": "array"}}}
	schema["then"] = output.Object{"required": []string{"page"}, "properties": output.Object{"page": page}}
	schema["else"] = output.Object{"not": output.Object{"required": []string{"page"}}}
}

func describeTaxonQuery(c *cobra.Command, d, options output.Object) {
	schema := getSchema()
	props := schema["properties"].(output.Object)
	codes := []string{"USAGE", "INVALID_TAXID", "UNKNOWN_TAXID", "DELETED_TAXID", "DB_MISSING", "SNAPSHOT_NOT_FOUND", "INDEX_INCOMPATIBLE", "INDEX_CORRUPT", "IO_ERROR"}
	if c.Annotations["relationship"] != "" || c.Name() == "subtree" {
		delete(props, "redirect")
		props["redirects"] = redirectsSchema()
		d["min_arguments"] = 2
		if c.Name() == "subtree" {
			d["min_arguments"] = 1
			d["max_arguments"] = maxSelectionInputs
			codes = append(codes, "TREE_LIMIT", "INPUT_TOO_LONG")
		} else if c.Name() != "lca" {
			d["max_arguments"] = 2
		}
	}
	if fields := c.Flags().Lookup("fields"); fields != nil {
		codes = append(codes, "INVALID_FIELD")
		d["fields"] = output.TaxonFields.Schema()
		d["default_fields"] = strings.Split(fields.DefValue, ",")
	}
	switch c.Name() {
	case "tree", "subtree":
		describeTree(d, options, props, c.Name() == "subtree")
	case "names":
		d["fields"] = output.NameFields.Schema()
		d["ordering"] = "scientific names first, then class, normalized name, spelling and unique name"
	case "ranks":
		d["fields"] = output.RankFields.Schema()
		d["ordering"] = "count descending, then rank ascending"
	case "stats":
		d["fields"] = output.StatsFields.Schema()
	case "validate":
		fields := output.ValidationFields.Schema()
		fields["status"].(output.Object)["enum"] = []string{"current", "merged", "deleted", "unknown"}
		d["fields"] = fields
		codes = []string{"USAGE", "INVALID_FIELD", "INVALID_TAXID", "DB_MISSING", "SNAPSHOT_NOT_FOUND", "INDEX_INCOMPATIBLE", "INDEX_CORRUPT", "IO_ERROR"}
	case "random":
		delete(props, "redirect")
		codes = []string{"USAGE", "INVALID_FIELD", "NO_MATCH", "DB_MISSING", "SNAPSHOT_NOT_FOUND", "INDEX_INCOMPATIBLE", "INDEX_CORRUPT", "IO_ERROR"}
		props["sample"] = output.Object{"type": "object", "required": []string{"algorithm", "seed"}, "properties": output.Object{
			"algorithm": output.Object{"const": storage.SamplingAlgorithm}, "seed": output.Object{"type": "string", "pattern": "^[0-9]+$"}, "rank": output.Object{"type": "string"},
		}}
		schema["required"] = []string{"schema_version", "snapshot", "data", "sample"}
	case "parent":
		props["data"].(output.Object)["type"] = []string{"object", "null"}
	case "compare":
		fields := output.ComparisonFields.Schema()
		fields["relationship"].(output.Object)["enum"] = []string{"same", "ancestor", "descendant", "sibling", "divergent"}
		d["fields"] = fields
	case "distance", "contains":
		value := output.Object{"type": "integer", "minimum": 0}
		if c.Name() == "contains" {
			value = output.Object{"type": "boolean"}
		}
		props["data"] = output.Object{"type": "object", "required": []string{c.Name()}, "properties": output.Object{c.Name(): value}}
	}
	if fields, ok := d["fields"]; ok && c.Name() != "tree" && c.Name() != "subtree" {
		props["data"].(output.Object)["properties"] = fields
	}
	if order := c.Annotations["ordering"]; order != "" {
		d["ordering"] = order
	}
	if c.Flags().Lookup("count") != nil {
		options["--count"].(output.Object)["excludes"] = []string{"--limit", "--offset", "--fields"}
		collectionSchema(schema)
	}
	d["success_schema"] = schema
	d["error_codes"] = codes
}

func describeDatabase(c *cobra.Command, d output.Object) {
	schema := infoSchema()
	props := schema["properties"].(output.Object)
	codes := []string{"USAGE", "IO_ERROR", "INDEX_CORRUPT", "INDEX_INCOMPATIBLE", "SNAPSHOT_NOT_FOUND"}
	switch c.Name() {
	case "init", "update":
		codes = append(codes, "INVALID_DUMP", "DOWNLOAD_FAILED", "DB_BUSY")
		if c.Name() == "init" {
			codes = append(codes, "SNAPSHOT_CONFLICT")
		}
	case "use":
		codes = append(codes, "DB_BUSY")
	case "info":
		codes = append(codes, "DB_MISSING")
	case "list":
		item := props["data"].(output.Object)
		fields := item["properties"].(output.Object)
		fields["snapshot"] = props["snapshot"]
		fields["active"] = output.Object{"type": "boolean"}
		item["required"] = append(item["required"].([]string), "snapshot", "active")
		props["snapshot"] = output.Object{"type": []string{"string", "null"}, "pattern": "^sha256:[a-f0-9]{64}$"}
		props["data"] = output.Object{"type": "array", "items": item}
		d["ordering"] = "snapshot digest ascending"
	case "verify":
		codes = append(codes, "DB_MISSING")
		props["data"] = output.Object{"type": "object", "required": []string{"valid", "index_digest"}, "properties": output.Object{
			"valid":        output.Object{"const": true},
			"index_digest": output.Object{"type": []string{"string", "null"}, "pattern": "^sha256:[a-f0-9]{64}$"},
		}}
	}
	d["success_schema"] = schema
	d["error_codes"] = codes
}

func describeTree(d, options, props output.Object, connecting bool) {
	d["mutually_exclusive"] = [][]string{{"--json", "--jsonl", "--tsv", "--newick", "--bundle"}}
	options["--portable"].(output.Object)["requires"] = []string{"--newick"}
	options["--bundle"].(output.Object)["files"] = []string{"tree.json", "nodes.tsv", "tree.nwk", "portable.nwk"}
	options["--fields"].(output.Object)["requires_one_of"] = []string{"--json", "--jsonl", "--tsv"}
	options["--limit"].(output.Object)["maximum"] = taxonomy.MaxTreeNodes
	data := output.Object{
		"root":  output.Object{"type": "integer", "minimum": 1},
		"limit": output.Object{"type": "integer", "minimum": 1, "maximum": taxonomy.MaxTreeNodes},
	}
	var required []string
	if connecting {
		fields := output.ExportFields(output.SimplifiedFields).Schema()
		fields["collapsed_taxids"].(output.Object)["items"] = output.Object{"type": "integer", "minimum": 1, "maximum": taxonomy.MaxID}
		d["fields"] = fields
		options["--simplify"].(output.Object)["default_fields"] = strings.Split(output.SimplifiedFields.Names(), ",")
		data["simplified"] = output.Object{"const": true}
		d["ordering"] = "minimal connecting tree in preorder, siblings by ascending TaxID before simplification, inputs in request order"
		required = []string{"root", "inputs", "limit", "nodes"}
		data["inputs"] = output.Object{
			"type": "array", "minItems": 1, "maxItems": maxSelectionInputs,
			"items": output.Object{"type": "integer", "minimum": 1, "maximum": taxonomy.MaxID},
		}
	} else {
		d["fields"] = output.ExportFields(output.TreeFields).Schema()
		d["ordering"] = "allocate breadth first in parent order, siblings by ascending TaxID, emit preorder"
		options["--depth"].(output.Object)["maximum"] = taxonomy.MaxTreeDepth
		required = []string{"root", "depth", "limit", "truncated", "nodes"}
		data["depth"] = output.Object{"type": "integer", "minimum": 0, "maximum": taxonomy.MaxTreeDepth}
		data["truncated"] = output.Object{"type": "boolean"}
	}
	node := output.Object{"type": "object", "minProperties": 1, "additionalProperties": false, "properties": d["fields"]}
	data["nodes"] = output.Object{"type": "array", "minItems": 1, "maxItems": taxonomy.MaxTreeNodes, "items": node}
	props["data"] = output.Object{"type": "object", "required": required, "properties": data}
}

func redirectsSchema() output.Object {
	return output.Object{"type": "array", "items": output.Object{
		"type": "object", "required": []string{"position", "from", "to"},
		"properties": output.Object{"position": output.Object{"type": "integer", "minimum": 1}, "from": output.Object{"type": "integer"}, "to": output.Object{"type": "integer"}},
	}}
}
