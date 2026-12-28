package frontmatter

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/Aydin-ab/barn/internal/model"
)

// dump is yaml.safe_dump(meta, sort_keys=False, allow_unicode=True, default_flow_style=False): a port of
// PyYAML's emitter for the plain values a Dict holds, so a TASK.md Barn rewrites reads as Python wrote it.
func dump(meta *model.Dict) string {
	e := &emitter{whitespace: true, indention: true, indent: -1}
	e.node(meta, true, false, false, false)
	e.writeIndent()
	return e.out.String()
}

const (
	bestIndent = 2
	bestWidth  = 80
)

type scalarEvent struct {
	tag      string
	value    []rune
	implicit [2]bool
}

// represent is PyYAML's SafeRepresenter for a scalar. Anything it doesn't know is written as its str().
func represent(v any) scalarEvent {
	tag, value := tagStr, ""
	switch v := v.(type) {
	case nil:
		tag, value = tagNull, "null"
	case bool:
		tag, value = tagBool, "false"
		if v {
			value = "true"
		}
	case int:
		tag, value = tagInt, strconv.Itoa(v)
	case int64:
		tag, value = tagInt, strconv.FormatInt(v, 10)
	case *big.Int:
		tag, value = tagInt, v.String()
	case float64:
		tag, value = tagFloat, yamlFloat(v)
	case string:
		value = v
	case model.Date:
		tag, value = tagTimestamp, v.IsoFormat()
	case time.Time:
		tag, value = tagTimestamp, model.PyStr(v)
	default:
		value = model.PyStr(v)
	}
	return scalarEvent{tag, []rune(value), [2]bool{resolvePlain(value) == tag, tag == tagStr}}
}

func yamlFloat(f float64) string {
	switch {
	case math.IsNaN(f):
		return ".nan"
	case math.IsInf(f, 1):
		return ".inf"
	case math.IsInf(f, -1):
		return "-.inf"
	}
	s := strings.ToLower(model.FloatRepr(f))
	if !strings.Contains(s, ".") && strings.Contains(s, "e") {
		s = strings.Replace(s, "e", ".0e", 1)
	}
	return s
}

type emitter struct {
	out        strings.Builder
	column     int
	whitespace bool
	indention  bool
	indent     int
	indents    []int
	flowLevel  int

	mappingContext   bool
	simpleKeyContext bool
}

func (e *emitter) increaseIndent(flow, indentless bool) {
	e.indents = append(e.indents, e.indent)
	if e.indent < 0 {
		if flow {
			e.indent = bestIndent
		} else {
			e.indent = 0
		}
	} else if !indentless {
		e.indent += bestIndent
	}
}

func (e *emitter) popIndent() {
	e.indent = e.indents[len(e.indents)-1]
	e.indents = e.indents[:len(e.indents)-1]
}

func (e *emitter) node(v any, root, sequence, mapping, simpleKey bool) {
	e.mappingContext = mapping
	e.simpleKeyContext = simpleKey
	switch v := v.(type) {
	case []string:
		items := make([]any, len(v))
		for i, s := range v {
			items[i] = s
		}
		e.node(items, root, sequence, mapping, simpleKey)
	case []any:
		if e.flowLevel > 0 || len(v) == 0 {
			e.writeIndicator("[", true, true, false)
			e.flowLevel++
			e.increaseIndent(true, false)
			for i, item := range v {
				if i > 0 {
					e.writeIndicator(",", false, false, false)
				}
				if e.column > bestWidth {
					e.writeIndent()
				}
				e.node(item, false, true, false, false)
			}
			e.popIndent()
			e.flowLevel--
			e.writeIndicator("]", false, false, false)
			return
		}
		e.increaseIndent(false, e.mappingContext && !e.indention)
		for _, item := range v {
			e.writeIndent()
			e.writeIndicator("-", true, false, true)
			e.node(item, false, true, false, false)
		}
		e.popIndent()
	case *model.Dict:
		if e.flowLevel > 0 || v.Len() == 0 {
			e.writeIndicator("{", true, true, false)
			e.flowLevel++
			e.increaseIndent(true, false)
			for i, it := range v.Items() {
				if i > 0 {
					e.writeIndicator(",", false, false, false)
				}
				if e.column > bestWidth {
					e.writeIndent()
				}
				if e.simpleKey(it.Key) {
					e.node(it.Key, false, false, true, true)
					e.writeIndicator(":", false, false, false)
				} else {
					e.writeIndicator("?", true, false, false)
					e.node(it.Key, false, false, true, false)
					if e.column > bestWidth {
						e.writeIndent()
					}
					e.writeIndicator(":", true, false, false)
				}
				e.node(it.Value, false, false, true, false)
			}
			e.popIndent()
			e.flowLevel--
			e.writeIndicator("}", false, false, false)
			return
		}
		e.increaseIndent(false, false)
		for _, it := range v.Items() {
			e.writeIndent()
			if e.simpleKey(it.Key) {
				e.node(it.Key, false, false, true, true)
				e.writeIndicator(":", false, false, false)
			} else {
				e.writeIndicator("?", true, false, true)
				e.node(it.Key, false, false, true, false)
				e.writeIndent()
				e.writeIndicator(":", true, false, true)
			}
			e.node(it.Value, false, false, true, false)
		}
		e.popIndent()
	default:
		e.scalar(represent(v))
	}
}

func shortTag(tag string) string {
	if rest, ok := strings.CutPrefix(tag, "tag:yaml.org,2002:"); ok {
		return "!!" + rest
	}
	return tag
}

func (e *emitter) simpleKey(key any) bool {
	switch key.(type) {
	case []any, []string, *model.Dict:
		return false
	}
	ev := represent(key)
	a := analyze(ev.value)
	length := len([]rune(shortTag(ev.tag))) + len(ev.value)
	return length < 128 && !a.empty && !a.multiline
}

func (e *emitter) scalar(ev scalarEvent) {
	e.increaseIndent(true, false)
	a := analyze(ev.value)
	style := e.chooseStyle(ev, a)
	if !(style == 0 && ev.implicit[0] || style != 0 && ev.implicit[1]) {
		e.writeIndicator(shortTag(ev.tag), true, false, false)
	}
	split := !e.simpleKeyContext
	switch style {
	case '"':
		e.writeDoubleQuoted(ev.value, split)
	case '\'':
		e.writeSingleQuoted(ev.value, split)
	default:
		e.writePlain(ev.value, split)
	}
	e.popIndent()
}

func (e *emitter) chooseStyle(ev scalarEvent, a analysis) rune {
	if ev.implicit[0] && !(e.simpleKeyContext && (a.empty || a.multiline)) &&
		(e.flowLevel > 0 && a.allowFlowPlain || e.flowLevel == 0 && a.allowBlockPlain) {
		return 0
	}
	if a.allowSingleQuoted && !(e.simpleKeyContext && a.multiline) {
		return '\''
	}
	return '"'
}

type analysis struct {
	empty, multiline                                   bool
	allowFlowPlain, allowBlockPlain, allowSingleQuoted bool
}

func isBreak(ch rune) bool { return ch == '\n' || ch == '\x85' || ch == '\u2028' || ch == '\u2029' }

func isSpaceOrBreak(ch rune) bool {
	return ch == 0 || ch == ' ' || ch == '\t' || ch == '\r' || isBreak(ch)
}

func analyze(s []rune) analysis {
	if len(s) == 0 {
		return analysis{empty: true, allowBlockPlain: true, allowSingleQuoted: true}
	}
	var blockIndicators, flowIndicators, lineBreaks, special bool
	var leadingSpace, leadingBreak, trailingSpace, trailingBreak, breakSpace, spaceBreak bool
	str := string(s)
	if strings.HasPrefix(str, "---") || strings.HasPrefix(str, "...") {
		blockIndicators, flowIndicators = true, true
	}
	precededByWhitespace := true
	followedByWhitespace := len(s) == 1 || isSpaceOrBreak(s[1])
	previousSpace, previousBreak := false, false
	for i, ch := range s {
		if i == 0 {
			if strings.ContainsRune("#,[]{}&*!|>'\"%@`", ch) {
				flowIndicators, blockIndicators = true, true
			}
			if ch == '?' || ch == ':' {
				flowIndicators = true
				if followedByWhitespace {
					blockIndicators = true
				}
			}
			if ch == '-' && followedByWhitespace {
				flowIndicators, blockIndicators = true, true
			}
		} else {
			if strings.ContainsRune(",?[]{}", ch) {
				flowIndicators = true
			}
			if ch == ':' {
				flowIndicators = true
				if followedByWhitespace {
					blockIndicators = true
				}
			}
			if ch == '#' && precededByWhitespace {
				flowIndicators, blockIndicators = true, true
			}
		}
		if isBreak(ch) {
			lineBreaks = true
		}
		if !(ch == '\n' || ch >= 0x20 && ch <= 0x7e) {
			if !((ch == 0x85 || ch >= 0xa0 && ch <= 0xd7ff || ch >= 0xe000 && ch <= 0xfffd || ch >= 0x10000 && ch < 0x10ffff) && ch != 0xfeff) {
				special = true
			}
		}
		switch {
		case ch == ' ':
			if i == 0 {
				leadingSpace = true
			}
			if i == len(s)-1 {
				trailingSpace = true
			}
			if previousBreak {
				breakSpace = true
			}
			previousSpace, previousBreak = true, false
		case isBreak(ch):
			if i == 0 {
				leadingBreak = true
			}
			if i == len(s)-1 {
				trailingBreak = true
			}
			if previousSpace {
				spaceBreak = true
			}
			previousSpace, previousBreak = false, true
		default:
			previousSpace, previousBreak = false, false
		}
		precededByWhitespace = isSpaceOrBreak(ch)
		followedByWhitespace = i+2 >= len(s) || isSpaceOrBreak(s[i+2])
	}
	a := analysis{multiline: lineBreaks, allowFlowPlain: true, allowBlockPlain: true, allowSingleQuoted: true}
	if leadingSpace || leadingBreak || trailingSpace || trailingBreak {
		a.allowFlowPlain, a.allowBlockPlain = false, false
	}
	if breakSpace {
		a.allowFlowPlain, a.allowBlockPlain, a.allowSingleQuoted = false, false, false
	}
	if spaceBreak || special {
		a.allowFlowPlain, a.allowBlockPlain, a.allowSingleQuoted = false, false, false
	}
	if lineBreaks {
		a.allowFlowPlain, a.allowBlockPlain = false, false
	}
	if flowIndicators {
		a.allowFlowPlain = false
	}
	if blockIndicators {
		a.allowBlockPlain = false
	}
	return a
}

func (e *emitter) write(s string) {
	e.out.WriteString(s)
	e.column += len([]rune(s))
}

func (e *emitter) writeIndicator(indicator string, needWhitespace, whitespace, indention bool) {
	if !e.whitespace && needWhitespace {
		indicator = " " + indicator
	}
	e.whitespace = whitespace
	e.indention = e.indention && indention
	e.write(indicator)
}

func (e *emitter) writeIndent() {
	indent := max(e.indent, 0)
	if !e.indention || e.column > indent || e.column == indent && !e.whitespace {
		e.writeLineBreak("\n")
	}
	if e.column < indent {
		e.whitespace = true
		e.write(strings.Repeat(" ", indent-e.column))
	}
}

func (e *emitter) writeLineBreak(br string) {
	e.whitespace = true
	e.indention = true
	e.out.WriteString(br)
	e.column = 0
}

func (e *emitter) writeBreaks(text []rune) {
	if text[0] == '\n' {
		e.writeLineBreak("\n")
	}
	for _, br := range text {
		e.writeLineBreak(string(br))
	}
	e.writeIndent()
}

func (e *emitter) writeSingleQuoted(text []rune, split bool) {
	e.writeIndicator("'", true, false, false)
	spaces, breaks := false, false
	start := 0
	for end := 0; end <= len(text); end++ {
		var ch rune = -1
		if end < len(text) {
			ch = text[end]
		}
		switch {
		case spaces:
			if ch != ' ' {
				if start+1 == end && e.column > bestWidth && split && start != 0 && end != len(text) {
					e.writeIndent()
				} else {
					e.write(string(text[start:end]))
				}
				start = end
			}
		case breaks:
			if ch == -1 || !isBreak(ch) {
				e.writeBreaks(text[start:end])
				start = end
			}
		default:
			if ch == -1 || ch == ' ' || isBreak(ch) || ch == '\'' {
				if start < end {
					e.write(string(text[start:end]))
					start = end
				}
			}
		}
		if ch == '\'' {
			e.write("''")
			start = end + 1
		}
		if ch != -1 {
			spaces = ch == ' '
			breaks = isBreak(ch)
		}
	}
	e.writeIndicator("'", false, false, false)
}

var escapes = map[rune]string{
	0: "0", 0x07: "a", 0x08: "b", 0x09: "t", 0x0a: "n", 0x0b: "v", 0x0c: "f", 0x0d: "r", 0x1b: "e",
	'"': "\"", '\\': "\\", 0x85: "N", 0xa0: "_", 0x2028: "L", 0x2029: "P",
}

func (e *emitter) writeDoubleQuoted(text []rune, split bool) {
	e.writeIndicator("\"", true, false, false)
	start := 0
	for end := 0; end <= len(text); end++ {
		var ch rune = -1
		if end < len(text) {
			ch = text[end]
		}
		if ch == -1 || ch == '"' || ch == '\\' || ch == 0x85 || ch == 0x2028 || ch == 0x2029 || ch == 0xfeff ||
			!(ch >= 0x20 && ch <= 0x7e || ch >= 0xa0 && ch <= 0xd7ff || ch >= 0xe000 && ch <= 0xfffd) {
			if start < end {
				e.write(string(text[start:end]))
				start = end
			}
			if ch != -1 {
				var data string
				if r, ok := escapes[ch]; ok {
					data = "\\" + r
				} else if ch <= 0xff {
					data = fmt.Sprintf("\\x%02X", ch)
				} else if ch <= 0xffff {
					data = fmt.Sprintf("\\u%04X", ch)
				} else {
					data = fmt.Sprintf("\\U%08X", ch)
				}
				e.write(data)
				start = end + 1
			}
		}
		if 0 < end && end < len(text)-1 && (ch == ' ' || start >= end) && e.column+(end-start) > bestWidth && split {
			data := "\\"
			if start < end {
				data = string(text[start:end]) + data
			}
			if start < end {
				start = end
			}
			e.write(data)
			e.writeIndent()
			e.whitespace = false
			e.indention = false
			if text[start] == ' ' {
				e.write("\\")
			}
		}
	}
	e.writeIndicator("\"", false, false, false)
}

func (e *emitter) writePlain(text []rune, split bool) {
	if len(text) == 0 {
		return
	}
	if !e.whitespace {
		e.write(" ")
	}
	e.whitespace = false
	e.indention = false
	spaces, breaks := false, false
	start := 0
	for end := 0; end <= len(text); end++ {
		var ch rune = -1
		if end < len(text) {
			ch = text[end]
		}
		switch {
		case spaces:
			if ch != ' ' {
				if start+1 == end && e.column > bestWidth && split {
					e.writeIndent()
					e.whitespace = false
					e.indention = false
				} else {
					e.write(string(text[start:end]))
				}
				start = end
			}
		case breaks:
			if ch == -1 || !isBreak(ch) {
				e.writeBreaks(text[start:end])
				e.whitespace = false
				e.indention = false
				start = end
			}
		default:
			if ch == -1 || ch == ' ' || isBreak(ch) {
				e.write(string(text[start:end]))
				start = end
			}
		}
		if ch != -1 {
			spaces = ch == ' '
			breaks = isBreak(ch)
		}
	}
}
