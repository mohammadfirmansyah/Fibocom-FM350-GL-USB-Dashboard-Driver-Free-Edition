package modem

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/at"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

// ISDRAID is the GSMA ISD-R application identifier of an eUICC.
const ISDRAID = "A0000005591010FFFFFFFF8900000100"

// Slot kinds: what sits in a SIM slot. A slot holds a card, and an eSIM
// card (a removable eUICC) is still a card in the slot. The digital eSIM is
// the profile inside an eUICC (see the Form* constants). A built-in eSIM
// chip (a soldered eUICC wired to a slot) answers exactly like an eSIM card
// over AT commands, so only the user can mark a slot as one.
const (
	SlotCard     = "card"      // SIM card (classic UICC)
	SlotESIMCard = "esim_card" // SIM card that is an eSIM card (removable eUICC)
	SlotESIMChip = "esim_chip" // built-in eSIM chip (soldered eUICC), marked by the user
	SlotEmpty    = "empty"     // the active slot holds no card
	// "" means not checked yet: a slot that has never been active
)

// Forms of the active line (SimInfo.Type).
const (
	FormPhysical = "physical" // the profile of a classic SIM card
	FormESIM     = "esim"     // a digital eSIM profile inside an eUICC
)

// SlotInfo describes one SIM slot.
type SlotInfo struct {
	Index  int    `json:"index"`
	Kind   string `json:"kind"` // card | esim_card | esim_chip | empty | "" (not checked yet)
	Active bool   `json:"active"`
	Live   bool   `json:"live"`   // detected just now (active slot), not remembered
	Marked bool   `json:"marked"` // the user marked it as a built-in eSIM chip
}

// SlotState describes the SIM slot configuration (+GTDUALSIM, +SIMTYPE, +GTESIMCFG).
type SlotState struct {
	Current int    `json:"current"` // active slot index (0 or 1)
	Sub     string `json:"sub"`     // "SUB1"/"SUB2"
	SysMode string `json:"sysMode"` // network system of the active slot
	Slots   []int  `json:"slots"`   // selectable slots (from AT+GTDUALSIM=?)
	// SimType is the module's +SIMTYPE setting (0 USIM, 1 eSIM interface). It
	// is a persistent module option, not the form of the card in the slot.
	SimType    int    `json:"simType"`
	ESIMCfg    string `json:"esimCfg"`    // +GTESIMCFG raw value
	CardStatus string `json:"cardStatus"` // +CPIN status of the active slot
	Present    bool   `json:"present"`    // a card answers in the active slot
	IsEUICC    bool   `json:"isEuicc"`    // ISD-R reachable: the active card is an eUICC
	Switchable bool   `json:"switchable"`
	// Kind is what the active slot holds; Form is the kind of line it serves.
	Kind string     `json:"kind"`
	Form string     `json:"form"`
	List []SlotInfo `json:"list"`
	// ProbeFailed: the eUICC probe got no definite answer (busy/timeout).
	ProbeFailed bool `json:"-"`
}

// SlotKindText names a slot kind in both languages.
func SlotKindText(kind string) i18n.Text {
	switch kind {
	case SlotCard:
		return i18n.T("SIM card", "Kartu SIM")
	case SlotESIMCard:
		return i18n.T("SIM card · eSIM card (eUICC)", "Kartu SIM · kartu eSIM (eUICC)")
	case SlotESIMChip:
		return i18n.T("eSIM · built-in chip", "eSIM · chip tertanam")
	case SlotEmpty:
		return i18n.T("no card", "tidak ada kartu")
	}
	return i18n.T("not checked yet", "belum diperiksa")
}

// SlotKindLabel names a slot kind in the active language.
func SlotKindLabel(kind string) string { return SlotKindText(kind).String() }

// FormOf is the form of the line served by a slot kind.
func FormOf(kind string) string {
	switch kind {
	case SlotCard:
		return FormPhysical
	case SlotESIMCard, SlotESIMChip:
		return FormESIM
	}
	return ""
}

// FormLabel names the form of the active line in the active language.
func FormLabel(form string) string {
	switch form {
	case FormPhysical:
		return i18n.S("physical SIM", "SIM fisik")
	case FormESIM:
		return i18n.S("eSIM (digital profile)", "eSIM (profil digital)")
	}
	return i18n.S("unknown", "tidak diketahui")
}

// KindOf returns the kind of a slot ("" when it was never checked).
func (s SlotState) KindOf(slot int) string {
	for _, in := range s.List {
		if in.Index == slot {
			return in.Kind
		}
	}
	return ""
}

// SlotLabel returns "Slot n — <kind>" in the active language.
func (s SlotState) SlotLabel(slot int) string {
	return fmt.Sprintf("Slot %d — %s", slot+1, SlotKindLabel(s.KindOf(slot)))
}

// ResolveKinds labels every slot. The active slot is identified from what
// its card answers now (an eUICC → eSIM card, otherwise a SIM card); the
// other slots keep what was seen while they were active. marks are the
// user's built-in eSIM chip markings; both maps are keyed by slot index.
// It returns the kind learned for the active slot, "" when nothing new was
// learned.
func (s *SlotState) ResolveKinds(remembered, marks map[string]string) (learned string) {
	key := strconv.Itoa
	active, live := "", true
	switch {
	case s.IsEUICC:
		active = SlotESIMCard
	case s.ProbeFailed:
		// a card may be there but its kind is unsure: keep what was known
		active, live = remembered[key(s.Current)], false
		if active == "" && s.Present {
			active = SlotCard
		}
	case s.Present:
		active = SlotCard
	case s.CardStatus == "NOT INSERTED":
		active = SlotEmpty
	default:
		active, live = remembered[key(s.Current)], false
	}
	if live && (active == SlotCard || active == SlotESIMCard) && remembered[key(s.Current)] != active {
		learned = active
	}
	s.List = nil
	for _, i := range s.Slots {
		in := SlotInfo{Index: i, Active: i == s.Current}
		if in.Active {
			in.Kind, in.Live = active, live
		} else {
			in.Kind = remembered[key(i)]
		}
		if marks[key(i)] == SlotESIMChip && !(in.Live && in.Kind == SlotEmpty) {
			in.Kind, in.Marked = SlotESIMChip, true
		}
		if in.Active {
			s.Kind = in.Kind
		}
		s.List = append(s.List, in)
	}
	s.Form = FormOf(s.Kind)
	return learned
}

// simPresent reports whether a +CPIN status means a card answers.
func simPresent(st string) bool {
	switch st {
	case "", "ERROR", "NOT INSERTED":
		return false
	}
	return true
}

// QuerySlots reads the SIM slot configuration.
func (m *Modem) QuerySlots() (SlotState, error) {
	s := SlotState{SimType: -1}
	r, err := m.send("AT+GTDUALSIM?", tShort)
	if err != nil {
		return s, err
	}
	f := at.Fields(at.Value(r.Lines, "+GTDUALSIM:"))
	if len(f) > 0 {
		s.Current = at.IntOr(f[0], 0)
	}
	if len(f) > 1 {
		s.Sub = f[1]
	}
	if len(f) > 2 {
		s.SysMode = SysMode(f[2])
	}
	if r, err := m.send("AT+GTDUALSIM=?", tShort); err == nil {
		s.Slots = at.ParseSet(at.Value(r.Lines, "+GTDUALSIM:"))
	}
	if len(s.Slots) == 0 {
		s.Slots = []int{s.Current}
	}
	s.Switchable = len(s.Slots) > 1
	if r, err := m.send("AT+SIMTYPE?", tShort); err == nil {
		s.SimType = at.IntOr(at.Value(r.Lines, "+SIMTYPE:"), -1)
	}
	if r, err := m.send("AT+GTESIMCFG?", tShort); err == nil {
		s.ESIMCfg = at.Value(r.Lines, "+GTESIMCFG:")
	}
	s.CardStatus, _ = m.SimStatus()
	s.Present = simPresent(s.CardStatus)
	// the probe runs even without a ready line: an eSIM card whose profiles
	// are all disabled has no USIM, but its ISD-R still answers
	found, sure := m.probeISDR()
	s.IsEUICC = found
	s.ProbeFailed = !sure
	if found {
		s.Present = true
	}
	return s, nil
}

// probeISDR reports whether the active card exposes the eUICC ISD-R: it opens
// and immediately closes a logical channel (read-only). sure is false
// when the modem gave no definite answer (busy, timeout, port closed), so a
// missing answer is not mistaken for "not an eUICC".
func (m *Modem) probeISDR() (found, sure bool) {
	r, err := m.send(fmt.Sprintf(`AT+CCHO="%s"`, ISDRAID), tShort)
	if err != nil {
		var ae *at.Error
		if !errors.As(err, &ae) || ExplainError(err).Code == 14 { // no reply / SIM busy
			return false, false
		}
		return false, true // the card answered: no ISD-R
	}
	id := ParseCCHO(r.Lines)
	if id <= 0 {
		return false, true
	}
	_, _ = m.send(fmt.Sprintf("AT+CCHC=%d", id), tShort)
	return true, true
}

// ParseCCHO extracts the session id from an AT+CCHO response, which may be a
// bare number ("2") or "+CCHO: 2".
func ParseCCHO(lines []string) int {
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(strings.ToUpper(t), "+CCHO:") {
			t = strings.TrimSpace(t[6:])
		}
		if n, ok := at.Int(t); ok {
			return n
		}
	}
	return -1
}

// ErrSlotSwitchRejected is returned when the firmware refuses the switch.
var ErrSlotSwitchRejected = i18n.NewError("the modem refused to switch the SIM slot", "modem menolak perpindahan slot SIM")

// SwitchSlot selects the active SIM slot. Fibocom firmware rejects
// AT+GTDUALSIM until host-APDU eSIM mode is set (AT+GTESIMCFG=0,0,0), so the
// prerequisite is applied when the first attempt fails. The module re-inits
// the SIM (and may re-enumerate USB); callers must wait for SIM readiness.
func (m *Modem) SwitchSlot(slot int) error {
	try := func() error {
		_, err := m.send(fmt.Sprintf("AT+GTDUALSIM=%d", slot), tLong)
		if errors.Is(err, at.ErrClosed) || errors.Is(err, at.ErrTimeout) {
			return nil // the module is resetting
		}
		return err
	}
	err := try()
	if err == nil {
		return nil
	}
	var ae *at.Error
	if !errors.As(err, &ae) {
		return err
	}
	if _, cfgErr := m.send("AT+GTESIMCFG=0,0,0", tMedium); cfgErr != nil {
		return fmt.Errorf("%w (%v)", ErrSlotSwitchRejected, err)
	}
	time.Sleep(time.Second)
	if err := try(); err != nil {
		return fmt.Errorf("%w (%v)", ErrSlotSwitchRejected, err)
	}
	return nil
}

// QuickICCID reads the ICCID quickly (AT+CCID?), "" when unavailable.
func (m *Modem) QuickICCID() string {
	r, err := m.send("AT+CCID?", tShort)
	if err != nil {
		return ""
	}
	return strings.TrimRight(firstQuoted(r.Lines, "+CCID:"), "Ff")
}

// WaitSIMReady polls +CPIN until READY or a terminal state, up to timeout.
// It returns the last status seen.
func (m *Modem) WaitSIMReady(timeout time.Duration) string {
	deadline := time.Now().Add(timeout)
	last := ""
	for time.Now().Before(deadline) {
		st, err := m.SimStatus()
		if err == nil {
			last = st
			if st == "READY" || st == "SIM PIN" || st == "SIM PUK" {
				return st
			}
		} else if errors.Is(err, at.ErrClosed) {
			return "CLOSED"
		}
		time.Sleep(time.Second)
	}
	return last
}

// SIMRefresh forces the module to re-read the SIM (CFUN 0 → 1), used after an
// eSIM profile change when the card's REFRESH is not acted upon.
func (m *Modem) SIMRefresh() error {
	if _, err := m.send("AT+CFUN=0", tLong); err != nil {
		if _, err2 := m.send("AT+CFUN=4", tLong); err2 != nil {
			return err
		}
	}
	time.Sleep(2 * time.Second)
	_, err := m.send("AT+CFUN=1", tLong)
	return err
}

// decodeNumber converts a phone number that may be UCS2 hex encoded (as
// returned with +CSCS="UCS2", e.g. "002B0036...") to plain digits.
func decodeNumber(s string) string {
	if len(s) < 8 || len(s)%4 != 0 || !isHex(s) {
		return s
	}
	txt, ok := DecodeUCS2Hex(s)
	if !ok || txt == "" {
		return s
	}
	for _, r := range txt {
		if !(r >= '0' && r <= '9') && r != '+' && r != '*' && r != '#' {
			return s
		}
	}
	return txt
}

func isHex(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return false
		}
	}
	return true
}
