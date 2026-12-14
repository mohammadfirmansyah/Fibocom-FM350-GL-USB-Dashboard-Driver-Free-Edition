package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/logx"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/modem"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/store"
)

// The subscriber's own phone number (MSISDN). A SIM card or eSIM profile
// reports it only when the operator stored it (+CNUM) — most prepaid SIMs
// leave the field empty. The app therefore also learns the number from an
// operator reply that quotes it (a balance check by SMS) or takes it from the
// user, and remembers it per SIM: every card and every eSIM profile keeps its
// own number. The store is keyed by a hash of the ICCID, never the ICCID.

// Number sources.
const (
	NumberFromSIM      = "sim"
	NumberFromOperator = "operator"
	NumberFromUser     = "user"
)

// LineNumber is a remembered subscriber number.
type LineNumber struct {
	Number string    `json:"number"`
	Source string    `json:"source"`
	At     time.Time `json:"at"`
}

type numberData struct {
	Lines map[string]LineNumber `json:"lines"`
}

type numberStore struct {
	mu   sync.Mutex
	path string
	d    numberData
}

func openNumberStore(path string) *numberStore {
	s := &numberStore{path: path}
	if err := store.Load(path, &s.d); err != nil && !errors.Is(err, os.ErrNotExist) {
		logx.Warnf("numbers", "unreadable, starting fresh: %v", err)
		s.d = numberData{}
	}
	if s.d.Lines == nil {
		s.d.Lines = map[string]LineNumber{}
	}
	return s
}

func simKey(iccid string) string {
	iccid = strings.ToUpper(strings.TrimRight(strings.TrimSpace(iccid), "Ff"))
	if iccid == "" {
		return ""
	}
	sum := sha256.Sum256([]byte("fm350-line:" + iccid))
	return hex.EncodeToString(sum[:12])
}

func (s *numberStore) get(iccid string) (LineNumber, bool) {
	k := simKey(iccid)
	if k == "" {
		return LineNumber{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	n, ok := s.d.Lines[k]
	return n, ok && n.Number != ""
}

// put stores a number for a SIM. A number the user typed or confirmed is
// replaced only on the user's request (byUser), never by a learned one.
func (s *numberStore) put(iccid string, n LineNumber, byUser bool) (bool, error) {
	k := simKey(iccid)
	if k == "" {
		return false, i18n.Err("the SIM has not reported its ICCID yet", "SIM belum melaporkan ICCID-nya")
	}
	s.mu.Lock()
	old, had := s.d.Lines[k]
	if had && old.Source == NumberFromUser && !byUser {
		s.mu.Unlock()
		return false, nil
	}
	if had && old.Number == n.Number && old.Source == n.Source {
		s.mu.Unlock()
		return false, nil
	}
	if n.Number == "" {
		delete(s.d.Lines, k)
	} else {
		s.d.Lines[k] = n
	}
	data := numberData{Lines: make(map[string]LineNumber, len(s.d.Lines))}
	for key, v := range s.d.Lines {
		data.Lines[key] = v
	}
	s.mu.Unlock()
	return true, store.Save(s.path, data)
}

// NormalizeNumber turns a typed or quoted number into international form
// when the country is known (mcc 510 = Indonesia: 0812… → +62812…). It
// returns "" for anything that is not a plausible subscriber number.
func NormalizeNumber(raw, mcc string) string {
	var b strings.Builder
	for i, r := range strings.TrimSpace(raw) {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '+' && i == 0:
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '.' || r == '(' || r == ')':
		default:
			return ""
		}
	}
	n := b.String()
	switch {
	case strings.HasPrefix(n, "+"):
	case strings.HasPrefix(n, "62") && len(n) >= 10:
		n = "+" + n
	case strings.HasPrefix(n, "0") && mcc == "510":
		n = "+62" + n[1:]
	case strings.HasPrefix(n, "8") && mcc == "510" && len(n) >= 9 && len(n) <= 12:
		n = "+62" + n // bare national number, as operator replies write it
	}
	digits := strings.TrimPrefix(n, "+")
	if len(digits) < 6 || len(digits) > 15 {
		return ""
	}
	return n
}

// numberInReply finds the subscriber number an operator reply quotes.
func numberInReply(text, mcc string) string {
	for _, m := range phoneNumbersIn(text) {
		if n := NormalizeNumber(m, mcc); n != "" {
			return n
		}
	}
	return ""
}

// applyLineNumber fills the remembered number into a snapshot SIM.
func (e *Engine) applyLineNumber(sim *modem.SimInfo) {
	if sim.Number != "" {
		if sim.NumberSource == "" {
			sim.NumberSource = NumberFromSIM
		}
		return
	}
	if !sim.Ready || sim.ICCID == "" || e.numbers == nil {
		return
	}
	if n, ok := e.numbers.get(sim.ICCID); ok {
		sim.Number, sim.NumberSource, sim.NumberAt = n.Number, n.Source, n.At
	}
}

// LineNumberFor returns the number remembered for an ICCID (eSIM profiles
// that are not active right now included).
func (e *Engine) LineNumberFor(iccid string) (LineNumber, bool) {
	if e.numbers == nil {
		return LineNumber{}, false
	}
	return e.numbers.get(iccid)
}

// rememberSIMNumber keeps a number the SIM itself reported, so it stays
// visible for that card or profile later (for example on the eSIM list).
func (e *Engine) rememberSIMNumber(sim modem.SimInfo) {
	if sim.Number == "" || sim.ICCID == "" || e.numbers == nil {
		return
	}
	if old, ok := e.numbers.get(sim.ICCID); ok && old.Source == NumberFromUser {
		return
	}
	n := NormalizeNumber(sim.Number, sim.MCC)
	if n == "" {
		n = sim.Number
	}
	if old, ok := e.numbers.get(sim.ICCID); ok && old.Number == n && old.Source == NumberFromSIM {
		return // already known: no write every two minutes
	}
	if _, err := e.numbers.put(sim.ICCID, LineNumber{Number: n, Source: NumberFromSIM, At: time.Now()}, false); err != nil {
		logx.Warnf("numbers", "save: %v", err)
	}
}

// learnNumberFromReply remembers the subscriber number an operator reply
// quotes. Only services known to quote it are used, and the reply arrived
// while this SIM was active, so the number belongs to it. A number the SIM
// stores itself or the user entered is never replaced. It reports whether
// the quoted number is now this SIM's known number.
func (e *Engine) learnNumberFromReply(svc modem.SMSService, text string) bool {
	if !svc.QuotesNumber || e.numbers == nil {
		return false
	}
	sim := e.Snapshot().SIM
	if !sim.Ready || sim.ICCID == "" {
		return false
	}
	n := numberInReply(text, sim.MCC)
	if n == "" {
		return false
	}
	if sim.NumberSource == NumberFromSIM || sim.NumberSource == NumberFromUser {
		return nz(NormalizeNumber(sim.Number, sim.MCC), sim.Number) == n
	}
	changed, err := e.numbers.put(sim.ICCID, LineNumber{Number: n, Source: NumberFromOperator, At: time.Now()}, false)
	if err != nil {
		logx.Warnf("numbers", "save: %v", err)
		return false
	}
	if changed {
		logx.Infof("numbers", "subscriber number learned from the operator's reply (%s)", MaskPhoneNumbers(n))
		e.emit(Event{Type: "sim", Level: "success", title: i18n.T("Phone number found", "Nomor HP ditemukan"),
			msg: i18n.Tf("The operator's reply gave this SIM's number (%s). It is shown on the SIM & eSIM page.", "Balasan operator menyebut nomor SIM ini (%s). Nomor tampil di halaman SIM & eSIM.", MaskPhoneNumbers(n))})
	}
	return true
}

// NumberSuggestion is a number quoted by an earlier operator reply in the
// SMS archive. The archive does not record which SIM received a message, so
// the user confirms it before it is attached to the active SIM.
type NumberSuggestion struct {
	Number string    `json:"number"`
	From   string    `json:"from"`
	At     time.Time `json:"at"`
}

// LineNumberView is GET /api/sim/number.
type LineNumberView struct {
	Number     string            `json:"number,omitempty"`
	Source     string            `json:"source,omitempty"`
	SourceText string            `json:"sourceText,omitempty"`
	At         time.Time         `json:"at,omitzero"`
	Ready      bool              `json:"ready"`
	Suggestion *NumberSuggestion `json:"suggestion,omitempty"`
	// Services that answer with the number (send one to learn it).
	Services []modem.SMSService `json:"services"`
}

// numberSuggestion finds the newest operator reply in the inbox that quotes
// a subscriber number different from the one already known.
func (e *Engine) numberSuggestion(s Snapshot) *NumberSuggestion {
	var best *NumberSuggestion
	for _, svc := range s.Operator.SMSServices {
		if !svc.QuotesNumber {
			continue
		}
		for _, it := range e.sms.list(BoxInbox, 0) {
			if !sameShortCode(it.Address, svc.To) {
				continue
			}
			n := numberInReply(it.Text, s.SIM.MCC)
			if n == "" || n == s.SIM.Number {
				continue
			}
			if best == nil || it.Time.After(best.At) {
				best = &NumberSuggestion{Number: n, From: it.Address, At: it.Time}
			}
		}
	}
	return best
}

// LineNumber describes the active SIM's number for the SIM page.
func (e *Engine) LineNumber() LineNumberView {
	s := e.Snapshot()
	v := LineNumberView{Number: s.SIM.Number, Source: s.SIM.NumberSource, At: s.SIM.NumberAt, Ready: s.SIM.Ready, Services: []modem.SMSService{}}
	v.SourceText = NumberSourceText(v.Source)
	for _, svc := range s.Operator.SMSServices {
		if svc.QuotesNumber {
			v.Services = append(v.Services, svc)
		}
	}
	if s.SIM.Ready && v.Source != NumberFromSIM && v.Source != NumberFromUser {
		v.Suggestion = e.numberSuggestion(s)
	}
	return v
}

// UseSuggestedNumber attaches the number from an earlier operator reply to
// the active SIM (the user confirmed it is theirs).
func (e *Engine) UseSuggestedNumber() (LineNumber, error) {
	s := e.Snapshot()
	if !s.SIM.Ready || s.SIM.ICCID == "" {
		return LineNumber{}, i18n.Err("the SIM is not ready", "SIM belum siap")
	}
	sg := e.numberSuggestion(s)
	if sg == nil {
		return LineNumber{}, i18n.Err("no operator reply quotes a phone number", "tidak ada balasan operator yang menyebut nomor telepon")
	}
	ln := LineNumber{Number: sg.Number, Source: NumberFromOperator, At: sg.At}
	if _, err := e.numbers.put(s.SIM.ICCID, ln, true); err != nil {
		return LineNumber{}, err
	}
	e.emit(Event{Type: "sim", Level: "success", title: i18n.T("Phone number saved", "Nomor HP disimpan"),
		msg: i18n.Tf("This SIM's number is %s (from the operator's reply).", "Nomor SIM ini %s (dari balasan operator).", MaskPhoneNumbers(sg.Number))})
	return ln, nil
}

// SetLineNumber stores the number the user typed for the active SIM; an
// empty number forgets it.
func (e *Engine) SetLineNumber(raw string) (LineNumber, error) {
	sim := e.Snapshot().SIM
	if !sim.Ready || sim.ICCID == "" {
		return LineNumber{}, i18n.Err("the SIM is not ready", "SIM belum siap")
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		if _, err := e.numbers.put(sim.ICCID, LineNumber{}, true); err != nil {
			return LineNumber{}, err
		}
		e.emit(Event{Type: "sim", Level: "info", title: i18n.T("Phone number removed", "Nomor HP dihapus")})
		return LineNumber{}, nil
	}
	n := NormalizeNumber(raw, sim.MCC)
	if n == "" {
		return LineNumber{}, i18n.Err("that is not a valid phone number (6–15 digits, an optional + at the start)",
			"itu bukan nomor telepon yang valid (6–15 digit, boleh diawali +)")
	}
	ln := LineNumber{Number: n, Source: NumberFromUser, At: time.Now()}
	if _, err := e.numbers.put(sim.ICCID, ln, true); err != nil {
		return LineNumber{}, err
	}
	e.emit(Event{Type: "sim", Level: "success", title: i18n.T("Phone number saved", "Nomor HP disimpan")})
	return ln, nil
}

// RefreshLineNumber reads the SIM again (+CNUM, PIN counters, identity).
func (e *Engine) RefreshLineNumber() (modem.SimInfo, error) {
	m := e.modem()
	if m == nil {
		return modem.SimInfo{}, ErrNoModem
	}
	sim, err := m.QuerySIM()
	if err != nil && !sim.Ready {
		return e.Snapshot().SIM, err
	}
	e.setSIM(sim)
	return e.Snapshot().SIM, nil
}

// NumberSourceText names where a number came from.
func NumberSourceText(src string) string {
	switch src {
	case NumberFromSIM:
		return i18n.S("stored on the SIM", "tersimpan di SIM")
	case NumberFromOperator:
		return i18n.S("from the operator's reply", "dari balasan operator")
	case NumberFromUser:
		return i18n.S("entered by you", "diisi oleh Anda")
	}
	return ""
}
