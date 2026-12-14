package modem

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/at"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

// USSDResult is a network answer to a USSD request.
type USSDResult struct {
	Status     int    `json:"status"`
	StatusText string `json:"statusText"`
	Text       string `json:"text"`
	DCS        int    `json:"dcs"`
	Session    bool   `json:"session"` // the network expects a reply
}

// ErrUSSDTimeout is returned when the network does not answer in time.
var ErrUSSDTimeout = i18n.NewError("the network did not answer the USSD request (timeout)", "jaringan tidak menjawab permintaan USSD (waktu habis)")

var ussdStatusText = map[int]i18n.Text{
	0: i18n.T("Done", "Selesai"),
	1: i18n.T("Waiting for your reply", "Menunggu balasan Anda"),
	2: i18n.T("Session ended by the network", "Sesi diakhiri oleh jaringan"),
	3: i18n.T("Answered by another client", "Dijawab oleh klien lain"),
	4: i18n.T("Operation not supported by the network", "Operasi tidak didukung jaringan"),
	5: i18n.T("The network session timed out", "Waktu sesi jaringan habis"),
}

func (m *Modem) handleURC(line string) {
	if strings.HasPrefix(strings.ToUpper(line), "+CUSD:") {
		select {
		case m.ussd <- line:
		default:
		}
	}
}

func validUSSD(code string) bool {
	if code == "" || len(code) > 182 {
		return false
	}
	for _, r := range code {
		if r < 0x20 || r == '"' || r > 0x7E {
			return false
		}
	}
	return true
}

// USSD sends a USSD string (initial code such as "*123#" or a menu reply)
// and waits for the network answer.
func (m *Modem) USSD(code string, timeout time.Duration) (USSDResult, error) {
	code = strings.TrimSpace(code)
	if !validUSSD(code) {
		return USSDResult{}, i18n.Err("invalid USSD code", "kode USSD tidak valid")
	}
	if timeout <= 0 {
		timeout = 40 * time.Second
	}
	m.ussdMu.Lock()
	defer m.ussdMu.Unlock()
	for drained := false; !drained; {
		select {
		case <-m.ussd:
		default:
			drained = true
		}
	}
	cs := m.CharacterSet()
	args := []string{code}
	if cs == "UCS2" {
		args = []string{EncodeUCS2Hex(code), code}
	} else {
		args = append(args, EncodeUCS2Hex(code))
	}
	var err error
	for _, a := range args {
		_, err = m.send(fmt.Sprintf(`AT+CUSD=1,"%s",15`, a), tMedium)
		if err == nil {
			break
		}
		var ae *at.Error
		if !errors.As(err, &ae) {
			return USSDResult{}, err
		}
	}
	if err != nil {
		return USSDResult{}, err
	}
	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case line := <-m.ussd:
		res := ParseCUSD(line, cs)
		return res, nil
	case <-t.C:
		_, _ = m.send("AT+CUSD=2", tShort)
		return USSDResult{}, ErrUSSDTimeout
	case <-m.P.Closed():
		return USSDResult{}, at.ErrClosed
	}
}

// USSDRoute tells which domains can carry USSD right now: the circuit-switched
// domain (+CREG registered, 1 or 5 — "SMS only" 6/7 does not carry USSD) or
// IMS (+CIREG reg_info 1). Networks without 2G/3G (e.g. Smartfren) answer
// USSD only over IMS.
func (m *Modem) USSDRoute() (cs, ims bool, err error) {
	r, err := m.send("AT+CREG?", tShort)
	if err != nil {
		return false, false, err
	}
	if at.Value(r.Lines, "+CREG:") == "" {
		return false, false, i18n.Err("unrecognised +CREG answer", "jawaban +CREG tidak dikenal")
	}
	stat, ok := parseReg(r.Lines, "+CREG:")
	cs = ok && (stat == 1 || stat == 5)
	if r, err := m.send("AT+CIREG?", tShort); err == nil {
		f := at.Fields(at.Value(r.Lines, "+CIREG:"))
		ims = len(f) >= 2 && at.IntOr(f[1], 0) == 1
	}
	return cs, ims, nil
}

// CancelUSSD ends an active USSD session.
func (m *Modem) CancelUSSD() error {
	_, err := m.send("AT+CUSD=2", tShort)
	return err
}

// ParseCUSD parses a +CUSD URC (possibly multi-line, joined with "\n").
func ParseCUSD(line, cscs string) USSDResult {
	v := strings.TrimSpace(line)
	if i := strings.Index(v, ":"); i >= 0 {
		v = strings.TrimSpace(v[i+1:])
	}
	res := USSDResult{DCS: 15}
	// status
	head, rest, _ := strings.Cut(v, ",")
	res.Status = at.IntOr(head, 0)
	// string (quoted, may contain commas/newlines) and dcs
	rest = strings.TrimSpace(rest)
	str := ""
	if strings.HasPrefix(rest, `"`) {
		if end := strings.LastIndex(rest, `"`); end > 0 {
			str = rest[1:end]
			tail := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rest[end+1:]), ","))
			res.DCS = at.IntOr(tail, 15)
		} else {
			str = rest[1:]
		}
	} else if rest != "" {
		f := at.Fields(rest)
		str = f[0]
		if len(f) > 1 {
			res.DCS = at.IntOr(f[1], 15)
		}
	}
	res.Text = decodeUSSDText(str, res.DCS, cscs)
	res.Session = res.Status == 1
	res.StatusText = USSDStatusText(res.Status).String()
	return res
}

func cbsIsUCS2(dcs int) bool {
	switch {
	case dcs == 0x11:
		return true
	case dcs&0xC0 == 0x40, dcs&0xF0 == 0x90:
		return (dcs>>2)&0x03 == 2
	}
	return false
}

func decodeUSSDText(s string, dcs int, cscs string) string {
	t := strings.TrimSpace(s)
	if t == "" {
		return ""
	}
	if isHex(t) && len(t)%4 == 0 && (strings.EqualFold(cscs, "UCS2") || cbsIsUCS2(dcs)) {
		if txt, ok := DecodeUCS2Hex(t); ok {
			if dcs == 0x11 && len([]rune(txt)) > 2 { // language prefix
				txt = string([]rune(txt)[2:])
			}
			return normalizeNewlines(txt)
		}
	}
	if isHex(t) && len(t)%2 == 0 && len(t) >= 8 && !strings.ContainsAny(t, "*#") {
		if strings.EqualFold(cscs, "HEX") || !looksLikeDigits(t) {
			if txt, ok := DecodeGSM7PackedHex(t); ok {
				return normalizeNewlines(txt)
			}
		}
	}
	return normalizeNewlines(s)
}

func looksLikeDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func normalizeNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

// USSDStatusText names a +CUSD status in both languages.
func USSDStatusText(status int) i18n.Text {
	if t, ok := ussdStatusText[status]; ok {
		return t
	}
	return i18n.Tf("Status %d", "Status %d", status)
}
