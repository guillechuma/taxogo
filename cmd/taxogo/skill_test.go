package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// Exercise the actual documented argv without running Markdown through a shell.
// Examples use whitespace-separated words and one quoted snapshot variable.
func checkSkill(t *testing.T, run func(int, ...string) string, pin string) {
	doc, err := os.ReadFile("../../skills/taxogo/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	var listing struct{ Data []struct{ Path []string } }
	if err := json.Unmarshal([]byte(run(0, "commands", "--json")), &listing); err != nil {
		t.Fatal(err)
	}
	paths := map[string][]string{}
	for _, cmd := range listing.Data {
		paths[strings.Join(cmd.Path, " ")] = cmd.Path
	}
	seen := map[string]bool{}
	inBlock := false
	for _, line := range strings.Split(string(doc), "\n") {
		if line == "```sh" {
			inBlock = true
			continue
		}
		if line == "```" {
			inBlock = false
			continue
		}
		if !inBlock || line == "" {
			continue
		}
		words := strings.Fields(strings.ReplaceAll(line, `"$snapshot"`, pin))
		if len(words) < 3 || words[0] != "taxogo" {
			t.Fatalf("unexpected example %q", line)
		}
		args := words[1:]
		path := args[0]
		if path == "db" {
			path += " " + args[1]
		}
		if paths[path] == nil {
			t.Fatalf("undiscoverable command %s", path)
		}
		seen[path] = true
		var schema struct {
			Data struct {
				Options map[string]any
				Fields  map[string]any
			}
		}
		request := append([]string{"schema"}, paths[path]...)
		if err := json.Unmarshal([]byte(run(0, append(request, "--json")...)), &schema); err != nil {
			t.Fatal(err)
		}
		for i, arg := range args {
			if strings.HasPrefix(arg, "--") && schema.Data.Options[arg] == nil {
				t.Fatalf("undocumented option %s in %q", arg, line)
			}
			if arg == "--fields" && i+1 < len(args) {
				for _, field := range strings.Split(args[i+1], ",") {
					if schema.Data.Fields[field] == nil {
						t.Fatalf("undocumented field %s in %q", field, line)
					}
				}
			}
		}
		var result struct {
			Snapshot string
			Data     json.RawMessage
		}
		if err := json.Unmarshal([]byte(run(0, args...)), &result); err != nil || result.Data == nil {
			t.Fatalf("invalid response for %q: %v", line, err)
		}
		if schema.Data.Options["--snapshot"] != nil && result.Snapshot != pin {
			t.Fatalf("wrong snapshot for %q", line)
		}
	}
	for _, path := range []string{"commands", "schema", "db info", "resolve", "lineage"} {
		if !seen[path] {
			t.Errorf("missing workflow example for %s", path)
		}
	}
}
