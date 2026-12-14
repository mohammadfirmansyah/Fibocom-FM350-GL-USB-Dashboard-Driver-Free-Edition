package modem

import (
	"strconv"
	"strings"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/at"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

// ----------------------------------------------------------------------------
// Subscriber number (+CNUM, 3GPP TS 27.007 §7.1)

// OwnNumber is a subscriber number stored on the SIM or eSIM profile (EF_MSISDN).
type OwnNumber struct {
	Name   string `json:"name,omitempty"`
	Number string `json:"number"`
	Type   int    `json:"type,omitempty"` // 145 = international, 129 = national
}

// ParseCNUM parses +CNUM lines. With the UCS2 character set the modem sends
// the name and the number hex-encoded.
func ParseCNUM(lines []string, ucs2 bool) []OwnNumber {
	var out []OwnNumber
	for _, v := range at.Values(lines, "+CNUM:") {
		f := at.Fields(v)
		if len(f) < 2 {
			continue
		}
		n := OwnNumber{Name: at.Unquote(f[0]), Number: at.Unquote(f[1])}
		if len(f) >= 3 {
			n.Type = at.IntOr(f[2], 0)
		}
		if ucs2 {
			if s, ok := DecodeUCS2Hex(n.Name); ok {
				n.Name = s
			}
		}
		n.Number = strings.TrimSpace(decodeNumber(n.Number)) // decodes only hex that spells digits
		if n.Number == "" {
			continue
		}
		if n.Type == 145 && !strings.HasPrefix(n.Number, "+") {
			n.Number = "+" + n.Number
		}
		out = append(out, n)
	}
	return out
}

// OwnNumbers reads the subscriber numbers of the active SIM card or eSIM
// profile. Many prepaid SIMs leave EF_MSISDN empty: the result is then empty
// without an error.
func (m *Modem) OwnNumbers() ([]OwnNumber, error) {
	r, err := m.send("AT+CNUM", tMedium)
	if err != nil {
		return nil, err
	}
	return ParseCNUM(r.Lines, m.CharacterSet() == "UCS2"), nil
}

// ----------------------------------------------------------------------------
// PIN / PUK attempts left (+EPINC on MediaTek-based modems, +CPINR elsewhere)

// PINCounters are the attempts left for each SIM code.
type PINCounters struct {
	PIN1 int `json:"pin1"`
	PIN2 int `json:"pin2"`
	PUK1 int `json:"puk1"`
	PUK2 int `json:"puk2"`
}

// ParseEPINC parses "+EPINC: <pin1>,<pin2>,<puk1>,<puk2>".
func ParseEPINC(lines []string) (PINCounters, bool) {
	f := at.Fields(at.Value(lines, "+EPINC:"))
	if len(f) < 4 {
		return PINCounters{}, false
	}
	return PINCounters{PIN1: at.IntOr(f[0], -1), PIN2: at.IntOr(f[1], -1), PUK1: at.IntOr(f[2], -1), PUK2: at.IntOr(f[3], -1)}, true
}

// ParseCPINR parses "+CPINR: <code>,<retries>[,<default>]" lines.
func ParseCPINR(lines []string) (PINCounters, bool) {
	pc := PINCounters{PIN1: -1, PIN2: -1, PUK1: -1, PUK2: -1}
	found := false
	for _, v := range at.Values(lines, "+CPINR:") {
		f := at.Fields(v)
		if len(f) < 2 {
			continue
		}
		n := at.IntOr(f[1], -1)
		switch strings.ToUpper(at.Unquote(f[0])) {
		case "SIM PIN":
			pc.PIN1, found = n, true
		case "SIM PIN2":
			pc.PIN2, found = n, true
		case "SIM PUK":
			pc.PUK1, found = n, true
		case "SIM PUK2":
			pc.PUK2, found = n, true
		}
	}
	return pc, found
}

// PINCounters reads how many PIN and PUK attempts are left.
func (m *Modem) PINCounters() (PINCounters, error) {
	r, err := m.send("AT+EPINC?", tShort)
	if err == nil {
		if pc, ok := ParseEPINC(r.Lines); ok {
			return pc, nil
		}
	}
	r, err2 := m.send(`AT+CPINR="SIM*"`, tShort)
	if err2 == nil {
		if pc, ok := ParseCPINR(r.Lines); ok {
			return pc, nil
		}
	}
	if err == nil {
		err = err2
	}
	if err == nil {
		err = i18n.Err("the modem does not report PIN attempts", "modem tidak melaporkan sisa percobaan PIN")
	}
	return PINCounters{}, err
}

// ----------------------------------------------------------------------------
// Quality of service granted by the network (+CGEQOSRDP, TS 27.007 §10.1.27)

// QoS is the EPS bearer QoS of a context. AMBR is the aggregate maximum bit
// rate the network allows on the APN — the ceiling a plan or a fair-usage
// policy imposes.
type QoS struct {
	CID       int `json:"cid"`
	QCI       int `json:"qci"`
	DLGBRKbps int `json:"dlGbrKbps,omitempty"`
	ULGBRKbps int `json:"ulGbrKbps,omitempty"`
	DLMBRKbps int `json:"dlMbrKbps,omitempty"`
	ULMBRKbps int `json:"ulMbrKbps,omitempty"`
	DLAMBR    int `json:"dlAmbrKbps,omitempty"`
	ULAMBR    int `json:"ulAmbrKbps,omitempty"`
}

// ParseCGEQOSRDP parses "+CGEQOSRDP: <cid>,<QCI>,[<DL_GBR>,<UL_GBR>],[<DL_MBR>,<UL_MBR>][,<DL_AMBR>,<UL_AMBR>]".
func ParseCGEQOSRDP(lines []string) []QoS {
	var out []QoS
	for _, v := range at.Values(lines, "+CGEQOSRDP:") {
		f := at.Fields(v)
		if len(f) < 2 {
			continue
		}
		q := QoS{CID: at.IntOr(f[0], 0), QCI: at.IntOr(f[1], 0)}
		get := func(i int) int {
			if i < len(f) {
				return at.IntOr(f[i], 0)
			}
			return 0
		}
		q.DLGBRKbps, q.ULGBRKbps = get(2), get(3)
		q.DLMBRKbps, q.ULMBRKbps = get(4), get(5)
		q.DLAMBR, q.ULAMBR = get(6), get(7)
		out = append(out, q)
	}
	return out
}

// QoS reads the QoS the network granted to a context (default: the data context 1).
func (m *Modem) QoS(cid int) ([]QoS, error) {
	cmd := "AT+CGEQOSRDP"
	if cid > 0 {
		cmd += "=" + strconv.Itoa(cid)
	}
	r, err := m.send(cmd, tShort)
	if err != nil {
		return nil, err
	}
	return ParseCGEQOSRDP(r.Lines), nil
}

// QCIName explains a QoS class identifier (TS 23.203 table 6.1.7).
func QCIName(qci int) i18n.Text {
	switch qci {
	case 1:
		return i18n.T("voice call (guaranteed)", "panggilan suara (dijamin)")
	case 2:
		return i18n.T("video call (guaranteed)", "panggilan video (dijamin)")
	case 3:
		return i18n.T("real-time gaming (guaranteed)", "game waktu-nyata (dijamin)")
	case 4:
		return i18n.T("buffered video (guaranteed)", "video ber-buffer (dijamin)")
	case 5:
		return i18n.T("IMS signalling", "pensinyalan IMS")
	case 6:
		return i18n.T("premium internet data (no guaranteed speed, priority 6)", "data internet premium (tanpa jaminan kecepatan, prioritas 6)")
	case 7:
		return i18n.T("voice, video & interactive gaming (no guaranteed speed)", "suara, video & game interaktif (tanpa jaminan kecepatan)")
	case 8:
		return i18n.T("internet data (no guaranteed speed, priority 8)", "data internet (tanpa jaminan kecepatan, prioritas 8)")
	case 9:
		return i18n.T("standard internet data (no guaranteed speed, lowest priority)", "data internet standar (tanpa jaminan kecepatan, prioritas terendah)")
	}
	if qci > 0 {
		return i18n.Tf("class %d", "kelas %d", qci)
	}
	return i18n.Text{}
}

// QCIText is QCIName in the active language.
func QCIText(qci int) string { return QCIName(qci).String() }

// KbpsText formats a bit rate given in kbit/s ("240 Mbps", "512 kbps").
func KbpsText(v int) string { return kbps(v) }

// ----------------------------------------------------------------------------
// IMS (VoLTE) registration and voice availability

// IMSState tells whether the modem is registered with the operator's IMS core
// (+CIREG) and whether IMS voice is available (+CAVIMS). Without IMS, USSD
// cannot reach operators that have no 2G/3G network.
type IMSState struct {
	Registered bool `json:"registered"`
	Voice      bool `json:"voice"`
	Known      bool `json:"known"`
}

// IMS reads the IMS registration state.
func (m *Modem) IMS() (IMSState, error) {
	var st IMSState
	r, err := m.send("AT+CIREG?", tShort)
	if err != nil {
		return st, err
	}
	f := at.Fields(at.Value(r.Lines, "+CIREG:"))
	if len(f) >= 2 {
		st.Known = true
		st.Registered = at.IntOr(f[1], 0) == 1
	}
	if r, e := m.send("AT+CAVIMS?", tShort); e == nil {
		st.Voice = at.IntOr(at.Value(r.Lines, "+CAVIMS:"), 0) == 1
	}
	return st, nil
}
