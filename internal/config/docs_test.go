package config

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/docgen"
	"github.com/Aydin-ab/barn/internal/testutil"
)

const configReference = "../../docs/pages/reference/config/index.md"

// The configuration reference's key tables come from the JSON Schemas, so the docs and the editor hints match.
// make docs rewrites them.
func TestConfigReferenceMatchesTheSchemas(t *testing.T) {
	config, recipe := decodeSchema(t, Schema), decodeSchema(t, RecipeSchema)
	defs := config.object("$defs")
	var top [][]string
	for _, key := range config.object("properties").keys {
		node := config.object("properties").object(key)
		if node.str("type") == "object" || strings.HasSuffix(node.str("$ref"), "/steps") || strings.HasSuffix(node.str("$ref"), "/events") {
			continue
		}
		top = append(top, keyRow(key, node, defs))
	}
	var accounts [][]string
	for _, harness := range config.object("properties").object("accounts").object("properties").keys {
		desc := config.object("properties").object("accounts").object("properties").object(harness).str("description")
		_, folder, ok := strings.Cut(desc, "The folder is: ")
		if harness == "fake" || !ok {
			continue
		}
		accounts = append(accounts, []string{"`" + harness + "`", cellText(sentenceCase(folder))})
	}
	handlers := [][]string{{"`shell`", "Shell command", cellText(defs.object("shell").object("properties").object("shell").str("description"))}}
	sent, started := defs.object("sentMessage").object("properties"), defs.object("message").object("properties")
	for _, key := range sent.keys {
		meaning := cellText(describe(sent.object(key), defs))
		if _, inBoth := started.values[key]; !inBoth {
			meaning += ". Only on `write_task` and events"
		}
		handlers = append(handlers, []string{"`" + key + "`", "Message", meaning})
	}
	handlers = append(handlers, []string{"`switch_to`", "`switch_to`", cellText(describe(defs.object("switchTo"), defs))})
	var recipeKeys [][]string
	for _, key := range recipe.object("properties").keys {
		recipeKeys = append(recipeKeys, keyRow(key, recipe.object("properties").object(key), recipe.object("$defs")))
	}
	header := []string{"Key", "Type", "Meaning"}
	testutil.GoldenRegions(t, configReference, map[string]string{
		"config-keys":  docgen.Table(append([][]string{header}, top...)),
		"accounts":     docgen.Table(append([][]string{{"Harness", "The folder is"}}, accounts...)),
		"harness-keys": docgen.Table(append([][]string{header}, rows(defs.object("harness").object("properties"), defs)...)),
		"watch-keys":   docgen.Table(append([][]string{header}, rows(config.object("properties").object("watch").object("properties"), defs)...)),
		"handler-keys": docgen.Table(append([][]string{{"Key", "Handler", "Meaning"}}, handlers...)),
		"recipe-keys":  docgen.Table(append([][]string{header}, recipeKeys...)),
	})
}

func rows(props, defs *object) [][]string {
	var out [][]string
	for _, key := range props.keys {
		out = append(out, keyRow(key, props.object(key), defs))
	}
	return out
}

// keyRow is a key's row: its name, its type and what it means, with its default when the schema gives one.
func keyRow(key string, node, defs *object) []string {
	meaning := cellText(describe(node, defs))
	if d, ok := lookup(node, defs, "default"); ok {
		literal, _ := json.Marshal(d)
		meaning += ". Default: `" + strings.ReplaceAll(string(literal), ",", ", ") + "`"
	}
	return []string{"`" + key + "`", typeName(node, defs), meaning}
}

// describe is a node's description, or the description of the definition it refers to.
func describe(node, defs *object) string {
	d, _ := lookup(node, defs, "description")
	s, _ := d.(string)
	return s
}

// lookup finds a field on node, or on the definitions node refers to.
func lookup(node, defs *object, field string) (any, bool) {
	for node != nil {
		if v, ok := node.values[field]; ok {
			return v, true
		}
		ref := node.str("$ref")
		if ref == "" {
			return nil, false
		}
		node = defs.object(strings.TrimPrefix(ref, "#/$defs/"))
	}
	return nil, false
}

var friendly = map[string]string{"folder": "path", "account": "account", "recipeName": "name", "duration": "duration", "args": "list of strings", "harnessArgs": "list of strings", "usage": "duration or `\"off\"`"}

func typeName(node, defs *object) string {
	if ref := strings.TrimPrefix(node.str("$ref"), "#/$defs/"); ref != "" {
		if name, ok := friendly[ref]; ok {
			return name
		}
		return typeName(defs.object(ref), defs)
	}
	if enum, ok := node.values["enum"].([]any); ok {
		quoted := make([]string, len(enum))
		for i, v := range enum {
			quoted[i] = "`\"" + v.(string) + "\"`"
		}
		return strings.Join(quoted, " or ")
	}
	switch node.str("type") {
	case "boolean":
		return "`true` or `false`"
	case "array":
		if items := node.object("items"); items != nil && strings.HasSuffix(items.str("$ref"), "/recipeName") {
			return "list of names"
		}
		return "list"
	case "object":
		return "table"
	}
	return "string"
}

func sentenceCase(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// cellText is a description as a table cell: code in code, and no full stop at the end.
func cellText(s string) string { return strings.TrimSuffix(docgen.Code(strings.TrimSpace(s)), ".") }

// object is a JSON object that keeps its keys in order, as the schema lists them.
type object struct {
	keys   []string
	values map[string]any
}

func (o *object) object(key string) *object {
	if o == nil {
		return nil
	}
	v, _ := o.values[key].(*object)
	return v
}

func (o *object) str(key string) string {
	if o == nil {
		return ""
	}
	s, _ := o.values[key].(string)
	return s
}

func decodeSchema(t *testing.T, schema string) *object {
	t.Helper()
	v, err := decodeValue(json.NewDecoder(bytes.NewReader([]byte(schema))))
	if err != nil {
		t.Fatal(err)
	}
	return v.(*object)
}

func decodeValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch tok {
	case json.Delim('{'):
		o := &object{values: map[string]any{}}
		for dec.More() {
			k, err := dec.Token()
			if err != nil {
				return nil, err
			}
			v, err := decodeValue(dec)
			if err != nil {
				return nil, err
			}
			o.keys = append(o.keys, k.(string))
			o.values[k.(string)] = v
		}
		_, err = dec.Token()
		return o, err
	case json.Delim('['):
		list := []any{}
		for dec.More() {
			v, err := decodeValue(dec)
			if err != nil {
				return nil, err
			}
			list = append(list, v)
		}
		_, err = dec.Token()
		return list, err
	}
	return tok, nil
}
