// Package privacy takes out of text and data what points to a person, a line
// or a place before it leaves this PC: in the support report, which people
// attach to public issues, and in what the optional cloud assistant receives.
package privacy

import (
	"bytes"
	"encoding/json"
	"net/netip"
	"regexp"
	"slices"
	"strings"
)

const dot = "•"

var (
	// IMEI, IMSI, ICCID, EID and phone numbers: nine digits or more in a row
	longNumber = regexp.MustCompile(`\+?\d{9,}`)
	dotted     = regexp.MustCompile(`\d+(?:\.\d+){3,}`)
	colons     = regexp.MustCompile(`\b[0-9A-Fa-f]{1,4}(?::[0-9A-Fa-f]{0,4}){2,7}`)
	mac        = regexp.MustCompile(`\b[0-9A-Fa-f]{2}(?:[-:][0-9A-Fa-f]{2}){5}\b`)
	userDir    = regexp.MustCompile(`(?i)([\\/]Users[\\/])[^\\/\s"]+`)

	// addresses that say nothing about anybody
	public = []string{"0.0.0.0", "127.0.0.1", "1.1.1.1", "1.0.0.1", "8.8.8.8", "8.8.4.4", "9.9.9.9", "149.112.112.112"}

	// the cell that serves the modem names a place on the map
	cellKeys = []string{"cellId", "enb", "sector", "tac"}
)

// Text masks long numbers (all but the last 4 digits), IP addresses (all but
// the first part, which tells a private address from a public one), MAC
// addresses and the Windows user name in paths. Versions are written like IP
// addresses: the ones in keep stay.
func Text(s string, keep ...string) string {
	s = userDir.ReplaceAllString(s, "${1}"+dot)
	s = mac.ReplaceAllString(s, strings.Repeat(dot, 4))
	s = dotted.ReplaceAllStringFunc(s, func(m string) string {
		if slices.Contains(keep, m) || slices.Contains(public, m) {
			return m
		}
		first, _, _ := strings.Cut(m, ".")
		if a, err := netip.ParseAddr(m); err == nil && a.Is4() {
			return first + strings.Repeat("."+dot, 3)
		}
		if strings.Count(m, ".") == 15 { // +CGPADDR writes IPv6 as 16 numbers
			return first + "." + dot
		}
		return m // a version number
	})
	s = colons.ReplaceAllStringFunc(s, func(m string) string {
		if a, err := netip.ParseAddr(m); err != nil || !a.Is6() || a.IsLoopback() || a.IsUnspecified() {
			return m // a time of day, for example
		}
		first, _, _ := strings.Cut(m, ":")
		return first + ":" + dot
	})
	return longNumber.ReplaceAllStringFunc(s, func(m string) string {
		return strings.Repeat(dot, len(m)-4) + m[len(m)-4:]
	})
}

// Data returns v as plain JSON data without the identity of the serving cell
// and with every text masked by Text.
func Data(v any, keep ...string) any {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber() // large numbers stay exact
	var out any
	if d.Decode(&out) != nil {
		return nil
	}
	return clean(out, keep)
}

func clean(v any, keep []string) any {
	switch x := v.(type) {
	case map[string]any:
		for k, c := range x {
			if slices.Contains(cellKeys, k) {
				delete(x, k)
				continue
			}
			x[k] = clean(c, keep)
		}
	case []any:
		for i := range x {
			x[i] = clean(x[i], keep)
		}
	case string:
		return Text(x, keep...)
	}
	return v
}
