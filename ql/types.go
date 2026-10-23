package ql

import (
	"math/big"
	"regexp"
	"strings"
	"time"
)

// Type is the type of an attribute name's values.
type Type uint8

const (
	String Type = iota
	Path
	Boolean
	FullDate
	PartialTime
	DateTime
)

var typeText = [...]string{String: "string", Path: "path", Boolean: "boolean",
	FullDate: "full-date", PartialTime: "partial-time", DateTime: "date-time"}

func (t Type) String() string { return typeText[t] }

// Ordered reports whether the type has an order.
func (t Type) Ordered() bool { return t >= FullDate }

// globs reports whether values of the type may be globs.
func (t Type) globs() bool { return t == String || t == Path }

// Types gives the type of an attribute name.
type Types func(name string) Type

// DefaultTypes is memo's typing: date, time, path, and capability.* as
// boolean. Every other name is a string.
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
// (`/`, `~`, or starting with `/` or `~/`), no trailing `/` but for `/`,
// no empty, `.` or `..` elements.
func IsPathForm(s string) bool {
	switch {
	case s == "/" || s == "~":
		return true
	case strings.HasPrefix(s, "/"):
		s = s[1:]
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

var (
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

// ordinal parses a value of an ordered type into a number that orders and
// compares as the type does.
func ordinal(t Type, s string) (*big.Rat, bool) {
	switch t {
	case FullDate:
		return parseFullDate(s)
	case PartialTime:
		return parsePartialTime(s)
	case DateTime:
		return parseDateTime(s)
	}
	return nil, false
}

// Fits reports whether the literal value s fits type t.
func Fits(t Type, s string) bool {
	switch t {
	case String:
		return s != ""
	case Path:
		return IsPathForm(s)
	case Boolean:
		return s == "true" || s == "false"
	}
	_, ok := ordinal(t, s)
	return ok
}
