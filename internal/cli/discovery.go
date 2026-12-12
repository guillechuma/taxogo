package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/guillechuma/taxogo/internal/output"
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
	return output.Object{"path": strings.Fields(commandPath(c)), "summary": c.Short, "formats": []string{"text", "json"}}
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
		d["requires_db"] = c.Name() == "get" || c.Name() == "info"
		d["supports_stdin"] = false
		d["error_schema"] = errorSchema()
		options := output.Object{}
		describe := func(f *pflag.Flag) {
			if f.Name == "help" {
				return
			}
			opt := output.Object{"type": f.Value.Type(), "description": f.Usage}
			if f.Name == "json" {
				opt["default"] = false
			} else if f.Name == "db" {
				opt["default"] = "TAXOGO_DB or user cache"
			} else {
				opt["default"] = f.DefValue
			}
			options["--"+f.Name] = opt
		}
		c.LocalNonPersistentFlags().VisitAll(describe)
		c.InheritedFlags().VisitAll(describe)
		d["options"] = options
		if c.Name() == "init" || c.Name() == "info" {
			d["success_schema"] = infoSchema()
			codes := []string{"USAGE", "IO_ERROR", "INDEX_CORRUPT", "INDEX_INCOMPATIBLE", "SNAPSHOT_NOT_FOUND"}
			if c.Name() == "init" {
				codes = append(codes, "INVALID_DUMP", "DB_BUSY", "SNAPSHOT_CONFLICT")
			} else {
				codes = append(codes, "DB_MISSING")
			}
			d["error_codes"] = codes
		}
		if c.Name() == "get" {
			d["fields"] = output.FieldSchema()
			d["default_fields"] = strings.Split(output.Defaults, ",")
			d["success_schema"] = getSchema()
			d["error_codes"] = []string{"USAGE", "INVALID_FIELD", "INVALID_TAXID", "UNKNOWN_TAXID", "DELETED_TAXID", "DB_MISSING", "SNAPSHOT_NOT_FOUND", "INDEX_INCOMPATIBLE", "INDEX_CORRUPT", "IO_ERROR"}
		}
		text, err := json.MarshalIndent(d, "", "  ")
		if err != nil {
			return err
		}
		return s.respond(cmd, d, string(text)+"\n")
	}
	return fmt.Errorf("unknown command %q", strings.Join(args, " "))
}

func getSchema() output.Object {
	return output.Object{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"type":    "object", "required": []string{"schema_version", "snapshot", "data"},
		"properties": output.Object{
			"schema_version": output.Object{"const": 1},
			"snapshot":       output.Object{"type": "string", "pattern": "^sha256:[a-f0-9]{64}$"},
			"data":           output.Object{"type": "object", "minProperties": 1, "additionalProperties": false, "properties": output.FieldSchema()},
			"redirect":       output.Object{"type": "object", "required": []string{"from", "to"}, "properties": output.Object{"from": output.Object{"type": "integer"}, "to": output.Object{"type": "integer"}}},
		},
	}
}

func errorSchema() output.Object {
	return output.Object{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"type":    "object", "required": []string{"schema_version", "snapshot", "error"},
		"properties": output.Object{
			"schema_version": output.Object{"const": 1},
			"snapshot":       output.Object{"type": []string{"string", "null"}},
			"error": output.Object{"type": "object", "required": []string{"code", "message", "retryable"},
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
