package engine

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/device"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/modem"
)

func TestSameICCID(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"8962090000000000001", "8962090000000000001F", true},
		{"89620900000000000012", "8962090000000000001", true}, // with/without check digit
		{"8962090000000000001", "8962090000000000002", false},
		{"", "", false},
		{"123", "1234", false},
	}
	for _, c := range cases {
		if got := sameICCID(c.a, c.b); got != c.want {
			t.Errorf("sameICCID(%q,%q)=%v want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestNumberMatch(t *testing.T) {
	if !numberMatch(normNumber("+6281234567890"), normNumber("081234567890")) {
		t.Error("international vs national format should match")
	}
	if numberMatch(normNumber("+6281234567890"), normNumber("+6281299999999")) {
		t.Error("different numbers matched")
	}
}

func msg(id, addr, text string, idx []int, unread bool, parts int, complete bool) modem.SMSMessage {
	return modem.SMSMessage{ID: id, Kind: modem.PDUDeliver, Address: addr, Text: text, Indexes: idx, Unread: unread,
		Parts: parts, Complete: complete, Time: time.Unix(1700000000, 0)}
}

func TestSMSStoreSync(t *testing.T) {
	s := openSMSStore(filepath.Join(t.TempDir(), "sms.json"))
	fresh, _ := s.sync([]modem.SMSMessage{msg("a|-1|1|x", "+62811", "halo", []int{0}, true, 1, true)}, true)
	if len(fresh) != 1 || s.unread() != 1 {
		t.Fatalf("first sync: fresh=%d unread=%d", len(fresh), s.unread())
	}
	// second listing: modem now reports it read (CMGL marks read) — our flag stays
	fresh, _ = s.sync([]modem.SMSMessage{msg("a|-1|1|x", "+62811", "halo", []int{0}, false, 1, true)}, true)
	if len(fresh) != 0 || s.unread() != 1 {
		t.Fatalf("second sync: fresh=%d unread=%d", len(fresh), s.unread())
	}
	s.markRead(nil)
	if s.unread() != 0 {
		t.Fatal("markRead failed")
	}
	// concatenated message completing later keeps one item
	s.sync([]modem.SMSMessage{
		msg("a|-1|1|x", "+62811", "halo", []int{0}, false, 1, true),
		msg("b|7|5", "+62822", "bagian1 … [1 dari 2 bagian diterima]", []int{1}, true, 2, false),
	}, true)
	s.sync([]modem.SMSMessage{
		msg("a|-1|1|x", "+62811", "halo", []int{0}, false, 1, true),
		msg("b|7|5", "+62822", "bagian1bagian2", []int{1, 2}, true, 2, true),
	}, true)
	if n := len(s.list(BoxInbox, 0)); n != 2 {
		t.Fatalf("inbox items = %d, want 2", n)
	}
	it, _ := s.get("b|7|5")
	if !it.Complete || it.Text != "bagian1bagian2" || len(it.Indexes) != 2 {
		t.Fatalf("concat item: %+v", it)
	}
	// removed from the modem: archived copy stays (archive on) …
	s.sync(nil, true)
	if n := len(s.list(BoxInbox, 0)); n != 2 {
		t.Fatalf("archive kept %d, want 2", n)
	}
	if it, _ := s.get("a|-1|1|x"); it.OnModem || len(it.Indexes) != 0 {
		t.Fatalf("detached item still on modem: %+v", it)
	}
	// … and is dropped when archiving is off
	s2 := openSMSStore(filepath.Join(t.TempDir(), "sms.json"))
	s2.sync([]modem.SMSMessage{msg("c", "+1", "x", []int{3}, false, 1, true)}, false)
	s2.sync(nil, false)
	if n := len(s2.list("", 0)); n != 0 {
		t.Fatalf("no-archive kept %d", n)
	}
}

func TestSMSStatusReports(t *testing.T) {
	s := openSMSStore(filepath.Join(t.TempDir(), "sms.json"))
	s.addSent("081234567890", "tes", []int{10, 11}, 2, true, nil)
	rep := func(ref, st int) modem.SMSMessage {
		return modem.SMSMessage{Kind: modem.PDUStatusReport, Address: "+6281234567890", MsgRef: ref, ReportStatus: st}
	}
	it, ok := s.applyReport(rep(10, 0))
	if !ok || it.Status != SentPending {
		t.Fatalf("after first part: %+v ok=%v", it, ok)
	}
	it, _ = s.applyReport(rep(11, 0))
	if it.Status != SentDelivered {
		t.Fatalf("after second part: %+v", it)
	}
	s.addSent("0811", "x", []int{12}, 1, true, nil)
	it, ok = s.applyReport(modem.SMSMessage{Kind: modem.PDUStatusReport, Address: "0811", MsgRef: 12, ReportStatus: 0x46})
	if !ok || it.Status != SentFailed || it.Error == "" {
		t.Fatalf("failed report: %+v", it)
	}
	if _, ok := s.applyReport(rep(99, 0)); ok {
		t.Fatal("unknown reference matched")
	}
	failed := s.addSent("0811", "y", nil, 1, false, errors.New("CMS ERROR 500"))
	if failed.Status != SentFailed {
		t.Fatal("send error not recorded")
	}
	// persistence round trip
	s.dirty = true
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	s3 := openSMSStore(s.path)
	if len(s3.list(BoxSent, 0)) != 3 {
		t.Fatal("sent items not persisted")
	}
}

func TestStatsAggregation(t *testing.T) {
	s := openStatsStore(filepath.Join(t.TempDir(), "stats.json"))
	r1, r2 := -90.0, -100.0
	s.addSignal(modem.Signal{Score: 60, Tech: "4G", Serving: &modem.Cell{RAT: "LTE", PCI: 10, Band: "B3", RSRP: &r1}})
	s.addSignal(modem.Signal{Score: 40, Tech: "4G", Serving: &modem.Cell{RAT: "LTE", PCI: 11, Band: "B3", RSRP: &r2}})
	h := s.history("1h")
	if len(h.Signal) != 1 || h.Signal[0].Score != 50 || h.Signal[0].RSRP == nil || *h.Signal[0].RSRP != -95 {
		t.Fatalf("minute aggregate: %+v", h.Signal)
	}
	if len(s.cells(0)) != 2 {
		t.Fatalf("cell changes = %d, want 2", len(s.cells(0)))
	}
	now := time.Now()
	s.addRate(1000, 100, now)
	s.addRate(3000, 300, now)
	h = s.history("live")
	if len(h.Rate) != 2 || len(h.Signal) != 2 {
		t.Fatalf("live: rate=%d signal=%d", len(h.Rate), len(h.Signal))
	}
	h = s.history("1h")
	if len(h.Rate) != 1 || h.Rate[0].Rx != 2000 || h.Rate[0].PeakRx != 3000 {
		t.Fatalf("rate aggregate: %+v", h.Rate)
	}
	s.addLatency(40, true)
	s.addLatency(0, false)
	h = s.history("1h")
	if len(h.Latency) != 1 || h.Latency[0].Ms != 40 || h.Latency[0].Loss != 0.5 {
		t.Fatalf("latency aggregate: %+v", h.Latency)
	}
	s.addRecovery(i18n.T("Restart radio", "Mulai ulang radio"), true)
	s.addSpeedTest(SpeedResult{DownMbps: 100})
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	s2 := openStatsStore(s.path)
	if r := s2.recoveries(0); len(r) != 1 || r[0].Action.ID != "Mulai ulang radio" || len(s2.speedTests(0)) != 1 || len(s2.cells(0)) != 2 {
		t.Fatal("stats not persisted")
	}
}

func TestPingStats(t *testing.T) {
	med, jit := pingStats([]float64{30, 50, 40})
	if med != 40 || jit != 15 {
		t.Fatalf("median=%v jitter=%v", med, jit)
	}
}

func TestRiskyAT(t *testing.T) {
	for _, c := range []string{"AT+CFUN=15", "at+gtusbmode=40", "AT+CGDCONT=1,\"IP\",\"x\"", "ATZ", "AT&F",
		// several commands on one line are looked at one by one
		"AT+CSQ;+CFUN=15", "ATE0+CFUN=0", "AT+CGMI?; +COPS=2", "AT+CSQ;Z", "AT+CFUN=?;+CFUN=0", "ATE1&F",
		// a network scan interrupts the data session; these can cost credit
		"AT+COPS=?", "ATD*99#", "atd112;", "AT+CMGS=20", "AT+CMSS=3", "AT+CUSD=1,\"*123#\",15",
		"AT+CLCK=\"SC\",1,\"1234\"", "AT+CCHO=\"A0\""} {
		if !IsRiskyAT(c) {
			t.Errorf("%s should need confirmation", c)
		}
	}
	for _, c := range []string{"AT+CSQ", "AT+GTCCINFO?", "AT+CGDCONT?", "AT+CFUN?", "ATI",
		"AT+CFUN=?", "AT+GTDUALSIM=?", "AT+CLCK=\"SC\",2", "AT+CUSD=2", "AT+CGPADDR=1", "AT&D2", "ATE0", "AT",
		"AT+CSQ;+CESQ", "AT+CPBS=\"SM\";+CPBS?"} {
		if IsRiskyAT(c) {
			t.Errorf("%s should not need confirmation", c)
		}
	}
	for _, c := range []string{"AT+EGMR=1,7,\"123\"", "at + egmr = 1,7,\"1\"", "AT+CSQ;+EGMR=1,7,\"1\"", "ATE0+EGMR=1,7,\"1\"", "AT+CSQ; +cgsn=123", "AT+GTIMEI=1"} {
		if !isForbiddenAT(c) {
			t.Errorf("%s: IMEI write not forbidden", c)
		}
	}
	for _, c := range []string{"AT+CGSN?", "AT+EGMR=0,7", "AT+CSCS=\"a;+EGMR=1\""} {
		if isForbiddenAT(c) {
			t.Errorf("%s is no IMEI write", c)
		}
	}
}

func TestEventsFollowTheLanguage(t *testing.T) {
	old := i18n.Lang()
	t.Cleanup(func() { i18n.Set(old) })
	i18n.Set(i18n.EN)
	e := &Engine{subs: map[int]chan Event{}, lastNotice: map[string]time.Time{}}
	live, stop := e.Subscribe()
	defer stop()
	e.emit(Event{Type: "state", Level: "info", title: stateText[StateNoDevice]})
	e.notify("recovered", "recovery", "success", i18n.T("Connection recovered", "Koneksi pulih"), i18n.Tf("%s worked", "%s berhasil", recoveryNames[0]), 0)
	e.notify("recovered", "recovery", "success", i18n.T("again", "lagi"), i18n.Text{}, time.Hour) // rate limited
	e.emit(Event{Type: "sms", Level: "info", Title: "plain title", Message: "plain text"})
	if ev := <-live; ev.Title != "Modem not detected" {
		t.Errorf("live event in English: %q", ev.Title)
	}
	i18n.Set(i18n.ID)
	got := e.Events(0)
	if len(got) != 3 {
		t.Fatalf("want 3 events, got %+v", got)
	}
	if got[0].Title != "Modem tidak terdeteksi" || got[1].Title != "Koneksi pulih" ||
		got[1].Message != "Mengaktifkan ulang konteks data berhasil" || got[2].Title != "plain title" || got[2].Message != "plain text" {
		t.Errorf("events after the switch: %+v", got)
	}
	if b, _ := json.Marshal(got[1]); strings.Contains(string(b), `"en"`) || !strings.Contains(string(b), `"title":"Koneksi pulih"`) {
		t.Errorf("event JSON: %s", b)
	}
	if last := e.Events(1); len(last) != 1 || last[0].Title != "plain title" {
		t.Errorf("Events(1): %+v", last)
	}
}

func TestRankFollowsTheLanguage(t *testing.T) {
	old := i18n.Lang()
	t.Cleanup(func() { i18n.Set(old) })
	i18n.Set(i18n.ID)
	if r := levelOf(0, 0).Rank; r != "Rekrut" {
		t.Errorf("level 1 rank in Indonesian: %q", r)
	}
	for lvl, want := range map[int]string{1: "Recruit", 2: "Recruit", 3: "Operator", 6: "Specialist", 8: "Commander", 9: "Legend", 40: "Legend"} {
		if got := rankOf(lvl).In(i18n.EN); got != want {
			t.Errorf("rank of level %d: %q, want %q", lvl, got, want)
		}
	}
}

// Versions up to 2026.12.5 stored what the modem answers while its radio
// restarts (SINR 4096 dB, technology 2G) as if it had been measured. The
// history, the signal record, its medals and past sessions are corrected.
func TestHistoryWithPlaceholdersIsCorrected(t *testing.T) {
	dir := t.TempDir()
	hour := time.Now().Add(-5 * time.Hour).Truncate(time.Hour)
	v := func(x float64) *float64 { return &x }
	s := openStatsStore(filepath.Join(dir, "stats.json"))
	for i, p := range []SignalPoint{{Score: 50, RSRP: v(-98), SINR: v(3), Tech: "5G NSA"}, {Score: 100, SINR: v(4096), Tech: "2G"}, {Score: 60, RSRP: v(-94), SINR: v(5), Tech: "5G NSA"}} {
		p.T = hour.Unix() + int64(60*i)
		s.d.SignalMin = append(s.d.SignalMin, p)
	}
	other := hour.Add(-time.Hour)
	s.d.SignalHour = []SignalPoint{{T: other.Unix(), Score: 51, SINR: v(3.1), Tech: "5G NSA"}, {T: hour.Unix(), Score: 66, SINR: v(9.9), Tech: "2G"}}
	s.d.Cells = []CellChange{{Time: other, Tech: "2G", Band: "B5", CA: "B5 (10MHz) + B1 (15MHz)"}, {Time: other.Add(time.Second), Tech: "2G", Band: "B5"},
		{Time: other.Add(10 * time.Second), Tech: "5G NSA", Band: "B3"}, {Time: hour.Add(70 * time.Second), Tech: "2G", Band: "n40"}}
	s.dirty = true
	if err := s.save(); err != nil {
		t.Fatal(err)
	}

	s = openStatsStore(s.path)
	if len(s.d.SignalMin) != 2 || len(s.d.SignalHour) != 2 || len(s.removed) != 1 {
		t.Fatalf("minutes %d, hours %d, removed %v", len(s.d.SignalMin), len(s.d.SignalHour), s.removed)
	}
	if h := s.d.SignalHour[1]; h.Score != 55 || h.SINR == nil || *h.SINR != 4 || h.Tech != "5G NSA" {
		t.Fatalf("hour not averaged again: %+v", h)
	}
	for i, want := range []string{"4G+", "4G", "5G NSA", "5G"} {
		if got := s.d.Cells[i].Tech; got != want {
			t.Errorf("cell %d: %q, want %q", i, got, want)
		}
	}
	if got := s.techDuring(other.Add(2*time.Second), hour); got != "5G NSA" {
		t.Errorf("technology of the session: %q", got)
	}
	if got := s.techDuring(other.Add(-2*time.Hour), other.Add(-time.Hour)); got != "" {
		t.Errorf("nothing recorded, got %q", got)
	}

	a := openAchievements(filepath.Join(dir, "achievements.json"))
	at := hour.Add(90 * time.Second) // inside the false minute
	a.unlock("first_link", other)
	a.unlock("ai_25", other.Add(time.Minute))
	a.unlock("signal_75", at)
	a.unlock("signal_90", at)
	a.unlock("data_1g", hour.Add(time.Hour))
	a.best("best_signal", 100, at, false)
	if !a.withdrawSignal(s.removed, s.d.SignalMin) {
		t.Fatal("false record kept")
	}
	if a.d.Best["best_signal"] != 60 || len(a.d.Unlocked) != 3 {
		t.Fatalf("record %v, medals %v", a.d.Best["best_signal"], a.d.Unlocked)
	}
	level, notes := 0, 0
	for i, r := range a.d.Timeline {
		if r.Ref == "signal_75" || r.Ref == "signal_90" {
			t.Errorf("withdrawn medal still in the history: %+v", r)
		}
		if r.Kind == "level" {
			level = r.Level
		}
		if r.Icon == "info" {
			notes++
		}
		if i > 0 && r.Time.Before(a.d.Timeline[i-1].Time) {
			t.Error("history out of order")
		}
	}
	if want := levelOf(a.xpLocked(), 0).Level; level != want || notes != 1 {
		t.Fatalf("last level line %d, want %d; notes %d", level, want, notes)
	}
	if a.withdrawSignal(s.removed, s.d.SignalMin) {
		t.Fatal("corrected twice")
	}
	// a record from a real minute stays untouched
	a.best("best_signal", 80, hour, false)
	if a.withdrawSignal(s.removed, s.d.SignalMin) || a.d.Best["best_signal"] != 80 {
		t.Fatal("real record touched")
	}
}

// One reading while the radio restarts can be the strong 5G part alone. It
// must not become a record, and a record an earlier version took from one is
// corrected once.
func TestASignalRecordNeedsTwoReadings(t *testing.T) {
	dir := t.TempDir()
	a := openAchievements(filepath.Join(dir, "achievements.json"))
	var got []int
	for _, v := range []int{72, 71, 92, 72, 80, 81, 0, 95, 79} {
		got = append(got, a.steady(v))
	}
	if want := []int{0, 71, 71, 72, 72, 80, 0, 0, 79}; !slices.Equal(got, want) {
		t.Errorf("steady scores %v, want %v", got, want)
	}

	at := time.Now().Add(-time.Hour).Truncate(time.Minute).Add(9 * time.Second)
	minutes := []SignalPoint{{T: at.Unix() - 9 - 60, Score: 75}, {T: at.Unix() - 9, Score: 74}}
	a.unlock("signal_75", at.Add(-time.Minute))
	a.unlock("signal_90", at)
	a.best("best_signal", 92, at, false)
	if m := a.singleReading(minutes); m != nil {
		t.Fatalf("a record of this version is questioned: %v", m)
	}
	a.d.Version = 1 // as written by 2026.12.6
	m := a.singleReading(minutes)
	if !a.withdrawSignal(m, minutes) {
		t.Fatal("the single reading stays a record")
	}
	if _, has := a.d.Unlocked["signal_90"]; has || a.d.Best["best_signal"] != 75 || len(a.d.Unlocked) != 1 {
		t.Errorf("record %v, medals %v", a.d.Best["best_signal"], a.d.Unlocked)
	}
	a.best("best_signal", 93, at, false) // a steady peak may well stand above the average
	if a.singleReading(minutes) != nil || a.d.Version != achVersion {
		t.Error("the correction runs only once")
	}
}

// A VPN's tunnel may take the default route, but the network below it counts.
func TestPickRouteLooksBelowAVPN(t *testing.T) {
	const modem = 19
	tunnel := device.Route{IfIndex: 40, Alias: "MNL", Effective: 5, Tunnel: true}
	mine, wifi := device.Route{IfIndex: modem, Alias: "Ethernet 13", Effective: 25}, device.Route{IfIndex: 7, Alias: "Wi-Fi", Effective: 50}
	for _, c := range []struct {
		name     string
		routes   []device.Route
		via      string
		viaModem bool
		fallback string
	}{
		{"none", nil, "", false, ""},
		{"modem first", []device.Route{mine, wifi}, "Ethernet 13", true, "Wi-Fi"},
		{"Wi-Fi first", []device.Route{wifi, mine}, "Wi-Fi", false, "Wi-Fi"},
		{"a VPN over the modem", []device.Route{tunnel, mine, wifi}, "Ethernet 13", true, "Wi-Fi"},
		{"a VPN over Wi-Fi", []device.Route{tunnel, wifi, mine}, "Wi-Fi", false, "Wi-Fi"},
		{"only the modem below", []device.Route{tunnel, mine}, "Ethernet 13", true, ""},
		{"only the VPN is visible", []device.Route{tunnel}, "MNL", false, "MNL"},
	} {
		via, viaModem, fallback := pickRoute(c.routes, modem)
		if via != c.via || viaModem != c.viaModem || fallback != c.fallback {
			t.Errorf("%s: %q %v %q, want %q %v %q", c.name, via, viaModem, fallback, c.via, c.viaModem, c.fallback)
		}
	}
}

// Connecting rewrites the list of data contexts; the pages must follow.
func TestDataContextsFollowTheConnection(t *testing.T) {
	e := &Engine{}
	e.snap.PDPDefs = []modem.PDPDefinition{{CID: 1, APN: "old"}}
	e.setPDP(modem.PDPInfo{Active: true, APN: "internet", Defs: []modem.PDPDefinition{{CID: 0, APN: "attach"}, {CID: 1, APN: "internet"}}})
	if d := e.snap.PDPDefs; len(d) != 2 || d[1].APN != "internet" {
		t.Errorf("contexts after connecting: %+v", d)
	}
	e.setPDP(modem.PDPInfo{}) // a failed read keeps what is known
	if d := e.snap.PDPDefs; len(d) != 2 {
		t.Errorf("contexts after a failed read: %+v", d)
	}
}
