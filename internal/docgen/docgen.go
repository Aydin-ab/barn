// Package docgen renders what the docs take from Barn's code: the CLI reference, the configuration keys and the
// error codes. It makes tables, code spans and heading ids the way the docs build does.
package docgen

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Table renders rows as a Markdown table, the first row its header, each column padded to its widest cell.
func Table(rows [][]string) string {
	widths := make([]int, len(rows[0]))
	for _, row := range rows {
		for i, c := range row {
			widths[i] = max(widths[i], utf8.RuneCountInString(c))
		}
	}
	var b strings.Builder
	line := func(cells []string) {
		b.WriteString("|")
		for i, c := range cells {
			b.WriteString(" " + c + strings.Repeat(" ", widths[i]-utf8.RuneCountInString(c)) + " |")
		}
		b.WriteString("\n")
	}
	line(rows[0])
	rule := make([]string, len(widths))
	for i, w := range widths {
		rule[i] = strings.Repeat("-", w)
	}
	line(rule)
	for _, row := range rows[1:] {
		line(row)
	}
	return b.String()
}

// codeSpan matches what a sentence names in code, most specific first: paths, config tables, quoted values and
// lists, variables, options, barn commands, constants, snake_case names, files, accounts, folders, placeholders
// and durations.
var codeSpan = regexp.MustCompile(strings.Join([]string{
	`\$XDG_[A-Z_]+/[\w./-]*\w`,
	`~/[\w./-]*\w`,
	`\[[a-z]+\."[^"]+"\]`,
	`\["[^\]]*\]`,
	`"[^"\s][^"]*"`,
	`\$\{?[A-Z][A-Z_]*\}?(?:<[A-Z]+>)?`,
	`--[a-z][a-z-]*`,
	`\bbarn (?:new|list|show|cd|remove|start|attach|switch|finish|reopen|restore|reset|status|accounts|events|watch|init|doctor|config|recipe list|recipe show|recipe new|recipe|cookbook add|cookbook update|cookbook remove|cookbook check|cookbook|completion)\b`,
	`\b[A-Z][A-Z0-9]*_[A-Z0-9_]+\b`,
	`\b[a-z]+(?:_[a-z]+)+\b`,
	`\b[\w-]+\.(?:md|toml|jsonl|json)\b`,
	`\b[a-z-]+:[a-z-]+\b`,
	`\b[a-z]+/\B`,
	`<[a-z-]+>`,
	`(?:/bin/)?\bsh -c\b`,
	`\b(?:true|false)\b`,
	`\b\d+(?:\.\d+)?[smhd](?:\d+[smhd])*\b`,
}, "|"))

// Code puts what s names in code into code spans.
func Code(s string) string { return codeSpan.ReplaceAllString(s, "`$0`") }

var (
	slugDrop  = regexp.MustCompile(`[^\w\s-]`)
	slugSpace = regexp.MustCompile(`[-\s]+`)
)

// Anchor is the id the docs build gives a heading, as Python-Markdown's toc slugify makes it.
func Anchor(title string) string {
	s := strings.ToLower(strings.TrimSpace(slugDrop.ReplaceAllString(title, "")))
	return slugSpace.ReplaceAllString(s, "-")
}

// YAMLRegion puts content between page's # generated:name and # /generated:name comment lines, indented like them.
func YAMLRegion(page, name, content string) (string, error) {
	start := regexp.MustCompile(`(?m)^([ \t]*)# generated:` + regexp.QuoteMeta(name) + `\n`)
	end := regexp.MustCompile(`(?m)^[ \t]*# /generated:` + regexp.QuoteMeta(name) + `$`)
	s, e := start.FindStringSubmatchIndex(page), end.FindStringIndex(page)
	if s == nil || e == nil || e[0] < s[1] {
		return "", fmt.Errorf("no region %s", name)
	}
	var b strings.Builder
	for _, line := range strings.Split(strings.TrimRight(content, "\n"), "\n") {
		b.WriteString(page[s[2]:s[3]] + line + "\n")
	}
	return page[:s[1]] + b.String() + page[e[0]:], nil
}

// Region puts content between page's <!-- generated:name --> and <!-- /generated:name --> lines, with a blank line
// on each side so the docs build sees a table.
func Region(page, name, content string) (string, error) {
	start, end := "<!-- generated:"+name+" -->\n", "<!-- /generated:"+name+" -->"
	i := strings.Index(page, start)
	j := strings.Index(page, end)
	if i < 0 || j < i {
		return "", fmt.Errorf("no region %s", name)
	}
	return page[:i] + start + "\n" + strings.TrimRight(content, "\n") + "\n\n" + page[j:], nil
}
