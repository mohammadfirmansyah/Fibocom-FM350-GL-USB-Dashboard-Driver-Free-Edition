package engine

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/modem"
)

// The modem inventory gathers everything the modem reports (read fresh with
// read-only AT commands) plus what the app knows about the line and the
// Windows side, so the user and Smart AI can see the whole picture at once.

// InventorySection groups facts.
type InventorySection struct {
	ID    string    `json:"id"`
	Title i18n.Text `json:"title"`
	Icon  string    `json:"icon"`
}

// Inventory is GET /api/modem/inventory.
type Inventory struct {
	Time     time.Time          `json:"time"`
	Seconds  float64            `json:"seconds"`
	Sections []InventorySection `json:"sections"`
	Facts    []modem.Fact       `json:"facts"`
	Counts   map[string]int     `json:"counts"` // ok / empty / unsupported / error
	Commands int                `json:"commands"`
}

var inventorySections = []InventorySection{
	{ID: "device", Title: i18n.T("Modem", "Modem"), Icon: "cpu"},
	{ID: "sim", Title: i18n.T("SIM & eSIM", "SIM & eSIM"), Icon: "sim"},
	{ID: "network", Title: i18n.T("Network", "Jaringan"), Icon: "globe"},
	{ID: "radio", Title: i18n.T("Radio", "Radio"), Icon: "signal"},
	{ID: "data", Title: i18n.T("Data connection", "Koneksi data"), Icon: "database"},
	{ID: "messages", Title: i18n.T("Messages & phonebook", "Pesan & buku telepon"), Icon: "sms"},
	{ID: "windows", Title: i18n.T("Windows side", "Sisi Windows"), Icon: "monitor"},
	{ID: "diag", Title: i18n.T("Diagnostics", "Diagnostik"), Icon: "diagnostics"},
}

var inv struct {
	sync.Mutex
	running sync.Mutex
	last    *Inventory
}

// ModemInventory returns the last inventory, reading the modem again when
// it is older than maxAge (0 = always read).
func (e *Engine) ModemInventory(maxAge time.Duration) (Inventory, error) {
	inv.Lock()
	if inv.last != nil && maxAge > 0 && time.Since(inv.last.Time) < maxAge {
		c := *inv.last
		inv.Unlock()
		return c, nil
	}
	inv.Unlock()
	m := e.modem()
	if m == nil {
		return Inventory{}, ErrNoModem
	}
	inv.running.Lock() // one reading at a time; a second caller gets its result
	defer inv.running.Unlock()
	inv.Lock()
	if inv.last != nil && time.Since(inv.last.Time) < 5*time.Second {
		c := *inv.last
		inv.Unlock()
		return c, nil
	}
	inv.Unlock()

	start := time.Now()
	e.emit(Event{Type: "inventory", Level: "info", title: i18n.T("Reading everything the modem reports…", "Membaca semua data modem…")})
	facts := m.Inventory(nil)
	commands := len(facts)
	facts = append(facts, e.appFacts()...)
	out := Inventory{Time: time.Now(), Seconds: time.Since(start).Seconds(), Sections: inventorySections, Facts: facts, Counts: map[string]int{}, Commands: commands}
	for _, f := range facts {
		out.Counts[f.Status]++
	}
	inv.Lock()
	c := out
	inv.last = &c
	inv.Unlock()
	e.emit(Event{Type: "inventory", Level: "success", title: i18n.T("Modem data read", "Data modem terbaca"),
		msg: i18n.Tf("%d facts in %s s — %d not supported by this modem", "%d data dalam %s dtk — %d tidak didukung modem ini", len(facts), i18n.Num(out.Seconds, 1), out.Counts[modem.FactUnsupported])})
	return out, nil
}

// LastInventory returns the cached inventory without touching the modem.
func (e *Engine) LastInventory() (Inventory, bool) {
	inv.Lock()
	defer inv.Unlock()
	if inv.last == nil {
		return Inventory{}, false
	}
	return *inv.last, true
}

func appFact(section, key string, label i18n.Text, value i18n.Text, status string) modem.Fact {
	return modem.Fact{Section: section, Key: key, Label: label, Value: value, Status: status}
}

func plain(s string) i18n.Text { return i18n.T(s, s) }

// appFacts adds what the app knows beyond the AT replies.
func (e *Engine) appFacts() []modem.Fact {
	s := e.Snapshot()
	var out []modem.Fact
	// the line's phone number as the app knows it
	if s.SIM.Number != "" {
		src := numberSourceName(s.SIM.NumberSource)
		masked := maskNumber(s.SIM.Number)
		out = append(out, modem.Fact{Section: "sim", Key: "line_number", Label: i18n.T("Phone number (this line)", "Nomor HP (jalur ini)"),
			Value:  i18n.T(masked+" — "+src.EN+" · reveal it on the SIM & eSIM page", masked+" — "+src.ID+" · tampilkan di halaman SIM & eSIM"),
			Status: modem.FactOK, Masked: true})
	} else if s.SIM.Ready {
		out = append(out, appFact("sim", "line_number", i18n.T("Phone number (this line)", "Nomor HP (jalur ini)"),
			i18n.T("not known yet — ask the operator or enter it on the SIM & eSIM page", "belum diketahui — tanyakan ke operator atau isi di halaman SIM & eSIM"), modem.FactEmpty))
	}
	if s.SIM.Type != "" {
		out = append(out, appFact("sim", "line_form", i18n.T("Active line", "Jalur aktif"), formText(s.SIM.Type), modem.FactOK))
	}
	if sl := s.Slots; sl != nil {
		var en, id []string
		for _, in := range sl.List {
			k := modem.SlotKindText(in.Kind)
			if in.Active {
				k = i18n.T(k.EN+" (active)", k.ID+" (aktif)")
			}
			en = append(en, fmt.Sprintf("%d: %s", in.Index+1, k.EN))
			id = append(id, fmt.Sprintf("%d: %s", in.Index+1, k.ID))
		}
		if len(en) > 0 {
			out = append(out, appFact("sim", "slots", i18n.T("Slots", "Slot"), i18n.T(strings.Join(en, " · "), strings.Join(id, " · ")), modem.FactOK))
		}
	}
	if es := s.ESIM; es != nil && es.Available {
		out = append(out, modem.Fact{Section: "sim", Key: "esim", Label: i18n.T("eSIM (eUICC)", "eSIM (eUICC)"),
			Value: i18n.Tf("EID %s · %d profiles · active: %s · %d notifications pending", "EID %s · %d profil · aktif: %s · %d notifikasi tertunda",
				maskTail(es.EID), es.Profiles, nz(es.Active, "—"), es.Notifications),
			Status: modem.FactOK, Masked: true})
	}
	// Windows side
	d := s.Device
	w := okWord(d.DriverOK)
	ver := nz(d.DriverVersion, "?")
	out = append(out,
		appFact("windows", "usb", i18n.T("USB device", "Perangkat USB"), plain(strings.TrimSuffix(nz(d.USBID, "—")+" · "+d.NetMode, " · ")), statusOf(d.Present)),
		appFact("windows", "port", i18n.T("AT port", "Port AT"), plain(strings.TrimSpace(nz(s.Port, "—")+" "+d.ATPortName)), statusOf(s.Port != "")),
		appFact("windows", "driver", i18n.T("Driver", "Driver"), i18n.T("version "+ver+" · "+w.EN, "versi "+ver+" · "+w.ID), statusOf(d.DriverOK)),
		appFact("windows", "adapter", i18n.T("Network adapter", "Adaptor jaringan"), plain(nz(s.Net.Alias, nz(d.AdapterName, "—"))), statusOf(s.Net.Alias != "" || d.AdapterName != "")),
	)
	return out
}

func numberSourceName(src string) i18n.Text {
	switch src {
	case NumberFromSIM:
		return i18n.T("stored on the SIM", "tersimpan di SIM")
	case NumberFromOperator:
		return i18n.T("from the operator's reply", "dari balasan operator")
	case NumberFromUser:
		return i18n.T("entered by you", "diisi oleh Anda")
	}
	return i18n.T("", "")
}

// maskNumber hides the middle of a phone number: +6288•••••890.
func maskNumber(n string) string {
	n = strings.TrimSpace(n)
	if len(n) <= 7 {
		return n
	}
	return n[:5] + strings.Repeat("•", len(n)-8) + n[len(n)-3:]
}

func statusOf(ok bool) string {
	if ok {
		return modem.FactOK
	}
	return modem.FactEmpty
}

func okWord(ok bool) i18n.Text {
	if ok {
		return i18n.T("working", "berfungsi")
	}
	return i18n.T("needs attention", "perlu perhatian")
}

func formText(form string) i18n.Text {
	switch form {
	case "physical":
		return i18n.T("physical SIM card", "kartu SIM fisik")
	case "esim":
		return i18n.T("digital eSIM profile", "profil eSIM digital")
	}
	return plain(form)
}

func maskTail(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= 4 {
		return s
	}
	return "••••" + s[len(s)-4:]
}

// NetworkQoS reads the QoS the network granted to the data connection
// (context 1): its class (QCI) and the aggregate maximum bit rate (AMBR) —
// the speed ceiling the operator sets for this SIM, whatever the signal.
func (e *Engine) NetworkQoS() (modem.QoS, error) {
	m := e.modem()
	if m == nil {
		return modem.QoS{}, ErrNoModem
	}
	list, err := m.QoS(1)
	if err != nil {
		return modem.QoS{}, err
	}
	if len(list) == 0 {
		return modem.QoS{}, i18n.Err("the network has not granted a data bearer yet (the modem is not connected)",
			"jaringan belum memberi bearer data (modem belum terhubung)")
	}
	return list[0], nil
}

// IMSStatus reads the IMS (VoLTE) registration and IMS voice availability.
func (e *Engine) IMSStatus() (modem.IMSState, error) {
	m := e.modem()
	if m == nil {
		return modem.IMSState{}, ErrNoModem
	}
	return m.IMS()
}
