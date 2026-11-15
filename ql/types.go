package ql

import (
	"math/big"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// Windows makes path values read and start as they do on Windows
// (memo.md, `path`). Tests set it.
var Windows = runtime.GOOS == "windows"

// ReadPath reads a path value: on Windows every `\` becomes `/`.
func ReadPath(s string) string {
	if Windows {
		return strings.ReplaceAll(s, `\`, "/")
	}
	return s
}

// rootLen returns the length of the `/` or, on Windows, the drive that s
// starts with, and 0 when it starts with neither.
func rootLen(s string) int {
	switch {
	case strings.HasPrefix(s, "/"):
		return 1
	case Windows && len(s) >= 3 && (s[0]|0x20 >= 'a' && s[0]|0x20 <= 'z') && s[1:3] == ":/":
		return 3
	}
	return 0
}

// Type is the type of an attribute name's values.
type Type uint8

const (
	String Type = iota
	Path
	Boolean
	Number
	Version
	FullDate
	PartialTime
	DateTime
)

var typeText = [...]string{String: "string", Path: "path", Boolean: "boolean",
	Number: "number", Version: "version",
	FullDate: "full-date", PartialTime: "partial-time", DateTime: "date-time"}

func (t Type) String() string { return typeText[t] }

// Ordered reports whether the type has an order.
func (t Type) Ordered() bool { return t >= Number }

// globs reports whether values of the type may be globs.
func (t Type) globs() bool { return t == String || t == Path }

// Types gives the type of an attribute name.
type Types func(name string) Type

// DefaultTypes is the typing the stores memo ships give their names:
// date, time, path, and capability.* as boolean; every other name is a
// string. Tests type their calls with it; a call's own typing comes from
// its stores.
func DefaultTypes(name string) Type {
	switch {
	case name == "date":
		return FullDate
	case name == "time":
		return PartialTime
	case name == "path":
		return Path
	case strings.HasPrefix(name, "capability."):
		return Boolean
	}
	return String
}

// IsPathForm reports whether s has the form of the path type: absolute
// (`~`, or starting with `/`, a drive or `~/`), no trailing `/` but for
// `/` or a drive, no empty, `.` or `..` elements.
func IsPathForm(s string) bool {
	switch n := rootLen(s); {
	case s == "~" || n == len(s) && n > 0:
		return true
	case n > 0:
		s = s[n:]
	case strings.HasPrefix(s, "~/"):
		s = s[2:]
	default:
		return false
	}
	for _, e := range strings.Split(s, "/") {
		if e == "" || e == "." || e == ".." {
			return false
		}
	}
	return true
}

// IsRelativePathForm reports whether s has the form of a relative path
// value, which fits the path type only in a store: elements separated by
// `/`, none empty or `.`, and only leading ones `..`.
func IsRelativePathForm(s string) bool {
	if s == "" || rootLen(s) > 0 || s == "~" || strings.HasPrefix(s, "~/") {
		return false
	}
	lead := true
	for _, e := range strings.Split(s, "/") {
		switch {
		case e == "" || e == ".":
			return false
		case e == "..":
			if !lead {
				return false
			}
		default:
			lead = false
		}
	}
	return true
}

// ResolvePath returns the path a relative path value leads to from dir,
// an absolute directory, and false when dir isn't one or a `..` would
// lead above `/` or a drive.
func ResolvePath(dir, rel string) (string, bool) {
	root := rootLen(dir)
	if root == 0 || !IsPathForm(dir) {
		return "", false
	}
	for {
		r, ok := strings.CutPrefix(rel, "..")
		if !ok || r != "" && !strings.HasPrefix(r, "/") {
			break
		}
		if len(dir) == root {
			return "", false
		}
		dir = dir[:max(strings.LastIndex(dir, "/"), root)]
		if rel = strings.TrimPrefix(r, "/"); rel == "" {
			return dir, true
		}
	}
	return strings.TrimSuffix(dir, "/") + "/" + rel, true
}

var (
	numberRe      = regexp.MustCompile(`^-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?$`)
	fullDateRe    = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})$`)
	partialTimeRe = regexp.MustCompile(`^(\d{2}):(\d{2}):(\d{2})(?:\.(\d+))?$`)
	dateTimeRe    = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})T(\d{2}:\d{2}:\d{2}(?:\.\d+)?)(Z|[+-]\d{2}:\d{2})$`)
)

func atoi(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}

// parseFullDate returns the day number of an RFC 3339 full-date.
func parseFullDate(s string) (*big.Rat, bool) {
	m := fullDateRe.FindStringSubmatch(s)
	if m == nil {
		return nil, false
	}
	y, mo, d := atoi(m[1]), atoi(m[2]), atoi(m[3])
	t := time.Date(y, time.Month(mo), d, 0, 0, 0, 0, time.UTC)
	if mo < 1 || mo > 12 || t.Day() != d {
		return nil, false
	}
	return new(big.Rat).SetInt64(t.Unix() / 86400), true
}

// parsePartialTime returns the seconds since midnight of an RFC 3339
// partial-time. Seconds of 60 are invalid.
func parsePartialTime(s string) (*big.Rat, bool) {
	m := partialTimeRe.FindStringSubmatch(s)
	if m == nil {
		return nil, false
	}
	h, mi, sec := atoi(m[1]), atoi(m[2]), atoi(m[3])
	if h > 23 || mi > 59 || sec > 59 {
		return nil, false
	}
	r := new(big.Rat).SetInt64(int64(h*3600 + mi*60 + sec))
	if m[4] != "" {
		frac, _ := new(big.Rat).SetString("0." + m[4])
		r.Add(r, frac)
	}
	return r, true
}

// parseDateTime returns the instant of an RFC 3339 date-time, in seconds
// since the Unix epoch. The offset -00:00 is invalid.
func parseDateTime(s string) (*big.Rat, bool) {
	m := dateTimeRe.FindStringSubmatch(s)
	if m == nil || m[3] == "-00:00" {
		return nil, false
	}
	days, ok := parseFullDate(m[1])
	if !ok {
		return nil, false
	}
	secs, ok := parsePartialTime(m[2])
	if !ok {
		return nil, false
	}
	r := new(big.Rat).Mul(days, big.NewRat(86400, 1))
	r.Add(r, secs)
	if m[3] != "Z" {
		oh, om := atoi(m[3][1:3]), atoi(m[3][4:6])
		if oh > 23 || om > 59 {
			return nil, false
		}
		off := big.NewRat(int64(oh*3600+om*60), 1)
		if m[3][0] == '+' {
			r.Sub(r, off)
		} else {
			r.Add(r, off)
		}
	}
	return r, true
}

// parseNumber returns the decimal a number value denotes.
func parseNumber(s string) (*big.Rat, bool) {
	if !numberRe.MatchString(s) {
		return nil, false
	}
	return new(big.Rat).SetString(s)
}

// ordinal parses a value of a number, date or time type into a number
// that orders and compares as the type does.
func ordinal(t Type, s string) (*big.Rat, bool) {
	switch t {
	case Number:
		return parseNumber(s)
	case FullDate:
		return parseFullDate(s)
	case PartialTime:
		return parsePartialTime(s)
	case DateTime:
		return parseDateTime(s)
	}
	return nil, false
}

// compare orders two values of an ordered type: negative when a sorts
// first, zero when they are equal. ok is false when one doesn't fit t.
func compare(t Type, a, b string) (r int, ok bool) {
	if t == Version {
		return compareVersion(a, b), true
	}
	x, ok1 := ordinal(t, a)
	y, ok2 := ordinal(t, b)
	if !ok1 || !ok2 {
		return 0, false
	}
	return x.Cmp(y), true
}

// splitVersion splits a version value into the components of its release
// and of its pre-release, build metadata dropped. pre is nil without a
// pre-release.
func splitVersion(s string) (rel, pre []string) {
	s, _, _ = strings.Cut(s, "+")
	s, p, ok := strings.Cut(s, "-")
	if ok {
		pre = strings.Split(p, ".")
	}
	return strings.Split(s, "."), pre
}

// compareVersion is the order of memo.md, Types, `version`.
func compareVersion(a, b string) int {
	ra, pa := splitVersion(a)
	rb, pb := splitVersion(b)
	for i := range max(len(ra), len(rb)) {
		x, y := "0", "0"
		if i < len(ra) && ra[i] != "" {
			x = ra[i]
		}
		if i < len(rb) && rb[i] != "" {
			y = rb[i]
		}
		if r := compareComponent(x, y); r != 0 {
			return r
		}
	}
	switch {
	case pa == nil && pb == nil:
		return 0
	case pa == nil:
		return 1
	case pb == nil:
		return -1
	}
	for i := range min(len(pa), len(pb)) {
		if r := compareComponent(pa[i], pb[i]); r != 0 {
			return r
		}
	}
	return len(pa) - len(pb)
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

// run returns the longest run of digits or of other bytes s starts with.
func run(s string) string {
	i := 1
	for i < len(s) && isDigit(s[i]) == isDigit(s[0]) {
		i++
	}
	return s[:i]
}

// compareComponent compares two version components run by run.
func compareComponent(a, b string) int {
	for a != "" && b != "" {
		x, y := run(a), run(b)
		a, b = a[len(x):], b[len(y):]
		dx, dy := isDigit(x[0]), isDigit(y[0])
		var r int
		switch {
		case dx && dy:
			x, y = strings.TrimLeft(x, "0"), strings.TrimLeft(y, "0")
			if r = len(x) - len(y); r == 0 {
				r = strings.Compare(x, y)
			}
		case dx:
			r = -1
		case dy:
			r = 1
		default:
			r = strings.Compare(x, y)
		}
		if r != 0 {
			return r
		}
	}
	// Fewer runs first: what's left of one is at least one more run.
	return len(a) - len(b)
}

// Fits reports whether the literal value s fits type t.
func Fits(t Type, s string) bool {
	switch t {
	case String, Version:
		return true // an empty value only comes from a value source
	case Path:
		return IsPathForm(s)
	case Boolean:
		return s == "true" || s == "false"
	}
	_, ok := ordinal(t, s)
	return ok
}
