package model

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Date is a calendar date, as Python's datetime.date: what YAML gives for created: 2026-12-01.
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

// IsoFormat is the date as YYYY-MM-DD.
func (d Date) IsoFormat() string { return fmt.Sprintf("%04d-%02d-%02d", d.Year, int(d.Month), d.Day) }

func (d Date) String() string { return d.IsoFormat() }

// Naive is the location of a time with no UTC offset, as a naive Python datetime: IsoFormat leaves the offset out.
var Naive = time.FixedZone("naive", 0)

// IsoFormat is t as Python's datetime.isoformat(): 2026-12-18T23:00:00+01:00, with .ffffff when there are
// microseconds, and no offset for a Naive time.
func IsoFormat(t time.Time) string { return isoFormat(t, 'T') }

func isoFormat(t time.Time, sep byte) string {
	s := fmt.Sprintf("%04d-%02d-%02d%c%02d:%02d:%02d", t.Year(), int(t.Month()), t.Day(), sep, t.Hour(), t.Minute(), t.Second())
	if us := t.Nanosecond() / 1000; us != 0 {
		s += fmt.Sprintf(".%06d", us)
	}
	if t.Location() == Naive {
		return s
	}
	return s + offset(t)
}

func offset(t time.Time) string {
	_, off := t.Zone()
	sign := '+'
	if off < 0 {
		sign, off = '-', -off
	}
	s := fmt.Sprintf("%c%02d:%02d", sign, off/3600, off/60%60)
	if off%60 != 0 {
		s += fmt.Sprintf(":%02d", off%60)
	}
	return s
}

// FromIsoFormat parses text as Python's datetime.fromisoformat does for the forms Barn meets:
// YYYY-MM-DD or YYYYMMDD, then optionally T or a space and HH[:MM[:SS[.ffffff]]], then optionally Z or
// ±HH[:MM[:SS]]. No offset gives a Naive time.
func FromIsoFormat(text string) (time.Time, error) {
	bad := fmt.Errorf("Invalid isoformat string: %s", pyRepr(text))
	var date, rest string
	switch {
	case len(text) >= 10 && text[4] == '-' && text[7] == '-':
		date, rest = text[0:4]+text[5:7]+text[8:10], text[10:]
	case len(text) >= 8:
		date, rest = text[:8], text[8:]
	default:
		return time.Time{}, bad
	}
	y, ok1 := digits(date[0:4])
	mo, ok2 := digits(date[4:6])
	d, ok3 := digits(date[6:8])
	if !ok1 || !ok2 || !ok3 {
		return time.Time{}, bad
	}
	return finishIso(rest, y, mo, d, bad)
}

func finishIso(s string, y, mo, d int, bad error) (time.Time, error) {
	if err := checkDate(y, mo, d); err != nil {
		return time.Time{}, err
	}
	if s == "" {
		return time.Date(y, time.Month(mo), d, 0, 0, 0, 0, Naive), nil
	}
	if s[0] != 'T' && s[0] != ' ' || len(s) < 3 {
		return time.Time{}, bad
	}
	s = s[1:]
	clock, zone := s, ""
	if i := strings.IndexAny(s, "Z+-"); i >= 0 {
		clock, zone = s[:i], s[i:]
	}
	h, m, sec, us := 0, 0, 0, 0
	var ok bool
	parts := strings.SplitN(clock, ":", 3)
	if h, ok = digits(parts[0]); !ok || len(parts[0]) != 2 {
		return time.Time{}, bad
	}
	if len(parts) > 1 {
		if m, ok = digits(parts[1]); !ok || len(parts[1]) != 2 {
			return time.Time{}, bad
		}
	}
	if len(parts) > 2 {
		whole, frac, hasFrac := strings.Cut(strings.Replace(parts[2], ",", ".", 1), ".")
		if sec, ok = digits(whole); !ok || len(whole) != 2 {
			return time.Time{}, bad
		}
		if hasFrac {
			if _, ok = digits(frac); !ok || frac == "" {
				return time.Time{}, bad
			}
			frac = (frac + "000000")[:6]
			us, _ = strconv.Atoi(frac)
		}
	}
	if h > 23 || m > 59 || sec > 59 {
		return time.Time{}, bad
	}
	loc := Naive
	switch {
	case zone == "Z":
		loc = time.UTC
	case zone != "":
		sign := 1
		if zone[0] == '-' {
			sign = -1
		}
		zp := strings.Split(zone[1:], ":")
		if len(zp) == 1 && len(zp[0]) == 4 {
			zp = []string{zp[0][:2], zp[0][2:]}
		}
		off := 0
		for i, p := range zp {
			n, ok := digits(p)
			if !ok || len(p) != 2 || i > 2 {
				return time.Time{}, bad
			}
			off += n * []int{3600, 60, 1}[i]
		}
		if off >= 86400 {
			return time.Time{}, bad
		}
		loc = time.FixedZone("", sign*off)
	}
	return time.Date(y, time.Month(mo), d, h, m, sec, us*1000, loc), nil
}

func digits(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}

// checkDate reports a bad date in Python's words.
func checkDate(y, mo, d int) error {
	switch {
	case y < 1 || y > 9999:
		return fmt.Errorf("year %d is out of range", y)
	case mo < 1 || mo > 12:
		return fmt.Errorf("month must be in 1..12")
	case d < 1 || d > time.Date(y, time.Month(mo)+1, 0, 0, 0, 0, 0, time.UTC).Day():
		return fmt.Errorf("day is out of range for month")
	}
	return nil
}

// PyStr is Python's str() of a plain value: None, True, 1.0, 2026-12-01, ['a', 'b'], {'a': 1}.
// A time is written as str(datetime) is, with a space between date and time.
func PyStr(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case Date:
		return v.IsoFormat()
	case time.Time:
		return isoFormat(v, ' ')
	}
	return pyRepr(v)
}

func pyRepr(v any) string {
	switch v := v.(type) {
	case nil:
		return "None"
	case bool:
		if v {
			return "True"
		}
		return "False"
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case *big.Int:
		return v.String()
	case float64:
		return FloatRepr(v)
	case string:
		return reprString(v)
	case Date:
		return fmt.Sprintf("datetime.date(%d, %d, %d)", v.Year, int(v.Month), v.Day)
	case time.Time:
		return reprTime(v)
	case []any:
		parts := make([]string, len(v))
		for i, x := range v {
			parts[i] = pyRepr(x)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case []string:
		parts := make([]string, len(v))
		for i, x := range v {
			parts[i] = reprString(x)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case *Dict:
		parts := make([]string, 0, v.Len())
		for _, it := range v.Items() {
			parts = append(parts, pyRepr(it.Key)+": "+pyRepr(it.Value))
		}
		return "{" + strings.Join(parts, ", ") + "}"
	}
	return fmt.Sprint(v)
}

func reprTime(t time.Time) string {
	fields := []int{t.Year(), int(t.Month()), t.Day(), t.Hour(), t.Minute()}
	if us := t.Nanosecond() / 1000; us != 0 {
		fields = append(fields, t.Second(), us)
	} else if t.Second() != 0 {
		fields = append(fields, t.Second())
	}
	parts := make([]string, len(fields))
	for i, f := range fields {
		parts[i] = strconv.Itoa(f)
	}
	s := "datetime.datetime(" + strings.Join(parts, ", ")
	if t.Location() != Naive {
		_, off := t.Zone()
		if off == 0 {
			s += ", tzinfo=datetime.timezone.utc"
		} else {
			days, secs := off/86400, off%86400
			if secs < 0 {
				days, secs = days-1, secs+86400
			}
			delta := fmt.Sprintf("seconds=%d", secs)
			if days != 0 {
				delta = fmt.Sprintf("days=%d, %s", days, delta)
			}
			s += ", tzinfo=datetime.timezone(datetime.timedelta(" + delta + "))"
		}
	}
	return s + ")"
}

func reprString(s string) string {
	quote := byte('\'')
	if strings.ContainsRune(s, '\'') && !strings.ContainsRune(s, '"') {
		quote = '"'
	}
	var b strings.Builder
	b.WriteByte(quote)
	for _, r := range s {
		switch {
		case r == rune(quote) || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\x%02x`, r)
		case r < 0x7f || unicode.IsPrint(r):
			b.WriteRune(r)
		case r <= 0xff:
			fmt.Fprintf(&b, `\x%02x`, r)
		case r <= 0xffff:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			fmt.Fprintf(&b, `\U%08x`, r)
		}
	}
	b.WriteByte(quote)
	return b.String()
}

// FloatRepr is Python's repr() of a float: the shortest form that reads back, 1.0, 0.0001, 1e-05, 1e+16, inf.
func FloatRepr(f float64) string {
	switch {
	case math.IsNaN(f):
		return "nan"
	case math.IsInf(f, 1):
		return "inf"
	case math.IsInf(f, -1):
		return "-inf"
	}
	e := strconv.FormatFloat(f, 'e', -1, 64)
	exp, _ := strconv.Atoi(e[strings.IndexByte(e, 'e')+1:])
	if exp < -4 || exp >= 16 {
		return e
	}
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.ContainsRune(s, '.') {
		s += ".0"
	}
	return s
}
