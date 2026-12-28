package frontmatter

import (
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/Aydin-ab/barn/internal/model"
)

// PyYAML's YAML 1.1 implicit resolvers, which safe_load applies to plain scalars.
var (
	boolRE  = regexp.MustCompile(`^(?:yes|Yes|YES|no|No|NO|true|True|TRUE|false|False|FALSE|on|On|ON|off|Off|OFF)$`)
	floatRE = regexp.MustCompile(`^(?:[-+]?(?:[0-9][0-9_]*)\.[0-9_]*(?:[eE][-+][0-9]+)?|\.[0-9][0-9_]*(?:[eE][-+][0-9]+)?|[-+]?[0-9][0-9_]*(?::[0-5]?[0-9])+\.[0-9_]*|[-+]?\.(?:inf|Inf|INF)|\.(?:nan|NaN|NAN))$`)
	intRE   = regexp.MustCompile(`^(?:[-+]?0b[0-1_]+|[-+]?0[0-7_]+|[-+]?(?:0|[1-9][0-9_]*)|[-+]?0x[0-9a-fA-F_]+|[-+]?[1-9][0-9_]*(?::[0-5]?[0-9])+)$`)
	mergeRE = regexp.MustCompile(`^(?:<<)$`)
	nullRE  = regexp.MustCompile(`^(?:~|null|Null|NULL|)$`)
	timeRE  = regexp.MustCompile(`^(?:[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]|[0-9][0-9][0-9][0-9]-[0-9][0-9]?-[0-9][0-9]?(?:[Tt]|[ \t]+)[0-9][0-9]?:[0-9][0-9]:[0-9][0-9](?:\.[0-9]*)?(?:[ \t]*(?:Z|[-+][0-9][0-9]?(?::[0-9][0-9])?))?)$`)
	valueRE = regexp.MustCompile(`^(?:=)$`)

	timestampRE = regexp.MustCompile(`^([0-9][0-9][0-9][0-9])-([0-9][0-9]?)-([0-9][0-9]?)(?:(?:[Tt]|[ \t]+)([0-9][0-9]?):([0-9][0-9]):([0-9][0-9])(?:\.([0-9]*))?(?:[ \t]*(Z|([-+])([0-9][0-9]?)(?::([0-9][0-9]))?))?)?$`)
)

const (
	tagNull      = "tag:yaml.org,2002:null"
	tagBool      = "tag:yaml.org,2002:bool"
	tagInt       = "tag:yaml.org,2002:int"
	tagFloat     = "tag:yaml.org,2002:float"
	tagStr       = "tag:yaml.org,2002:str"
	tagTimestamp = "tag:yaml.org,2002:timestamp"
	tagMerge     = "tag:yaml.org,2002:merge"
	tagValue     = "tag:yaml.org,2002:value"
	tagSeq       = "tag:yaml.org,2002:seq"
	tagMap       = "tag:yaml.org,2002:map"
)

// resolvePlain is the tag PyYAML gives a plain scalar.
func resolvePlain(value string) string {
	switch {
	case boolRE.MatchString(value):
		return tagBool
	case floatRE.MatchString(value):
		return tagFloat
	case intRE.MatchString(value):
		return tagInt
	case mergeRE.MatchString(value):
		return tagMerge
	case nullRE.MatchString(value):
		return tagNull
	case timeRE.MatchString(value):
		return tagTimestamp
	case valueRE.MatchString(value):
		return tagValue
	}
	return tagStr
}

func longTag(tag string) string {
	if rest, ok := strings.CutPrefix(tag, "!!"); ok {
		return "tag:yaml.org,2002:" + rest
	}
	return tag
}

func nodeTag(n *yaml.Node) string {
	if n.Style&yaml.TaggedStyle != 0 {
		return longTag(n.Tag)
	}
	switch n.Kind {
	case yaml.SequenceNode:
		return tagSeq
	case yaml.MappingNode:
		return tagMap
	}
	if n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle|yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		return tagStr
	}
	return resolvePlain(n.Value)
}

func deref(n *yaml.Node) *yaml.Node {
	for n != nil && n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	return n
}

// load is yaml.safe_load: nil for an empty document.
func load(text string) (any, error) {
	v, err := loadYAML(text)
	if err == nil || !strings.Contains(text, slashEscape) || strings.Contains(text, slashCode) {
		return v, err
	}
	retried, retryErr := loadYAML(strings.ReplaceAll(text, slashEscape, slashCode))
	if retryErr != nil {
		return nil, err
	}
	return unslash(retried), nil
}

// yaml.v3 refuses the \/ escape that PyYAML reads in double-quoted scalars. load reads it as \u002F instead,
// and unslash puts \/ back where the \u002F was read as plain text.
const (
	slashEscape = `\/`
	slashCode   = `\u002F`
)

func unslash(v any) any {
	switch v := v.(type) {
	case string:
		return strings.ReplaceAll(v, slashCode, slashEscape)
	case []any:
		for i, x := range v {
			v[i] = unslash(x)
		}
	case *model.Dict:
		out := &model.Dict{}
		for _, it := range v.Items() {
			out.Set(unslash(it.Key), unslash(it.Value))
		}
		return out
	}
	return v
}

func loadYAML(text string) (any, error) {
	dec := yaml.NewDecoder(strings.NewReader(text))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, nil
		}
		return nil, err
	}
	var next yaml.Node
	if err := dec.Decode(&next); !errors.Is(err, io.EOF) {
		return nil, errors.New("expected a single document in the stream")
	}
	if len(doc.Content) == 0 {
		return nil, nil
	}
	c := &constructor{active: map[*yaml.Node]bool{}, budget: treeSize(doc.Content[0]) + aliasBudget}
	return c.construct(doc.Content[0])
}

// aliasBudget is how many nodes aliases and merge keys may add to the document as written, so a few
// kilobytes of anchors can't expand into gigabytes.
const aliasBudget = 10000

var errAliasBudget = fmt.Errorf("aliases expand to more than %d nodes", aliasBudget)

func treeSize(n *yaml.Node) int {
	size := 1
	for _, child := range n.Content {
		size += treeSize(child)
	}
	return size
}

type constructor struct {
	active map[*yaml.Node]bool
	budget int
}

func (c *constructor) construct(n *yaml.Node) (any, error) {
	if c.budget--; c.budget < 0 {
		return nil, errAliasBudget
	}
	n = deref(n)
	if c.active[n] {
		return nil, errors.New("found a recursive alias")
	}
	c.active[n] = true
	defer delete(c.active, n)
	tag := nodeTag(n)
	switch n.Kind {
	case yaml.SequenceNode:
		if tag != tagSeq {
			return nil, unknownTag(tag)
		}
		list := []any{}
		for _, item := range n.Content {
			v, err := c.construct(item)
			if err != nil {
				return nil, err
			}
			list = append(list, v)
		}
		return list, nil
	case yaml.MappingNode:
		if tag != tagMap {
			return nil, unknownTag(tag)
		}
		return c.mapping(n)
	case yaml.ScalarNode:
		return scalar(tag, n.Value)
	}
	return nil, fmt.Errorf("unexpected YAML node")
}

func unknownTag(tag string) error {
	return fmt.Errorf("could not determine a constructor for the tag '%s'", tag)
}

type pair struct{ key, value *yaml.Node }

// flatten is PyYAML's flatten_mapping: merge keys' pairs go first, then the mapping's own.
func (c *constructor) flatten(n *yaml.Node) ([]pair, error) {
	var own []pair
	merges := map[string]*yaml.Node{}
	var mergeOrder []string
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := deref(n.Content[i]), n.Content[i+1]
		if k.Kind == yaml.ScalarNode && nodeTag(k) == tagMerge {
			if _, seen := merges[k.Value]; !seen {
				mergeOrder = append(mergeOrder, k.Value)
			}
			merges[k.Value] = v
			continue
		}
		own = append(own, pair{k, v})
	}
	if len(merges) == 0 {
		return own, nil
	}
	var merged []pair
	seen := map[*yaml.Node]bool{}
	add := func(m *yaml.Node) error {
		if c.budget -= len(m.Content)/2 + 1; c.budget < 0 {
			return errAliasBudget
		}
		if c.active[m] {
			return errors.New("found a recursive alias")
		}
		c.active[m] = true
		pairs, err := c.flatten(m)
		delete(c.active, m)
		if err != nil {
			return err
		}
		for _, p := range pairs {
			if !seen[p.key] {
				seen[p.key] = true
				merged = append(merged, p)
			}
		}
		return nil
	}
	for _, key := range mergeOrder {
		v := deref(merges[key])
		switch v.Kind {
		case yaml.MappingNode:
			if err := add(v); err != nil {
				return nil, err
			}
		case yaml.SequenceNode:
			for i := len(v.Content) - 1; i >= 0; i-- {
				sub := deref(v.Content[i])
				if sub.Kind != yaml.MappingNode {
					return nil, errors.New("expected a mapping for merging")
				}
				if err := add(sub); err != nil {
					return nil, err
				}
			}
		default:
			return nil, errors.New("expected a mapping or list of mappings for merging")
		}
	}
	return append(merged, own...), nil
}

func (c *constructor) mapping(n *yaml.Node) (*model.Dict, error) {
	pairs, err := c.flatten(n)
	if err != nil {
		return nil, err
	}
	d := &model.Dict{}
	for _, p := range pairs {
		var key any
		if p.key.Kind == yaml.ScalarNode && nodeTag(p.key) == tagValue {
			key = p.key.Value
		} else if key, err = c.construct(p.key); err != nil {
			return nil, err
		}
		switch key.(type) {
		case []any, *model.Dict:
			return nil, errors.New("found unhashable key")
		}
		value, err := c.construct(p.value)
		if err != nil {
			return nil, err
		}
		d.Set(key, value)
	}
	return d, nil
}

func scalar(tag, value string) (any, error) {
	switch tag {
	case tagStr:
		return value, nil
	case tagNull:
		return nil, nil
	case tagBool:
		switch strings.ToLower(value) {
		case "yes", "true", "on":
			return true, nil
		case "no", "false", "off":
			return false, nil
		}
		return nil, fmt.Errorf("invalid bool %q", value)
	case tagInt:
		return constructInt(value)
	case tagFloat:
		return constructFloat(value)
	case tagTimestamp:
		return constructTimestamp(value)
	}
	return nil, unknownTag(tag)
}

func signOf(value string) (string, int) {
	if value == "" {
		return value, 1
	}
	sign := 1
	if value[0] == '-' {
		sign = -1
	}
	if value[0] == '-' || value[0] == '+' {
		value = value[1:]
	}
	return value, sign
}

func constructInt(text string) (any, error) {
	value, sign := signOf(strings.ReplaceAll(text, "_", ""))
	n := new(big.Int)
	ok := true
	switch {
	case value == "0":
	case strings.HasPrefix(value, "0b"):
		_, ok = n.SetString(value[2:], 2)
	case strings.HasPrefix(value, "0x"):
		_, ok = n.SetString(value[2:], 16)
	case strings.HasPrefix(value, "0"):
		_, ok = n.SetString(value, 8)
	case strings.Contains(value, ":"):
		base := big.NewInt(1)
		parts := strings.Split(value, ":")
		for i := len(parts) - 1; i >= 0; i-- {
			d, good := new(big.Int).SetString(parts[i], 10)
			if !good {
				ok = false
				break
			}
			n.Add(n, d.Mul(d, base))
			base.Mul(base, big.NewInt(60))
		}
	default:
		_, ok = n.SetString(value, 10)
	}
	if !ok || value == "" {
		return nil, fmt.Errorf("invalid literal for int(): %q", text)
	}
	if sign < 0 {
		n.Neg(n)
	}
	if n.IsInt64() && n.Int64() >= math.MinInt && n.Int64() <= math.MaxInt {
		return int(n.Int64()), nil
	}
	return n, nil
}

func constructFloat(text string) (any, error) {
	value, sign := signOf(strings.ToLower(strings.ReplaceAll(text, "_", "")))
	var f float64
	switch {
	case value == ".inf":
		f = math.Inf(1)
	case value == ".nan":
		return math.NaN(), nil
	case strings.Contains(value, ":"):
		base := 1.0
		parts := strings.Split(value, ":")
		for i := len(parts) - 1; i >= 0; i-- {
			d, err := parseFloat(parts[i])
			if err != nil {
				return nil, err
			}
			f += d * base
			base *= 60
		}
	default:
		var err error
		if f, err = parseFloat(value); err != nil {
			return nil, err
		}
	}
	return float64(sign) * f, nil
}

func parseFloat(s string) (float64, error) {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) || strings.HasPrefix(s, "0x") {
		return 0, fmt.Errorf("could not convert string to float: '%s'", s)
	}
	return f, nil
}

func constructTimestamp(value string) (any, error) {
	m := timestampRE.FindStringSubmatch(value)
	if m == nil {
		return nil, fmt.Errorf("invalid timestamp %q", value)
	}
	atoi := func(s string) int { n, _ := strconv.Atoi(s); return n }
	year, month, day := atoi(m[1]), atoi(m[2]), atoi(m[3])
	if err := checkDate(year, month, day); err != nil {
		return nil, err
	}
	if m[4] == "" {
		return model.Date{Year: year, Month: time.Month(month), Day: day}, nil
	}
	hour, minute, second := atoi(m[4]), atoi(m[5]), atoi(m[6])
	switch {
	case hour > 23:
		return nil, errors.New("hour must be in 0..23")
	case minute > 59:
		return nil, errors.New("minute must be in 0..59")
	case second > 59:
		return nil, errors.New("second must be in 0..59")
	}
	fraction := 0
	if m[7] != "" {
		fraction = atoi((m[7] + "000000")[:6])
	}
	loc := model.Naive
	switch {
	case m[9] != "":
		off := atoi(m[10])*3600 + atoi(m[11])*60
		if off >= 86400 {
			return nil, errors.New("offset must be a timedelta strictly between -timedelta(hours=24) and timedelta(hours=24)")
		}
		if m[9] == "-" {
			off = -off
		}
		loc = time.FixedZone("", off)
	case m[8] != "":
		loc = time.UTC
	}
	return time.Date(year, time.Month(month), day, hour, minute, second, fraction*1000, loc), nil
}

func checkDate(y, mo, d int) error {
	switch {
	case y < 1:
		return fmt.Errorf("year %d is out of range", y)
	case mo < 1 || mo > 12:
		return errors.New("month must be in 1..12")
	case d < 1 || d > time.Date(y, time.Month(mo)+1, 0, 0, 0, 0, 0, time.UTC).Day():
		return errors.New("day is out of range for month")
	}
	return nil
}
