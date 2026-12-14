package ai

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/engine"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/modem"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/usage"
)

// nodeList is the whole question tree. A node's parent is its id up to the
// last dot ("conn.auto.on" → "conn.auto"); top-level topics hang under
// "root". Children appear in the order listed here.
var nodeList = append(append(append([]*Node{}, nodesA...), nodesB...), glossaryNodes()...)

var nodesA = []*Node{
	{ID: "root", Kind: KindMenu, Icon: "✦", Label: T("Main menu", "Menu utama"), Answer: ansRoot, Dynamic: dynRoot},

	// ---------------------------------------------------------------- connection
	{ID: "conn", Kind: KindMenu, Icon: "🔌", Label: T("Connection", "Koneksi"), Answer: ansConn},
	{ID: "conn.status", Kind: KindInfo, Icon: "📡", Label: T("What's my connection status?", "Bagaimana status koneksi saya?"),
		Answer: func(t *turn) string { return statusText(t.a, t.s) }, Next: []string{"conn.internet", "sig.now", "data.usage"}},
	{ID: "conn.internet", Kind: KindInfo, Icon: "🌐", Label: T("Is the internet working through the modem?", "Apakah internet lewat modem berjalan?"),
		Answer: ansInternet, Next: []string{"fix.noint", "conn.route", "speed.light"}},
	{ID: "conn.connect", Kind: KindAction, Icon: "▶", Label: T("Connect now", "Sambungkan sekarang"),
		Answer: ansConnect, Visible: func(t *turn) bool { return t.s.State != engine.StateConnected }, Next: []string{"conn.internet", "sig.now"}},
	{ID: "conn.reconnect", Kind: KindAction, Icon: "🔄", Label: T("Reconnect (fresh registration)", "Sambung ulang (daftar ulang)"),
		Answer: ansReconnect, Next: []string{"conn.internet", "fix.drops"}},
	{ID: "conn.disconnect", Kind: KindAction, Icon: "⏹", Label: T("Disconnect", "Putuskan koneksi"),
		Answer: ansDisconnect, Visible: func(t *turn) bool { return t.s.State == engine.StateConnected }},
	{ID: "conn.auto", Kind: KindMenu, Icon: "🤖", Label: T("Auto-connect settings", "Pengaturan sambung otomatis"), Answer: ansAuto},
	{ID: "conn.auto.on", Kind: KindAction, Icon: "✅", Label: T("Turn auto-connect on", "Aktifkan sambung otomatis"),
		Answer: setAuto(true), Visible: func(t *turn) bool { return !t.e().Config().Get().AutoConnect }},
	{ID: "conn.auto.off", Kind: KindAction, Icon: "⏸", Label: T("Turn auto-connect off", "Matikan sambung otomatis"),
		Answer: setAuto(false), Visible: func(t *turn) bool { return t.e().Config().Get().AutoConnect }},
	{ID: "conn.route", Kind: KindMenu, Icon: "🛣", Label: T("Which connection does Windows use?", "Koneksi mana yang dipakai Windows?"), Answer: ansRoute},
	{ID: "conn.route.modem", Kind: KindAction, Icon: "📶", Label: T("Use the modem first", "Utamakan modem"), Answer: setRoute("modem"),
		Visible: func(t *turn) bool { return t.e().Config().Get().RoutePriority != "modem" }},
	{ID: "conn.route.auto", Kind: KindAction, Icon: "⚖", Label: T("Let Windows decide", "Biarkan Windows memilih"), Answer: setRoute("auto"),
		Visible: func(t *turn) bool { return t.e().Config().Get().RoutePriority != "auto" }},
	{ID: "conn.route.other", Kind: KindAction, Icon: "📡", Label: T("Wi-Fi/Ethernet first, modem as backup", "Utamakan Wi-Fi/Ethernet, modem cadangan"), Answer: setRoute("other"),
		Visible: func(t *turn) bool { return t.e().Config().Get().RoutePriority != "other" }},
	{ID: "conn.session", Kind: KindInfo, Icon: "⏱", Label: T("Details of the current session", "Detail sesi saat ini"),
		Answer: ansSession, Next: []string{"net.attach", "data.usage"}},
	{ID: "conn.history", Kind: KindInfo, Icon: "🗂", Label: T("Connection history & recoveries", "Riwayat koneksi & pemulihan"),
		Answer: ansConnHistory, Next: []string{"fix.drops", "sig.trend"}, Pages: []string{"stats"}},

	// ---------------------------------------------------------------- signal
	{ID: "sig", Kind: KindMenu, Icon: "📶", Label: T("Signal & radio", "Sinyal & radio"), Answer: ansSig},
	{ID: "sig.now", Kind: KindInfo, Icon: "📶", Label: T("How is my signal right now?", "Bagaimana sinyal saya sekarang?"),
		Answer: ansSignal, Next: []string{"sig.explain", "sig.improve", "sig.cells"}},
	{ID: "sig.explain", Kind: KindInfo, Icon: "🧮", Label: T("What do my signal numbers mean?", "Apa arti angka sinyal saya?"),
		Answer: ansExplain, Next: []string{"learn.rsrp", "learn.sinr", "learn.rsrq"}},
	{ID: "sig.cells", Kind: KindInfo, Icon: "🗼", Label: T("Which cell towers does the modem see?", "Sel/BTS mana yang terlihat modem?"),
		Answer: ansCells, Next: []string{"learn.pci", "net.bands"}, Pages: []string{"signal"}},
	{ID: "sig.ca", Kind: KindInfo, Icon: "🔗", Label: T("Is carrier aggregation (4G+) active?", "Apakah carrier aggregation (4G+) aktif?"),
		Answer: ansCA, Next: []string{"learn.ca", "speed.light"}},
	{ID: "sig.5g", Kind: KindMenu, Icon: "5️⃣", Label: T("5G mode (SA / NSA)", "Mode 5G (SA / NSA)"), Answer: ans5G},
	{ID: "sig.5g.auto", Kind: KindAction, Icon: "✨", Label: T("5G automatic (SA + NSA)", "5G otomatis (SA + NSA)"), Answer: set5G("auto"), Visible: fiveGNot("auto")},
	{ID: "sig.5g.nsa", Kind: KindAction, Icon: "⚓", Label: T("5G NSA only (4G anchor)", "Hanya 5G NSA (jangkar 4G)"), Answer: set5G("nsa"), Visible: fiveGNot("nsa")},
	{ID: "sig.5g.sa", Kind: KindAction, Icon: "🚀", Label: T("Prefer 5G SA (standalone)", "Utamakan 5G SA (standalone)"), Answer: set5G("sa"), Visible: fiveGNot("sa")},
	{ID: "sig.5g.lte", Kind: KindAction, Icon: "4️⃣", Label: T("No 5G (LTE only)", "Tanpa 5G (hanya LTE)"), Answer: set5G("lte"), Visible: fiveGNot("lte")},
	{ID: "sig.rrc", Kind: KindInfo, Icon: "🟢", Label: T("Is the radio link active (RRC)?", "Apakah link radio aktif (RRC)?"),
		Answer: ansRRC, Next: []string{"learn.rrc", "sig.5g", "learn.nsa"}},
	{ID: "sig.improve", Kind: KindGuide, Icon: "🧭", Label: T("How can I improve my signal?", "Bagaimana memperbaiki sinyal saya?"),
		Answer: ansImprove, Next: []string{"sig.5g", "net.mode", "sig.temp"}},
	{ID: "sig.trend", Kind: KindInfo, Icon: "📈", Label: T("Signal over the last 24 hours", "Sinyal dalam 24 jam terakhir"),
		Answer: ansTrend, Next: []string{"fix.drops", "sig.improve"}, Pages: []string{"stats"}},
	{ID: "sig.temp", Kind: KindInfo, Icon: "🌡", Label: T("Is the modem too hot?", "Apakah modem terlalu panas?"), Answer: ansTemp},

	// ---------------------------------------------------------------- data
	{ID: "data", Kind: KindMenu, Icon: "📊", Label: T("Data & quota", "Data & kuota"), Answer: ansData},
	{ID: "data.usage", Kind: KindInfo, Icon: "📊", Label: T("How much data have I used?", "Berapa kuota yang sudah terpakai?"),
		Answer: ansUsage, Next: []string{"data.forecast", "msg.balance", "data.top"}},
	{ID: "data.forecast", Kind: KindInfo, Icon: "🔮", Label: T("Will my data last until the cycle ends?", "Apakah kuota cukup sampai akhir siklus?"),
		Answer: ansForecast, Next: []string{"data.plan", "data.top"}},
	{ID: "data.plan", Kind: KindMenu, Icon: "📦", Label: T("Set my data plan", "Atur paket data saya"), Answer: ansPlan, Pages: []string{"usage"}},
	{ID: "data.plan.10", Kind: KindAction, Icon: "📦", Label: T("10 GB per cycle", "10 GB per siklus"), Answer: setPlan("10 GB")},
	{ID: "data.plan.25", Kind: KindAction, Icon: "📦", Label: T("25 GB per cycle", "25 GB per siklus"), Answer: setPlan("25 GB")},
	{ID: "data.plan.50", Kind: KindAction, Icon: "📦", Label: T("50 GB per cycle", "50 GB per siklus"), Answer: setPlan("50 GB")},
	{ID: "data.plan.100", Kind: KindAction, Icon: "📦", Label: T("100 GB per cycle", "100 GB per siklus"), Answer: setPlan("100 GB")},
	{ID: "data.plan.unlimited", Kind: KindAction, Icon: "♾", Label: T("Unlimited (monitor only)", "Tanpa batas (hanya pantau)"), Answer: setPlan("0")},
	{ID: "data.top", Kind: KindInfo, Icon: "📅", Label: T("Which days used the most data?", "Hari apa yang paling boros kuota?"),
		Answer: ansTop, Next: []string{"data.records", "data.forecast"}, Pages: []string{"usage"}},
	{ID: "data.limit", Kind: KindAction, Icon: "🚧", Label: T("Continue past the data limit (this cycle)", "Lanjutkan melewati batas kuota (siklus ini)"),
		Answer: ansLimit, Visible: func(t *turn) bool { return t.s.Usage.Blocked || t.s.Usage.Level == "exceeded" }},
	{ID: "data.records", Kind: KindInfo, Icon: "🏁", Label: T("My data records", "Rekor pemakaian data saya"),
		Answer: ansDataRecords, Next: []string{"ach.records", "data.top"}},

	// ---------------------------------------------------------------- speed
	{ID: "speed", Kind: KindMenu, Icon: "🚀", Label: T("Speed", "Kecepatan"), Answer: ansSpeed},
	{ID: "speed.light", Kind: KindAction, Icon: "⚡", Label: T("Run a quick speed test (~80 MB)", "Uji kecepatan cepat (~80 MB)"),
		Answer: runSpeed("light"), Next: []string{"speed.last", "speed.best"}},
	{ID: "speed.full", Kind: KindAction, Icon: "🏎", Label: T("Run a full speed test (~380 MB)", "Uji kecepatan lengkap (~380 MB)"),
		Answer: runSpeed("full"), Next: []string{"speed.last", "speed.best"}},
	{ID: "speed.last", Kind: KindInfo, Icon: "🧾", Label: T("Show my latest speed tests", "Tampilkan uji kecepatan terakhir"),
		Answer: ansSpeedLast, Next: []string{"speed.best", "speed.slow"}},
	{ID: "speed.slow", Kind: KindInfo, Icon: "🐢", Label: T("Why does the internet feel slow?", "Kenapa internet terasa lambat?"),
		Answer: ansSlow, Next: []string{"speed.cap", "sig.improve", "conn.route", "speed.light"}},
	{ID: "speed.cap", Kind: KindInfo, Icon: "🚧", Label: T("What speed does the network allow my SIM?", "Berapa kecepatan yang diizinkan jaringan untuk SIM saya?"),
		Answer: ansSpeedCap, Next: []string{"speed.light", "learn.fup", "data.forecast"}},
	{ID: "speed.best", Kind: KindInfo, Icon: "🏆", Label: T("My best speed records", "Rekor kecepatan terbaik saya"),
		Answer: ansSpeedBest, Next: []string{"ach.records", "speed.full"}},
}

// ----------------------------------------------------------------------------
// shared

func modemMissing(t *turn) string {
	if t.s.Port != "" {
		return ""
	}
	return F("The modem is not available to the app right now (status: %s). This answer needs the modem — see **Troubleshoot → Modem not detected**.",
		"Modem belum tersedia untuk aplikasi (status: %s). Jawaban ini memerlukan modem — lihat **Atasi masalah → Modem tidak terdeteksi**.", t.s.StateText)
}

func ansRoot(t *turn) string {
	// the live status and the discovery count are already on screen (top bar,
	// mission and explorer), so the greeting only says what Smart AI is
	return S("I'm your FM350 co-pilot. I read live data from the modem on this PC, so every answer is about your own connection — offline, no account needed.",
		"Saya kopilot FM350 Anda. Saya membaca data langsung dari modem di PC ini, jadi setiap jawaban membahas koneksi Anda sendiri — offline, tanpa akun.")
}

// dynRoot puts the questions behind current insights first.
func dynRoot(t *turn) []Option {
	var out []Option
	for _, in := range t.a.Insights() {
		if len(out) >= 3 {
			break
		}
		n, _ := resolveNode(in.Node)
		if n == nil || n.Param {
			continue
		}
		out = append(out, Option{ID: n.ID, Label: n.Label.String(), Icon: "💡", Kind: n.Kind, New: !t.a.prog.seen(n.ID)})
	}
	return out
}

// ----------------------------------------------------------------------------
// connection

func ansConn(t *turn) string {
	s := t.s
	line := S("Connection: ", "Koneksi: ") + s.StateText
	if s.State == engine.StateConnected {
		line += " • IP " + nzs(s.Net.IP, s.PDP.IP)
		if s.Session != nil {
			line += F(" • session %s", " • sesi %s", durText(time.Since(s.Session.Start)))
		}
	}
	return line + ".\n" + S("What would you like to know or do?", "Apa yang ingin Anda ketahui atau lakukan?")
}

func ansInternet(t *turn) string {
	s := t.s
	if s.State != engine.StateConnected {
		return F("The modem has no data connection right now (status: %s), so no traffic goes through it.",
			"Modem belum punya koneksi data (status: %s), jadi belum ada lalu lintas lewat modem.", s.StateText)
	}
	var b strings.Builder
	if s.Net.Internet {
		fmt.Fprintf(&b, S("✅ The internet works through the modem — latency %.0f ms", "✅ Internet lewat modem berjalan — latensi %.0f ms"), s.Net.LatencyMs)
	} else {
		b.WriteString(S("❌ The modem is connected but the internet does not answer", "❌ Modem terhubung tetapi internet tidak merespons"))
	}
	switch s.Net.CheckVia {
	case "dns":
		b.WriteString(S(" (checked via the operator's DNS — a VPN/firewall blocks direct tests through the modem)", " (dicek lewat DNS operator — VPN/firewall memblokir uji langsung lewat modem)"))
	case "system":
		b.WriteString(S(" (checked through Windows' own route — a VPN is active)", " (dicek lewat rute Windows — VPN aktif)"))
	case "modem":
		b.WriteString(S(" (tested directly through the modem)", " (diuji langsung lewat modem)"))
	}
	b.WriteString(".\n")
	if s.Net.ViaModem {
		b.WriteString(S("🛣 Windows sends its traffic through the modem.\n", "🛣 Windows mengirim lalu lintas lewat modem.\n"))
	} else if s.Net.DefaultVia != "" {
		fmt.Fprintf(&b, S("🛣 Windows uses %s for the internet; the modem is the backup.\n", "🛣 Windows memakai %s untuk internet; modem menjadi cadangan.\n"), s.Net.DefaultVia)
	}
	if s.Net.Fallback != "" && s.Net.ViaModem {
		fmt.Fprintf(&b, S("↪ Backup available: %s.\n", "↪ Cadangan tersedia: %s.\n"), s.Net.Fallback)
	}
	b.WriteString("IP " + nzs(s.Net.IP, s.PDP.IP))
	if s.PDP.IPv6 != "" {
		b.WriteString(" • IPv6 ✓")
	}
	if len(s.Net.DNS) > 0 {
		b.WriteString(" • DNS " + strings.Join(s.Net.DNS, ", "))
	}
	if !s.Net.LastCheck.IsZero() {
		b.WriteString(S(" • checked ", " • dicek ") + tglText(s.Net.LastCheck))
	}
	if !s.Net.Internet {
		b.WriteString("\n\n" + S("Try **Troubleshoot → Connected but no internet** for a step-by-step check.",
			"Coba **Atasi masalah → Terhubung tanpa internet** untuk pemeriksaan langkah demi langkah."))
	}
	return b.String()
}

func ansConnect(t *turn) string {
	s := t.s
	switch {
	case s.State == engine.StateConnected:
		return F("Already connected to %s (%s), IP %s. %s", "Sudah terhubung ke %s (%s), IP %s. %s", operatorName(s), techName(s), nzs(s.Net.IP, s.PDP.IP), internetLine(s))
	case s.State == engine.StateBlocked:
		return S("The data limit blocks the connection. Use **Data & quota → Continue past the data limit** to go on this cycle.",
			"Batas kuota memblokir koneksi. Pakai **Data & kuota → Lanjutkan melewati batas kuota** untuk tetap tersambung siklus ini.")
	case s.Port == "":
		return modemMissing(t)
	case !s.SIM.Ready:
		return F("The SIM is not ready (%s), so the modem cannot connect yet. See **SIM & eSIM → Is my SIM ready?**",
			"SIM belum siap (%s), jadi modem belum bisa tersambung. Lihat **SIM & eSIM → Apakah SIM saya siap?**", nzs(s.SIM.Status, "?"))
	}
	r := t.act("connect", nil)
	if s2 := t.e().Snapshot(); s2.State == engine.StateConnected {
		r += " " + internetLine(s2)
	}
	return r
}

func ansReconnect(t *turn) string {
	if m := modemMissing(t); m != "" {
		return m
	}
	t.act("reconnect", nil)
	return S("A reconnect re-registers on the network and renews the IP address — it fixes most stuck connections.",
		"Sambung ulang mendaftar ulang ke jaringan dan memperbarui alamat IP — memperbaiki sebagian besar koneksi macet.")
}

func ansDisconnect(t *turn) string {
	if t.s.State != engine.StateConnected {
		return F("Not connected right now (status: %s).", "Saat ini tidak terhubung (status: %s).", t.s.StateText)
	}
	t.act("disconnect", nil)
	return S("Disconnecting stops the modem data; auto-connect waits until you connect again.",
		"Memutus menghentikan data modem; sambung otomatis menunggu sampai Anda menyambung lagi.")
}

func ansAuto(t *turn) string {
	cfg := t.e().Config().Get()
	return F("Auto-connect is **%s**. When on, the background service connects as soon as Windows starts and reconnects by itself after a drop; the watchdog checks the internet every %d s.",
		"Sambung otomatis **%s**. Bila aktif, layanan latar belakang menyambung begitu Windows menyala dan menyambung ulang sendiri setelah terputus; watchdog mengecek internet tiap %d dtk.",
		onOff(cfg.AutoConnect), cfg.WatchdogSeconds)
}

func setAuto(on bool) func(t *turn) string {
	return func(t *turn) string {
		if t.e().Config().Get().AutoConnect == on {
			return F("Auto-connect is already %s.", "Sambung otomatis sudah %s.", onOff(on))
		}
		t.act("set_auto_connect", Args{"enabled": on})
		return ""
	}
}

func ansRoute(t *turn) string {
	cfg := t.e().Config().Get()
	s := t.s
	b := F("Route priority: **%s**.", "Prioritas rute: **%s**.", routeLabel(cfg.RoutePriority))
	if s.Net.DefaultVia != "" {
		if s.Net.ViaModem {
			b += S(" Windows sends its traffic through the modem right now.", " Saat ini Windows mengirim lalu lintas lewat modem.")
		} else {
			b += F(" Right now Windows uses %s.", " Saat ini Windows memakai %s.", s.Net.DefaultVia)
		}
	}
	b += "\n" + S("• Modem first: everything goes through the modem.\n• Windows decides: by its own interface metrics.\n• Wi-Fi/Ethernet first: the modem takes over only when the others drop.",
		"• Utamakan modem: semua lewat modem.\n• Windows memilih: berdasarkan metrik antarmuka.\n• Utamakan Wi-Fi/Ethernet: modem baru dipakai bila yang lain putus.")
	if !s.Elevated {
		b += "\n" + S("Note: changing the route needs the installed service.", "Catatan: mengubah rute memerlukan layanan yang terpasang.")
	}
	return b
}

func setRoute(p string) func(t *turn) string {
	return func(t *turn) string {
		if t.e().Config().Get().RoutePriority == p {
			return F("The route priority is already “%s”.", "Prioritas rute sudah “%s”.", routeLabel(p))
		}
		t.act("set_route_priority", Args{"priority": p})
		return ""
	}
}

func ansSession(t *turn) string {
	s := t.s
	if s.Session == nil || s.State != engine.StateConnected {
		return S("There is no active data session right now.", "Belum ada sesi data aktif saat ini.")
	}
	ss := s.Session
	var b strings.Builder
	fmt.Fprintf(&b, S("⏱ Started %s — running for %s.\n", "⏱ Dimulai %s — berjalan %s.\n"), tglText(ss.Start), durText(time.Since(ss.Start)))
	fmt.Fprintf(&b, S("⬇ %s received, ⬆ %s sent.\n", "⬇ %s diterima, ⬆ %s dikirim.\n"), usage.FormatBytes(int64(ss.Rx)), usage.FormatBytes(int64(ss.Tx)))
	b.WriteString("🌐 IP " + nzs(s.PDP.IP, s.Net.IP))
	if s.PDP.IPv6 != "" {
		b.WriteString(" • IPv6 " + s.PDP.IPv6)
	}
	b.WriteString("\n")
	if apn := nzs(s.PDP.APN, s.Operator.APN); apn != "" {
		b.WriteString("📶 APN " + apn)
		if s.PDP.NetAPN != "" && !strings.EqualFold(s.PDP.NetAPN, apn) {
			fmt.Fprintf(&b, S(" (the network reports %s)", " (jaringan melaporkan %s)"), s.PDP.NetAPN)
		}
		if s.PDP.PDPType != "" {
			b.WriteString(" • " + s.PDP.PDPType)
		}
		b.WriteString("\n")
	}
	if len(s.PDP.DNS) > 0 {
		b.WriteString(S("DNS from the operator: ", "DNS dari operator: ") + strings.Join(s.PDP.DNS, ", ") + "\n")
	}
	fmt.Fprintf(&b, S("Peak speed seen: ⬇ %s Mbps ⬆ %s Mbps.", "Kecepatan puncak: ⬇ %s Mbps ⬆ %s Mbps."), dec1(s.Rate.PeakRx*8/1e6), dec1(s.Rate.PeakTx*8/1e6))
	return b.String()
}

func ansConnHistory(t *turn) string {
	var b strings.Builder
	ss := t.e().UsageTracker().Sessions(5)
	if len(ss) == 0 {
		b.WriteString(S("No sessions recorded yet.\n", "Belum ada sesi tercatat.\n"))
	} else {
		b.WriteString(S("**Latest sessions:**\n", "**Sesi terakhir:**\n"))
		for _, x := range ss {
			end := x.End
			if end.IsZero() {
				end = time.Now()
			}
			fmt.Fprintf(&b, "• %s — %s, %s", tglText(x.Start), durText(end.Sub(x.Start)), usage.FormatBytes(int64(x.Rx+x.Tx)))
			if x.Tech != "" {
				b.WriteString(", " + x.Tech)
			}
			if !x.Reason.IsZero() {
				b.WriteString(" (" + x.Reason.String() + ")")
			}
			b.WriteString("\n")
		}
	}
	rec := t.e().RecoveryLog(5)
	if len(rec) == 0 {
		b.WriteString(S("No automatic recoveries were needed recently. 👍", "Belum ada pemulihan otomatis yang diperlukan. 👍"))
		return b.String()
	}
	b.WriteString(S("**Automatic recoveries:**\n", "**Pemulihan otomatis:**\n"))
	for _, r := range rec {
		mark := "✅"
		if !r.OK {
			mark = "❌"
		}
		fmt.Fprintf(&b, "%s %s — %s\n", mark, tglText(r.Time), r.Action)
	}
	return b.String()
}

// ----------------------------------------------------------------------------
// signal

func ansSig(t *turn) string {
	s := t.s
	if m := modemMissing(t); m != "" {
		return m
	}
	if s.Signal.Score == 0 {
		return S("No signal reading yet — the modem is still registering. Pick a question:", "Belum ada pembacaan sinyal — modem masih mendaftar. Pilih pertanyaan:")
	}
	return F("Signal %d/100 (%s) on %s%s. Pick a question:", "Sinyal %d/100 (%s) di %s%s. Pilih pertanyaan:",
		s.Signal.Score, qualityText(s.Signal.Quality), techName(s), signalBrief(s.Signal))
}

func ansSignal(t *turn) string {
	s := t.s
	sig := s.Signal
	if m := modemMissing(t); m != "" {
		return m
	}
	if !s.SIM.Ready {
		return F("The SIM is not ready (%s), so the modem is not registered on a network yet.", "SIM belum siap (%s), modem belum mendaftar ke jaringan.", nzs(s.SIM.Status, "?"))
	}
	var b strings.Builder
	fmt.Fprintf(&b, S("Network: %s, %s. Signal score %d/100 (%s).\n", "Jaringan: %s, %s. Skor sinyal %d/100 (%s).\n"),
		operatorName(s), nzs(sig.Tech, "?"), sig.Score, qualityText(sig.Quality))
	if c := sig.Serving; c != nil {
		if c.RSRP != nil {
			fmt.Fprintf(&b, S("• RSRP %.0f dBm — %s (signal strength)\n", "• RSRP %.0f dBm — %s (kekuatan sinyal)\n"), *c.RSRP, qualityText(modem.RsrpQuality(*c.RSRP)))
		}
		if c.SINR != nil {
			fmt.Fprintf(&b, S("• SINR %s dB — %s (clean from interference)\n", "• SINR %s dB — %s (bersih dari gangguan)\n"), dec1(*c.SINR), qualityText(modem.SinrQuality(*c.SINR)))
		}
		if c.RSRQ != nil {
			fmt.Fprintf(&b, S("• RSRQ %.0f dB — %s (quality/load)\n", "• RSRQ %.0f dB — %s (kualitas/kepadatan)\n"), *c.RSRQ, qualityText(modem.RsrqQuality(*c.RSRQ)))
		}
		if c.Band != "" {
			fmt.Fprintf(&b, "• Band %s, PCI %d, EARFCN %d\n", c.Band, c.PCI, c.ARFCN)
		}
	}
	if nr := sig.NR; nr != nil && nr.RSRP != nil {
		fmt.Fprintf(&b, "• 5G NR: RSRP %.0f dBm", *nr.RSRP)
		if nr.SINR != nil {
			fmt.Fprintf(&b, ", SINR %s dB", dec1(*nr.SINR))
		}
		if nr.Band != "" {
			b.WriteString(", " + nr.Band)
		}
		b.WriteString("\n")
	}
	if sig.CABands != "" {
		fmt.Fprintf(&b, S("• Carrier aggregation: %s (total %.0f MHz)\n", "• Carrier aggregation: %s (total %.0f MHz)\n"), sig.CABands, sig.TotalBWMHz)
	}
	if r := rrcSummary(s.RRC); r != "" {
		b.WriteString("• RRC: " + r + "\n")
	}
	b.WriteString(signalAdvice(sig))
	return b.String()
}

func ansExplain(t *turn) string {
	c := t.s.Signal.Serving
	if c == nil {
		c = &modem.Cell{}
	}
	var b strings.Builder
	b.WriteString(S("Three numbers describe your radio link:\n", "Tiga angka menggambarkan link radio Anda:\n"))
	fmt.Fprintf(&b, S("**RSRP** (strength) — yours: %s. Above −80 dBm is excellent, −80…−90 good, −90…−100 fair, below −100 weak (closer to 0 is better).\n",
		"**RSRP** (kekuatan) — milik Anda: %s. Di atas −80 dBm sangat baik, −80…−90 baik, −90…−100 cukup, di bawah −100 lemah (makin mendekati 0 makin baik).\n"), num(c.RSRP, "dBm"))
	fmt.Fprintf(&b, S("**SINR** (signal vs. noise) — yours: %s. Above 20 dB excellent, 13…20 good, 0…13 fair, below 0 weak. It decides the speed most.\n",
		"**SINR** (sinyal vs. gangguan) — milik Anda: %s. Di atas 20 dB sangat baik, 13…20 baik, 0…13 cukup, di bawah 0 lemah. Paling menentukan kecepatan.\n"), num(c.SINR, "dB"))
	fmt.Fprintf(&b, S("**RSRQ** (quality incl. load) — yours: %s. Above −10 dB excellent, −10…−15 good, −15…−20 fair, lower weak; it drops when the cell is busy.\n",
		"**RSRQ** (kualitas termasuk beban) — milik Anda: %s. Di atas −10 dB sangat baik, −10…−15 baik, −15…−20 cukup, di bawahnya lemah; turun saat sel sedang padat.\n"), num(c.RSRQ, "dB"))
	if t.s.Signal.Score > 0 {
		fmt.Fprintf(&b, S("Your overall score: %d/100.\n", "Skor keseluruhan Anda: %d/100.\n"), t.s.Signal.Score)
	}
	switch {
	case c.SINR != nil && *c.SINR < 3:
		b.WriteString(S("➡ The limiting factor is **interference** (low SINR): change the position or direction of the modem.", "➡ Faktor pembatasnya **gangguan** (SINR rendah): ubah posisi atau arah modem."))
	case c.RSRP != nil && *c.RSRP < -105:
		b.WriteString(S("➡ The limiting factor is **distance/obstacles** (weak RSRP): place the modem higher or near a window.", "➡ Faktor pembatasnya **jarak/penghalang** (RSRP lemah): letakkan modem lebih tinggi atau dekat jendela."))
	case c.RSRQ != nil && *c.RSRQ < -15 && c.RSRP != nil && *c.RSRP > -100:
		b.WriteString(S("➡ Strong signal but poor quality: the cell is **congested** — speed improves outside peak hours or on another band.", "➡ Sinyal kuat tetapi kualitas buruk: sel sedang **padat** — kecepatan membaik di luar jam sibuk atau di band lain."))
	}
	return b.String()
}

func ansCells(t *turn) string {
	if m := modemMissing(t); m != "" {
		return m
	}
	cells := append([]modem.Cell(nil), t.s.Signal.Cells...)
	sort.SliceStable(cells, func(i, j int) bool {
		if cells[i].Serving != cells[j].Serving {
			return cells[i].Serving
		}
		a, b := -999.0, -999.0
		if cells[i].RSRP != nil {
			a = *cells[i].RSRP
		}
		if cells[j].RSRP != nil {
			b = *cells[j].RSRP
		}
		return a > b
	})
	var b strings.Builder
	if len(cells) == 0 {
		b.WriteString(S("The modem reports no cell list right now.\n", "Modem belum melaporkan daftar sel saat ini.\n"))
	} else {
		b.WriteString(S("**Cells the modem sees** (⭐ = serving):\n", "**Sel yang terlihat modem** (⭐ = melayani):\n"))
		for i, c := range cells {
			if i >= 8 {
				fmt.Fprintf(&b, S("…and %d more.\n", "…dan %d lainnya.\n"), len(cells)-8)
				break
			}
			star := "•"
			if c.Serving {
				star = "⭐"
			}
			fmt.Fprintf(&b, "%s %s %s PCI %d (ARFCN %d) — RSRP %s", star, c.RAT, nzs(c.Band, "?"), c.PCI, c.ARFCN, num(c.RSRP, "dBm"))
			if c.SINR != nil {
				fmt.Fprintf(&b, ", SINR %s dB", dec1(*c.SINR))
			}
			b.WriteString("\n")
		}
	}
	if ch := t.e().CellLog(5); len(ch) > 0 {
		b.WriteString(S("**Recent cell changes:**\n", "**Pergantian sel terakhir:**\n"))
		for _, c := range ch {
			fmt.Fprintf(&b, "• %s — %s %s PCI %d", tglText(c.Time), c.Tech, c.Band, c.PCI)
			if c.CA != "" {
				b.WriteString(" (CA " + c.CA + ")")
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

func ansCA(t *turn) string {
	if m := modemMissing(t); m != "" {
		return m
	}
	sig := t.s.Signal
	if len(sig.CA) <= 1 {
		return S("Carrier aggregation is not active right now: the modem uses a single carrier. It switches on by itself when the operator schedules more carriers — usually during big downloads.",
			"Carrier aggregation sedang tidak aktif: modem memakai satu carrier. Ia aktif sendiri saat operator menjadwalkan carrier tambahan — biasanya saat mengunduh besar.")
	}
	var b strings.Builder
	fmt.Fprintf(&b, S("✅ Carrier aggregation is active: %d carriers, %.0f MHz in total (%s).\n", "✅ Carrier aggregation aktif: %d carrier, total %.0f MHz (%s).\n"), len(sig.CA), sig.TotalBWMHz, sig.CABands)
	for _, c := range sig.CA {
		up := ""
		if c.Upload {
			up = S(", upload", ", unggah")
		}
		fmt.Fprintf(&b, "• %s — %s %s, %.0f MHz, PCI %d%s\n", c.Name, c.RAT, c.Band, c.DLBandwidth, c.PCI, up)
	}
	b.WriteString(S("More carriers = more bandwidth = higher peak speed.", "Lebih banyak carrier = bandwidth lebih besar = kecepatan puncak lebih tinggi."))
	return b.String()
}

func fiveGNot(mode string) func(t *turn) bool {
	return func(t *turn) bool { return t.s.FiveG == nil || t.s.FiveG.Mode != mode }
}

// fiveGArch tells NSA from SA using the RRC links (+CSCON core network).
func fiveGArch(s engine.Snapshot) string {
	if s.RRC == nil {
		return ""
	}
	nr, core := false, ""
	for _, l := range s.RRC.Links {
		if l.RAT == "NR" {
			nr = true
		}
		if l.CoreName != "" {
			core = l.CoreName
		}
	}
	switch {
	case nr && core == "5GC":
		return S("Right now: **5G SA** (NR on the 5G core).", "Saat ini: **5G SA** (NR di inti 5G).")
	case nr:
		return S("Right now: **5G NSA** (NR together with LTE on the EPC core).", "Saat ini: **5G NSA** (NR bersama LTE di inti EPC).")
	case core != "" && strings.Contains(s.Signal.Tech, "5G"):
		return S("Right now: **5G NSA**, resting on its 4G anchor — the network adds the 5G carrier when data flows.",
			"Saat ini: **5G NSA**, bertumpu pada jangkar 4G — jaringan menambahkan carrier 5G saat data mengalir.")
	case core != "":
		return S("Right now: 4G only (no NR link).", "Saat ini: hanya 4G (tanpa link NR).")
	}
	return ""
}

func ans5G(t *turn) string {
	if m := modemMissing(t); m != "" {
		return m
	}
	var b strings.Builder
	if fg := t.s.FiveG; fg == nil {
		b.WriteString(S("The 5G option has not been read yet.", "Opsi 5G belum terbaca."))
	} else {
		fmt.Fprintf(&b, S("5G mode: **%s** (+E5GOPT=%d).", "Mode 5G: **%s** (+E5GOPT=%d)."), fiveGLabel(fg.Mode), fg.Value)
	}
	if arch := fiveGArch(t.s); arch != "" {
		b.WriteString("\n" + arch)
	}
	b.WriteString("\n" + S("NSA uses 4G as the anchor (what most Indonesian operators run today); SA is pure 5G on a 5G core and needs operator support. Automatic lets the modem use both.",
		"NSA memakai 4G sebagai jangkar (umum di operator Indonesia saat ini); SA adalah 5G murni di inti 5G dan butuh dukungan operator. Otomatis membiarkan modem memakai keduanya."))
	return b.String()
}

func set5G(mode string) func(t *turn) string {
	return func(t *turn) string {
		if m := modemMissing(t); m != "" {
			return m
		}
		if fg := t.s.FiveG; fg != nil && fg.Mode == mode {
			return F("The 5G mode is already “%s”.", "Mode 5G sudah “%s”.", fiveGLabel(mode))
		}
		t.act("set_5g_mode", Args{"mode": mode})
		switch mode {
		case "sa":
			return S("SA works only where the operator runs a 5G core; elsewhere the modem falls back to NSA/LTE by itself.", "SA hanya bekerja bila operator punya inti 5G; di tempat lain modem kembali ke NSA/LTE sendiri.")
		case "lte":
			return S("Without 5G the speed is limited to 4G+, but the link can be steadier where 5G is weak.", "Tanpa 5G kecepatan terbatas pada 4G+, tetapi link bisa lebih stabil di tempat 5G lemah.")
		}
		return ""
	}
}

func ansRRC(t *turn) string {
	if m := modemMissing(t); m != "" {
		return m
	}
	r := t.s.RRC
	if r == nil {
		if s2, err := t.e().RadioDetails(); err == nil {
			t.s, r = s2, s2.RRC
		}
	}
	if r == nil || len(r.Links) == 0 {
		return S("The RRC state is not available yet — try again in a few seconds.", "Status RRC belum tersedia — coba lagi beberapa detik lagi.")
	}
	var b strings.Builder
	if r.Connected {
		b.WriteString(S("🟢 The radio link is **active (RRC connected)** — data is flowing or just flowed.\n", "🟢 Link radio **aktif (RRC terhubung)** — data sedang atau baru saja mengalir.\n"))
	} else {
		b.WriteString(S("⚪ The radio link is **idle** — the modem is camped on the cell and wakes up instantly when data is needed (saves power).\n",
			"⚪ Link radio **siaga** — modem menempel di sel dan langsung aktif saat ada data (hemat daya).\n"))
	}
	for _, l := range r.Links {
		st := S("idle", "siaga")
		if l.Connected {
			st = S("connected", "terhubung")
		}
		fmt.Fprintf(&b, "• %s — %s", nzs(l.RAT, "?"), st)
		if l.CoreName != "" {
			fmt.Fprintf(&b, S(", core %s", ", inti %s"), l.CoreName)
		}
		b.WriteString("\n")
	}
	if arch := fiveGArch(t.s); arch != "" {
		b.WriteString(arch + "\n")
	}
	b.WriteString(S("RRC (Radio Resource Control) is the signalling link between the modem and the tower. Switching between idle and connected many times a minute is normal.",
		"RRC (Radio Resource Control) adalah link sinyal antara modem dan BTS. Berpindah antara siaga dan terhubung berkali-kali per menit itu normal."))
	return b.String()
}

func ansImprove(t *turn) string {
	var b strings.Builder
	if adv := signalAdvice(t.s.Signal); adv != "" && t.s.Signal.Score > 0 {
		b.WriteString(S("**For your current values:** ", "**Untuk nilai Anda saat ini:** ") + adv + "\n\n")
	}
	b.WriteString(S("**Tips that work:**\n1. Put the modem high and near a window facing the tower (try different sides of the room).\n2. Use a 1–2 m USB extension cable so the modem sits away from the laptop's interference and can be placed better.\n3. Avoid unpowered USB hubs; use a USB 3 port directly.\n4. Keep it cool — heat makes the modem slow down.\n5. If 5G keeps coming and going, try **5G mode → NSA only** or 4G only, then compare with a speed test.\n6. A band lock helps only if one band is clearly better; return to automatic when unsure.",
		"**Tips yang terbukti:**\n1. Letakkan modem tinggi dan dekat jendela yang menghadap BTS (coba sisi ruangan berbeda).\n2. Pakai kabel USB ekstensi 1–2 m agar modem jauh dari gangguan laptop dan bisa diposisikan lebih baik.\n3. Hindari hub USB tanpa daya; pakai port USB 3 langsung.\n4. Jaga tetap sejuk — panas membuat modem memperlambat diri.\n5. Bila 5G sering hilang-timbul, coba **Mode 5G → Hanya NSA** atau 4G saja, lalu bandingkan dengan uji kecepatan.\n6. Kunci band hanya membantu bila satu band jelas lebih baik; kembali ke otomatis bila ragu."))
	return b.String()
}

func ansTrend(t *turn) string {
	h := t.e().History("24h")
	if len(h.Signal) == 0 {
		return S("No signal history yet — it builds up while the service runs.", "Belum ada riwayat sinyal — riwayat terkumpul selama layanan berjalan.")
	}
	var score, rsrp, sinr, lat, loss []float64
	techs := map[string]int{}
	for _, p := range h.Signal {
		score = append(score, float64(p.Score))
		if p.RSRP != nil {
			rsrp = append(rsrp, *p.RSRP)
		}
		if p.SINR != nil {
			sinr = append(sinr, *p.SINR)
		}
		if p.Tech != "" {
			techs[p.Tech]++
		}
	}
	for _, p := range h.Latency {
		if p.Ms > 0 {
			lat = append(lat, p.Ms)
		}
		loss = append(loss, p.Loss*100)
	}
	sc := statOf(score)
	var b strings.Builder
	fmt.Fprintf(&b, S("**Last 24 hours** (%d samples):\n", "**24 jam terakhir** (%d sampel):\n"), sc.n)
	fmt.Fprintf(&b, S("• Score: average %.0f, lowest %.0f, highest %.0f\n", "• Skor: rata-rata %.0f, terendah %.0f, tertinggi %.0f\n"), sc.avg, sc.min, sc.max)
	if st := statOf(rsrp); st.n > 0 {
		fmt.Fprintf(&b, S("• RSRP: average %.0f dBm (%.0f…%.0f)\n", "• RSRP: rata-rata %.0f dBm (%.0f…%.0f)\n"), st.avg, st.min, st.max)
	}
	if st := statOf(sinr); st.n > 0 {
		fmt.Fprintf(&b, S("• SINR: average %s dB (%s…%s)\n", "• SINR: rata-rata %s dB (%s…%s)\n"), dec1(st.avg), dec1(st.min), dec1(st.max))
	}
	if len(techs) > 0 {
		type kv struct {
			k string
			v int
		}
		var tl []kv
		for k, v := range techs {
			tl = append(tl, kv{k, v})
		}
		sort.Slice(tl, func(i, j int) bool { return tl[i].v > tl[j].v })
		var p []string
		for _, x := range tl {
			p = append(p, fmt.Sprintf("%s %.0f%%", x.k, 100*float64(x.v)/float64(len(h.Signal))))
		}
		b.WriteString(S("• Technology: ", "• Teknologi: ") + strings.Join(p, ", ") + "\n")
	}
	if st := statOf(lat); st.n > 0 {
		fmt.Fprintf(&b, S("• Latency: average %.0f ms", "• Latensi: rata-rata %.0f ms"), st.avg)
		if l := statOf(loss); l.n > 0 {
			fmt.Fprintf(&b, S(", failed checks %s%%", ", cek gagal %s%%"), dec1(l.avg))
		}
		b.WriteString("\n")
	}
	if sc.max-sc.min > 40 {
		b.WriteString(S("➡ Big swings: the signal is unstable (people/objects moving, weather, or the modem switching cells).", "➡ Naik-turun besar: sinyal tidak stabil (orang/benda bergerak, cuaca, atau modem berganti sel)."))
	} else {
		b.WriteString(S("➡ The signal was fairly steady.", "➡ Sinyal cukup stabil."))
	}
	return b.String()
}

func ansTemp(t *turn) string {
	if t.s.Signal.Temperature == nil {
		return S("The modem temperature has not been read yet.", "Suhu modem belum terbaca.")
	}
	v := *t.s.Signal.Temperature
	warn := t.e().Config().Get().TempWarnCelsius
	switch {
	case v >= warn:
		return F("🔥 %.0f °C — hot. 5G modems slow themselves down to protect the hardware. Give it airflow, keep it out of the sun and away from the laptop's exhaust; a USB extension cable or a small fan helps. (Warning level %.0f °C.)",
			"🔥 %.0f °C — panas. Modem 5G memperlambat diri untuk melindungi perangkat. Beri aliran udara, jauhkan dari matahari dan hembusan panas laptop; kabel USB ekstensi atau kipas kecil membantu. (Batas peringatan %.0f °C.)", v, warn)
	case v >= warn-10:
		return F("🌡 %.0f °C — warm but safe (warning at %.0f °C).", "🌡 %.0f °C — hangat tetapi aman (peringatan pada %.0f °C).", v, warn)
	}
	return F("❄ %.0f °C — normal (warning at %.0f °C).", "❄ %.0f °C — normal (peringatan pada %.0f °C).", v, warn)
}

// ----------------------------------------------------------------------------
// data

func ansData(t *turn) string {
	return "📊 " + usageLine(t.s.Usage, t.e().Config().Get().Plan) + "."
}

func ansUsage(t *turn) string {
	cfg := t.e().Config().Get()
	u := t.e().UsageTracker().Evaluate(cfg.Plan)
	var b strings.Builder
	b.WriteString("📊 " + usageLine(u, cfg.Plan) + ".\n")
	if cfg.Plan.Enabled && u.Limit > 0 {
		if u.DailyBudget > 0 {
			fmt.Fprintf(&b, S("To last until the cycle ends, use at most about %s per day.\n", "Agar cukup sampai akhir siklus, gunakan maksimal ±%s per hari.\n"), usage.FormatBytes(u.DailyBudget))
		}
		if u.ExhaustAt != "" {
			fmt.Fprintf(&b, S("At %s/day the data is forecast to run out on %s.\n", "Dengan rata-rata %s/hari, kuota diperkirakan habis pada %s.\n"), usage.FormatBytes(u.AvgPerDay), dayText(u.ExhaustAt))
		}
	} else {
		b.WriteString(S("No data limit set — use **Set my data plan** so I can warn you before it runs out.\n", "Batas kuota belum diatur — pakai **Atur paket data saya** agar saya bisa memperingatkan sebelum habis.\n"))
	}
	fmt.Fprintf(&b, S("This month: %s. Total since %s: %s.", "Bulan ini: %s. Total sejak %s: %s."),
		usage.FormatBytes(int64(u.Month.Total())), dayText(u.Since), usage.FormatBytes(int64(u.Total.Total())))
	b.WriteString("\n" + S("Note: the app counts the modem's traffic itself; the operator's official balance is under **SMS & balance → Check balance & quota**.",
		"Catatan: aplikasi menghitung lalu lintas modem sendiri; sisa resmi dari operator ada di **SMS & pulsa → Cek pulsa & kuota**."))
	return b.String()
}

func ansForecast(t *turn) string {
	cfg := t.e().Config().Get()
	u := t.s.Usage
	if !cfg.Plan.Enabled || u.Limit <= 0 {
		return S("A forecast needs your data limit. Set it under **Set my data plan** (e.g. 50 GB per month).", "Prakiraan memerlukan batas kuota. Atur di **Atur paket data saya** (mis. 50 GB per bulan).")
	}
	var b strings.Builder
	fmt.Fprintf(&b, S("Cycle %s → %s: %.0f%% of the time passed, %.0f%% of the data used.\n", "Siklus %s → %s: %.0f%% waktu berlalu, %.0f%% kuota terpakai.\n"),
		dayText(u.Cycle.Start.Format("2006-01-02")), dayText(u.Cycle.End.AddDate(0, 0, -1).Format("2006-01-02")), u.ElapsedPct, u.Percent)
	fmt.Fprintf(&b, S("Average so far %s/day → forecast at the end: %s of %s.\n", "Rata-rata sejauh ini %s/hari → prakiraan di akhir: %s dari %s.\n"),
		usage.FormatBytes(u.AvgPerDay), usage.FormatBytes(u.Projected), usage.FormatBytes(u.Limit))
	if u.ExhaustAt != "" {
		fmt.Fprintf(&b, S("⚠️ At this pace the data runs out on %s — keep to about %s/day.", "⚠️ Dengan laju ini kuota habis pada %s — batasi sekitar %s/hari."), dayText(u.ExhaustAt), usage.FormatBytes(u.DailyBudget))
	} else {
		fmt.Fprintf(&b, S("✅ At this pace the data lasts until the cycle ends (budget %s/day).", "✅ Dengan laju ini kuota cukup sampai akhir siklus (anggaran %s/hari)."), usage.FormatBytes(u.DailyBudget))
	}
	if u.DailyLimit > 0 {
		fmt.Fprintf(&b, S("\nToday: %s of the daily limit %s (%.0f%%).", "\nHari ini: %s dari batas harian %s (%.0f%%)."), usage.FormatBytes(int64(u.Today.Total())), usage.FormatBytes(u.DailyLimit), u.DailyPercent)
	}
	return b.String()
}

func actionLabel(a string) string {
	if a == "disconnect" {
		return S("disconnect", "putuskan")
	}
	return S("notify only", "hanya beri tahu")
}

func ansPlan(t *turn) string {
	p := t.e().Config().Get().Plan
	if !p.Enabled || p.LimitBytes == 0 {
		return S("No data limit is set — the app only counts usage. Pick your package size below (monthly, starting on day 1 unless you set another day). Fine-tune everything on the Data page.",
			"Batas kuota belum diatur — aplikasi hanya menghitung pemakaian. Pilih besar paket di bawah (bulanan, mulai tanggal 1 kecuali Anda mengatur tanggal lain). Atur detailnya di halaman Kuota.")
	}
	return F("Current plan: %s %s, cycle starts on day %d, when used up: %s. Pick a new size below or fine-tune on the Data page.",
		"Paket saat ini: %s %s, siklus mulai tanggal %d, saat habis: %s. Pilih besar baru di bawah atau atur detailnya di halaman Kuota.",
		usage.FormatBytes(p.LimitBytes), periodLabel(p.Period), max(p.CycleStartDay, 1), actionLabel(p.Action))
}

func setPlan(limit string) func(t *turn) string {
	return func(t *turn) string {
		p := t.e().Config().Get().Plan
		args := Args{"limit": limit, "period": "monthly"}
		if p.Period == "weekly" || p.Period == "daily" {
			args["period"] = p.Period
		}
		if p.CycleStartDay >= 1 {
			args["start_day"] = float64(p.CycleStartDay)
		}
		t.act("set_data_plan", args)
		return ""
	}
}

func ansTop(t *turn) string {
	tr := t.e().UsageTracker()
	days := tr.Daily(30)
	top := topDays(days, 5)
	if len(top) == 0 {
		return S("No usage recorded in the last 30 days.", "Belum ada pemakaian tercatat dalam 30 hari terakhir.")
	}
	var total uint64
	active := 0
	for _, d := range days {
		if d.Rx+d.Tx > 0 {
			total += d.Rx + d.Tx
			active++
		}
	}
	var b strings.Builder
	b.WriteString(S("**Busiest days (last 30 days):**\n", "**Hari paling boros (30 hari terakhir):**\n"))
	for _, d := range top {
		fmt.Fprintf(&b, "• %s — %s\n", dayText(d.Label), usage.FormatBytes(int64(d.Rx+d.Tx)))
	}
	if active > 0 {
		fmt.Fprintf(&b, S("Average on active days: %s.\n", "Rata-rata pada hari aktif: %s.\n"), usage.FormatBytes(int64(total)/int64(active)))
	}
	var ms []string
	first := tr.Records().Since.Local().Format("2006-01")
	for _, m := range tr.Monthly(3) {
		if m.Label >= first { // nothing is known about the months before
			ms = append(ms, dayText(m.Label)+" "+usage.FormatBytes(int64(m.Rx+m.Tx)))
		}
	}
	b.WriteString(S("**Last months:** ", "**Bulan terakhir:** ") + strings.Join(ms, " • "))
	return b.String()
}

func ansLimit(t *turn) string {
	u := t.s.Usage
	if !u.Blocked {
		if u.Limit > 0 {
			return F("Nothing is blocked: %.0f%% of your limit is used. If the limit is reached and the plan action is “disconnect”, you can continue from here.",
				"Tidak ada yang diblokir: %.0f%% batas Anda terpakai. Bila batas tercapai dan tindakan paket “putuskan”, Anda bisa melanjutkan dari sini.", u.Percent)
		}
		return S("Nothing is blocked — no data limit is set.", "Tidak ada yang diblokir — batas kuota belum diatur.")
	}
	t.act("usage_override", nil)
	return S("This cycle's data limit is reached and the plan disconnects the modem. You can continue anyway — the counter keeps running and the limit applies again next cycle.",
		"Batas kuota siklus ini tercapai dan paket memutus modem. Anda tetap bisa melanjutkan — penghitung terus berjalan dan batas berlaku lagi di siklus berikutnya.")
}

func ansDataRecords(t *turn) string {
	r := t.e().UsageTracker().Records()
	if r.Total.Total() == 0 {
		return S("No records yet — they appear as you use the modem.", "Belum ada rekor — rekor muncul seiring pemakaian modem.")
	}
	var b strings.Builder
	since := "–"
	if !r.Since.IsZero() {
		since = dayText(r.Since.Local().Format("2006-01-02"))
	}
	fmt.Fprintf(&b, S("🏁 Total through the modem: %s since %s (%s, %s).\n", "🏁 Total lewat modem: %s sejak %s (%s, %s).\n"),
		usage.FormatBytes(int64(r.Total.Total())), since, counted(r.ActiveDays, "active day", "active days", "hari aktif"), counted(r.Sessions, "session", "sessions", "sesi"))
	if r.BestDay != "" {
		fmt.Fprintf(&b, S("📅 Busiest day: %s — %s\n", "📅 Hari terboros: %s — %s\n"), dayText(r.BestDay), usage.FormatBytes(int64(r.BestDayBytes)))
	}
	if r.BestMonth != "" {
		fmt.Fprintf(&b, S("🗓 Busiest month: %s — %s\n", "🗓 Bulan terboros: %s — %s\n"), dayText(r.BestMonth), usage.FormatBytes(int64(r.BestMonthBytes)))
	}
	if r.LongestSessionS > 0 {
		fmt.Fprintf(&b, S("⏱ Longest session: %s (%s)\n", "⏱ Sesi terlama: %s (%s)\n"), durText(time.Duration(r.LongestSessionS)*time.Second), tglText(r.LongestSessionAt))
	}
	if r.BiggestSession > 0 {
		fmt.Fprintf(&b, S("📦 Biggest session: %s\n", "📦 Sesi terbesar: %s\n"), usage.FormatBytes(int64(r.BiggestSession)))
	}
	return b.String()
}

// ----------------------------------------------------------------------------
// speed

func ansSpeed(t *turn) string {
	s := t.s
	b := F("Live: ⬇ %s Mbps ⬆ %s Mbps.", "Saat ini: ⬇ %s Mbps ⬆ %s Mbps.", dec1(s.Rate.RxBps*8/1e6), dec1(s.Rate.TxBps*8/1e6))
	if tests := t.e().SpeedTests(1); len(tests) > 0 && tests[0].Error == "" {
		r := tests[0]
		b += F(" Last test (%s): ⬇ %s ⬆ %s Mbps, ping %.0f ms.", " Uji terakhir (%s): ⬇ %s ⬆ %s Mbps, ping %.0f ms.", tglText(r.Time), dec1(r.DownMbps), dec1(r.UpMbps), r.PingMs)
	}
	return b
}

func runSpeed(mode string) func(t *turn) string {
	return func(t *turn) string {
		s := t.s
		if s.State != engine.StateConnected {
			return F("A speed test needs the modem connected. Status: %s.", "Uji kecepatan memerlukan modem terhubung. Status: %s.", s.StateText)
		}
		if s.SpeedTest != nil {
			return S("A speed test is already running — the result appears on the dashboard in a moment.", "Uji kecepatan sedang berjalan — hasilnya segera muncul di dasbor.")
		}
		t.act("run_speed_test", Args{"mode": mode})
		if mode == "full" {
			return S("The full test measures the maximum: about 12 s download and 10 s upload over several connections.", "Uji lengkap mengukur kecepatan maksimum: sekitar 12 dtk unduh dan 10 dtk unggah dengan beberapa koneksi.")
		}
		return S("The quick test is shorter and uses less data — good for a regular check.", "Uji cepat lebih singkat dan hemat kuota — cocok untuk pemeriksaan rutin.")
	}
}

func ansSpeedLast(t *turn) string {
	tests := t.e().SpeedTests(5)
	if len(tests) == 0 {
		return S("No speed tests yet. Run a quick one from this menu.", "Belum ada uji kecepatan. Jalankan uji cepat dari menu ini.")
	}
	var b strings.Builder
	b.WriteString(S("**Latest speed tests:**\n", "**Uji kecepatan terakhir:**\n"))
	for _, r := range tests {
		if r.Error != "" {
			fmt.Fprintf(&b, S("• %s — failed: %s\n", "• %s — gagal: %s\n"), tglText(r.Time), r.Error)
			continue
		}
		fmt.Fprintf(&b, "• %s — ⬇ %s Mbps ⬆ %s Mbps, ping %.0f ms (%s", tglText(r.Time), dec1(r.DownMbps), dec1(r.UpMbps), r.PingMs, nzs(r.Tech, "?"))
		if r.Band != "" {
			b.WriteString(" " + r.Band)
		}
		b.WriteString(", " + map[bool]string{true: S("full", "lengkap"), false: S("quick", "cepat")}[r.Mode == "full"] + ")\n")
	}
	return b.String()
}

func ansSpeedBest(t *turn) string {
	r := t.e().Achievements().Records
	if r.SpeedTests == 0 && r.BestDownMbps == 0 {
		return S("No speed records yet — run a speed test to set the first one.", "Belum ada rekor kecepatan — jalankan uji kecepatan untuk membuat rekor pertama.")
	}
	var b strings.Builder
	fmt.Fprintf(&b, S("🏆 Best download: %s Mbps (%s)\n", "🏆 Unduh terbaik: %s Mbps (%s)\n"), dec1(r.BestDownMbps), tglText(r.BestDownAt))
	fmt.Fprintf(&b, S("⬆ Best upload: %s Mbps\n", "⬆ Unggah terbaik: %s Mbps\n"), dec1(r.BestUpMbps))
	if r.BestPingMs > 0 {
		fmt.Fprintf(&b, S("⚡ Best ping: %.0f ms\n", "⚡ Ping terbaik: %.0f ms\n"), r.BestPingMs)
	}
	if r.BestSignal > 0 {
		fmt.Fprintf(&b, S("📶 Best signal score: %d/100 (%s)\n", "📶 Skor sinyal terbaik: %d/100 (%s)\n"), r.BestSignal, tglText(r.BestSignalAt))
	}
	if r.BestCarriers > 1 {
		fmt.Fprintf(&b, S("🔗 Most carriers aggregated: %d\n", "🔗 Carrier teragregasi terbanyak: %d\n"), r.BestCarriers)
	}
	fmt.Fprintf(&b, S("Speed tests run: %d.", "Uji kecepatan dijalankan: %d."), r.SpeedTests)
	return b.String()
}

// ansSpeedCap reads the QoS the network granted to the data connection (QCI
// and AMBR) — the ceiling the operator sets for the SIM — and compares it
// with the last speed test.
func ansSpeedCap(t *turn) string {
	if m := modemMissing(t); m != "" {
		return m
	}
	q, err := t.e().NetworkQoS()
	if err != nil {
		return S("The network's speed grant cannot be read right now: ", "Batas kecepatan dari jaringan belum bisa dibaca: ") + err.Error()
	}
	var b strings.Builder
	if q.QCI > 0 {
		fmt.Fprintf(&b, S("The network serves this connection as QoS class %d — %s.\n", "Jaringan melayani koneksi ini sebagai kelas QoS %d — %s.\n"), q.QCI, modem.QCIText(q.QCI))
	}
	if q.DLAMBR <= 0 && q.ULAMBR <= 0 {
		b.WriteString(S("The network states no speed ceiling (AMBR) for this connection, so only the radio and the cell load limit the speed.",
			"Jaringan tidak menyebut batas kecepatan (AMBR) untuk koneksi ini, jadi hanya radio dan beban sel yang membatasi kecepatan."))
		return b.String()
	}
	fmt.Fprintf(&b, S("🚧 **Speed ceiling (AMBR): %s down / %s up** — the most the operator lets this SIM use, however good the signal.\n",
		"🚧 **Batas kecepatan (AMBR): %s unduh / %s unggah** — maksimum yang diizinkan operator untuk SIM ini, sebagus apa pun sinyalnya.\n"),
		modem.KbpsText(q.DLAMBR), modem.KbpsText(q.ULAMBR))
	if q.DLAMBR > 0 && q.DLAMBR < 2000 {
		b.WriteString(S("⚠️ A ceiling this low usually means the fair-usage policy (FUP) slowed the SIM down or the package is used up — check the quota with the operator.\n",
			"⚠️ Batas serendah ini biasanya berarti kebijakan pemakaian wajar (FUP) memperlambat SIM atau paket habis — cek kuota ke operator.\n"))
	}
	st := t.e().SpeedTests(1)
	if len(st) == 0 || st[0].DownMbps <= 0 || q.DLAMBR <= 0 {
		b.WriteString(S("Run a speed test to see how close the connection gets to it.", "Jalankan uji kecepatan untuk melihat seberapa dekat koneksi dengan batas itu."))
		return b.String()
	}
	r := st[0]
	pct := r.DownMbps / (float64(q.DLAMBR) / 1000) * 100
	if pct >= 80 {
		fmt.Fprintf(&b, S("Your last speed test (%s Mbps, %s) reached %.0f%% of it — the ceiling limits you, not the signal.",
			"Uji kecepatan terakhir (%s Mbps, %s) mencapai %.0f%% darinya — batas inilah yang membatasi, bukan sinyal."), dec1(r.DownMbps), tglText(r.Time), pct)
	} else {
		fmt.Fprintf(&b, S("Your last speed test (%s Mbps, %s) used %.0f%% of it — the radio (signal, cell load) limits you, not the plan.",
			"Uji kecepatan terakhir (%s Mbps, %s) memakai %.0f%% darinya — yang membatasi adalah radio (sinyal, beban sel), bukan paket."), dec1(r.DownMbps), tglText(r.Time), pct)
	}
	return b.String()
}

// ansSlow explains why a working connection may feel slow: it reads what the
// modem and Windows report right now and ranks the likely causes.
func ansSlow(t *turn) string {
	s := t.s
	if s.State != engine.StateConnected {
		return F("The modem is not connected (status: %s) — connect first, then I can analyse the speed.", "Modem belum terhubung (status: %s) — sambungkan dulu, lalu saya bisa menganalisis kecepatan.", s.StateText)
	}
	cfg := t.e().Config().Get()
	sig := s.Signal
	var b strings.Builder
	var causes []string
	b.WriteString(S("**Speed analysis:**\n", "**Analisis kecepatan:**\n"))

	if !s.Net.ViaModem && s.Net.DefaultVia != "" {
		fmt.Fprintf(&b, S("⚠️ Windows sends its traffic through **%s**, not the modem — the speed you feel is %s's.\n", "⚠️ Windows mengirim lalu lintas lewat **%s**, bukan modem — kecepatan yang terasa adalah kecepatan %s.\n"), s.Net.DefaultVia, s.Net.DefaultVia)
		causes = append(causes, F("traffic goes through %s; choose **Use the modem first** under Connection", "lalu lintas lewat %s; pilih **Utamakan modem** di menu Koneksi", s.Net.DefaultVia))
	} else if s.Net.ViaModem {
		b.WriteString(S("✅ Windows traffic goes through the modem.\n", "✅ Lalu lintas Windows melewati modem.\n"))
	}

	line := F("Signal %d/100 (%s)", "Sinyal %d/100 (%s)", sig.Score, qualityText(sig.Quality))
	if c := sig.Serving; c != nil {
		if c.RSRP != nil {
			line += fmt.Sprintf(", RSRP %.0f dBm", *c.RSRP)
		}
		if c.SINR != nil {
			line += ", SINR " + dec1(*c.SINR) + " dB"
		}
	}
	line += " — " + nzs(sig.Tech, "?")
	if sig.CABands != "" {
		line += fmt.Sprintf(", carrier aggregation %s (%.0f MHz)", sig.CABands, sig.TotalBWMHz)
	}
	switch {
	case sig.Quality == modem.QPoor:
		b.WriteString("❌ " + line + ".\n")
		adv := signalAdvice(sig)
		if adv == "" {
			adv = S("Try another position for the modem (higher, near a window).", "Coba posisi lain untuk modem (lebih tinggi, dekat jendela).")
		}
		causes = append(causes, S("low signal quality. ", "kualitas sinyal rendah. ")+adv)
	case sig.Quality == modem.QFair:
		b.WriteString("⚠️ " + line + S(" — the speed may vary.\n", " — kecepatan bisa naik turun.\n"))
	case sig.Score > 0:
		b.WriteString("✅ " + line + ".\n")
	}

	if tp := sig.Temperature; tp != nil {
		if *tp >= cfg.TempWarnCelsius {
			fmt.Fprintf(&b, S("❌ Modem temperature %.0f °C — it slows down to protect itself.\n", "❌ Suhu modem %.0f °C — modem memperlambat diri untuk melindungi diri.\n"), *tp)
			causes = append(causes, S("the modem is too hot; give it airflow or use a USB extension cable", "modem terlalu panas; beri aliran udara atau pakai kabel USB ekstensi"))
		} else {
			fmt.Fprintf(&b, S("✅ Modem temperature %.0f °C — normal.\n", "✅ Suhu modem %.0f °C — normal.\n"), *tp)
		}
	}

	if l := s.Net.LatencyMs; l > 0 {
		via := ""
		switch s.Net.CheckVia {
		case "dns":
			via = S(" to the operator's DNS", " ke DNS operator")
		case "system":
			via = S(" through Windows/VPN", " lewat rute Windows/VPN")
		}
		switch {
		case l >= 150:
			fmt.Fprintf(&b, S("⚠️ Latency %.0f ms%s — high; pages and games react slowly.\n", "⚠️ Latensi %.0f ms%s — tinggi; web dan game lambat merespons.\n"), l, via)
			causes = append(causes, S("high latency; usually a busy tower (peak hours) or an unstable signal", "latensi tinggi; biasanya BTS padat (jam sibuk) atau sinyal tidak stabil"))
		case l >= 80:
			fmt.Fprintf(&b, S("ℹ️ Latency %.0f ms%s — normal for cellular.\n", "ℹ️ Latensi %.0f ms%s — wajar untuk seluler.\n"), l, via)
		default:
			fmt.Fprintf(&b, S("✅ Latency %.0f ms%s — good.\n", "✅ Latensi %.0f ms%s — baik.\n"), l, via)
		}
	}
	if s.Net.CheckVia == "dns" || s.Net.CheckVia == "system" {
		b.WriteString(S("ℹ️ A VPN/firewall (e.g. Cloudflare WARP) filters direct traffic through the modem; VPNs add latency and can lower the speed.\n",
			"ℹ️ Ada VPN/firewall (mis. Cloudflare WARP) yang menyaring koneksi langsung lewat modem; VPN menambah latensi dan dapat menurunkan kecepatan.\n"))
		causes = append(causes, S("a VPN is active; turn it off briefly to compare", "VPN aktif; matikan sementara untuk membandingkan"))
	}
	if u := s.Usage; u.Limit > 0 && u.Percent >= 100 {
		fmt.Fprintf(&b, S("⚠️ %.0f%% of the plan in the app is used — operators often slow down after the main quota (FUP).\n", "⚠️ Kuota paket di aplikasi sudah %.0f%% terpakai — operator sering memperlambat setelah kuota utama habis (FUP).\n"), u.Percent)
		causes = append(causes, S("the package quota is used up; operators usually throttle afterwards", "kuota paket habis; operator biasanya membatasi kecepatan setelahnya"))
	}
	if s.Operator.Roaming {
		b.WriteString(S("ℹ️ The modem is roaming — the partner network may limit the speed.\n", "ℹ️ Modem sedang roaming — jaringan mitra bisa membatasi kecepatan.\n"))
	}
	if mbps := s.Rate.RxBps * 8 / 1e6; mbps >= 2 {
		fmt.Fprintf(&b, S("ℹ️ A download of %s Mbps is running now — other apps (Windows Update, cloud sync, streaming) share the bandwidth.\n", "ℹ️ Ada unduhan berjalan %s Mbps — aplikasi lain (Windows Update, sinkronisasi cloud, streaming) ikut memakai bandwidth.\n"), dec1(mbps))
		if len(causes) == 0 {
			causes = append(causes, S("other apps are using the bandwidth; check Task Manager → Performance", "bandwidth dipakai aplikasi lain; cek Task Manager → Performa"))
		}
	}
	tests := t.e().SpeedTests(1)
	if len(tests) > 0 && tests[0].Error == "" {
		r := tests[0]
		fmt.Fprintf(&b, S("ℹ️ Last speed test (%s): ⬇ %s Mbps, ⬆ %s Mbps, ping %.0f ms.\n", "ℹ️ Uji kecepatan terakhir (%s): ⬇ %s Mbps, ⬆ %s Mbps, ping %.0f ms.\n"), tglText(r.Time), dec1(r.DownMbps), dec1(r.UpMbps), r.PingMs)
	}
	if len(causes) > 0 {
		b.WriteString(S("\n**Most likely cause:** ", "\n**Kemungkinan penyebab utama:** ") + causes[0] + ".")
		if len(causes) > 1 {
			b.WriteString(S(" Other factors: ", " Faktor lain: ") + strings.Join(causes[1:], "; ") + ".")
		}
	} else {
		b.WriteString(S("\n**Conclusion:** the modem and the Windows path look good. If it still feels slow, the tower is probably busy (peak hours) or the website itself is slow.",
			"\n**Kesimpulan:** kondisi modem dan jalur Windows baik. Bila tetap terasa lambat, kemungkinan BTS sedang padat (jam sibuk) atau situs tujuannya yang lambat."))
	}
	if len(tests) == 0 || time.Since(tests[0].Time) > time.Hour {
		b.WriteString("\n" + S("To measure the real speed I can run a quick test:", "Untuk mengukur kecepatan sebenarnya, saya bisa menjalankan uji cepat:"))
		t.act("run_speed_test", Args{"mode": "light"})
	}
	return b.String()
}
