package modem

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/at"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

// The modem inventory: everything the FM350 reports, read fresh with
// read-only AT commands and explained in both languages. Identifiers (IMEI,
// serial, ICCID, IMSI, phone numbers) are masked in values and raw lines.

// Fact is one piece of information the modem reports.
type Fact struct {
	Section string    `json:"section"`
	Key     string    `json:"key"`
	Label   i18n.Text `json:"label"`
	Value   i18n.Text `json:"value"`
	Command string    `json:"command,omitempty"`
	Status  string    `json:"status"`        // ok | empty | unsupported | error
	Raw     []string  `json:"raw,omitempty"` // the modem's own lines (identifiers masked)
	Masked  bool      `json:"masked,omitempty"`
}

// Fact statuses.
const (
	FactOK          = "ok"
	FactEmpty       = "empty"
	FactUnsupported = "unsupported"
	FactError       = "error"
)

type factSpec struct {
	section, key string
	label        i18n.Text
	cmd          string
	timeout      time.Duration
	masked       bool
	empty        i18n.Text // value shown when the modem answers OK with nothing
	render       func(r *at.Response) (i18n.Text, bool)
}

func same(s string) i18n.Text { return i18n.T(s, s) }

func yesNo(v bool) i18n.Text {
	if v {
		return i18n.T("yes", "ya")
	}
	return i18n.T("no", "tidak")
}

func tf(en, id string, a ...any) i18n.Text { return i18n.Tf(en, id, a...) }

var reIdent = regexp.MustCompile(`[0-9A-Za-z]{6,}`)

// maskIdent keeps the last 4 characters of an identifier.
func maskIdent(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= 4 {
		return s
	}
	return "••••" + s[len(s)-4:]
}

// maskPhone keeps the first 4 and the last 3 characters of a phone number.
func maskPhone(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= 7 {
		return s
	}
	return s[:4] + strings.Repeat("•", len(s)-7) + s[len(s)-3:]
}

func maskLines(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = reIdent.ReplaceAllStringFunc(l, func(t string) string {
			if strings.IndexFunc(t, func(r rune) bool { return r >= '0' && r <= '9' }) < 0 {
				return t // words stay readable
			}
			return maskIdent(t)
		})
	}
	return out
}

func firstValue(r *at.Response, prefix string) []string { return at.Fields(at.Value(r.Lines, prefix)) }

func unq(fields []string, i int) string {
	if i < len(fields) {
		return at.Unquote(fields[i])
	}
	return ""
}

func regText(stat int) i18n.Text {
	switch stat {
	case 0:
		return i18n.T("not registered", "tidak terdaftar")
	case 1:
		return i18n.T("registered (home network)", "terdaftar (jaringan asal)")
	case 2:
		return i18n.T("searching", "mencari")
	case 3:
		return i18n.T("rejected by the network", "ditolak jaringan")
	case 5:
		return i18n.T("registered (roaming)", "terdaftar (roaming)")
	case 6:
		return i18n.T("SMS only (home network)", "hanya SMS (jaringan asal)")
	case 7:
		return i18n.T("SMS only (roaming)", "hanya SMS (roaming)")
	case 8:
		return i18n.T("emergency calls only", "hanya panggilan darurat")
	case 9, 10:
		return i18n.T("registered (CSFB not preferred)", "terdaftar (CSFB tidak diutamakan)")
	}
	return tf("state %d", "status %d", stat)
}

func regRender(prefix string) func(r *at.Response) (i18n.Text, bool) {
	return func(r *at.Response) (i18n.Text, bool) {
		if at.Value(r.Lines, prefix) == "" {
			return i18n.Text{}, false
		}
		stat, ok := parseReg(r.Lines, prefix)
		if !ok {
			return i18n.T("not used on this network", "tidak dipakai di jaringan ini"), true
		}
		return regText(stat), true
	}
}

func kbps(v int) string {
	if v >= 1000 {
		return strconv.FormatFloat(float64(v)/1000, 'f', -1, 64) + " Mbps"
	}
	return strconv.Itoa(v) + " kbps"
}

func dbm(p *float64) string {
	if p == nil {
		return ""
	}
	return strconv.FormatFloat(*p, 'f', -1, 64)
}

var inventorySpecs = []factSpec{
	// ---------------------------------------------------------------- device
	{section: "device", key: "manufacturer", label: i18n.T("Manufacturer", "Produsen"), cmd: "AT+CGMI?", render: func(r *at.Response) (i18n.Text, bool) {
		v := unq(firstValue(r, "+CGMI:"), 0)
		return same(v), v != ""
	}},
	{section: "device", key: "model", label: i18n.T("Model", "Model"), cmd: "AT+FMM?", render: func(r *at.Response) (i18n.Text, bool) {
		f := firstValue(r, "+FMM:")
		parts := []string{}
		for i := range f {
			if v := unq(f, i); v != "" {
				parts = append(parts, v)
			}
		}
		return same(strings.Join(parts, " · ")), len(parts) > 0
	}},
	{section: "device", key: "firmware", label: i18n.T("Firmware package", "Paket firmware"), cmd: "AT+GTPKGVER?", render: func(r *at.Response) (i18n.Text, bool) {
		v := unq(firstValue(r, "+GTPKGVER:"), 0)
		return same(v), v != ""
	}},
	{section: "device", key: "revision", label: i18n.T("Firmware revision", "Revisi firmware"), cmd: "AT+CGMR", render: func(r *at.Response) (i18n.Text, bool) {
		if len(r.Lines) == 0 {
			return i18n.Text{}, false
		}
		v := strings.TrimSpace(strings.TrimPrefix(r.Lines[0], "+CGMR:"))
		return same(v), v != ""
	}},
	{section: "device", key: "imei", label: i18n.T("IMEI", "IMEI"), cmd: "AT+CGSN?", masked: true, render: func(r *at.Response) (i18n.Text, bool) {
		v := unq(firstValue(r, "+CGSN:"), 0)
		return same(maskIdent(v)), v != ""
	}},
	{section: "device", key: "serial", label: i18n.T("Serial number", "Nomor seri"), cmd: "AT+CFSN?", masked: true, render: func(r *at.Response) (i18n.Text, bool) {
		v := unq(firstValue(r, "+CFSN:"), 0)
		return same(maskIdent(v)), v != ""
	}},
	{section: "device", key: "usb_mode", label: i18n.T("USB mode", "Mode USB"), cmd: "AT+GTUSBMODE?", render: func(r *at.Response) (i18n.Text, bool) {
		v := at.Value(r.Lines, "+GTUSBMODE:")
		return tf("%s (USB composition set in the modem)", "%s (komposisi USB yang diatur di modem)", v), v != ""
	}},
	{section: "device", key: "charset", label: i18n.T("Character set", "Set karakter"), cmd: "AT+CSCS?", render: func(r *at.Response) (i18n.Text, bool) {
		v := unq(firstValue(r, "+CSCS:"), 0)
		return same(v), v != ""
	}},
	{section: "device", key: "radio_power", label: i18n.T("Radio power", "Daya radio"), cmd: "AT+CFUN?", render: func(r *at.Response) (i18n.Text, bool) {
		v := at.IntOr(at.Value(r.Lines, "+CFUN:"), -1)
		switch v {
		case 1:
			return i18n.T("full — radio on", "penuh — radio menyala"), true
		case 4:
			return i18n.T("airplane mode — radio off", "mode pesawat — radio mati"), true
		case 0:
			return i18n.T("minimum — radio off", "minimum — radio mati"), true
		case -1:
			return i18n.Text{}, false
		}
		return tf("mode %d", "mode %d", v), true
	}},
	{section: "device", key: "temperature", label: i18n.T("Temperature", "Suhu"), cmd: "AT+GTSENRDTEMP=1", render: func(r *at.Response) (i18n.Text, bool) {
		f := firstValue(r, "+GTSENRDTEMP:")
		if len(f) < 2 {
			return i18n.Text{}, false
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(f[1]), 64)
		if err != nil {
			return i18n.Text{}, false
		}
		if v > 1000 || v < -1000 {
			v /= 1000
		}
		c := strconv.FormatFloat(v, 'f', 1, 64) + " °C"
		return i18n.T(c, strings.Replace(c, ".", ",", 1)), true
	}},
	{section: "device", key: "clock", label: i18n.T("Modem clock", "Jam modem"), cmd: "AT+CCLK?", render: func(r *at.Response) (i18n.Text, bool) {
		t, err := ParseCCLK(at.Value(r.Lines, "+CCLK:"))
		if err != nil {
			return i18n.Text{}, false
		}
		t = clockMeant(t, time.Now())
		drift := t.Sub(time.Now()).Round(time.Second)
		ts := t.Format("2006-01-02 15:04:05 -07:00")
		if drift > -2*time.Minute && drift < 2*time.Minute {
			return tf("%s (matches Windows)", "%s (sama dengan Windows)", ts), true
		}
		return tf("%s (%s off from Windows)", "%s (selisih %s dari Windows)", ts, drift.String()), true
	}},
	{section: "device", key: "gnss", label: i18n.T("GNSS (satellite positioning)", "GNSS (posisi satelit)"), cmd: "AT+GTGPS?", render: func(r *at.Response) (i18n.Text, bool) {
		v := at.Value(r.Lines, "+GTGPS:")
		return same(v), v != ""
	}},

	// ---------------------------------------------------------------- SIM
	{section: "sim", key: "status", label: i18n.T("SIM status", "Status SIM"), cmd: "AT+CPIN?", render: func(r *at.Response) (i18n.Text, bool) {
		v := strings.ToUpper(strings.TrimSpace(at.Value(r.Lines, "+CPIN:")))
		switch v {
		case "READY":
			return i18n.T("ready", "siap"), true
		case "SIM PIN":
			return i18n.T("waiting for the PIN", "menunggu PIN"), true
		case "SIM PUK":
			return i18n.T("blocked — the PUK is needed", "terblokir — perlu PUK"), true
		}
		return same(v), v != ""
	}},
	{section: "sim", key: "slot", label: i18n.T("Active slot", "Slot aktif"), cmd: "AT+GTDUALSIM?", render: func(r *at.Response) (i18n.Text, bool) {
		f := firstValue(r, "+GTDUALSIM:")
		if len(f) < 1 {
			return i18n.Text{}, false
		}
		n := at.IntOr(f[0], -1)
		mode := ""
		if len(f) >= 3 {
			mode = " · " + string(SysMode(at.Unquote(f[2])))
		}
		return tf("slot %d (%s)%s", "slot %d (%s)%s", n+1, unq(f, 1), mode), n >= 0
	}},
	{section: "sim", key: "iccid", label: i18n.T("ICCID (card number)", "ICCID (nomor kartu)"), cmd: "AT+CCID?", masked: true, render: func(r *at.Response) (i18n.Text, bool) {
		v := strings.TrimRight(unq(firstValue(r, "+CCID:"), 0), "Ff")
		return same(maskIdent(v)), v != ""
	}},
	{section: "sim", key: "imsi", label: i18n.T("IMSI (subscriber identity)", "IMSI (identitas pelanggan)"), cmd: "AT+CIMI", masked: true, render: func(r *at.Response) (i18n.Text, bool) {
		v := ""
		if len(r.Lines) > 0 {
			v = strings.TrimSpace(strings.Trim(strings.TrimPrefix(r.Lines[0], "+CIMI:"), " \""))
		}
		if v == "" {
			return i18n.Text{}, false
		}
		home := ""
		if mcc, mnc, op, ok := LookupOperator(v); ok {
			home = fmt.Sprintf(" — %s (MCC %s / MNC %s)", op.Name, mcc, mnc)
		}
		return same(maskIdent(v) + home), true
	}},
	{section: "sim", key: "own_number", label: i18n.T("Phone number on the SIM", "Nomor HP di SIM"), cmd: "AT+CNUM", masked: true,
		empty: i18n.T("not stored on the SIM (normal for prepaid SIMs — the app can learn it from the operator)", "tidak tersimpan di SIM (wajar untuk SIM prabayar — aplikasi dapat mempelajarinya dari operator)"),
		render: func(r *at.Response) (i18n.Text, bool) {
			nums := ParseCNUM(r.Lines, false)
			if len(nums) == 0 {
				return i18n.Text{}, false
			}
			var parts []string
			for _, n := range nums {
				parts = append(parts, maskPhone(n.Number))
			}
			return same(strings.Join(parts, ", ")), true
		}},
	{section: "sim", key: "pin_lock", label: i18n.T("PIN lock", "Kunci PIN"), cmd: `AT+CLCK="SC",2`, render: func(r *at.Response) (i18n.Text, bool) {
		v := at.IntOr(at.Value(r.Lines, "+CLCK:"), -1)
		if v < 0 {
			return i18n.Text{}, false
		}
		if v == 1 {
			return i18n.T("on — the PIN is asked at every start", "aktif — PIN diminta setiap mulai"), true
		}
		return i18n.T("off", "nonaktif"), true
	}},
	{section: "sim", key: "pin_attempts", label: i18n.T("Attempts left", "Sisa percobaan"), cmd: "AT+EPINC?", render: func(r *at.Response) (i18n.Text, bool) {
		pc, ok := ParseEPINC(r.Lines)
		if !ok {
			return i18n.Text{}, false
		}
		return tf("PIN %d · PIN2 %d · PUK %d · PUK2 %d", "PIN %d · PIN2 %d · PUK %d · PUK2 %d", pc.PIN1, pc.PIN2, pc.PUK1, pc.PUK2), true
	}},
	{section: "sim", key: "smsc", label: i18n.T("SMS centre (SMSC)", "Pusat SMS (SMSC)"), cmd: "AT+CSCA?", masked: true, render: func(r *at.Response) (i18n.Text, bool) {
		v := decodeNumber(unq(firstValue(r, "+CSCA:"), 0))
		return same(maskPhone(v)), v != ""
	}},
	{section: "sim", key: "sim_type", label: i18n.T("Module SIM setting (+SIMTYPE)", "Pengaturan SIM modul (+SIMTYPE)"), cmd: "AT+SIMTYPE?", render: func(r *at.Response) (i18n.Text, bool) {
		n, ok := at.Int(at.Value(r.Lines, "+SIMTYPE:"))
		if !ok {
			return i18n.Text{}, false
		}
		switch n {
		case 0:
			return i18n.T("USIM interface", "antarmuka USIM"), true
		case 1:
			return i18n.T("eSIM interface (a module option — it says nothing about the card in the slot)", "antarmuka eSIM (opsi modul — tidak menyatakan kartu di slot)"), true
		}
		return tf("value %d", "nilai %d", n), true
	}},
	{section: "sim", key: "esim_cfg", label: i18n.T("eSIM configuration (+GTESIMCFG)", "Konfigurasi eSIM (+GTESIMCFG)"), cmd: "AT+GTESIMCFG?", render: func(r *at.Response) (i18n.Text, bool) {
		v := at.Value(r.Lines, "+GTESIMCFG:")
		return same(v), v != ""
	}},

	// ---------------------------------------------------------------- network
	{section: "network", key: "operator", label: i18n.T("Network operator", "Operator jaringan"), cmd: "AT+COPS?", render: func(r *at.Response) (i18n.Text, bool) {
		f := firstValue(r, "+COPS:")
		if len(f) == 0 {
			return i18n.Text{}, false
		}
		sel := i18n.T("automatic selection", "pemilihan otomatis")
		if at.IntOr(f[0], 0) == 1 {
			sel = i18n.T("manual selection", "pemilihan manual")
		}
		if len(f) < 3 {
			return i18n.T("none ("+sel.EN+")", "tidak ada ("+sel.ID+")"), true
		}
		name := unq(f, 2)
		tech := ""
		if len(f) >= 4 {
			tech = " · " + ParseAcT(at.IntOr(f[3], -1)).Name
		}
		return i18n.T(name+tech+" · "+sel.EN, name+tech+" · "+sel.ID), true
	}},
	{section: "network", key: "reg_cs", label: i18n.T("Registration — calls & SMS (CS)", "Registrasi — panggilan & SMS (CS)"), cmd: "AT+CREG?", render: regRender("+CREG:")},
	{section: "network", key: "reg_ps", label: i18n.T("Registration — packet data (GPRS)", "Registrasi — data paket (GPRS)"), cmd: "AT+CGREG?", render: regRender("+CGREG:")},
	{section: "network", key: "reg_eps", label: i18n.T("Registration — LTE (EPS)", "Registrasi — LTE (EPS)"), cmd: "AT+CEREG?", render: regRender("+CEREG:")},
	{section: "network", key: "reg_5gs", label: i18n.T("Registration — 5G core (5GS)", "Registrasi — inti 5G (5GS)"), cmd: "AT+C5GREG?", render: regRender("+C5GREG:")},
	{section: "network", key: "attach", label: i18n.T("Packet attach", "Attach paket"), cmd: "AT+CGATT?", render: func(r *at.Response) (i18n.Text, bool) {
		v := at.IntOr(at.Value(r.Lines, "+CGATT:"), -1)
		if v < 0 {
			return i18n.Text{}, false
		}
		if v == 1 {
			return i18n.T("attached", "terpasang"), true
		}
		return i18n.T("detached", "terlepas"), true
	}},
	{section: "network", key: "mode", label: i18n.T("Network mode & bands", "Mode jaringan & band"), cmd: "AT+GTACT?", render: func(r *at.Response) (i18n.Text, bool) {
		raw := at.Value(r.Lines, "+GTACT:")
		if raw == "" {
			return i18n.Text{}, false
		}
		bc := ParseBandConfig(raw)
		name := i18n.T(fmt.Sprintf("RAT %d", bc.RAT), fmt.Sprintf("RAT %d", bc.RAT))
		for _, nm := range NetworkModes {
			if nm.RAT == bc.RAT {
				name = nm.Text()
			}
		}
		if bc.All {
			return i18n.T(name.EN+" · all bands", name.ID+" · semua band"), true
		}
		n := len(bc.LTE) + len(bc.NR) + len(bc.UMTS)
		return i18n.T(fmt.Sprintf("%s · %d bands allowed (LTE %d, NR %d)", name.EN, n, len(bc.LTE), len(bc.NR)),
			fmt.Sprintf("%s · %d band diizinkan (LTE %d, NR %d)", name.ID, n, len(bc.LTE), len(bc.NR))), true
	}},
	{section: "network", key: "fiveg", label: i18n.T("5G option (SA/NSA)", "Opsi 5G (SA/NSA)"), cmd: "AT+E5GOPT?", render: func(r *at.Response) (i18n.Text, bool) {
		v, ok := at.Int(at.Value(r.Lines, "+E5GOPT:"))
		if !ok {
			return i18n.Text{}, false
		}
		o := decode5G(v)
		for _, p := range FiveGModes {
			if p.Mode == o.Mode {
				return p.Label, true
			}
		}
		return tf("custom (%d)", "kustom (%d)", v), true
	}},
	{section: "network", key: "rrc", label: i18n.T("Radio connection (RRC)", "Koneksi radio (RRC)"), cmd: "AT+CSCON?", render: func(r *at.Response) (i18n.Text, bool) {
		st := ParseCSCON(r.Lines)
		if len(st.Links) == 0 {
			return i18n.Text{}, false
		}
		var en, id []string
		for _, l := range st.Links {
			w, wi := "idle", "siaga"
			if l.Connected {
				w, wi = "connected", "tersambung"
			}
			lab := strings.TrimSpace(l.RAT + " " + l.CoreName)
			en = append(en, lab+" "+w)
			id = append(id, lab+" "+wi)
		}
		return i18n.T(strings.Join(en, " · "), strings.Join(id, " · ")), true
	}},
	{section: "network", key: "ims", label: i18n.T("IMS (VoLTE) registration", "Registrasi IMS (VoLTE)"), cmd: "AT+CIREG?", render: func(r *at.Response) (i18n.Text, bool) {
		f := firstValue(r, "+CIREG:")
		if len(f) < 2 {
			return i18n.Text{}, false
		}
		if at.IntOr(f[1], 0) == 1 {
			return i18n.T("registered", "terdaftar"), true
		}
		return i18n.T("not registered — USSD and VoLTE need IMS on networks without 2G/3G", "tidak terdaftar — USSD dan VoLTE memerlukan IMS di jaringan tanpa 2G/3G"), true
	}},
	{section: "network", key: "ims_voice", label: i18n.T("IMS voice available", "Suara IMS tersedia"), cmd: "AT+CAVIMS?", render: func(r *at.Response) (i18n.Text, bool) {
		v := at.IntOr(at.Value(r.Lines, "+CAVIMS:"), -1)
		if v < 0 {
			return i18n.Text{}, false
		}
		return yesNo(v == 1), true
	}},
	{section: "network", key: "ue_mode", label: i18n.T("Device mode of operation", "Mode operasi perangkat"), cmd: "AT+CEMODE?", render: func(r *at.Response) (i18n.Text, bool) {
		switch at.IntOr(at.Value(r.Lines, "+CEMODE:"), -1) {
		case 0:
			return i18n.T("PS mode 2 (data only)", "PS mode 2 (hanya data)"), true
		case 1:
			return i18n.T("CS/PS mode 1 (voice first)", "CS/PS mode 1 (suara diutamakan)"), true
		case 2:
			return i18n.T("CS/PS mode 2 (data first)", "CS/PS mode 2 (data diutamakan)"), true
		case 3:
			return i18n.T("PS mode 1 (voice first, data only)", "PS mode 1 (suara diutamakan, hanya data)"), true
		}
		return i18n.Text{}, false
	}},
	{section: "network", key: "sms_domain", label: i18n.T("SMS path", "Jalur SMS"), cmd: "AT+CGSMS?", render: func(r *at.Response) (i18n.Text, bool) {
		switch at.IntOr(at.Value(r.Lines, "+CGSMS:"), -1) {
		case 0:
			return i18n.T("packet domain", "domain paket"), true
		case 1:
			return i18n.T("circuit domain (SMS over SGs)", "domain sirkuit (SMS lewat SGs)"), true
		case 2:
			return i18n.T("packet domain preferred", "utamakan domain paket"), true
		case 3:
			return i18n.T("circuit domain preferred", "utamakan domain sirkuit"), true
		}
		return i18n.Text{}, false
	}},

	// ---------------------------------------------------------------- radio
	{section: "radio", key: "csq", label: i18n.T("Signal strength (CSQ)", "Kekuatan sinyal (CSQ)"), cmd: "AT+CSQ", render: func(r *at.Response) (i18n.Text, bool) {
		f := firstValue(r, "+CSQ:")
		if len(f) < 1 {
			return i18n.Text{}, false
		}
		c := at.IntOr(f[0], 99)
		if p := CSQdBm(c); p != nil {
			return tf("RSSI %s dBm (CSQ %d of 31)", "RSSI %s dBm (CSQ %d dari 31)", dbm(p), c), true
		}
		return i18n.T("unknown (CSQ 99)", "tidak diketahui (CSQ 99)"), true
	}},
	{section: "radio", key: "cesq", label: i18n.T("Extended quality (CESQ)", "Kualitas lengkap (CESQ)"), cmd: "AT+CESQ", render: func(r *at.Response) (i18n.Text, bool) {
		c := ParseCESQ(firstValue(r, "+CESQ:"))
		var parts []string
		if c.LteRsrp != nil {
			parts = append(parts, "LTE RSRP "+dbm(c.LteRsrp)+" dBm")
		}
		if c.LteRsrq != nil {
			parts = append(parts, "RSRQ "+dbm(c.LteRsrq)+" dB")
		}
		if c.NrSsRsrp != nil {
			parts = append(parts, "NR SS-RSRP "+dbm(c.NrSsRsrp)+" dBm")
		}
		if c.NrSsRsrq != nil {
			parts = append(parts, "SS-RSRQ "+dbm(c.NrSsRsrq)+" dB")
		}
		if c.NrSsSinr != nil {
			parts = append(parts, "SS-SINR "+dbm(c.NrSsSinr)+" dB")
		}
		return same(strings.Join(parts, " · ")), len(parts) > 0
	}},
	{section: "radio", key: "cells", label: i18n.T("Serving & neighbour cells", "Sel pelayan & tetangga"), cmd: "AT+GTCCINFO?", timeout: tMedium, render: func(r *at.Response) (i18n.Text, bool) {
		cells := parseCCInfo(r.Lines)
		if len(cells) == 0 {
			return i18n.Text{}, false
		}
		serving, nb := "", 0
		for _, c := range cells {
			if c.Serving && serving == "" {
				serving = strings.TrimSpace(c.RAT + " " + c.Band + " · PCI " + strconv.Itoa(c.PCI))
				if c.RSRP != nil {
					serving += " · RSRP " + dbm(c.RSRP) + " dBm"
				}
			} else if !c.Serving {
				nb++
			}
		}
		return tf("%s · %d neighbour cells", "%s · %d sel tetangga", serving, nb), true
	}},
	{section: "radio", key: "ca", label: i18n.T("Carrier aggregation", "Agregasi carrier"), cmd: "AT+GTCAINFO?", timeout: tMedium,
		empty: i18n.T("no aggregation right now", "tidak ada agregasi saat ini"),
		render: func(r *at.Response) (i18n.Text, bool) {
			cs := parseCAInfo(r.Lines)
			if len(cs) == 0 {
				return i18n.Text{}, false
			}
			var bands []string
			total := 0.0
			for _, c := range cs {
				bands = append(bands, c.Band)
				total += c.DLBandwidth
			}
			return tf("%d carriers: %s · %s MHz downlink", "%d carrier: %s · %s MHz unduh", len(cs), strings.Join(bands, " + "), strconv.FormatFloat(total, 'f', -1, 64)), true
		}},

	// ---------------------------------------------------------------- data
	{section: "data", key: "contexts", label: i18n.T("Defined contexts (APN)", "Konteks terdefinisi (APN)"), cmd: "AT+CGDCONT?", render: func(r *at.Response) (i18n.Text, bool) {
		var parts []string
		for _, v := range at.Values(r.Lines, "+CGDCONT:") {
			f := at.Fields(v)
			if len(f) < 3 {
				continue
			}
			apn := unq(f, 2)
			if apn == "" {
				apn = "—"
			}
			parts = append(parts, "cid "+at.Unquote(f[0])+" "+unq(f, 1)+" "+apn)
		}
		return same(strings.Join(parts, " · ")), len(parts) > 0
	}},
	{section: "data", key: "active", label: i18n.T("Active contexts", "Konteks aktif"), cmd: "AT+CGACT?",
		empty: i18n.T("none active", "tidak ada yang aktif"),
		render: func(r *at.Response) (i18n.Text, bool) {
			var on []string
			for _, v := range at.Values(r.Lines, "+CGACT:") {
				f := at.Fields(v)
				if len(f) >= 2 && at.IntOr(f[1], 0) == 1 {
					on = append(on, "cid "+at.Unquote(f[0]))
				}
			}
			return same(strings.Join(on, ", ")), len(on) > 0
		}},
	{section: "data", key: "address", label: i18n.T("IP addresses (cid 1)", "Alamat IP (cid 1)"), cmd: "AT+CGPADDR=1", render: func(r *at.Response) (i18n.Text, bool) {
		f := firstValue(r, "+CGPADDR:")
		var ips []string
		for i := 1; i < len(f); i++ {
			if v := unq(f, i); v != "" {
				ips = append(ips, v)
			}
		}
		return same(strings.Join(ips, " · ")), len(ips) > 0
	}},
	{section: "data", key: "dynamic", label: i18n.T("APN & DNS from the network", "APN & DNS dari jaringan"), cmd: "AT+CGCONTRDP=1", render: func(r *at.Response) (i18n.Text, bool) {
		apn := ""
		var dns []string
		for _, v := range at.Values(r.Lines, "+CGCONTRDP:") {
			f := at.Fields(v)
			if apn == "" {
				apn = unq(f, 2)
			}
			for _, i := range []int{5, 6} {
				if d := unq(f, i); d != "" {
					dns = append(dns, d)
				}
			}
		}
		if apn == "" && len(dns) == 0 {
			return i18n.Text{}, false
		}
		return tf("APN %s · DNS %s", "APN %s · DNS %s", apn, strings.Join(dns, ", ")), true
	}},
	{section: "data", key: "qos", label: i18n.T("Speed ceiling from the network (QoS)", "Batas kecepatan dari jaringan (QoS)"), cmd: "AT+CGEQOSRDP=1", render: func(r *at.Response) (i18n.Text, bool) {
		qs := ParseCGEQOSRDP(r.Lines)
		if len(qs) == 0 {
			return i18n.Text{}, false
		}
		q := qs[0]
		cls := QCIName(q.QCI)
		if q.DLAMBR > 0 || q.ULAMBR > 0 {
			return i18n.T(fmt.Sprintf("QCI %d — %s · APN maximum %s ↓ / %s ↑", q.QCI, cls.EN, kbps(q.DLAMBR), kbps(q.ULAMBR)),
				fmt.Sprintf("QCI %d — %s · maksimum APN %s ↓ / %s ↑", q.QCI, cls.ID, kbps(q.DLAMBR), kbps(q.ULAMBR))), true
		}
		return i18n.T(fmt.Sprintf("QCI %d — %s", q.QCI, cls.EN), fmt.Sprintf("QCI %d — %s", q.QCI, cls.ID)), true
	}},

	// ---------------------------------------------------------------- messages & phonebook
	{section: "messages", key: "sms_storage", label: i18n.T("SMS memory", "Memori SMS"), cmd: "AT+CPMS?", render: func(r *at.Response) (i18n.Text, bool) {
		f := firstValue(r, "+CPMS:")
		if len(f) < 3 {
			return i18n.Text{}, false
		}
		return tf("%s: %s of %s used", "%s: %s dari %s terpakai", unq(f, 0), strings.TrimSpace(f[1]), strings.TrimSpace(f[2])), true
	}},
	{section: "messages", key: "pb_sm", label: i18n.T("SIM phonebook", "Buku telepon SIM"), cmd: `AT+CPBS="SM";+CPBS?`, render: pbRender},
	{section: "messages", key: "pb_on", label: i18n.T("Own-number list (ON)", "Daftar nomor sendiri (ON)"), cmd: `AT+CPBS="ON";+CPBS?`, render: pbRender},
	{section: "messages", key: "pb_fd", label: i18n.T("Fixed dialling list (FD)", "Daftar panggilan tetap (FD)"), cmd: `AT+CPBS="FD";+CPBS?`, render: pbRender},
	{section: "messages", key: "pb_me", label: i18n.T("Modem phonebook (ME)", "Buku telepon modem (ME)"), cmd: `AT+CPBS="ME";+CPBS?`, render: pbRender},

	// ---------------------------------------------------------------- diagnostics
	{section: "diag", key: "last_failure", label: i18n.T("Last network failure (CEER)", "Kegagalan jaringan terakhir (CEER)"), cmd: "AT+CEER", render: func(r *at.Response) (i18n.Text, bool) {
		v := at.Value(r.Lines, "+CEER:")
		f := at.Fields(v)
		if len(f) >= 2 && (at.IntOr(f[0], -1) == 0 || strings.EqualFold(f[1], "NONE")) {
			return i18n.T("none", "tidak ada"), true
		}
		v = strings.TrimSpace(strings.ReplaceAll(v, "\"", ""))
		return same(v), v != ""
	}},
}

func pbRender(r *at.Response) (i18n.Text, bool) {
	f := firstValue(r, "+CPBS:")
	if len(f) < 3 {
		return i18n.Text{}, false
	}
	return tf("%s of %s entries used", "%s dari %s entri terpakai", strings.TrimSpace(f[1]), strings.TrimSpace(f[2])), true
}

// unsupportedFinal reports whether a final result means "this modem does not
// have the command" rather than a state-dependent failure.
func unsupportedFinal(final string) bool {
	f := strings.ToLower(strings.TrimSpace(final))
	return f == "error" || strings.Contains(f, "unknown") || strings.Contains(f, "not supported") || strings.Contains(f, "cme error: 4") || strings.Contains(f, "cme error: 100")
}

// Inventory reads every fact. progress (optional) is told how far it got.
func (m *Modem) Inventory(progress func(done, total int)) []Fact {
	out := make([]Fact, 0, len(inventorySpecs))
	for i, sp := range inventorySpecs {
		if progress != nil {
			progress(i, len(inventorySpecs))
		}
		t := sp.timeout
		if t == 0 {
			t = tShort
		}
		f := Fact{Section: sp.section, Key: sp.key, Label: sp.label, Command: strings.SplitN(sp.cmd, ";", 2)[0], Masked: sp.masked}
		r, err := m.Raw(sp.cmd, t)
		switch {
		case r == nil || (err != nil && len(r.Lines) == 0 && r.Final == ""):
			f.Status, f.Value = FactError, i18n.T("no answer", "tidak ada jawaban")
		case !r.OK:
			if unsupportedFinal(r.Final) {
				f.Status, f.Value = FactUnsupported, i18n.T("not supported by this modem", "tidak didukung modem ini")
			} else {
				f.Status, f.Value = FactError, same(strings.TrimSpace(r.Final))
			}
		default:
			if v, ok := sp.render(r); ok {
				f.Status, f.Value = FactOK, v
			} else {
				f.Status = FactEmpty
				f.Value = sp.empty
				if f.Value.IsZero() {
					f.Value = i18n.T("nothing reported", "tidak ada yang dilaporkan")
				}
			}
		}
		if r != nil {
			raw := append([]string{}, r.Lines...)
			if r.Final != "" {
				raw = append(raw, r.Final)
			}
			if sp.masked {
				raw = maskLines(raw)
			}
			f.Raw = raw
		}
		out = append(out, f)
	}
	// leave the SIM phonebook selected, as the app's phonebook reader expects
	_, _ = m.Raw(`AT+CPBS="SM"`, tShort)
	if progress != nil {
		progress(len(inventorySpecs), len(inventorySpecs))
	}
	return out
}
