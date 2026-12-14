// Package modem implements Fibocom FM350-GL specific AT command logic.
package modem

import (
	"errors"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/at"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

// Default command timeouts.
const (
	tShort    = 4 * time.Second
	tMedium   = 15 * time.Second
	tLong     = 35 * time.Second
	tRegister = 65 * time.Second
	tScan     = 190 * time.Second
)

// Modem wraps an AT port with FM350 operations.
type Modem struct {
	P *at.Port

	mu   sync.Mutex
	caps *BandCaps
	cscs string

	ussdMu sync.Mutex
	ussd   chan string
}

// New creates a Modem on an open port.
func New(p *at.Port) *Modem {
	m := &Modem{P: p, ussd: make(chan string, 8)}
	p.OnURC(m.handleURC)
	return m
}

func (m *Modem) send(cmd string, t time.Duration) (*at.Response, error) {
	r, err := m.P.Send(cmd, t)
	if err != nil {
		return r, err
	}
	return r, r.Err()
}

// Raw sends an arbitrary command (AT console) without converting errors.
func (m *Modem) Raw(cmd string, t time.Duration) (*at.Response, error) {
	return m.P.Send(cmd, t)
}

// Init configures echo, verbose errors, operator format and SMS reporting.
func (m *Modem) Init() error {
	if _, err := m.send("AT", tShort); err != nil {
		// one retry: the first command after opening may be swallowed
		if _, err = m.send("AT", tShort); err != nil {
			return err
		}
	}
	_, _ = m.send("ATE0", tShort)
	_, _ = m.send("AT+CMEE=2", tShort)
	_, _ = m.send("AT+COPS=3,0", tShort)
	_, _ = m.send("AT+CMGF=0", tShort)
	// new SMS stored + "+CMTI"; delivery reports routed directly as "+CDS"
	// (FM350 supports ds 0/1 only; +CSMS service 0 needs no +CNMA ack)
	if _, err := m.send("AT+CNMI=2,1,0,1,0", tShort); err != nil {
		_, _ = m.send("AT+CNMI=2,1,0,0,0", tShort)
	}
	_, _ = m.send("AT+CGEREP=2,1", tShort) // +CGEV: network-initiated PDP deactivation
	if r, err := m.send("AT+CSCS?", tShort); err == nil {
		m.mu.Lock()
		m.cscs = strings.ToUpper(at.Unquote(at.Value(r.Lines, "+CSCS:")))
		m.mu.Unlock()
	}
	return nil
}

// CharacterSet returns the cached TE character set (+CSCS).
func (m *Modem) CharacterSet() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cscs
}

func firstQuoted(lines []string, prefix string) string {
	v := at.Value(lines, prefix)
	if v == "" {
		return ""
	}
	return at.Unquote(at.Fields(v)[0])
}

// QueryInfo reads manufacturer/model/firmware/serial/IMEI.
func (m *Modem) QueryInfo() (Info, error) {
	var in Info
	if r, err := m.send("AT+CGMI?", tShort); err == nil {
		in.Manufacturer = firstQuoted(r.Lines, "+CGMI:")
	} else if r, err := m.send("AT+CGMI", tShort); err == nil && len(r.Lines) > 0 {
		in.Manufacturer = strings.TrimSpace(r.Lines[0])
	}
	if r, err := m.send("AT+FMM?", tShort); err == nil {
		f := at.Fields(at.Value(r.Lines, "+FMM:"))
		if len(f) > 0 {
			in.Model = strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(f[0], "Module"), " 5G"))
		}
		if len(f) > 1 {
			in.ModelCode = f[1]
		}
	}
	if r, err := m.send("AT+GTPKGVER?", tShort); err == nil {
		in.Firmware = firstQuoted(r.Lines, "+GTPKGVER:")
	}
	if r, err := m.send("AT+CGMR", tShort); err == nil && len(r.Lines) > 0 {
		in.Revision = strings.TrimSpace(r.Lines[0])
	}
	if r, err := m.send("AT+CFSN?", tShort); err == nil {
		in.Serial = firstQuoted(r.Lines, "+CFSN:")
	}
	if r, err := m.send("AT+CGSN?", tShort); err == nil {
		in.IMEI = firstQuoted(r.Lines, "+CGSN:")
	}
	if in.IMEI == "" {
		if r, err := m.send("AT+CGSN", tShort); err == nil && len(r.Lines) > 0 {
			in.IMEI = strings.TrimSpace(r.Lines[0])
		}
	}
	if r, err := m.send("AT+GTUSBMODE?", tShort); err == nil {
		in.USBMode = at.Value(r.Lines, "+GTUSBMODE:")
	}
	if in.Model == "" {
		in.Model = "FM350-GL"
	}
	if in.Manufacturer == "" && in.IMEI == "" {
		return in, i18n.Err("the modem did not return its device information", "modem tidak mengembalikan informasi perangkat")
	}
	in.IsGL16 = strings.HasPrefix(strings.TrimSpace(in.Firmware), "11600") || strings.Contains(in.ModelCode, "GL-16")
	return in, nil
}

// SimStatus reads +CPIN? ("READY", "SIM PIN", "SIM PUK", "NOT INSERTED", ...).
func (m *Modem) SimStatus() (string, error) {
	r, err := m.send("AT+CPIN?", tShort)
	if err != nil {
		var ae *at.Error
		if errors.As(err, &ae) {
			h := ExplainError(err)
			switch h.Code {
			case 10:
				return "NOT INSERTED", nil
			case 13, 15:
				return "SIM FAILURE", nil
			case 14:
				return "SIM BUSY", nil
			}
		}
		return "ERROR", err
	}
	return strings.ToUpper(strings.TrimSpace(at.Value(r.Lines, "+CPIN:"))), nil
}

// QuerySIM reads SIM identity and status.
func (m *Modem) QuerySIM() (SimInfo, error) {
	s := SimInfo{LastChecked: time.Now()}
	st, err := m.SimStatus()
	s.Status = st
	s.Ready = st == "READY"
	if r, e := m.send("AT+GTDUALSIM?", tShort); e == nil {
		for _, v := range at.Values(r.Lines, "+GTDUALSIM:") {
			f := at.Fields(v)
			if len(f) >= 3 {
				s.Slots = append(s.Slots, SimSlot{Slot: at.IntOr(f[0], 0), Sub: f[1], SysMode: SysMode(f[2])})
			}
		}
	}
	// s.Type (physical SIM / digital eSIM) is set by the engine from the slot
	// kind: +SIMTYPE is a module option and says nothing about the card
	if pc, e := m.PINCounters(); e == nil { // matters most while the SIM asks for its PIN/PUK
		s.PINRetries, s.PUKRetries = &pc.PIN1, &pc.PUK1
	}
	if !s.Ready {
		return s, err
	}
	if r, e := m.send("AT+CIMI?", tShort); e == nil {
		s.IMSI = firstQuoted(r.Lines, "+CIMI:")
	}
	if s.IMSI == "" {
		if r, e := m.send("AT+CIMI", tShort); e == nil && len(r.Lines) > 0 {
			s.IMSI = strings.TrimSpace(r.Lines[0])
		}
	}
	if r, e := m.send("AT+CCID?", tShort); e == nil {
		s.ICCID = strings.TrimRight(firstQuoted(r.Lines, "+CCID:"), "F")
	}
	if s.ICCID == "" {
		if r, e := m.send("AT+ICCID", tShort); e == nil {
			s.ICCID = firstQuoted(r.Lines, "+ICCID:")
		}
	}
	if r, e := m.send(`AT+CLCK="SC",2`, tShort); e == nil {
		v := at.IntOr(at.Value(r.Lines, "+CLCK:"), -1)
		if v >= 0 {
			b := v == 1
			s.PINEnabled = &b
		}
	}
	if r, e := m.send("AT+CSCA?", tShort); e == nil {
		s.SMSC = decodeNumber(firstQuoted(r.Lines, "+CSCA:"))
	}
	if nums, e := m.OwnNumbers(); e == nil && len(nums) > 0 {
		s.Number, s.NumberSource = nums[0].Number, "sim"
	}
	mcc, mnc, op, ok := LookupOperator(s.IMSI)
	s.MCC, s.MNC = mcc, mnc
	if ok {
		s.HomeName = op.Name
	}
	return s, nil
}

// UnlockPIN enters the SIM PIN.
func (m *Modem) UnlockPIN(pin string) error {
	if !validPIN(pin) {
		return i18n.Err("the PIN must be 4–8 digits", "PIN harus 4–8 digit angka")
	}
	_, err := m.send(fmt.Sprintf(`AT+CPIN="%s"`, pin), tMedium)
	return err
}

// EnterPUK unblocks the SIM with PUK and sets a new PIN.
func (m *Modem) EnterPUK(puk, newPIN string) error {
	if len(puk) != 8 || !digits(puk) || !validPIN(newPIN) {
		return i18n.Err("the PUK must be 8 digits and the new PIN 4–8 digits", "PUK harus 8 digit dan PIN baru 4–8 digit")
	}
	_, err := m.send(fmt.Sprintf(`AT+CPIN="%s","%s"`, puk, newPIN), tMedium)
	return err
}

// SetPINLock enables or disables the SIM PIN requirement.
func (m *Modem) SetPINLock(enable bool, pin string) error {
	if !validPIN(pin) {
		return i18n.Err("the PIN must be 4–8 digits", "PIN harus 4–8 digit angka")
	}
	mode := 0
	if enable {
		mode = 1
	}
	_, err := m.send(fmt.Sprintf(`AT+CLCK="SC",%d,"%s"`, mode, pin), tMedium)
	return err
}

// ChangePIN changes the SIM PIN.
func (m *Modem) ChangePIN(oldPIN, newPIN string) error {
	if !validPIN(oldPIN) || !validPIN(newPIN) {
		return i18n.Err("the PIN must be 4–8 digits", "PIN harus 4–8 digit angka")
	}
	_, err := m.send(fmt.Sprintf(`AT+CPWD="SC","%s","%s"`, oldPIN, newPIN), tMedium)
	return err
}

func digits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func validPIN(p string) bool { return len(p) >= 4 && len(p) <= 8 && digits(p) }

// ----------------------------------------------------------------------------
// Radio status

var regStates = map[int]string{0: "not_registered", 1: "registered", 2: "searching", 3: "denied", 4: "unknown", 5: "roaming", 6: "registered", 7: "roaming", 8: "emergency", 9: "registered", 10: "roaming"}

func parseReg(lines []string, prefix string) (int, bool) {
	v := at.Value(lines, prefix)
	if v == "" {
		return 0, false
	}
	f := at.Fields(v)
	if len(f) >= 2 {
		return at.IntOr(f[1], -1), true
	}
	return 0, false // only <n> → not registered on this domain
}

// QueryRegistration reads C5GREG/CEREG/CGREG/CREG and returns the best state.
func (m *Modem) QueryRegistration() Registration {
	best := Registration{State: "not_registered"}
	rank := func(stat int) int {
		switch stat {
		case 1, 9:
			return 5
		case 5, 10:
			return 4
		case 2:
			return 3
		case 3:
			return 2
		case 6, 7:
			return 1
		}
		return 0
	}
	bestRank := -1
	for _, q := range []struct{ cmd, pfx, src string }{
		{"AT+C5GREG?", "+C5GREG:", "5G"}, {"AT+CEREG?", "+CEREG:", "LTE"}, {"AT+CGREG?", "+CGREG:", "GPRS"}, {"AT+CREG?", "+CREG:", "CS"},
	} {
		r, err := m.send(q.cmd, tShort)
		if err != nil {
			continue
		}
		stat, ok := parseReg(r.Lines, q.pfx)
		if !ok {
			continue
		}
		if rk := rank(stat); rk > bestRank {
			bestRank = rk
			best = Registration{
				Registered: stat == 1 || stat == 5 || stat == 9 || stat == 10,
				Roaming:    stat == 5 || stat == 7 || stat == 10,
				State:      regStates[stat],
				Source:     q.src,
			}
			if best.State == "" {
				best.State = "unknown"
			}
		}
	}
	return best
}

// Temperature reads the module temperature in °C.
func (m *Modem) Temperature() (*float64, error) {
	r, err := m.send("AT+GTSENRDTEMP=1", tShort)
	if err != nil {
		return nil, err
	}
	f := at.Fields(at.Value(r.Lines, "+GTSENRDTEMP:"))
	if len(f) < 2 {
		return nil, i18n.Err("unrecognised temperature format", "format suhu tidak dikenal")
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(f[1]), 64)
	if err != nil {
		return nil, err
	}
	if v > 1000 || v < -1000 {
		v /= 1000
	}
	if v <= -40 || v > 150 {
		return nil, nil
	}
	return &v, nil
}

// QuerySignal reads operator, signal, cells, CA and temperature.
// When full is false the slower registration query is skipped.
func (m *Modem) QuerySignal(full bool) (Signal, error) {
	s := Signal{Updated: time.Now(), CSQ: 99}
	var firstErr error
	note := func(err error) {
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}

	if r, err := m.send("AT+COPS?", tShort); err == nil {
		f := at.Fields(at.Value(r.Lines, "+COPS:"))
		if len(f) >= 3 {
			s.Operator = at.Unquote(f[2])
		}
		if len(f) >= 4 {
			s.AcT = ParseAcT(at.IntOr(f[3], -1))
		}
	} else {
		note(err)
	}
	if r, err := m.send("AT+CSQ", tShort); err == nil {
		f := at.Fields(at.Value(r.Lines, "+CSQ:"))
		if len(f) > 0 {
			s.CSQ = at.IntOr(f[0], 99)
		}
	} else {
		note(err)
	}
	s.RSSI = CSQdBm(s.CSQ)
	s.Percent = CSQPercent(s.CSQ)

	var cesq CESQ
	if r, err := m.send("AT+CESQ", tShort); err == nil {
		cesq = ParseCESQ(at.Fields(at.Value(r.Lines, "+CESQ:")))
	}
	if r, err := m.send("AT+GTCCINFO?", tShort); err == nil {
		s.Cells = parseCCInfo(r.Lines)
	} else {
		note(err)
	}
	if r, err := m.send("AT+GTCAINFO?", tShort); err == nil {
		s.CA = parseCAInfo(r.Lines)
	}
	if t, err := m.Temperature(); err == nil {
		s.Temperature = t
	}
	if r, err := m.send("AT+CGATT?", tShort); err == nil {
		s.Attached = at.IntOr(at.Value(r.Lines, "+CGATT:"), 0) == 1
	}
	if full {
		s.Registration = m.QueryRegistration()
	}

	// Serving cell (prefer LTE anchor for NSA, NR for SA)
	for i := range s.Cells {
		c := s.Cells[i]
		if !c.Serving {
			continue
		}
		if c.RAT == "NR" {
			if s.NR == nil {
				s.NR = &NRLeg{}
			}
			s.NR.RSRP, s.NR.RSRQ, s.NR.SINR, s.NR.Band, s.NR.PCI = c.RSRP, c.RSRQ, c.SINR, c.Band, c.PCI
			if s.Serving == nil && s.AcT.Code == 11 {
				cc := c
				s.Serving = &cc
			}
			continue
		}
		if s.Serving == nil {
			cc := c
			s.Serving = &cc
		}
	}
	if s.Serving == nil {
		for i := range s.Cells {
			if s.Cells[i].Serving {
				cc := s.Cells[i]
				s.Serving = &cc
				break
			}
		}
	}
	// Fill gaps from CESQ (standardized values)
	if s.Serving != nil && s.Serving.RAT == "LTE" {
		if s.Serving.RSRP == nil {
			s.Serving.RSRP = cesq.LteRsrp
		}
		if s.Serving.RSRQ == nil {
			s.Serving.RSRQ = cesq.LteRsrq
		}
	}
	if cesq.NrSsRsrp != nil || cesq.NrSsSinr != nil {
		if s.NR == nil {
			s.NR = &NRLeg{}
		}
		if cesq.NrSsRsrp != nil {
			s.NR.RSRP = cesq.NrSsRsrp
		}
		if cesq.NrSsRsrq != nil {
			s.NR.RSRQ = cesq.NrSsRsrq
		}
		if cesq.NrSsSinr != nil {
			s.NR.SINR = cesq.NrSsSinr
		}
	}
	for _, c := range s.CA {
		if c.RAT == "NR" && s.NR != nil && s.NR.Band == "" {
			s.NR.Band, s.NR.PCI = c.Band, c.PCI
		}
	}
	if s.NR != nil && s.NR.RSRP == nil && s.NR.SINR == nil && s.NR.Band == "" {
		s.NR = nil
	}

	// PLMN of serving cell
	if s.Serving != nil && s.Serving.MCC != "" {
		s.PLMN = s.Serving.MCC + "-" + pad2(s.Serving.MNC)
	}

	// Carrier aggregation summary
	var dl, ul []string
	for _, c := range s.CA {
		label := c.Band
		if c.DLBandwidth > 0 {
			label += fmt.Sprintf(" (%gMHz)", c.DLBandwidth)
			s.TotalBWMHz += c.DLBandwidth
		}
		dl = append(dl, label)
		if c.Upload {
			ul = append(ul, c.Band)
		}
	}
	if len(dl) > 0 {
		s.CABands = strings.Join(dl, " + ")
		s.ULBands = strings.Join(ul, " + ")
	}

	s.AcT, s.Tech = technology(s.AcT, s.Serving, s.CA)

	// Quality score
	s.Score = scoreFor(&s)
	s.Bars = BarsFromScore(s.Score)
	s.Quality = QualityFromScore(s.Score)
	if s.Operator == "" && s.Serving == nil && s.CSQ == 99 {
		s.Score, s.Bars, s.Quality = 0, 0, QNone
	}
	return s, firstErr
}

// technology returns the access technology in use and its label. The FM350-GL
// has no 2G radio: while it registers again, +COPS answers "GSM" although an
// LTE or NR cell already serves. That code says nothing, so the serving cell
// decides.
func technology(act AcT, serving *Cell, ca []CACell) (AcT, string) {
	if act.Gen == 2 {
		act = ParseAcT(-1)
	}
	tech := act.Short
	if tech == "" && serving != nil {
		switch serving.RAT {
		case "LTE":
			tech = "4G"
		case "NR":
			tech = "5G"
		case "UMTS":
			tech = "3G"
		}
	}
	lte := 0
	for _, c := range ca {
		if c.RAT == "LTE" {
			lte++
		}
	}
	if tech == "4G" && lte > 1 {
		tech = "4G+"
	}
	return act, tech
}

func pad2(mnc string) string {
	if len(mnc) == 1 {
		return "0" + mnc
	}
	return mnc
}

func scoreFor(s *Signal) int {
	var lte, nr int = -1, -1
	if s.Serving != nil {
		switch s.Serving.RAT {
		case "LTE", "NR":
			lte = SignalScore(s.Serving.RSRP, s.Serving.SINR, s.Serving.RSRQ, s.CSQ)
		case "UMTS":
			if s.Serving.RSCP != nil {
				lte = int(clamp((*s.Serving.RSCP+115)/45*100, 0, 100))
			}
		}
	}
	if s.NR != nil && (s.NR.RSRP != nil || s.NR.SINR != nil) {
		nr = SignalScore(s.NR.RSRP, s.NR.SINR, s.NR.RSRQ, s.CSQ)
	}
	switch {
	case s.AcT.Code == 11 && nr >= 0:
		return nr
	case lte >= 0 && nr >= 0:
		return int(0.6*float64(lte) + 0.4*float64(nr))
	case lte >= 0:
		return lte
	case nr >= 0:
		return nr
	}
	return CSQPercent(s.CSQ)
}

// parseCCInfo parses +GTCCINFO records (one per line after the header).
func parseCCInfo(lines []string) []Cell {
	var cells []Cell
	in := false
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(strings.ToUpper(t), "+GTCCINFO:") {
			in = true
			t = strings.TrimSpace(t[len("+GTCCINFO:"):])
			if t == "" {
				continue
			}
		}
		if !in || len(t) < 3 || (t[0] != '1' && t[0] != '2') || t[1] != ',' {
			continue
		}
		if c, ok := parseCCRecord(t); ok {
			cells = append(cells, c)
		}
	}
	return cells
}

func parseCCRecord(rec string) (Cell, bool) {
	f := at.RawFields(rec)
	if len(f) < 8 {
		return Cell{}, false
	}
	get := func(i int) (int, bool) {
		if i >= len(f) {
			return 0, false
		}
		return at.Int(f[i])
	}
	ratCode, _ := get(1)
	c := Cell{Serving: f[0] == "1", RAT: RATName(ratCode), MCC: f[2], MNC: f[3]}
	if c.RAT == "" {
		return c, false
	}
	if tac, ok := at.Hex(f[4]); ok && tac != 0xFFFF && tac != 0xFFFFFFF && tac != 0xFFFFFF {
		c.TAC = tac
	}
	if cid, ok := at.Hex(f[5]); ok && cid != 0xFFFFFFF && cid != 0xFFFFFFFFF && cid != 0 {
		c.CellID = cid
		if c.RAT == "LTE" {
			c.ENB, c.Sector = cid>>8, cid&0xFF
		}
	}
	c.ARFCN, _ = get(6)
	c.PCI, _ = get(7)

	switch c.RAT {
	case "LTE":
		if c.Serving {
			if code, ok := get(8); ok {
				if k, n, ok2 := DecodeBand(code); ok2 && k == KindLTE {
					c.BandNum = n
				}
			}
			if bw, ok := get(9); ok {
				c.Bandwidth = BandwidthMHz(bw)
			}
			c.SINR = LteSinr(get(10))
			c.RSRP = LteRsrp(get(12))
			c.RSRQ = LteRsrq(get(13))
		} else {
			if bw, ok := get(8); ok {
				c.Bandwidth = BandwidthMHz(bw)
			}
			c.RSRP = LteRsrp(get(10))
			c.RSRQ = LteRsrq(get(11))
		}
		if c.BandNum == 0 {
			c.BandNum = LteBandFromEarfcn(c.ARFCN)
		}
		if c.BandNum > 0 {
			c.Band = BandLabel(KindLTE, c.BandNum)
		}
	case "NR":
		if c.Serving {
			if code, ok := get(8); ok {
				if k, n, ok2 := DecodeBand(code); ok2 && k == KindNR {
					c.BandNum = n
				}
			}
			if bw, ok := get(9); ok {
				c.Bandwidth = BandwidthMHz(bw)
			}
			c.SINR = NrSinr(get(10))
			c.RSRP = NrRsrp(get(12))
			c.RSRQ = NrRsrq(get(13))
		} else {
			c.SINR = NrSinr(get(8))
			c.RSRP = NrRsrp(get(10))
			c.RSRQ = NrRsrq(get(11))
		}
		if c.BandNum == 0 {
			c.BandNum = NrBandFromArfcn(c.ARFCN)
		}
		if c.BandNum > 0 {
			c.Band = BandLabel(KindNR, c.BandNum)
		}
	case "UMTS":
		if c.Serving {
			if b, ok := get(8); ok && b > 0 {
				c.BandNum = b
				c.Band = BandLabel(KindUMTS, b)
			}
			c.ECNO = UmtsEcno(get(9))
			c.RSCP = UmtsRscp(get(10))
		} else {
			c.ECNO = UmtsEcno(get(11))
			c.RSCP = UmtsRscp(get(14))
		}
	}
	if c.Band == "" {
		c.Band = "--"
	}
	return c, true
}

// parseCAInfo parses +GTCAINFO PCC/SCC lines.
func parseCAInfo(lines []string) []CACell {
	var out []CACell
	for _, l := range lines {
		t := strings.TrimSpace(l)
		up := strings.ToUpper(t)
		var name, body string
		switch {
		case strings.HasPrefix(up, "PCC:"):
			name, body = "PCC", t[4:]
		case strings.HasPrefix(up, "SCC"):
			i := strings.Index(t, ":")
			if i < 0 {
				continue
			}
			name, body = strings.TrimSpace(t[:i]), t[i+1:]
		default:
			continue
		}
		f := at.RawFields(body)
		get := func(i int) int {
			if i >= len(f) {
				return -1
			}
			return at.IntOr(f[i], -1)
		}
		c := CACell{Name: name, Primary: name == "PCC"}
		off := 0
		if !c.Primary {
			off = 2 // SCC lines carry two extra leading fields (state, UL flag)
			c.Upload = get(1) == 1
		} else {
			c.Upload = true
		}
		code := get(off + 0)
		if k, n, ok := DecodeBand(code); ok {
			c.Band = BandLabel(k, n)
			if k == KindNR {
				c.RAT = "NR"
			} else {
				c.RAT = "LTE"
			}
		}
		c.PCI = get(off + 1)
		c.ARFCN = get(off + 2)
		if c.RAT == "" {
			if b := LteBandFromEarfcn(c.ARFCN); b > 0 && c.ARFCN < 100000 {
				c.RAT, c.Band = "LTE", BandLabel(KindLTE, b)
			} else if b := NrBandFromArfcn(c.ARFCN); b > 0 {
				c.RAT, c.Band = "NR", BandLabel(KindNR, b)
			}
		}
		c.DLBandwidth = BandwidthMHz(get(off + 3))
		c.ULBandwidth = BandwidthMHz(get(off + 4))
		c.DLMIMO = get(off + 5)
		c.ULMIMO = get(off + 6)
		dlm, ulm := get(off+7), get(off+8)
		c.DLModulation = Modulation(dlm)
		c.ULModulation = Modulation(ulm)
		if rsrp := get(off + 9); rsrp < 0 && rsrp > -160 {
			v := float64(rsrp)
			c.RSRP = &v
		}
		if !c.Primary && (c.ULMIMO <= 0 || c.ULMIMO == 255) && (ulm <= 0 || ulm == 255) {
			c.Upload = false
		}
		if c.DLMIMO == 255 {
			c.DLMIMO = 0
		}
		if c.ULMIMO == 255 {
			c.ULMIMO = 0
		}
		if c.Band == "" {
			c.Band = "--"
		}
		out = append(out, c)
	}
	return out
}

// ----------------------------------------------------------------------------
// PDP / data connection

// QueryPDP reads the state of PDP context cid.
func (m *Modem) QueryPDP(cid int) (PDPInfo, error) {
	p := PDPInfo{}
	r, err := m.send("AT+CGACT?", tShort)
	if err != nil {
		return p, err
	}
	for _, v := range at.Values(r.Lines, "+CGACT:") {
		f := at.Fields(v)
		if len(f) >= 2 && at.IntOr(f[0], -1) == cid && at.IntOr(f[1], 0) == 1 {
			p.Active = true
		}
	}
	if defs, err := m.PDPDefinitions(); err == nil {
		p.Defs = defs
		for _, d := range defs {
			if d.CID == cid {
				p.PDPType, p.APN = d.Type, d.APN
			}
		}
	}
	if !p.Active {
		return p, nil
	}
	if r, err := m.send(fmt.Sprintf("AT+CGPADDR=%d", cid), tShort); err == nil {
		f := at.Fields(at.Value(r.Lines, "+CGPADDR:"))
		for _, a := range f[1:] {
			ip := net.ParseIP(at.Unquote(a))
			if ip == nil {
				continue
			}
			if v4 := ip.To4(); v4 != nil && !v4.IsUnspecified() {
				if p.IP == "" {
					p.IP = v4.String()
				}
			} else if v4 == nil && !ip.IsUnspecified() && p.IPv6 == "" {
				p.IPv6 = ip.String()
			}
		}
	}
	if r, err := m.send(fmt.Sprintf("AT+GTDNS=%d", cid), tShort); err == nil {
		seen := map[string]bool{}
		for _, v := range at.Values(r.Lines, "+GTDNS:") {
			for _, a := range at.Fields(v)[1:] {
				ip := net.ParseIP(at.Unquote(a))
				if ip != nil && ip.To4() != nil && !ip.IsUnspecified() && !seen[ip.String()] {
					seen[ip.String()] = true
					p.DNS = append(p.DNS, ip.String())
				}
			}
		}
	}
	if r, err := m.send(fmt.Sprintf("AT+CGCONTRDP=%d", cid), tShort); err == nil {
		f := at.Fields(at.Value(r.Lines, "+CGCONTRDP:"))
		if len(f) >= 3 {
			p.NetAPN = f[2]
		}
	}
	return p, nil
}

// ConnectOptions configure the data connection.
type ConnectOptions struct {
	APN       string
	User      string
	Password  string
	Auth      string // none|pap|chap
	PDPType   string // IPV4V6 (default), IP, IPV6
	Mode      *NetworkMode
	BandCodes []int  // nil/empty = all bands
	Operator  string // manual PLMN (empty = automatic)
	ForceFull bool
}

// ProgressFunc reports human readable connection steps.
type ProgressFunc func(step i18n.Text)

// Connect brings up PDP context 1 and returns its addressing.
func (m *Modem) Connect(o ConnectOptions, progress ProgressFunc) (PDPInfo, error) {
	if progress == nil {
		progress = func(i18n.Text) {}
	}
	if o.PDPType == "" {
		o.PDPType = "IPV4V6"
	}
	if strings.TrimSpace(o.APN) == "" {
		o.APN = "internet"
	}

	progress(i18n.T("Turning on the modem's radio", "Mengaktifkan radio modem"))
	if r, err := m.send("AT+CFUN?", tShort); err == nil && at.IntOr(at.Value(r.Lines, "+CFUN:"), 1) != 1 {
		if _, err := m.send("AT+CFUN=1", tMedium); err != nil {
			return PDPInfo{}, i18n.Errorf("could not turn on the radio: %w", "gagal menyalakan radio: %w", err)
		}
	}
	progress(i18n.T("Checking the SIM", "Memeriksa SIM"))
	var st string
	for i := 0; i < 15; i++ {
		s, err := m.SimStatus()
		st = s
		if err == nil && s == "READY" {
			break
		}
		if s == "SIM PIN" || s == "SIM PUK" || s == "NOT INSERTED" {
			break
		}
		time.Sleep(time.Second)
	}
	if st != "READY" {
		return PDPInfo{}, &SimError{Status: st}
	}
	_, _ = m.send("AT+CGPIAF=1,0,0,0", tShort)

	cur, _ := m.QueryPDP(1)
	needFull := o.ForceFull || !strings.EqualFold(cur.APN, o.APN) || !strings.EqualFold(cur.PDPType, o.PDPType) || o.Mode != nil || o.Operator != ""
	if !needFull {
		reg := m.QueryRegistration()
		if !reg.Registered {
			needFull = true
		}
	}

	if !needFull {
		progress(i18n.T("Activating the data connection (fast path)", "Mengaktifkan koneksi data (jalur cepat)"))
		if p, err := m.activate(); err == nil {
			return p, nil
		}
		progress(i18n.T("The fast path failed, running a full re-registration", "Jalur cepat gagal, menjalankan pendaftaran ulang penuh"))
	}

	progress(i18n.Tf("Preparing the APN profile %s", "Menyiapkan profil APN %s", o.APN))
	_, _ = m.send("AT+CREG=0", tShort)
	_, _ = m.send("AT+CGREG=0", tShort)
	_, _ = m.send("AT+CEREG=0", tShort)
	_, _ = m.send("AT+CGATT=0", tMedium)
	_, _ = m.send("AT+COPS=2", tLong)
	_, _ = m.send("AT+COPS=3,0", tShort)
	if _, err := m.send(`AT+CGDCONT=0,"IPV4V6"`, tShort); err != nil {
		return PDPInfo{}, i18n.Errorf("could not set the attach context: %w", "gagal mengatur konteks attach: %w", err)
	}
	if _, err := m.send(fmt.Sprintf(`AT+CGDCONT=1,"%s","%s"`, o.PDPType, sanitizeAT(o.APN)), tShort); err != nil {
		return PDPInfo{}, i18n.Errorf("could not set the APN: %w", "gagal mengatur APN: %w", err)
	}
	if o.User != "" || o.Password != "" {
		prot := 1
		if strings.EqualFold(o.Auth, "chap") {
			prot = 2
		}
		_, _ = m.send(fmt.Sprintf(`AT+CGAUTH=1,%d,"%s","%s"`, prot, sanitizeAT(o.User), sanitizeAT(o.Password)), tShort)
	} else if strings.EqualFold(o.Auth, "none") {
		_, _ = m.send("AT+CGAUTH=1,0", tShort)
	}

	mode := NetworkModes[0]
	if o.Mode != nil {
		mode = *o.Mode
	}
	progress(i18n.Tf("Setting the network mode: %s", "Mengatur mode jaringan: %s", mode.Text()))
	if err := m.SetBands(mode.RAT, mode.Pref1, mode.Pref2, o.BandCodes); err != nil {
		return PDPInfo{}, i18n.Errorf("could not set the network mode/bands: %w", "gagal mengatur mode/band jaringan: %w", err)
	}
	time.Sleep(3 * time.Second) // GTACT triggers registration; avoid "SIM busy"

	progress(i18n.T("Registering on the operator's network", "Mendaftar ke jaringan operator"))
	copsCmd := "AT+COPS=0"
	if o.Operator != "" {
		copsCmd = fmt.Sprintf(`AT+COPS=1,2,"%s"`, sanitizeAT(o.Operator))
	}
	if _, err := m.send(copsCmd, tRegister); err != nil {
		return PDPInfo{}, i18n.Errorf("could not register on the network: %w", "gagal mendaftar ke jaringan: %w", err)
	}
	progress(i18n.T("Connecting to the data service", "Menghubungkan ke layanan data"))
	if _, err := m.send("AT+CGATT=1", tLong); err != nil {
		return PDPInfo{}, i18n.Errorf("could not attach to the data service: %w", "gagal attach ke layanan data: %w", err)
	}
	return m.activate()
}

func (m *Modem) activate() (PDPInfo, error) {
	if r, err := m.send("AT+CGATT?", tShort); err == nil && at.IntOr(at.Value(r.Lines, "+CGATT:"), 0) != 1 {
		if _, err := m.send("AT+CGATT=1", tLong); err != nil {
			return PDPInfo{}, i18n.Errorf("could not attach: %w", "gagal attach: %w", err)
		}
	}
	cur, _ := m.QueryPDP(1)
	if !cur.Active {
		if _, err := m.send("AT+CGACT=1,1", tLong); err != nil {
			return PDPInfo{}, i18n.Errorf("could not activate the data context (PDP): %w", "gagal mengaktifkan konteks data (PDP): %w", err)
		}
	}
	deadline := time.Now().Add(60 * time.Second)
	for {
		att := false
		csq := 99
		if r, err := m.send("AT+CGATT?", tShort); err == nil {
			att = at.IntOr(at.Value(r.Lines, "+CGATT:"), 0) == 1
		}
		if r, err := m.send("AT+CSQ", tShort); err == nil {
			csq = at.IntOr(at.Fields(at.Value(r.Lines, "+CSQ:"))[0], 99)
		}
		if att && csq != 99 {
			break
		}
		if time.Now().After(deadline) {
			return PDPInfo{}, i18n.Err("timed out while connecting (not attached / no signal)", "waktu tunggu koneksi habis (tidak attach / tanpa sinyal)")
		}
		time.Sleep(2 * time.Second)
	}
	var p PDPInfo
	var err error
	for i := 0; i < 10; i++ {
		p, err = m.QueryPDP(1)
		if err == nil && p.Active && p.IP != "" {
			return p, nil
		}
		time.Sleep(time.Second)
	}
	if err != nil {
		return p, err
	}
	return p, i18n.Err("the modem did not provide an IP address", "modem tidak memberikan alamat IP")
}

// Disconnect deactivates PDP context 1.
func (m *Modem) Disconnect() error {
	_, err := m.send("AT+CGACT=0,1", tLong)
	return err
}

// RadioRestart toggles airplane mode (CFUN 4 → 1).
func (m *Modem) RadioRestart() error {
	if _, err := m.send("AT+CFUN=4", tMedium); err != nil {
		return err
	}
	time.Sleep(3 * time.Second)
	_, err := m.send("AT+CFUN=1", tMedium)
	return err
}

// SetAirplane enables (CFUN=4) or disables (CFUN=1) airplane mode.
func (m *Modem) SetAirplane(on bool) error {
	cmd := "AT+CFUN=1"
	if on {
		cmd = "AT+CFUN=4"
	}
	_, err := m.send(cmd, tMedium)
	return err
}

// RadioOn reports CFUN state 1.
func (m *Modem) RadioOn() (bool, error) {
	r, err := m.send("AT+CFUN?", tShort)
	if err != nil {
		return false, err
	}
	return at.IntOr(at.Value(r.Lines, "+CFUN:"), 0) == 1, nil
}

// Reboot resets the module (AT+CFUN=15). The USB device re-enumerates.
func (m *Modem) Reboot() error {
	_, err := m.send("AT+CFUN=15", tMedium)
	if errors.Is(err, at.ErrClosed) || errors.Is(err, at.ErrTimeout) {
		return nil // port vanished as the modem reset
	}
	return err
}

// ----------------------------------------------------------------------------
// Bands / network mode

// BandCapabilities parses AT+GTACT=? (cached after first success).
func (m *Modem) BandCapabilities() (BandCaps, error) {
	m.mu.Lock()
	if m.caps != nil {
		c := *m.caps
		m.mu.Unlock()
		return c, nil
	}
	m.mu.Unlock()
	r, err := m.send("AT+GTACT=?", tShort)
	if err != nil {
		return BandCaps{}, err
	}
	c := ParseBandCaps(at.Value(r.Lines, "+GTACT:"))
	if c.Valid {
		m.mu.Lock()
		m.caps = &c
		m.mu.Unlock()
	}
	return c, nil
}

// ParseBandCaps parses the payload of +GTACT=?.
func ParseBandCaps(v string) BandCaps {
	g := at.Groups(v)
	c := BandCaps{}
	if len(g) < 3 {
		return c
	}
	c.RATs = at.ParseSet(g[0])
	c.Pref = at.ParseSet(g[1])
	for _, grp := range g[3:] {
		for _, code := range at.ParseSet(grp) {
			k, n, ok := DecodeBand(code)
			if !ok {
				continue
			}
			switch k {
			case KindUMTS:
				c.UMTS = append(c.UMTS, n)
			case KindLTE:
				c.LTE = append(c.LTE, n)
			case KindNR:
				c.NR = append(c.NR, n)
			}
		}
	}
	c.UMTS, c.LTE, c.NR = SortBands(c.UMTS), SortBands(c.LTE), SortBands(c.NR)
	c.Valid = len(c.RATs) > 0
	return c
}

// BandConfiguration parses AT+GTACT?.
func (m *Modem) BandConfiguration() (BandConfig, error) {
	r, err := m.send("AT+GTACT?", tShort)
	if err != nil {
		return BandConfig{}, err
	}
	raw := at.Value(r.Lines, "+GTACT:")
	bc := ParseBandConfig(raw)
	if caps, err := m.BandCapabilities(); err == nil && caps.Valid && !bc.All {
		mode, _ := ModeByRAT(bc.RAT)
		full := (!mode.UMTS || len(bc.UMTS) >= len(caps.UMTS)) && (!mode.LTE || len(bc.LTE) >= len(caps.LTE)) && (!mode.NR || len(bc.NR) >= len(caps.NR))
		bc.All = full
	}
	return bc, nil
}

// ParseBandConfig parses the payload of +GTACT?.
func ParseBandConfig(raw string) BandConfig {
	bc := BandConfig{Raw: raw}
	f := at.RawFields(raw)
	if len(f) >= 1 {
		bc.RAT = at.IntOr(f[0], 0)
	}
	if len(f) >= 2 {
		bc.Pref1 = at.IntOr(f[1], 0)
	}
	if len(f) >= 3 {
		bc.Pref2 = at.IntOr(f[2], 0)
	}
	codes := 0
	for _, s := range f[min(3, len(f)):] {
		code, ok := at.Int(s)
		if !ok {
			continue
		}
		codes++
		if code == 0 {
			bc.All = true
			continue
		}
		if k, n, ok := DecodeBand(code); ok {
			switch k {
			case KindUMTS:
				bc.UMTS = append(bc.UMTS, n)
			case KindLTE:
				bc.LTE = append(bc.LTE, n)
			case KindNR:
				bc.NR = append(bc.NR, n)
			}
		}
	}
	if codes == 0 {
		bc.All = true
	}
	return bc
}

// SetBands applies AT+GTACT=<rat>,<pref1>,<pref2>,<bands...> (nil = all).
func (m *Modem) SetBands(rat, pref1, pref2 int, codes []int) error {
	var b strings.Builder
	fmt.Fprintf(&b, "AT+GTACT=%d,%d,%d", rat, pref1, pref2)
	if len(codes) == 0 {
		b.WriteString(",0")
	} else {
		sorted := append([]int(nil), codes...)
		sort.Ints(sorted)
		for _, c := range sorted {
			fmt.Fprintf(&b, ",%d", c)
		}
	}
	_, err := m.send(b.String(), tLong)
	return err
}

// BuildBandCodes converts per-RAT band selections into GTACT codes. An empty
// selection for a RAT enabled in mode means "all supported bands of that RAT".
// Returns nil when every enabled RAT uses all bands (→ "0").
func BuildBandCodes(mode NetworkMode, caps BandCaps, umts, lte, nr []int) []int {
	if len(umts) == 0 && len(lte) == 0 && len(nr) == 0 {
		return nil
	}
	var out []int
	add := func(enabled bool, sel, all []int, kind BandKind) {
		if !enabled {
			return
		}
		src := sel
		if len(src) == 0 {
			src = all
		}
		for _, n := range src {
			out = append(out, EncodeBand(kind, n))
		}
	}
	add(mode.UMTS, umts, caps.UMTS, KindUMTS)
	add(mode.LTE, lte, caps.LTE, KindLTE)
	add(mode.NR, nr, caps.NR, KindNR)
	return out
}

// ScanOperators performs AT+COPS=? (can take up to 3 minutes).
func (m *Modem) ScanOperators() ([]Operator, error) {
	r, err := m.send("AT+COPS=?", tScan)
	if err != nil {
		return nil, err
	}
	var ops []Operator
	for _, v := range at.Values(r.Lines, "+COPS:") {
		for _, g := range at.Groups(v) {
			f := at.Fields(g)
			if len(f) < 4 || strings.Contains(g, "-") && len(f) < 5 {
				continue
			}
			st, ok := at.Int(f[0])
			if !ok {
				continue
			}
			op := Operator{Status: st, Long: f[1], Short: f[2], PLMN: f[3]}
			if len(f) >= 5 {
				op.AcT = at.IntOr(f[4], -1)
				op.Tech = ParseAcT(op.AcT).Short
			}
			op.StatText = map[int]i18n.Text{0: i18n.T("Unknown", "Tidak diketahui"), 1: i18n.T("Available", "Tersedia"),
				2: i18n.T("In use", "Sedang dipakai"), 3: i18n.T("Forbidden", "Dilarang")}[st].String()
			ops = append(ops, op)
		}
	}
	return ops, nil
}

// SelectOperator sets automatic (plmn == "") or manual operator selection.
func (m *Modem) SelectOperator(plmn string, act int) error {
	cmd := "AT+COPS=0"
	if plmn != "" {
		if !digits(plmn) {
			return i18n.Err("the operator code (PLMN) must be numeric", "kode operator (PLMN) harus angka")
		}
		if act >= 0 {
			cmd = fmt.Sprintf(`AT+COPS=1,2,"%s",%d`, plmn, act)
		} else {
			cmd = fmt.Sprintf(`AT+COPS=1,2,"%s"`, plmn)
		}
	}
	_, err := m.send(cmd, tRegister)
	return err
}

// SimError signals a SIM state that prevents connecting.
type SimError struct{ Status string }

func (e *SimError) Error() string {
	switch e.Status {
	case "SIM PIN":
		return i18n.S("The SIM is PIN-locked — enter the PIN to continue", "SIM terkunci PIN — masukkan PIN untuk melanjutkan")
	case "SIM PUK":
		return i18n.S("The SIM is PUK-locked — enter the PUK from your operator", "SIM terkunci PUK — masukkan PUK dari operator")
	case "NOT INSERTED":
		return i18n.S("No SIM card detected", "SIM card tidak terdeteksi")
	case "":
		return i18n.S("SIM status unknown", "status SIM tidak diketahui")
	}
	return i18n.S("The SIM is not ready (", "SIM belum siap (") + e.Status + ")"
}

func sanitizeAT(s string) string {
	return strings.NewReplacer(`"`, "", "\r", "", "\n", "", "\x1a", "", "\x1b", "").Replace(s)
}
