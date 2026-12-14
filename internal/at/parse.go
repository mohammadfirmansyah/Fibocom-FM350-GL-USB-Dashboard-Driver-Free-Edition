package at

import (
	"strconv"
	"strings"
)

// normPrefix removes a space before ':' so "+GTDUALSIM : 0" matches "+GTDUALSIM:".
func normPrefix(line string) string {
	if i := strings.Index(line, ":"); i > 0 && line[i-1] == ' ' {
		return strings.TrimRight(line[:i], " ") + line[i:]
	}
	return line
}

// Values returns, for every line starting with prefix (e.g. "+CSQ:"), the text
// after the prefix with surrounding spaces trimmed.
func Values(lines []string, prefix string) []string {
	var out []string
	up := strings.ToUpper(prefix)
	for _, l := range lines {
		n := normPrefix(l)
		if strings.HasPrefix(strings.ToUpper(n), up) {
			out = append(out, strings.TrimSpace(n[len(prefix):]))
		}
	}
	return out
}

// Value returns the first value for prefix, or "".
func Value(lines []string, prefix string) string {
	if v := Values(lines, prefix); len(v) > 0 {
		return v[0]
	}
	return ""
}

// Fields splits a comma-separated parameter list, honouring double quotes and
// parentheses (so "(1,2),(3)" yields two fields). Quotes are removed.
func Fields(s string) []string {
	var out []string
	var b strings.Builder
	inQ := false
	depth := 0
	for _, r := range s {
		switch {
		case r == '"':
			inQ = !inQ
		case r == '(' && !inQ:
			depth++
			b.WriteRune(r)
		case r == ')' && !inQ:
			if depth > 0 {
				depth--
			}
			b.WriteRune(r)
		case r == ',' && !inQ && depth == 0:
			out = append(out, strings.TrimSpace(b.String()))
			b.Reset()
		default:
			b.WriteRune(r)
		}
	}
	out = append(out, strings.TrimSpace(b.String()))
	return out
}

// RawFields splits on commas without quote handling but keeps quotes stripped
// per field; used for positional numeric records such as +GTCCINFO lines.
func RawFields(s string) []string {
	parts := strings.Split(s, ",")
	for i := range parts {
		parts[i] = strings.Trim(strings.TrimSpace(parts[i]), "\"")
	}
	return parts
}

// Unquote strips surrounding quotes and spaces.
func Unquote(s string) string {
	return strings.Trim(strings.TrimSpace(s), "\"")
}

// Int parses a decimal integer field; ok=false when empty/invalid.
func Int(s string) (int, bool) {
	s = Unquote(s)
	if s == "" {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	return n, true
}

// IntOr parses an integer or returns def.
func IntOr(s string, def int) int {
	if n, ok := Int(s); ok {
		return n
	}
	return def
}

// Hex parses a hexadecimal field ("1A2B" or "0x1A2B").
func Hex(s string) (int64, bool) {
	s = strings.TrimPrefix(strings.TrimPrefix(Unquote(s), "0x"), "0X")
	if s == "" {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 16, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

// ParseSet parses a test-command range list such as "(0-3,5,101,103)" or
// "0-3,5" into the explicit set of integers it covers.
func ParseSet(s string) []int {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "(")
	s = strings.TrimSuffix(s, ")")
	var out []int
	seen := map[int]bool{}
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(strings.Trim(part, "\""))
		if part == "" {
			continue
		}
		if a, b, ok := strings.Cut(part, "-"); ok {
			lo, e1 := strconv.Atoi(strings.TrimSpace(a))
			hi, e2 := strconv.Atoi(strings.TrimSpace(b))
			if e1 != nil || e2 != nil || hi < lo || hi-lo > 100000 {
				continue
			}
			for i := lo; i <= hi; i++ {
				if !seen[i] {
					seen[i] = true
					out = append(out, i)
				}
			}
			continue
		}
		if n, err := strconv.Atoi(part); err == nil && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

// Groups extracts each parenthesised group of a test response:
// "(1,2),(3-5),(7)" → ["1,2", "3-5", "7"]. Text outside parentheses is
// returned as its own group when it is not just separators.
func Groups(s string) []string {
	var out []string
	depth := 0
	start := -1
	for i, r := range s {
		switch r {
		case '(':
			if depth == 0 {
				start = i + 1
			}
			depth++
		case ')':
			depth--
			if depth == 0 && start >= 0 {
				out = append(out, s[start:i])
				start = -1
			}
		}
	}
	return out
}
