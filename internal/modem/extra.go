package modem

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/at"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

// Features verified on the FM350-GL (firmware 81600.0000.00.29.xx) that
// generic modem stacks do not expose: 5G option, RRC state, last failure
// cause, modem clock, SIM phonebook and the LTE attach APN.

// ----------------------------------------------------------------------------
// 5G architecture option (+E5GOPT)

// FiveGOption describes the +E5GOPT bitmap: 0x01 LTE, 0x02 option 2 (SA),
// 0x04 option 3 (NSA, the manual writes it as 0x05 = LTE + NSA).
type FiveGOption struct {
	Value int    `json:"value"`
	LTE   bool   `json:"lte"`
	SA    bool   `json:"sa"`
	NSA   bool   `json:"nsa"`
	Mode  string `json:"mode"` // auto | nsa | sa | lte | custom
}

// FiveGModes are the selectable presets (value per mode).
var FiveGModes = []struct {
	Mode  string
	Value int
	Label i18n.Text
}{
	{"auto", 7, i18n.T("5G SA + NSA (automatic, recommended)", "5G SA + NSA (otomatis, disarankan)")},
	{"nsa", 5, i18n.T("5G NSA only (LTE anchor)", "Hanya 5G NSA (jangkar LTE)")},
	{"sa", 3, i18n.T("5G SA preferred (standalone)", "Utamakan 5G SA (standalone)")},
	{"lte", 1, i18n.T("No 5G (LTE only)", "Tanpa 5G (hanya LTE)")},
}

func decode5G(v int) FiveGOption {
	o := FiveGOption{Value: v, LTE: v&1 != 0, SA: v&2 != 0, NSA: v&4 != 0, Mode: "custom"}
	for _, m := range FiveGModes {
		if m.Value == v {
			o.Mode = m.Mode
		}
	}
	return o
}

// Query5GOption reads +E5GOPT.
func (m *Modem) Query5GOption() (FiveGOption, error) {
	r, err := m.send("AT+E5GOPT?", tShort)
	if err != nil {
		return FiveGOption{}, err
	}
	v, ok := at.Int(at.Value(r.Lines, "+E5GOPT:"))
	if !ok {
		return FiveGOption{}, i18n.Err("unexpected +E5GOPT reply", "balasan +E5GOPT tidak dikenal")
	}
	return decode5G(v), nil
}

// Set5GOption writes +E5GOPT (persistent; the modem re-registers).
func (m *Modem) Set5GOption(mode string) (FiveGOption, error) {
	val := -1
	for _, p := range FiveGModes {
		if p.Mode == mode {
			val = p.Value
		}
	}
	if val < 0 {
		return FiveGOption{}, i18n.Errorf("unknown 5G mode %q", "mode 5G %q tidak dikenal", mode)
	}
	if _, err := m.send(fmt.Sprintf("AT+E5GOPT=%d", val), tMedium); err != nil {
		return FiveGOption{}, err
	}
	return m.Query5GOption()
}

// ----------------------------------------------------------------------------
// RRC signalling connection (+CSCON, 3GPP TS 27.007 §10.1.30)

// RRCLink is one +CSCON record (the FM350 reports LTE and NR separately in
// EN-DC).
type RRCLink struct {
	Connected bool   `json:"connected"`
	State     int    `json:"state"`
	Access    int    `json:"access"`
	Core      int    `json:"core"`
	RAT       string `json:"rat"` // LTE FDD, LTE TDD, NR, …
	CoreName  string `json:"coreName"`
}

// RRCState summarizes the radio connection: "connected" means the modem has
// an active RRC connection (data is flowing or was just flowing); "idle"
// means it is camped and will reconnect on demand.
type RRCState struct {
	Connected bool      `json:"connected"`
	Links     []RRCLink `json:"links"`
	Updated   time.Time `json:"updated"`
}

func rrcAccess(a int) string {
	switch a {
	case 0:
		return "GERAN"
	case 1:
		return "UTRAN TDD"
	case 2:
		return "UTRAN FDD"
	case 3:
		return "LTE TDD"
	case 4:
		return "LTE FDD"
	case 5, 6:
		return "NR"
	}
	return "?"
}

// ParseCSCON parses +CSCON lines ("+CSCON: <n>,<mode>[,<state>[,<access>[,<core>]]]").
func ParseCSCON(lines []string) RRCState {
	st := RRCState{Updated: time.Now()}
	for _, v := range at.Values(lines, "+CSCON:") {
		f := at.Fields(v)
		if len(f) < 2 {
			continue
		}
		l := RRCLink{Connected: at.IntOr(f[1], 0) == 1, State: -1, Access: -1, Core: -1}
		if len(f) > 2 {
			l.State = at.IntOr(f[2], -1)
		}
		if len(f) > 3 {
			l.Access = at.IntOr(f[3], -1)
			l.RAT = rrcAccess(l.Access)
		}
		if len(f) > 4 {
			l.Core = at.IntOr(f[4], -1)
			switch l.Core {
			case 0:
				l.CoreName = "EPC"
			case 1:
				l.CoreName = "5GC"
			}
		}
		if l.Connected {
			st.Connected = true
		}
		st.Links = append(st.Links, l)
	}
	return st
}

// QueryRRC reads the RRC connection state.
func (m *Modem) QueryRRC() (RRCState, error) {
	r, err := m.send("AT+CSCON?", tShort)
	if err != nil {
		return RRCState{}, err
	}
	return ParseCSCON(r.Lines), nil
}

// ----------------------------------------------------------------------------
// Extended error report (+CEER)

// LastFailure returns the modem's report on the last failed call/PDP setup,
// "" when there is none.
func (m *Modem) LastFailure() (string, error) {
	r, err := m.send("AT+CEER", tShort)
	if err != nil {
		return "", err
	}
	v := at.Value(r.Lines, "+CEER:")
	f := at.Fields(v)
	if len(f) >= 2 && (at.IntOr(f[0], -1) == 0 || strings.EqualFold(f[1], "NONE")) {
		return "", nil
	}
	return strings.TrimSpace(strings.ReplaceAll(v, "\"", "")), nil
}

// ----------------------------------------------------------------------------
// Modem clock (+CCLK)

// ParseCCLK parses "yy/MM/dd,hh:mm:ss±zz" (zz in quarters of an hour).
func ParseCCLK(v string) (time.Time, error) {
	v = at.Unquote(v)
	if len(v) < 17 {
		return time.Time{}, fmt.Errorf("bad +CCLK %q", v)
	}
	base, tz := v[:17], v[17:]
	t, err := time.Parse("06/01/02,15:04:05", base)
	if err != nil {
		return time.Time{}, err
	}
	offset := 0
	if len(tz) >= 2 && (tz[0] == '+' || tz[0] == '-') {
		q, err := strconv.Atoi(tz[1:])
		if err == nil {
			offset = q * 15 * 60
			if tz[0] == '-' {
				offset = -offset
			}
		}
	}
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.FixedZone("", offset)), nil
}

// Clock reads the modem's real-time clock.
func (m *Modem) Clock() (time.Time, error) {
	r, err := m.send("AT+CCLK?", tShort)
	if err != nil {
		return time.Time{}, err
	}
	t, err := ParseCCLK(at.Value(r.Lines, "+CCLK:"))
	return clockMeant(t, time.Now()), err
}

// clockMeant settles which time a +CCLK reply stands for. 3GPP TS 27.007 has
// it carry the local time, and so does a clock this app has set. But when the
// network sets the clock, the FM350-GL answers in UTC and only adds the zone,
// which would make it look whole hours off. A clock is off by seconds, so the
// reading nearer to now is the one meant.
func clockMeant(t, now time.Time) time.Time {
	_, off := t.Zone()
	if utc := t.Add(time.Duration(off) * time.Second); !t.IsZero() && utc.Sub(now).Abs() < t.Sub(now).Abs() {
		return utc
	}
	return t
}

// SetClock sets the modem clock (local time with zone, as Windows has it).
func (m *Modem) SetClock(t time.Time) error {
	_, off := t.Zone()
	sign := '+'
	if off < 0 {
		sign, off = '-', -off
	}
	v := fmt.Sprintf("%s%c%02d", t.Format("06/01/02,15:04:05"), sign, off/900)
	_, err := m.send(`AT+CCLK="`+v+`"`, tShort)
	return err
}

// ----------------------------------------------------------------------------
// SIM phonebook (+CPBS / +CPBR)

// Contact is a phonebook entry.
type Contact struct {
	Index  int    `json:"index"`
	Number string `json:"number"`
	Name   string `json:"name"`
}

// Phonebook is the content of one phonebook storage.
type Phonebook struct {
	Storage  string    `json:"storage"`
	Used     int       `json:"used"`
	Total    int       `json:"total"`
	Contacts []Contact `json:"contacts"`
}

// ReadPhonebook reads up to 250 entries of a phonebook storage ("SM" = SIM).
func (m *Modem) ReadPhonebook(storage string) (Phonebook, error) {
	if storage == "" {
		storage = "SM"
	}
	switch storage {
	case "SM", "ME", "FD", "ON":
	default:
		return Phonebook{}, i18n.Errorf("unknown phonebook %q", "buku telepon %q tidak dikenal", storage)
	}
	if _, err := m.send(`AT+CPBS="`+storage+`"`, tMedium); err != nil {
		return Phonebook{}, err
	}
	pb := Phonebook{Storage: storage}
	if r, err := m.send("AT+CPBS?", tShort); err == nil {
		f := at.Fields(at.Value(r.Lines, "+CPBS:"))
		if len(f) >= 3 {
			pb.Used, pb.Total = at.IntOr(f[1], 0), at.IntOr(f[2], 0)
		}
	}
	lo, hi := 1, pb.Total
	if r, err := m.send("AT+CPBR=?", tShort); err == nil {
		if g := at.Groups(at.Value(r.Lines, "+CPBR:")); len(g) > 0 {
			if a, b, ok := strings.Cut(g[0], "-"); ok {
				lo, hi = at.IntOr(a, 1), at.IntOr(b, hi)
			}
		}
	}
	if hi <= 0 || pb.Used == 0 {
		return pb, nil
	}
	if hi-lo > 249 {
		hi = lo + 249
	}
	r, err := m.send(fmt.Sprintf("AT+CPBR=%d,%d", lo, hi), tLong)
	if err != nil {
		return pb, err
	}
	ucs2 := m.CharacterSet() == "UCS2"
	for _, v := range at.Values(r.Lines, "+CPBR:") {
		f := at.Fields(v)
		if len(f) < 4 {
			continue
		}
		c := Contact{Index: at.IntOr(f[0], 0), Number: f[1], Name: f[3]}
		if ucs2 {
			if s, ok := DecodeUCS2Hex(c.Name); ok {
				c.Name = s
			}
			if s, ok := DecodeUCS2Hex(c.Number); ok {
				c.Number = s
			}
		}
		pb.Contacts = append(pb.Contacts, c)
	}
	return pb, nil
}

// ----------------------------------------------------------------------------
// LTE attach (initial EPS bearer) APN: PDP context 0 on MediaTek modems

// PDPDefinition is one +CGDCONT entry.
type PDPDefinition struct {
	CID  int    `json:"cid"`
	Type string `json:"type"`
	APN  string `json:"apn"`
}

// PDPDefinitions lists the defined PDP contexts (+CGDCONT?).
func (m *Modem) PDPDefinitions() ([]PDPDefinition, error) {
	r, err := m.send("AT+CGDCONT?", tShort)
	if err != nil {
		return nil, err
	}
	var out []PDPDefinition
	for _, v := range at.Values(r.Lines, "+CGDCONT:") {
		f := at.Fields(v)
		if len(f) < 3 {
			continue
		}
		out = append(out, PDPDefinition{CID: at.IntOr(f[0], -1), Type: f[1], APN: f[2]})
	}
	return out, nil
}
