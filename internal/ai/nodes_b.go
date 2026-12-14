package ai

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/appinfo"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/engine"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/modem"
)

var nodesB = []*Node{
	// ---------------------------------------------------------------- SMS & balance
	{ID: "msg", Kind: KindMenu, Icon: "✉", Label: T("SMS & balance", "SMS & pulsa"), Answer: ansMsg},
	{ID: "msg.inbox", Kind: KindInfo, Icon: "📥", Label: T("Show my latest messages", "Tampilkan pesan terbaru"),
		Answer: ansInbox, Next: []string{"msg.storage", "msg.balance"}, Pages: []string{"sms"}},
	{ID: "msg.balance", Kind: KindMenu, Icon: "💳", Label: T("Check balance & quota with the operator", "Cek pulsa & kuota ke operator"),
		Answer: ansBalance, Dynamic: dynBalance},
	{ID: "msg.balance.sms", Kind: KindAction, Icon: "✉", Label: T("Ask the operator by SMS", "Tanya operator lewat SMS"), Param: true,
		Title: titleSMSService, Answer: ansBalanceSMS},
	{ID: "msg.balance.ussd", Kind: KindAction, Icon: "☎", Label: T("Send a USSD code", "Kirim kode USSD"), Param: true,
		Title: func(t *turn) string { return F("Send the USSD code %s", "Kirim kode USSD %s", t.arg) }, Answer: ansBalanceUSSD},
	{ID: "msg.ussd", Kind: KindInfo, Icon: "☎", Label: T("Why don't USSD codes (*123#) work?", "Kenapa kode USSD (*123#) tidak jalan?"),
		Answer: ansUSSD, Next: []string{"msg.balance", "net.ims", "learn.ussd", "learn.ims"}},
	{ID: "msg.compose", Kind: KindGuide, Icon: "✏", Label: T("How do I send an SMS?", "Bagaimana mengirim SMS?"),
		Answer: ansCompose, Pages: []string{"sms"}},
	{ID: "msg.storage", Kind: KindInfo, Icon: "🗄", Label: T("Is the SMS memory full?", "Apakah memori SMS penuh?"), Answer: ansSMSStorage},
	{ID: "msg.contacts", Kind: KindInfo, Icon: "📇", Label: T("Contacts stored on the SIM", "Kontak yang tersimpan di SIM"),
		Answer: ansContacts, Pages: []string{"sim"}},

	// ---------------------------------------------------------------- SIM & eSIM
	{ID: "sim", Kind: KindMenu, Icon: "💳", Label: T("SIM & eSIM", "SIM & eSIM"), Answer: ansSim},
	{ID: "sim.status", Kind: KindInfo, Icon: "✅", Label: T("Is my SIM ready?", "Apakah SIM saya siap?"),
		Answer: ansSimStatus, Next: []string{"sim.number", "sim.slot", "sim.pin", "sim.info"}},
	{ID: "sim.number", Kind: KindMenu, Icon: "📞", Label: T("What is my phone number?", "Berapa nomor HP saya?"),
		Answer: ansNumber, Dynamic: dynNumber, Pages: []string{"sim"}},
	{ID: "sim.number.use", Kind: KindAction, Icon: "✅", Label: T("Use the number from the operator's reply", "Pakai nomor dari balasan operator"),
		Answer: ansNumberUse, Visible: hasNumberSuggestion},
	{ID: "sim.number.refresh", Kind: KindAction, Icon: "🔄", Label: T("Read the number from the SIM again", "Baca ulang nomor dari SIM"),
		Answer: ansNumberRefresh},
	{ID: "sim.slot", Kind: KindMenu, Icon: "🎴", Label: T("SIM slots — what is in each slot?", "Slot SIM — apa isi tiap slot?"),
		Answer: ansSlots, Dynamic: dynSlots, Pages: []string{"sim"}},
	{ID: "sim.slot.kinds", Kind: KindGuide, Icon: "🔎", Label: T("SIM card, eSIM card or eSIM — what's the difference?", "Kartu SIM, kartu eSIM atau eSIM — apa bedanya?"),
		Answer: ansSlotKinds, Next: []string{"sim.esim", "learn.esim"}},
	{ID: "sim.slot.to", Kind: KindAction, Icon: "🔀", Label: T("Switch the SIM slot", "Pindah slot SIM"), Param: true,
		Title: func(t *turn) string { return F("Switch to %s", "Pindah ke %s", slotName(argInt(t)-1)) }, Answer: ansSlotSwitch},
	{ID: "sim.slot.mark", Kind: KindAction, Icon: "🏷", Label: T("Mark a slot as a built-in eSIM chip", "Tandai slot sebagai chip eSIM tertanam"), Param: true,
		Title: titleSlotMark, Answer: ansSlotMark},
	{ID: "sim.pin", Kind: KindInfo, Icon: "🔐", Label: T("SIM PIN lock", "Kunci PIN SIM"), Answer: ansPIN, Pages: []string{"sim"}},
	{ID: "sim.esim", Kind: KindMenu, Icon: "📲", Label: T("eSIM profiles", "Profil eSIM"), Answer: ansESIM, Dynamic: dynESIM, Pages: []string{"sim"}},
	{ID: "sim.esim.on", Kind: KindAction, Icon: "▶", Label: T("Enable an eSIM profile", "Aktifkan profil eSIM"), Param: true,
		Title: func(t *turn) string { return F("Enable the eSIM profile …%s", "Aktifkan profil eSIM …%s", t.arg) }, Answer: ansESIMOn},
	{ID: "sim.esim.notify", Kind: KindAction, Icon: "📨", Label: T("Send pending eSIM notifications", "Kirim notifikasi eSIM tertunda"),
		Answer: ansESIMNotify},
	{ID: "sim.esim.add", Kind: KindGuide, Icon: "➕", Label: T("How do I add an eSIM profile?", "Bagaimana menambah profil eSIM?"),
		Answer: ansESIMAdd, Pages: []string{"sim"}},
	{ID: "sim.apn", Kind: KindInfo, Icon: "🔑", Label: T("Which APN is used?", "APN mana yang dipakai?"),
		Answer: ansAPN, Next: []string{"net.attach", "learn.apn"}},
	{ID: "sim.apn.auto", Kind: KindAction, Icon: "✨", Label: T("Use the automatic APN", "Pakai APN otomatis"),
		Answer: ansAPNAuto, Visible: func(t *turn) bool { return t.e().Config().Get().APN != "" }},
	{ID: "sim.info", Kind: KindInfo, Icon: "🪪", Label: T("SIM details (masked)", "Detail SIM (disamarkan)"), Answer: ansSimInfo},

	// ---------------------------------------------------------------- network settings
	{ID: "net", Kind: KindMenu, Icon: "🛰", Label: T("Network settings", "Pengaturan jaringan"), Answer: ansNet},
	{ID: "net.mode", Kind: KindMenu, Icon: "📶", Label: T("Network mode (5G / 4G / 3G)", "Mode jaringan (5G / 4G / 3G)"), Answer: ansMode},
	{ID: "net.mode.auto", Kind: KindAction, Icon: "✨", Label: T("Automatic 5G/4G/3G (recommended)", "Otomatis 5G/4G/3G (disarankan)"), Answer: setMode("auto"), Visible: modeNot("auto")},
	{ID: "net.mode.nr_lte", Kind: KindAction, Icon: "5️⃣", Label: T("5G + 4G", "5G + 4G"), Answer: setMode("nr_lte"), Visible: modeNot("nr_lte")},
	{ID: "net.mode.lte", Kind: KindAction, Icon: "4️⃣", Label: T("4G LTE only", "4G LTE saja"), Answer: setMode("lte"), Visible: modeNot("lte")},
	{ID: "net.mode.nr", Kind: KindAction, Icon: "🚀", Label: T("5G only (SA)", "5G saja (SA)"), Answer: setMode("nr"), Visible: modeNot("nr")},
	{ID: "net.bands", Kind: KindMenu, Icon: "🎚", Label: T("Band lock", "Kunci band"), Answer: ansBands, Pages: []string{"settings"}},
	{ID: "net.bands.unlock", Kind: KindAction, Icon: "🔓", Label: T("Unlock all bands", "Buka semua band"), Answer: ansUnlockBands, Visible: bandsLocked},
	{ID: "net.operator", Kind: KindMenu, Icon: "🏢", Label: T("Operator selection", "Pemilihan operator"), Answer: ansOperator},
	{ID: "net.operator.auto", Kind: KindAction, Icon: "✨", Label: T("Choose the operator automatically", "Pilih operator otomatis"),
		Answer: func(t *turn) string { t.act("set_operator_auto", nil); return "" }, Visible: func(t *turn) bool { return t.e().Config().Get().Operator != "" }},
	{ID: "net.dns", Kind: KindMenu, Icon: "🧭", Label: T("DNS servers", "Server DNS"), Answer: ansDNS},
	{ID: "net.dns.modem", Kind: KindAction, Icon: "📶", Label: T("Use the operator's DNS", "Pakai DNS operator"), Answer: setDNS(nil),
		Visible: func(t *turn) bool { return t.e().Config().Get().DNSMode == "custom" }},
	{ID: "net.dns.cloudflare", Kind: KindAction, Icon: "☁", Label: T("Use Cloudflare DNS (1.1.1.1)", "Pakai DNS Cloudflare (1.1.1.1)"), Answer: setDNS([]string{"1.1.1.1", "1.0.0.1"})},
	{ID: "net.dns.google", Kind: KindAction, Icon: "🔵", Label: T("Use Google DNS (8.8.8.8)", "Pakai DNS Google (8.8.8.8)"), Answer: setDNS([]string{"8.8.8.8", "8.8.4.4"})},
	{ID: "net.attach", Kind: KindInfo, Icon: "⚓", Label: T("What is the attach APN (context 0)?", "Apa itu APN attach (konteks 0)?"),
		Answer: ansAttach, Next: []string{"sim.apn", "learn.apn"}},
	{ID: "net.ims", Kind: KindInfo, Icon: "📞", Label: T("Is IMS / VoLTE registered?", "Apakah IMS / VoLTE terdaftar?"),
		Answer: ansIMS, Next: []string{"msg.ussd", "learn.ims", "msg.balance"}},
	{ID: "net.airplane", Kind: KindMenu, Icon: "✈", Label: T("Airplane mode", "Mode pesawat"), Answer: ansAirplane},
	{ID: "net.airplane.on", Kind: KindAction, Icon: "✈", Label: T("Turn the radio off", "Matikan radio"),
		Answer: func(t *turn) string { t.act("set_airplane_mode", Args{"on": true}); return "" }, Visible: func(t *turn) bool { return t.s.RadioOn }},
	{ID: "net.airplane.off", Kind: KindAction, Icon: "📡", Label: T("Turn the radio back on", "Nyalakan radio lagi"),
		Answer: func(t *turn) string { t.act("set_airplane_mode", Args{"on": false}); return "" }, Visible: func(t *turn) bool { return !t.s.RadioOn }},
	{ID: "net.clock", Kind: KindMenu, Icon: "🕒", Label: T("Is the modem clock right?", "Apakah jam modem tepat?"), Answer: ansClock},
	{ID: "net.clock.sync", Kind: KindAction, Icon: "🔁", Label: T("Set the modem clock to Windows time", "Samakan jam modem dengan Windows"),
		Answer: func(t *turn) string { t.act("sync_modem_clock", nil); return "" }},
	{ID: "net.schedule", Kind: KindMenu, Icon: "🗓", Label: T("My schedules", "Jadwal saya"), Answer: ansSchedules, Dynamic: dynSchedules, Pages: []string{"settings"}},
	{ID: "net.schedule.run", Kind: KindAction, Icon: "▶", Label: T("Run a schedule now", "Jalankan jadwal sekarang"), Param: true,
		Title:  func(t *turn) string { return F("Run “%s” now", "Jalankan “%s” sekarang", scheduleName(t.arg)) },
		Answer: func(t *turn) string { t.act("run_schedule", Args{"id": t.arg}); return "" }},

	// ---------------------------------------------------------------- troubleshooting
	{ID: "fix", Kind: KindMenu, Icon: "🛠", Label: T("Troubleshoot", "Atasi masalah"), Answer: ansFix},
	{ID: "fix.diagnose", Kind: KindInfo, Icon: "🩺", Label: T("Run a full check-up", "Jalankan pemeriksaan lengkap"),
		Answer: ansDiagnose, Dynamic: dynDiagnose, Probe: true, Pages: []string{"diagnostics"}},
	{ID: "fix.inventory", Kind: KindInfo, Icon: "📋", Label: T("Read everything the modem reports", "Baca semua data modem"),
		Answer: ansInventory, Next: []string{"fix.diagnose", "sim.number", "speed.cap", "net.ims"}, Pages: []string{"diagnostics"}},
	{ID: "fix.noint", Kind: KindGuide, Icon: "🚫", Label: T("Connected but no internet", "Terhubung tanpa internet"),
		Answer: ansNoInternet, Next: []string{"conn.reconnect", "msg.balance", "sim.apn", "conn.route"}},
	{ID: "fix.drops", Kind: KindGuide, Icon: "📉", Label: T("The connection keeps dropping", "Koneksi sering putus"),
		Answer: ansDrops, Next: []string{"sig.trend", "sig.5g", "net.mode", "sig.improve"}},
	{ID: "fix.notfound", Kind: KindGuide, Icon: "🔌", Label: T("Modem not detected", "Modem tidak terdeteksi"),
		Answer: ansNotFound, Next: []string{"fix.busy", "fix.driver", "fix.usb"}},
	{ID: "fix.busy", Kind: KindInfo, Icon: "🔒", Label: T("Is another program using the modem port?", "Apakah program lain memakai port modem?"), Answer: ansBusy},
	{ID: "fix.busy.stop", Kind: KindAction, Icon: "⏹", Label: T("Stop the old Fibocom Connect scripts", "Hentikan skrip Fibocom Connect lama"),
		Answer: func(t *turn) string { t.act("stop_legacy_scripts", nil); return "" }, Visible: legacyStoppable},
	{ID: "fix.sim", Kind: KindGuide, Icon: "💳", Label: T("SIM not detected / locked", "SIM tidak terdeteksi / terkunci"),
		Answer: ansFixSIM, Next: []string{"sim.slot", "sim.pin", "sim.esim"}},
	{ID: "fix.radio", Kind: KindAction, Icon: "📡", Label: T("Restart the modem radio", "Mulai ulang radio modem"),
		Answer: func(t *turn) string {
			if m := modemMissing(t); m != "" {
				return m
			}
			t.act("restart_radio", nil)
			return S("A radio restart re-registers on the network in about 10 seconds — it clears a stuck signal or registration.", "Mulai ulang radio mendaftar ulang ke jaringan dalam ±10 detik — membersihkan sinyal atau registrasi yang macet.")
		}},
	{ID: "fix.reboot", Kind: KindAction, Icon: "♻", Label: T("Reboot the modem", "Nyalakan ulang modem"),
		Answer: func(t *turn) string {
			if m := modemMissing(t); m != "" {
				return m
			}
			t.act("reboot_modem", nil)
			return S("The modem disappears for about 30 seconds and is picked up again automatically.", "Modem hilang sekitar 30 detik lalu terdeteksi lagi secara otomatis.")
		}},
	{ID: "fix.usb", Kind: KindAction, Icon: "🔁", Label: T("Reset the modem's USB device", "Reset perangkat USB milik modem"),
		Answer: func(t *turn) string {
			t.act("reset_usb", nil)
			return S("Use this when the modem stops answering: Windows restarts its USB device, like unplugging it.", "Pakai ini bila modem berhenti merespons: Windows memulai ulang perangkat USB-nya, seperti mencabutnya.")
		}},
	{ID: "fix.driver", Kind: KindAction, Icon: "💽", Label: T("Install the modem driver", "Pasang driver modem"),
		Answer: func(t *turn) string {
			d := t.s.Device
			pre := ""
			if d.Present && d.DriverOK {
				pre = F("The serial driver is already working (version %s). ", "Driver serial sudah berjalan (versi %s). ", nzs(d.DriverVersion, "?"))
			}
			t.act("install_driver", nil)
			return pre + S("The driver is bundled with the app (MediaTek USB serial port, signed); installing it needs the service.", "Driver dibawa oleh aplikasi (port serial USB MediaTek, bertanda tangan); pemasangan memerlukan layanan.")
		}},
	{ID: "fix.lastfail", Kind: KindInfo, Icon: "🧾", Label: T("Why did the last connection fail?", "Kenapa koneksi terakhir gagal?"),
		Answer: ansLastFail, Next: []string{"fix.diagnose", "sim.apn"}},
	{ID: "fix.report", Kind: KindGuide, Icon: "📋", Label: T("Make a report for support", "Buat laporan untuk dukungan"),
		Answer: ansReport, Pages: []string{"diagnostics"}},

	// ---------------------------------------------------------------- learn
	{ID: "learn", Kind: KindMenu, Icon: "🎓", Label: T("Learn the basics", "Belajar dasar-dasar"),
		Answer: func(t *turn) string {
			return S("Short, practical lessons about mobile networks — each one uses your live values where it can.", "Pelajaran singkat dan praktis tentang jaringan seluler — memakai nilai langsung Anda bila bisa.")
		}},
	{ID: "learn.rsrp", Kind: KindGuide, Icon: "📏", Label: T("What is RSRP?", "Apa itu RSRP?"), Answer: lessonRSRP, Next: []string{"learn.sinr", "sig.now"}},
	{ID: "learn.sinr", Kind: KindGuide, Icon: "🔊", Label: T("What is SINR?", "Apa itu SINR?"), Answer: lessonSINR, Next: []string{"learn.rsrq", "sig.improve"}},
	{ID: "learn.rsrq", Kind: KindGuide, Icon: "🚦", Label: T("What is RSRQ?", "Apa itu RSRQ?"), Answer: lessonRSRQ, Next: []string{"learn.ca"}},
	{ID: "learn.ca", Kind: KindGuide, Icon: "🔗", Label: T("What is carrier aggregation (4G+)?", "Apa itu carrier aggregation (4G+)?"), Answer: lessonCA, Next: []string{"sig.ca"}},
	{ID: "learn.nsa", Kind: KindGuide, Icon: "5️⃣", Label: T("5G NSA vs SA", "5G NSA vs SA"), Answer: lessonNSA, Next: []string{"sig.5g", "sig.rrc"}},
	{ID: "learn.apn", Kind: KindGuide, Icon: "🔑", Label: T("What is an APN?", "Apa itu APN?"), Answer: lessonAPN, Next: []string{"sim.apn", "net.attach"}},
	{ID: "learn.ussd", Kind: KindGuide, Icon: "☎", Label: T("What is USSD?", "Apa itu USSD?"), Answer: lessonUSSD, Next: []string{"msg.ussd", "learn.ims"}},
	{ID: "learn.esim", Kind: KindGuide, Icon: "📲", Label: T("How does eSIM work?", "Bagaimana eSIM bekerja?"), Answer: lessonESIM, Next: []string{"sim.slot.kinds", "sim.esim"}},
	{ID: "learn.band", Kind: KindGuide, Icon: "🎚", Label: T("What are bands?", "Apa itu band?"), Answer: lessonBand, Next: []string{"net.bands", "sig.cells"}},
	{ID: "learn.ims", Kind: KindGuide, Icon: "📞", Label: T("What is IMS / VoLTE?", "Apa itu IMS / VoLTE?"), Answer: lessonIMS, Next: []string{"net.ims", "learn.ussd"}},
	{ID: "learn.rrc", Kind: KindGuide, Icon: "🟢", Label: T("What is RRC idle/connected?", "Apa itu RRC siaga/terhubung?"), Answer: lessonRRC, Next: []string{"sig.rrc"}},
	{ID: "learn.pci", Kind: KindGuide, Icon: "🗼", Label: T("What are PCI and EARFCN?", "Apa itu PCI dan EARFCN?"), Answer: lessonPCI, Next: []string{"sig.cells"}},
	{ID: "learn.fup", Kind: KindGuide, Icon: "🐌", Label: T("What is FUP (fair usage)?", "Apa itu FUP (pemakaian wajar)?"), Answer: lessonFUP, Next: []string{"data.forecast", "speed.slow"}},

	// ---------------------------------------------------------------- app
	{ID: "app", Kind: KindMenu, Icon: "🧩", Label: T("App & Smart AI", "Aplikasi & Smart AI"), Answer: ansApp},
	{ID: "app.pages", Kind: KindGuide, Icon: "🗺", Label: T("What does each page do?", "Apa fungsi tiap halaman?"), Answer: ansPages, Pages: []string{"home"}},
	{ID: "app.service", Kind: KindInfo, Icon: "⚙", Label: T("Is the background service running?", "Apakah layanan latar belakang berjalan?"), Answer: ansService},
	{ID: "app.av", Kind: KindGuide, Icon: "🛡", Label: T("My antivirus warns about the app", "Antivirus saya memperingatkan aplikasi ini"), Answer: ansAV},
	{ID: "app.privacy", Kind: KindGuide, Icon: "🔏", Label: T("What happens to my data?", "Bagaimana data saya diperlakukan?"), Answer: ansPrivacy},
	{ID: "app.lang", Kind: KindMenu, Icon: "🌐", Label: T("Language", "Bahasa"),
		Answer: func(t *turn) string {
			return S("The app speaks English and Indonesian. Pick one — the whole app switches at once.", "Aplikasi berbahasa Inggris dan Indonesia. Pilih salah satu — seluruh aplikasi langsung berganti.")
		}},
	{ID: "app.lang.en", Kind: KindAction, Icon: "🇬🇧", Label: T("English", "English (Inggris)"), Answer: setLang("en")},
	{ID: "app.lang.id", Kind: KindAction, Icon: "🇮🇩", Label: T("Bahasa Indonesia", "Bahasa Indonesia"), Answer: setLang("id")},
	{ID: "app.claude", Kind: KindGuide, Icon: "✨", Label: T("Deeper answers with Claude (optional)", "Jawaban lebih dalam dengan Claude (opsional)"), Answer: ansClaude},
	{ID: "app.update", Kind: KindGuide, Icon: "⬆", Label: T("How do I update the app?", "Bagaimana memperbarui aplikasi?"), Answer: ansUpdate},
	{ID: "app.gpu", Kind: KindGuide, Icon: "🎮", Label: T("Which graphics card draws the app?", "Kartu grafis mana yang menggambar aplikasi?"), Answer: ansGPU, Pages: []string{"settings"}},
	{ID: "app.limits", Kind: KindGuide, Icon: "🚧", Label: T("What can't the modem or the app do?", "Apa yang tidak bisa dilakukan modem atau aplikasi?"), Answer: ansLimits},

	// ---------------------------------------------------------------- achievements
	{ID: "ach", Kind: KindMenu, Icon: "🏆", Label: T("Achievements & history", "Pencapaian & riwayat"), Answer: ansAch, Pages: []string{"achievements"}},
	{ID: "ach.level", Kind: KindInfo, Icon: "⭐", Label: T("What is my level?", "Berapa level saya?"), Answer: ansLevel},
	{ID: "ach.next", Kind: KindInfo, Icon: "🎯", Label: T("Which achievements are closest?", "Pencapaian mana yang paling dekat?"), Answer: ansAchNext},
	{ID: "ach.recent", Kind: KindInfo, Icon: "🕘", Label: T("My recent history", "Riwayat terbaru saya"), Answer: ansAchRecent},
	{ID: "ach.records", Kind: KindInfo, Icon: "🏅", Label: T("All my records", "Semua rekor saya"), Answer: ansAchRecords, Next: []string{"speed.best", "data.records"}},
	{ID: "ach.ai", Kind: KindInfo, Icon: "🔍", Label: T("How many questions have I discovered?", "Berapa pertanyaan yang sudah saya temukan?"), Answer: ansAchAI, Pages: []string{"ai"}},
}

// ----------------------------------------------------------------------------
// helpers

func argInt(t *turn) int {
	n, _ := strconv.Atoi(strings.TrimSpace(t.arg))
	return n
}

func maskedText(s string, n int) string { return preview(engine.MaskPhoneNumbers(s), n) }

// ----------------------------------------------------------------------------
// SMS & balance

func ansMsg(t *turn) string {
	s := t.s
	b := F("Unread SMS: %d.", "SMS belum dibaca: %d.", s.UnreadSMS)
	if st := s.SMSStorage; st != nil && st.Total > 0 {
		b += F(" Modem memory: %d/%d.", " Memori modem: %d/%d.", st.Used, st.Total)
	}
	if ok, _ := t.e().USSDAvailability(); !ok && len(s.Operator.SMSServices) > 0 {
		b += "\n" + S("Balance checks run through the operator's free SMS service here (USSD is not available on this network).",
			"Cek pulsa di sini memakai layanan SMS gratis operator (USSD tidak tersedia di jaringan ini).")
	}
	return b
}

func ansInbox(t *turn) string {
	items := t.e().SMSList(engine.BoxInbox, 5)
	if len(items) == 0 {
		return S("The inbox is empty.", "Kotak masuk kosong.")
	}
	var b strings.Builder
	b.WriteString(S("**Latest messages** (numbers are masked):\n", "**Pesan terbaru** (nomor disamarkan):\n"))
	for _, m := range items {
		mark := "•"
		if m.Unread {
			mark = "🔵"
		}
		fmt.Fprintf(&b, "%s %s — %s: %s\n", mark, tglText(m.Time), MaskNumber(m.Address), maskedText(m.Text, 120))
	}
	if t.s.UnreadSMS > 0 {
		fmt.Fprintf(&b, S("%d unread — open the SMS page to read them in full.", "%d belum dibaca — buka halaman SMS untuk membaca lengkap."), t.s.UnreadSMS)
	}
	return b.String()
}

func ansBalance(t *turn) string {
	s := t.s
	ok, why := t.e().USSDAvailability()
	var b strings.Builder
	if ok {
		b.WriteString(S("USSD works on this network: pick a code below, or ask by SMS.", "USSD berjalan di jaringan ini: pilih kode di bawah, atau tanya lewat SMS."))
	} else {
		// the reason also names what works instead: the operator's SMS service or app
		b.WriteString(nzs(why, S("USSD cannot reach the operator from this modem.", "USSD tidak dapat menjangkau operator dari modem ini.")))
		if len(s.Operator.SMSServices) > 0 {
			b.WriteString(" " + S("The reply arrives in about a minute and appears here.", "Balasan tiba dalam ±1 menit dan muncul di sini."))
		}
	}
	return b.String()
}

func dynBalance(t *turn) []Option {
	var out []Option
	for _, sv := range t.s.Operator.SMSServices {
		out = append(out, Option{ID: "msg.balance.sms:" + sv.ID, Label: sv.Label.String() + F(" (SMS “%s” to %s)", " (SMS “%s” ke %s)", sv.Text, sv.To), Icon: "✉", Kind: KindAction})
	}
	if ok, _ := t.e().USSDAvailability(); ok {
		for i, c := range t.s.Operator.USSD {
			if i >= 4 {
				break
			}
			out = append(out, Option{ID: "msg.balance.ussd:" + c.Code, Label: c.Label.String() + " (" + c.Code + ")", Icon: "☎", Kind: KindAction})
		}
	}
	return out
}

func titleSMSService(t *turn) string {
	if sv, ok := smsService(t.e(), t.arg); ok && t.arg != "" {
		return sv.Label.String()
	}
	return S("Ask the operator by SMS", "Tanya operator lewat SMS")
}

func ansBalanceSMS(t *turn) string {
	if t.s.State == engine.StateNoDevice || t.s.Port == "" {
		return modemMissing(t)
	}
	sv, ok := smsService(t.e(), t.arg)
	if !ok || t.arg == "" {
		return S("This operator SMS service is not available for the current SIM.", "Layanan SMS operator ini tidak tersedia untuk SIM saat ini.")
	}
	t.act("operator_sms_query", Args{"service": sv.ID})
	free := ""
	if sv.Free {
		free = S(" The operator documents it as free of charge.", " Operator menyatakan layanan ini gratis.")
	}
	return F("I will send “%s” to %s and wait up to 90 seconds for the reply; phone numbers in the reply are masked.%s",
		"Saya akan mengirim “%s” ke %s dan menunggu balasan hingga 90 detik; nomor telepon dalam balasan disamarkan.%s", sv.Text, sv.To, free)
}

func ansBalanceUSSD(t *turn) string {
	if ok, why := t.e().USSDAvailability(); !ok {
		return S("USSD is not available on this network: ", "USSD tidak tersedia di jaringan ini: ") + why
	}
	code := strings.TrimSpace(t.arg)
	known := false
	for _, c := range t.s.Operator.USSD {
		if c.Code == code {
			known = true
		}
	}
	if !known {
		return S("This code is not in the operator's list for the current SIM.", "Kode ini tidak ada di daftar operator untuk SIM saat ini.")
	}
	t.act("send_ussd", Args{"code": code})
	return ""
}

func ansUSSD(t *turn) string {
	ok, why := t.e().USSDAvailability()
	var b strings.Builder
	if ok {
		b.WriteString(S("✅ USSD is available on the current network — codes from the operator list can be sent from **Check balance & quota**.\n",
			"✅ USSD tersedia di jaringan saat ini — kode dari daftar operator bisa dikirim dari **Cek pulsa & kuota**.\n"))
	} else {
		b.WriteString("❌ " + nzs(why, S("USSD is not available here.", "USSD tidak tersedia di sini.")) + "\n")
		b.WriteString(S("USSD (*123#) travels over the old circuit-switched voice network (2G/3G) or over IMS on 4G/5G. On a 4G/5G-only network such as Smartfren, the operator answers USSD only through IMS — and a data modem like the FM350 does not register IMS, so the code never reaches the operator. This is a limit of the network + modem, not a fault of the app.\n",
			"USSD (*123#) berjalan lewat jaringan suara circuit-switched lama (2G/3G) atau lewat IMS di 4G/5G. Pada jaringan khusus 4G/5G seperti Smartfren, operator hanya menjawab USSD lewat IMS — dan modem data seperti FM350 tidak mendaftar IMS, sehingga kode tidak pernah sampai ke operator. Ini batas jaringan + modem, bukan kesalahan aplikasi.\n"))
		if len(t.s.Operator.SMSServices) > 0 {
			b.WriteString(S("➡ The working alternative: the operator's free SMS service (e.g. “CEK” to 995) under **Check balance & quota**.\n",
				"➡ Alternatif yang berjalan: layanan SMS gratis operator (mis. “CEK” ke 995) di **Cek pulsa & kuota**.\n"))
		}
	}
	if h := t.e().USSDHistory(); len(h) > 0 {
		b.WriteString(S("**Recent requests:**\n", "**Permintaan terakhir:**\n"))
		for i := len(h) - 1; i >= 0 && i >= len(h)-3; i-- {
			x := h[i]
			res := maskedText(x.Reply, 80)
			if x.Error != "" {
				res = "⚠ " + x.Error
			}
			via := "USSD"
			if x.Via == "sms" {
				via = "SMS"
			}
			fmt.Fprintf(&b, "• %s %s %s — %s\n", tglText(x.Time), via, x.Request, res)
		}
	}
	return b.String()
}

func ansCompose(t *turn) string {
	return S("Open the **SMS** page → **New**: enter the number (digits, optionally starting with +) and the text. The counter shows the characters and SMS parts (up to 10 parts; emoji or non-Latin letters switch to Unicode, 70 characters per part). Tick **Request a delivery report** to see when it arrives. Sending costs what your operator charges for an SMS.",
		"Buka halaman **SMS** → **Baru**: isi nomor (angka, boleh diawali +) dan teks. Penghitung menampilkan jumlah karakter dan bagian SMS (maksimal 10 bagian; emoji atau huruf non-Latin beralih ke Unicode, 70 karakter per bagian). Centang **Minta laporan terkirim** untuk melihat kapan pesan tiba. Biaya mengikuti tarif SMS operator Anda.")
}

func ansSMSStorage(t *turn) string {
	st := t.s.SMSStorage
	cfg := t.e().Config().Get()
	var b strings.Builder
	if st == nil || st.Total == 0 {
		b.WriteString(S("The SMS memory has not been read yet.", "Memori SMS belum terbaca."))
	} else {
		fmt.Fprintf(&b, S("Modem SMS memory (%s): %d of %d used.", "Memori SMS modem (%s): %d dari %d terpakai."), st.Memory, st.Used, st.Total)
		if st.Used >= st.Total-3 {
			b.WriteString(S(" ⚠️ Almost full — new messages may be rejected.", " ⚠️ Hampir penuh — pesan baru bisa ditolak."))
		}
	}
	b.WriteString("\n")
	if cfg.SMSArchive {
		b.WriteString(S("✅ The SMS archive is on: every message is copied into the app", "✅ Arsip SMS aktif: setiap pesan disalin ke aplikasi"))
		if cfg.SMSDeleteAfterArc {
			b.WriteString(S(" and removed from the modem, so the memory never fills up.", " lalu dihapus dari modem, sehingga memori tidak pernah penuh."))
		} else {
			b.WriteString(S(". Turn on “Empty the SIM memory after archiving” under Settings → SMS to keep the memory free.", ". Aktifkan “Kosongkan memori SIM setelah diarsipkan” di Pengaturan → SMS agar memori tetap lega."))
		}
	} else {
		b.WriteString(S("The SMS archive is off — turn it on in Settings so messages are kept in the app.", "Arsip SMS nonaktif — aktifkan di Pengaturan agar pesan tersimpan di aplikasi."))
	}
	return b.String()
}

func ansContacts(t *turn) string {
	if m := modemMissing(t); m != "" {
		return m
	}
	pb, err := t.e().Phonebook("SM")
	if err != nil {
		return S("The SIM phonebook cannot be read right now: ", "Buku telepon SIM belum bisa dibaca: ") + err.Error()
	}
	if len(pb.Contacts) == 0 {
		return F("No contacts are stored on the SIM (capacity %d).", "Tidak ada kontak di SIM (kapasitas %d).", pb.Total)
	}
	var b strings.Builder
	fmt.Fprintf(&b, S("%d of %d contacts are stored on the SIM (numbers masked):\n", "%d dari %d kontak tersimpan di SIM (nomor disamarkan):\n"), pb.Used, pb.Total)
	for i, c := range pb.Contacts {
		if i >= 8 {
			fmt.Fprintf(&b, S("…and %d more on the SIM page.\n", "…dan %d lainnya di halaman SIM.\n"), len(pb.Contacts)-8)
			break
		}
		fmt.Fprintf(&b, "• %s — %s\n", nzs(c.Name, "?"), MaskNumber(c.Number))
	}
	return b.String()
}

// ----------------------------------------------------------------------------
// SIM & eSIM

func simLine(s engine.Snapshot) string {
	switch s.SIM.Status {
	case "READY":
		l := S("SIM ready", "SIM siap")
		if s.SIM.Type != "" {
			l += " — " + modem.FormLabel(s.SIM.Type)
		}
		if op := nzs(s.Operator.Home, s.SIM.HomeName); op != "" {
			l += ", " + op
		}
		return l + "."
	case "":
		return S("The SIM has not been read yet.", "SIM belum terbaca.")
	}
	return S("SIM: ", "SIM: ") + describeSIMStatus(s.SIM.Status) + "."
}

func describeSIMStatus(st string) string {
	switch st {
	case "READY":
		return S("ready", "siap")
	case "SIM PIN":
		return S("locked with a PIN", "terkunci PIN")
	case "SIM PUK":
		return S("blocked — needs the PUK code", "terblokir — perlu kode PUK")
	case "NOT INSERTED":
		return S("no card detected in the active slot", "tidak ada kartu di slot aktif")
	case "SIM FAILURE":
		return S("the card does not answer (failure)", "kartu tidak merespons (gagal)")
	case "SIM BUSY":
		return S("the card is still starting", "kartu masih memulai")
	}
	return st
}

func slotLines(sl *modem.SlotState) string {
	if sl == nil || len(sl.List) == 0 {
		return ""
	}
	var b strings.Builder
	for _, in := range sl.List {
		b.WriteString("• " + sl.SlotLabel(in.Index))
		var notes []string
		if in.Active {
			notes = append(notes, S("active", "aktif"))
		}
		if in.Marked {
			notes = append(notes, S("marked by you", "ditandai Anda"))
		} else if !in.Active && in.Kind != "" {
			notes = append(notes, S("last seen", "terakhir terlihat"))
		}
		if len(notes) > 0 {
			b.WriteString(" (" + strings.Join(notes, ", ") + ")")
		}
		b.WriteString("\n")
	}
	return b.String()
}

func ansSim(t *turn) string {
	s := t.s
	var b strings.Builder
	b.WriteString(simLine(s) + "\n")
	if s.SIM.Number != "" {
		b.WriteString(S("Phone number: ", "Nomor HP: ") + MaskNumber(s.SIM.Number) + "\n")
	}
	b.WriteString(slotLines(s.Slots))
	if es := s.ESIM; es != nil && es.Available {
		fmt.Fprintf(&b, S("eSIM profiles: %d, active: %s.", "Profil eSIM: %d, aktif: %s."), es.Profiles, nzs(es.Active, S("none", "tidak ada")))
	}
	return b.String()
}

func ansSimStatus(t *turn) string {
	s := t.s
	if m := modemMissing(t); m != "" {
		return m
	}
	var b strings.Builder
	switch s.SIM.Status {
	case "READY":
		b.WriteString("✅ " + simLine(s) + "\n")
		if s.Signal.Registration.Registered {
			fmt.Fprintf(&b, S("Registered on %s (%s).\n", "Terdaftar di %s (%s).\n"), operatorName(s), techName(s))
		} else {
			b.WriteString(S("Not registered on a network yet — the modem is searching.\n", "Belum terdaftar di jaringan — modem sedang mencari.\n"))
		}
	case "SIM PIN":
		b.WriteString(S("🔐 The SIM is locked with a PIN. Enter it on the SIM page (you can let the app remember it for automatic unlock). Three wrong tries block the card (PUK).\n",
			"🔐 SIM terkunci PIN. Masukkan PIN di halaman SIM (aplikasi bisa mengingatnya untuk membuka otomatis). Tiga kali salah akan memblokir kartu (PUK).\n"))
	case "SIM PUK":
		b.WriteString(S("⛔ The SIM is blocked. Enter the PUK code from the operator (on the card holder or from customer service) and a new PIN on the SIM page. Ten wrong PUK tries destroy the card.\n",
			"⛔ SIM terblokir. Masukkan kode PUK dari operator (di kemasan kartu atau dari layanan pelanggan) dan PIN baru di halaman SIM. Sepuluh kali PUK salah merusak kartu permanen.\n"))
	default:
		fmt.Fprintf(&b, S("❌ %s.\n", "❌ %s.\n"), describeSIMStatus(s.SIM.Status))
		b.WriteString(S("See **Troubleshoot → SIM not detected** for the steps.\n", "Lihat **Atasi masalah → SIM tidak terdeteksi** untuk langkahnya.\n"))
	}
	if s.Signal.Registration.Roaming {
		if t.e().Config().Get().Roaming {
			b.WriteString(S("🌍 Roaming — data roaming is allowed in the settings.\n", "🌍 Roaming — data roaming diizinkan di pengaturan.\n"))
		} else {
			b.WriteString(S("🌍 Roaming — data roaming is off in the settings, so the app does not connect automatically.\n", "🌍 Roaming — data roaming dimatikan di pengaturan, jadi aplikasi tidak menyambung otomatis.\n"))
		}
	}
	if sl := s.Slots; sl != nil {
		b.WriteString(S("Active slot: ", "Slot aktif: ") + sl.SlotLabel(sl.Current) + ".")
	}
	return b.String()
}

func ansSlots(t *turn) string {
	sl := t.s.Slots
	if sl == nil || len(sl.List) == 0 {
		if m := modemMissing(t); m != "" {
			return m
		}
		return S("The SIM slots have not been read yet.", "Slot SIM belum terbaca.")
	}
	var b strings.Builder
	b.WriteString(S("**What each slot holds:**\n", "**Isi tiap slot:**\n"))
	b.WriteString(slotLines(sl))
	if t.s.SIM.Type != "" {
		b.WriteString(S("Active line: ", "Jalur aktif: ") + modem.FormLabel(t.s.SIM.Type) + ".\n")
	}
	b.WriteString(S("A slot always holds a card — an eSIM card (eUICC) is still a card. The digital eSIMs are the profiles inside it.",
		"Slot selalu berisi kartu — kartu eSIM (eUICC) tetap sebuah kartu. eSIM digital adalah profil di dalamnya."))
	if !sl.Switchable {
		b.WriteString("\n" + S("This modem reports a single selectable slot.", "Modem ini melaporkan satu slot yang bisa dipilih."))
	}
	return b.String()
}

func dynSlots(t *turn) []Option {
	sl := t.s.Slots
	if sl == nil {
		return nil
	}
	var out []Option
	if sl.Switchable {
		for _, in := range sl.List {
			if !in.Active {
				out = append(out, Option{ID: "sim.slot.to:" + strconv.Itoa(in.Index+1), Label: F("Switch to %s", "Pindah ke %s", sl.SlotLabel(in.Index)), Icon: "🔀", Kind: KindAction})
			}
		}
	}
	for _, in := range sl.List {
		switch {
		case in.Marked:
			out = append(out, Option{ID: "sim.slot.mark:" + strconv.Itoa(in.Index+1), Label: F("Slot %d: back to automatic detection", "Slot %d: kembali ke deteksi otomatis", in.Index+1), Icon: "🏷", Kind: KindAction})
		case in.Kind != modem.SlotCard && in.Kind != modem.SlotEmpty:
			// only an eUICC (or a slot never seen) can be a built-in chip
			out = append(out, Option{ID: "sim.slot.mark:" + strconv.Itoa(in.Index+1), Label: F("Slot %d is a built-in eSIM chip", "Slot %d adalah chip eSIM tertanam", in.Index+1), Icon: "🏷", Kind: KindAction})
		}
	}
	return out
}

func ansSlotKinds(t *turn) string {
	var b strings.Builder
	b.WriteString(S("**How the app names what is in a slot:**\n", "**Cara aplikasi menamai isi slot:**\n"))
	b.WriteString(S("• **SIM card** — a classic card with one fixed subscription.\n", "• **Kartu SIM** — kartu biasa dengan satu langganan tetap.\n"))
	b.WriteString(S("• **SIM card · eSIM card (eUICC)** — still a card you can remove, but it stores digital eSIM profiles you download and switch. The modem detects it because the card answers the eUICC address (ISD-R).\n",
		"• **Kartu SIM · kartu eSIM (eUICC)** — tetap kartu yang bisa dicabut, tetapi menyimpan profil eSIM digital yang bisa diunduh dan diganti. Modem mendeteksinya karena kartu menjawab alamat eUICC (ISD-R).\n"))
	b.WriteString(S("• **eSIM · built-in chip** — an eUICC soldered on the board. It answers exactly like an eSIM card, so the modem cannot tell them apart: you mark such a slot yourself under **SIM slots**.\n",
		"• **eSIM · chip tertanam** — eUICC yang disolder di papan. Ia menjawab persis seperti kartu eSIM, sehingga modem tidak bisa membedakannya: Anda sendiri yang menandai slot seperti itu di **Slot SIM**.\n"))
	b.WriteString(S("• **eSIM (digital profile)** — the subscription itself, living inside an eSIM card or chip. When one is enabled, the active line is shown as eSIM.\n",
		"• **eSIM (profil digital)** — langganannya sendiri, tinggal di dalam kartu atau chip eSIM. Saat salah satu aktif, jalur aktif ditampilkan sebagai eSIM.\n"))
	b.WriteString(S("An inactive slot keeps the kind seen the last time it was active (“last seen”); “not checked yet” means it has never been active.",
		"Slot yang tidak aktif menyimpan jenis yang terlihat saat terakhir aktif (“terakhir terlihat”); “belum diperiksa” berarti belum pernah aktif."))
	if sl := t.s.Slots; sl != nil && len(sl.List) > 0 {
		b.WriteString("\n\n" + S("**Your slots now:**\n", "**Slot Anda sekarang:**\n") + slotLines(sl))
	}
	return b.String()
}

func ansSlotSwitch(t *turn) string {
	sl := t.s.Slots
	n := argInt(t)
	if sl == nil || n < 1 {
		return S("The slot list is not available yet.", "Daftar slot belum tersedia.")
	}
	if n-1 == sl.Current {
		return F("The modem already uses %s.", "Modem sudah memakai %s.", sl.SlotLabel(n-1))
	}
	if !sl.Switchable {
		return S("This modem reports only one selectable slot.", "Modem ini hanya melaporkan satu slot yang bisa dipilih.")
	}
	t.act("switch_sim_slot", Args{"slot": float64(n)})
	return S("The modem goes offline for about a minute while it switches; if the new slot has no usable card it returns to the current slot by itself.",
		"Modem terputus sekitar satu menit selama berpindah; bila slot baru tidak berisi kartu yang bisa dipakai, modem kembali ke slot sekarang dengan sendirinya.")
}

func slotInfo(t *turn, slot int) (modem.SlotInfo, bool) {
	if sl := t.s.Slots; sl != nil {
		for _, in := range sl.List {
			if in.Index == slot {
				return in, true
			}
		}
	}
	return modem.SlotInfo{}, false
}

func titleSlotMark(t *turn) string {
	n := argInt(t)
	if in, ok := slotInfo(t, n-1); ok && in.Marked {
		return F("Slot %d: back to automatic detection", "Slot %d: kembali ke deteksi otomatis", n)
	}
	return F("Slot %d is a built-in eSIM chip", "Slot %d adalah chip eSIM tertanam", n)
}

func ansSlotMark(t *turn) string {
	n := argInt(t)
	in, ok := slotInfo(t, n-1)
	if !ok {
		return S("This slot is not known to the modem.", "Slot ini tidak dikenal modem.")
	}
	chip := !in.Marked
	if chip && (in.Kind == modem.SlotCard || in.Kind == modem.SlotEmpty) {
		return F("Slot %d holds a classic SIM card (or nothing), and a built-in eSIM chip is always an eUICC — so it cannot be marked as one.",
			"Slot %d berisi kartu SIM biasa (atau kosong), sedangkan chip eSIM tertanam selalu eUICC — jadi slot ini tidak bisa ditandai sebagai chip.", n)
	}
	res := t.act("set_slot_kind", Args{"slot": float64(n), "builtin_chip": chip})
	if chip {
		return res + "\n" + S("Only the label changes: the slot is now shown as eSIM (built-in chip). Choose the same question again to undo.",
			"Hanya labelnya yang berubah: slot kini ditampilkan sebagai eSIM (chip tertanam). Pilih pertanyaan yang sama lagi untuk membatalkan.")
	}
	return res + "\n" + S("The slot is identified automatically again (SIM card or eSIM card).", "Slot kembali dikenali otomatis (kartu SIM atau kartu eSIM).")
}

func ansPIN(t *turn) string {
	s := t.s
	cfg := t.e().Config().Get()
	var b strings.Builder
	switch {
	case s.SIM.Status == "SIM PIN":
		b.WriteString(S("🔐 The SIM is waiting for its PIN. ", "🔐 SIM menunggu PIN. "))
	case s.SIM.Status == "SIM PUK":
		b.WriteString(S("⛔ The SIM is blocked and needs the PUK. ", "⛔ SIM terblokir dan memerlukan PUK. "))
	case s.SIM.PINEnabled != nil && *s.SIM.PINEnabled:
		b.WriteString(S("The PIN lock is **on**: the SIM asks for the PIN every time the modem powers up. ", "Kunci PIN **aktif**: SIM meminta PIN setiap kali modem menyala. "))
	case s.SIM.PINEnabled != nil:
		b.WriteString(S("The PIN lock is **off** — the SIM starts without a PIN. ", "Kunci PIN **nonaktif** — SIM menyala tanpa PIN. "))
	default:
		b.WriteString(S("The PIN lock state has not been read yet. ", "Status kunci PIN belum terbaca. "))
	}
	if s.SIM.PINRetries != nil && s.SIM.PUKRetries != nil {
		fmt.Fprintf(&b, S("Attempts left: PIN %d, PUK %d. ", "Sisa percobaan: PIN %d, PUK %d. "), *s.SIM.PINRetries, *s.SIM.PUKRetries)
		if *s.SIM.PINRetries == 1 {
			b.WriteString(S("⚠️ One wrong PIN more blocks the card — use the PUK only from the operator. ", "⚠️ Satu kali PIN salah lagi memblokir kartu — gunakan PUK hanya dari operator. "))
		}
	}
	if cfg.AutoUnlockPIN && cfg.SimPIN != "" {
		b.WriteString(S("Automatic unlock is on (the PIN is stored encrypted with Windows DPAPI on this PC; one try per service start, so a wrong PIN never blocks the card).",
			"Buka otomatis aktif (PIN disimpan terenkripsi dengan Windows DPAPI di PC ini; satu percobaan per layanan mulai, sehingga PIN salah tidak memblokir kartu)."))
	} else {
		b.WriteString(S("On the SIM page you can enter the PIN, turn the lock on/off, change the PIN, or let the app unlock it automatically.",
			"Di halaman SIM Anda bisa memasukkan PIN, menyalakan/mematikan kunci, mengganti PIN, atau membiarkan aplikasi membukanya otomatis."))
	}
	return b.String()
}

func ansESIM(t *turn) string {
	sl := t.s.Slots
	info, err := t.e().ESIMInfo(false)
	if err != nil {
		var b strings.Builder
		if sl != nil && sl.Kind == modem.SlotCard {
			b.WriteString(F("The active slot holds a classic SIM card (%s), so there are no eSIM profiles to manage. eSIM profiles live on an eSIM card or a built-in eSIM chip.",
				"Slot aktif berisi kartu SIM biasa (%s), jadi tidak ada profil eSIM untuk dikelola. Profil eSIM ada di kartu eSIM atau chip eSIM tertanam.", sl.SlotLabel(sl.Current)))
		} else {
			b.WriteString(S("The eSIM profiles cannot be read right now: ", "Profil eSIM belum bisa dibaca: ") + err.Error())
		}
		return b.String()
	}
	var b strings.Builder
	holder := S("the eUICC", "eUICC")
	if sl != nil {
		holder = sl.SlotLabel(sl.Current)
	}
	fmt.Fprintf(&b, S("**eSIM profiles** on %s (EID %s):\n", "**Profil eSIM** di %s (EID %s):\n"), holder, MaskID(info.EID))
	if len(info.Profiles) == 0 {
		b.WriteString(S("No profiles yet — add one with an activation code or QR from the operator.\n", "Belum ada profil — tambahkan dengan kode aktivasi atau QR dari operator.\n"))
	}
	for _, p := range info.Profiles {
		st := S("off", "nonaktif")
		if p.Enabled {
			st = S("**enabled**", "**aktif**")
		}
		fmt.Fprintf(&b, S("• eSIM profile %s — %s, %s (ICCID …%s)\n", "• Profil eSIM %s — %s, %s (ICCID …%s)\n"), p.DisplayName(), nzs(p.Provider, "?"), st, last4(p.ICCID))
	}
	if n := len(info.Notifications); n > 0 {
		fmt.Fprintf(&b, S("📨 %d notification(s) waiting for the operator.\n", "📨 %d notifikasi menunggu dikirim ke operator.\n"), n)
	}
	if info.FreeNVM >= 0 {
		fmt.Fprintf(&b, S("Free eUICC memory: %d KB.", "Memori eUICC tersisa: %d KB."), info.FreeNVM/1024)
	}
	return b.String()
}

func last4(iccid string) string {
	iccid = strings.TrimRight(iccid, "Ff")
	if len(iccid) <= 4 {
		return iccid
	}
	return iccid[len(iccid)-4:]
}

func dynESIM(t *turn) []Option {
	info, err := t.e().ESIMInfo(false)
	if err != nil {
		return nil
	}
	var out []Option
	for _, p := range info.Profiles {
		if !p.Enabled && p.ICCID != "" {
			out = append(out, Option{ID: "sim.esim.on:" + last4(p.ICCID), Label: F("Enable the eSIM profile %s", "Aktifkan profil eSIM %s", p.DisplayName()), Icon: "▶", Kind: KindAction})
		}
	}
	return out
}

func ansESIMOn(t *turn) string {
	info, err := t.e().ESIMInfo(false)
	if err != nil {
		return S("The eSIM profiles cannot be read right now: ", "Profil eSIM belum bisa dibaca: ") + err.Error()
	}
	for _, p := range info.Profiles {
		if last4(p.ICCID) == t.arg {
			if p.Enabled {
				return F("The eSIM profile %s is already enabled.", "Profil eSIM %s sudah aktif.", p.DisplayName())
			}
			t.act("esim_enable_profile", Args{"profile": t.arg})
			return S("The modem is offline for about a minute while the profile switches; if the new profile does not come up, the previous one is restored automatically.",
				"Modem terputus sekitar satu menit selama profil berganti; bila profil baru tidak menyala, profil sebelumnya dipulihkan otomatis.")
		}
	}
	return S("That eSIM profile is not on the card any more.", "Profil eSIM itu sudah tidak ada di kartu.")
}

func ansESIMNotify(t *turn) string {
	if es := t.s.ESIM; es == nil || !es.Available {
		return S("No eSIM is available on the active slot.", "Tidak ada eSIM di slot aktif.")
	} else if es.Notifications == 0 {
		return S("There are no pending eSIM notifications. 👍", "Tidak ada notifikasi eSIM yang tertunda. 👍")
	}
	r := t.act("esim_send_notifications", nil)
	return r + "\n" + S("Notifications tell the operator's server that a profile was installed, enabled, disabled or deleted; sending them keeps the operator's records in step.",
		"Notifikasi memberi tahu server operator bahwa profil dipasang, diaktifkan, dinonaktifkan atau dihapus; mengirimnya menjaga catatan operator tetap sesuai.")
}

func ansESIMAdd(t *turn) string {
	return S("1. Get an eSIM from your operator — you receive a QR code or an activation code (it starts with “LPA:1$”).\n2. Open **SIM & eSIM → Add an eSIM profile**, paste the code (or the SM-DP+ address and matching ID) and add the confirmation code if the operator gave one.\n3. The app downloads the profile into the active eSIM card or chip; choose “enable now” to switch to it right away (the old profile comes back automatically if the new one fails).\n4. Send the eSIM notifications afterwards.\nThis needs an eUICC in the active slot and a working internet connection (the modem's own or Wi-Fi).",
		"1. Dapatkan eSIM dari operator — Anda menerima kode QR atau kode aktivasi (diawali “LPA:1$”).\n2. Buka **SIM & eSIM → Tambah profil eSIM**, tempel kodenya (atau alamat SM-DP+ dan matching ID) dan isi kode konfirmasi bila operator memberikannya.\n3. Aplikasi mengunduh profil ke kartu atau chip eSIM di slot aktif; pilih “aktifkan sekarang” untuk langsung berpindah (profil lama kembali otomatis bila yang baru gagal).\n4. Kirim notifikasi eSIM sesudahnya.\nIni memerlukan eUICC di slot aktif dan koneksi internet yang berjalan (dari modem sendiri atau Wi-Fi).")
}

func ansAPN(t *turn) string {
	s := t.s
	cfg := t.e().Config().Get()
	var b strings.Builder
	if cfg.APN != "" {
		fmt.Fprintf(&b, S("Manual APN: **%s** (stored for this SIM).\n", "APN manual: **%s** (disimpan untuk SIM ini).\n"), cfg.APN)
	} else {
		fmt.Fprintf(&b, S("Automatic APN from the SIM operator: **%s**.\n", "APN otomatis dari operator SIM: **%s**.\n"), nzs(s.Operator.APN, "?"))
	}
	if s.PDP.APN != "" {
		fmt.Fprintf(&b, S("In use for data now: %s", "Dipakai untuk data sekarang: %s"), s.PDP.APN)
		if s.PDP.NetAPN != "" && !strings.EqualFold(s.PDP.NetAPN, s.PDP.APN) {
			fmt.Fprintf(&b, S(" (the network names it %s)", " (jaringan menyebutnya %s)"), s.PDP.NetAPN)
		}
		b.WriteString(".\n")
		if s.PDP.Active && s.Operator.APN != "" && !strings.EqualFold(s.PDP.APN, s.Operator.APN) {
			fmt.Fprintf(&b, S("That session was already open, so the app kept it; the next new connection uses **%s**.\n",
				"Sesi itu sudah terbuka, jadi aplikasi mempertahankannya; koneksi baru berikutnya memakai **%s**.\n"), s.Operator.APN)
		}
	}
	if a := attachAPN(s); a != "" {
		fmt.Fprintf(&b, S("Attach APN (context 0, set by the network): %s.\n", "APN attach (konteks 0, dari jaringan): %s.\n"), a)
	}
	b.WriteString(S("A wrong APN gives an IP without internet, or no connection at all. Leave it automatic unless your operator tells you otherwise.",
		"APN yang salah membuat IP tanpa internet, atau tidak tersambung sama sekali. Biarkan otomatis kecuali operator meminta lain."))
	return b.String()
}

func ansAPNAuto(t *turn) string {
	if t.e().Config().Get().APN == "" {
		return S("The APN is already automatic.", "APN sudah otomatis.")
	}
	t.act("set_apn", Args{"apn": ""})
	return ""
}

func ansSimInfo(t *turn) string {
	s := t.s
	if s.SIM.ICCID == "" && s.SIM.IMSI == "" {
		if m := modemMissing(t); m != "" {
			return m
		}
		return simLine(s)
	}
	var b strings.Builder
	b.WriteString(simLine(s) + "\n")
	fmt.Fprintf(&b, "• ICCID %s\n• IMSI %s\n", MaskID(s.SIM.ICCID), MaskID(s.SIM.IMSI))
	if s.SIM.MCC != "" {
		fmt.Fprintf(&b, S("• Network code MCC %s / MNC %s", "• Kode jaringan MCC %s / MNC %s"), s.SIM.MCC, s.SIM.MNC)
		if s.SIM.HomeName != "" {
			b.WriteString(" — " + s.SIM.HomeName)
		}
		b.WriteString("\n")
	}
	if s.SIM.SMSC != "" {
		fmt.Fprintf(&b, S("• SMS centre %s\n", "• Pusat SMS %s\n"), MaskNumber(s.SIM.SMSC))
	}
	if sl := s.Slots; sl != nil {
		b.WriteString(S("• Slot: ", "• Slot: ") + sl.SlotLabel(sl.Current) + "\n")
	}
	if es := s.ESIM; es != nil && es.Available && es.EID != "" {
		b.WriteString("• EID " + MaskID(es.EID) + "\n")
	}
	if s.SIM.Number != "" {
		fmt.Fprintf(&b, S("• Phone number %s (%s)\n", "• Nomor HP %s (%s)\n"), MaskNumber(s.SIM.Number), engine.NumberSourceText(s.SIM.NumberSource))
	}
	if s.SIM.PINRetries != nil && s.SIM.PUKRetries != nil {
		fmt.Fprintf(&b, S("• Attempts left: PIN %d, PUK %d\n", "• Sisa percobaan: PIN %d, PUK %d\n"), *s.SIM.PINRetries, *s.SIM.PUKRetries)
	}
	b.WriteString(S("Identifiers are masked on purpose — never share them in full.", "Identitas sengaja disamarkan — jangan pernah membagikannya utuh."))
	return b.String()
}

// ----------------------------------------------------------------------------
// phone number

func ansNumber(t *turn) string {
	s := t.s
	if !s.SIM.Ready {
		if m := modemMissing(t); m != "" {
			return m
		}
		return simLine(s) + " " + S("The phone number belongs to the active SIM, so it appears once the SIM is ready.", "Nomor HP milik SIM aktif, jadi muncul setelah SIM siap.")
	}
	v := t.e().LineNumber()
	form := S("the active line", "jalur aktif")
	if s.SIM.Type != "" {
		form = modem.FormLabel(s.SIM.Type)
	}
	var b strings.Builder
	if v.Number != "" {
		fmt.Fprintf(&b, S("📞 The number of this line is **%s** — %s, %s.\n", "📞 Nomor HP jalur ini **%s** — %s, %s.\n"), MaskNumber(v.Number), form, v.SourceText)
		b.WriteString(S("It is masked here; the SIM & eSIM page shows it in full with a copy button.", "Di sini nomor disamarkan; halaman SIM & eSIM menampilkannya utuh dengan tombol salin."))
	} else {
		fmt.Fprintf(&b, S("%s does not store its own number — normal for prepaid SIMs (the modem's AT+CNUM answer is empty).",
			"%s tidak menyimpan nomornya sendiri — wajar untuk kartu SIM prabayar (jawaban AT+CNUM modem kosong)."), upperFirst(form))
		if len(v.Services) > 0 {
			sv := v.Services[0]
			b.WriteString("\n" + F("Ask the operator: the free SMS “%s” to %s replies with your number, and the app saves it for this SIM by itself.",
				"Tanyakan ke operator: SMS gratis “%s” ke %s membalas dengan nomor Anda, dan aplikasi menyimpannya untuk SIM ini dengan sendirinya.", sv.Text, sv.To))
		} else {
			b.WriteString("\n" + S("You can type it on the SIM & eSIM page; the app remembers it for this SIM.", "Anda bisa mengetiknya di halaman SIM & eSIM; aplikasi mengingatnya untuk SIM ini."))
		}
	}
	if sg := v.Suggestion; sg != nil {
		b.WriteString("\n" + F("💡 An earlier reply from %s (%s) names the number %s — use it if this SIM received that reply.",
			"💡 Balasan sebelumnya dari %s (%s) menyebut nomor %s — pakai bila SIM inilah yang menerimanya.", sg.From, tglText(sg.At), MaskNumber(sg.Number)))
	}
	if es := s.ESIM; es != nil && es.Available && es.Profiles > 1 {
		b.WriteString("\n" + S("Each eSIM profile keeps its own number: the eSIM list shows the ones already known.", "Tiap profil eSIM menyimpan nomornya sendiri: daftar eSIM menampilkan yang sudah diketahui."))
	}
	return b.String()
}

func dynNumber(t *turn) []Option {
	if !t.s.SIM.Ready || t.s.SIM.NumberSource == engine.NumberFromSIM {
		return nil
	}
	var out []Option
	for _, sv := range t.s.Operator.SMSServices {
		if sv.QuotesNumber {
			out = append(out, Option{ID: "msg.balance.sms:" + sv.ID, Label: F("Ask the operator for my number (free SMS “%s” to %s)", "Tanya nomor saya ke operator (SMS gratis “%s” ke %s)", sv.Text, sv.To), Icon: "✉", Kind: KindAction})
		}
	}
	return out
}

func hasNumberSuggestion(t *turn) bool {
	return t.s.SIM.Ready && t.e().LineNumber().Suggestion != nil
}

func ansNumberUse(t *turn) string {
	if !t.s.SIM.Ready {
		return S("The SIM is not ready yet.", "SIM belum siap.")
	}
	sg := t.e().LineNumber().Suggestion
	if sg == nil {
		return S("No operator reply in the inbox names a phone number. Ask the operator first (free SMS), or type the number on the SIM & eSIM page.",
			"Tidak ada balasan operator di kotak masuk yang menyebut nomor telepon. Tanyakan ke operator dulu (SMS gratis), atau ketik nomornya di halaman SIM & eSIM.")
	}
	t.act("use_reply_phone_number", nil)
	return S("Confirm only if this SIM received that reply — the inbox does not record which SIM a message came to.",
		"Konfirmasi hanya bila SIM ini yang menerima balasan itu — kotak masuk tidak mencatat SIM mana yang menerima pesan.")
}

func ansNumberRefresh(t *turn) string {
	if m := modemMissing(t); m != "" {
		return m
	}
	return t.act("refresh_phone_number", nil)
}

func upperFirst(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	return strings.ToUpper(string(r[0])) + string(r[1:])
}

// ----------------------------------------------------------------------------
// IMS

func ansIMS(t *turn) string {
	if m := modemMissing(t); m != "" {
		return m
	}
	st, err := t.e().IMSStatus()
	if err != nil {
		return S("The modem cannot report the IMS state: ", "Modem tidak dapat melaporkan status IMS: ") + err.Error()
	}
	if !st.Known {
		return S("The modem does not report the IMS state.", "Modem tidak melaporkan status IMS.")
	}
	var b strings.Builder
	if st.Registered {
		b.WriteString(S("✅ The modem is registered with the operator's IMS core", "✅ Modem terdaftar di inti IMS operator"))
		if st.Voice {
			b.WriteString(S(", and IMS voice (VoLTE) is available on this cell.", ", dan suara IMS (VoLTE) tersedia di sel ini."))
		} else {
			b.WriteString(S(", but this cell offers no IMS voice.", ", tetapi sel ini tidak menyediakan suara IMS."))
		}
		b.WriteString("\n" + S("USSD codes can be carried over IMS on this network.", "Kode USSD dapat dibawa lewat IMS di jaringan ini."))
		return b.String()
	}
	b.WriteString(S("❌ The modem is **not registered with IMS** (the operator's VoLTE core). Data and SMS work over LTE without it.",
		"❌ Modem **tidak terdaftar di IMS** (inti VoLTE operator). Data dan SMS tetap berjalan lewat LTE tanpanya."))
	b.WriteString("\n" + S("On networks without 2G/3G, USSD codes and calls need IMS — the operator does not offer IMS to this modem, which is why codes like *123# get no answer. The operator's SMS services work instead.",
		"Di jaringan tanpa 2G/3G, kode USSD dan panggilan memerlukan IMS — operator tidak membuka IMS untuk modem ini, karena itu kode seperti *123# tidak dijawab. Layanan SMS operator bisa dipakai sebagai gantinya."))
	return b.String()
}

// ----------------------------------------------------------------------------
// network settings

func ansNet(t *turn) string {
	cfg := t.e().Config().Get()
	s := t.s
	b := F("Mode: %s • DNS: %s • Operator: %s", "Mode: %s • DNS: %s • Operator: %s", modeLabel(cfg.NetworkMode),
		map[bool]string{true: S("custom", "kustom"), false: S("from the operator", "dari operator")}[cfg.DNSMode == "custom"],
		map[bool]string{true: cfg.Operator, false: S("automatic", "otomatis")}[cfg.Operator != ""])
	if s.FiveG != nil {
		b += " • 5G: " + fiveGLabel(s.FiveG.Mode)
	}
	if !s.RadioOn && s.Port != "" {
		b += "\n" + S("✈ The radio is off (airplane mode).", "✈ Radio mati (mode pesawat).")
	}
	return b
}

func modeNot(id string) func(t *turn) bool {
	return func(t *turn) bool { return t.e().Config().Get().NetworkMode != id }
}

func ansMode(t *turn) string {
	cfg := t.e().Config().Get()
	b := F("Network mode: **%s**.", "Mode jaringan: **%s**.", modeLabel(cfg.NetworkMode))
	if t.s.Signal.Tech != "" {
		b += F(" Connected technology now: %s.", " Teknologi saat ini: %s.", t.s.Signal.Tech)
	}
	b += "\n" + S("Automatic is best almost everywhere. “4G LTE only” can be steadier where 5G is weak; “5G only (SA)” works only where the operator runs standalone 5G. Band locks are kept when you change the mode.",
		"Otomatis paling baik hampir di mana pun. “4G LTE saja” bisa lebih stabil di tempat 5G lemah; “5G saja (SA)” hanya bekerja bila operator menjalankan 5G standalone. Kunci band tetap dipertahankan saat mode diganti.")
	return b
}

func setMode(id string) func(t *turn) string {
	return func(t *turn) string {
		if m := modemMissing(t); m != "" {
			return m
		}
		cfg := t.e().Config().Get()
		t.act("set_network_mode", Args{"mode": id, "umts_bands": cfg.BandsUMTS, "lte_bands": cfg.BandsLTE, "nr_bands": cfg.BandsNR})
		return ""
	}
}

func bandsLocked(t *turn) bool {
	cfg := t.e().Config().Get()
	return len(cfg.BandsLTE)+len(cfg.BandsNR)+len(cfg.BandsUMTS) > 0
}

func ansBands(t *turn) string {
	cfg := t.e().Config().Get()
	bc := t.s.BandConfig
	var b strings.Builder
	if bandsLocked(t) {
		fmt.Fprintf(&b, S("🔒 Bands are locked: %s; %s.\n", "🔒 Band dikunci: %s; %s.\n"), bandList("LTE", "B", cfg.BandsLTE), bandList("5G", "n", cfg.BandsNR))
	} else {
		b.WriteString(S("🔓 All bands are allowed (no lock).\n", "🔓 Semua band diizinkan (tanpa kunci).\n"))
	}
	if !bc.All && (len(bc.LTE) > 0 || len(bc.NR) > 0) {
		fmt.Fprintf(&b, S("The modem reports: %s; %s.\n", "Modem melaporkan: %s; %s.\n"), bandList("LTE", "B", bc.LTE), bandList("5G", "n", bc.NR))
	}
	if c := t.s.Signal.Serving; c != nil && c.Band != "" {
		fmt.Fprintf(&b, S("Serving band now: %s.\n", "Band yang melayani sekarang: %s.\n"), c.Band)
	}
	if caps := t.s.BandCaps; caps.Valid {
		fmt.Fprintf(&b, S("Supported by this modem: %s; %s.\n", "Didukung modem ini: %s; %s.\n"), bandList("LTE", "B", caps.LTE), bandList("5G", "n", caps.NR))
	}
	b.WriteString(S("Lock bands on the **Signal** page, under **Network mode & bands**, only when one band is clearly better where you are; if that band disappears the modem loses the connection, so unlock when you move.",
		"Kunci band di halaman **Sinyal**, bagian **Mode jaringan & band**, hanya bila satu band jelas lebih baik di lokasi Anda; bila band itu hilang, modem kehilangan koneksi — buka kunci saat berpindah tempat."))
	return b.String()
}

func ansUnlockBands(t *turn) string {
	if !bandsLocked(t) {
		return S("All bands are already allowed.", "Semua band sudah diizinkan.")
	}
	if m := modemMissing(t); m != "" {
		return m
	}
	t.act("set_network_mode", Args{"mode": t.e().Config().Get().NetworkMode})
	return ""
}

func ansOperator(t *turn) string {
	cfg := t.e().Config().Get()
	s := t.s
	b := F("Serving network: %s; SIM operator: %s.", "Jaringan yang melayani: %s; operator SIM: %s.", nzs(operatorName(s), "?"), nzs(s.Operator.Home, "?"))
	if cfg.Operator != "" {
		b += "\n" + F("Selection: manual (%s). If that network is out of reach the modem has no service — choose automatic below.",
			"Pemilihan: manual (%s). Bila jaringan itu tidak terjangkau, modem tidak mendapat layanan — pilih otomatis di bawah.", cfg.Operator)
	} else {
		b += "\n" + S("Selection: automatic — the modem picks the SIM's home network. A manual choice (**Signal** page → **Scan networks**) is only useful abroad or for testing.",
			"Pemilihan: otomatis — modem memilih jaringan asal SIM. Pilihan manual (halaman **Sinyal** → **Pindai jaringan**) hanya berguna di luar negeri atau untuk pengujian.")
	}
	return b
}

func ansDNS(t *turn) string {
	cfg := t.e().Config().Get()
	var b strings.Builder
	if cfg.DNSMode == "custom" && len(cfg.CustomDNS) > 0 {
		fmt.Fprintf(&b, S("Custom DNS: %s.\n", "DNS kustom: %s.\n"), strings.Join(cfg.CustomDNS, ", "))
	} else {
		b.WriteString(S("DNS from the operator (automatic).\n", "DNS dari operator (otomatis).\n"))
	}
	if len(t.s.Net.DNS) > 0 {
		fmt.Fprintf(&b, S("The modem adapter uses: %s.\n", "Adaptor modem memakai: %s.\n"), strings.Join(t.s.Net.DNS, ", "))
	}
	b.WriteString(S("DNS turns names (example.com) into addresses. A public DNS can be faster or avoid an operator's DNS blocking; the operator's DNS is usually closest. Changing it does not change your speed or quota.",
		"DNS mengubah nama (example.com) menjadi alamat. DNS publik bisa lebih cepat atau menghindari pemblokiran DNS operator; DNS operator biasanya paling dekat. Menggantinya tidak mengubah kecepatan atau kuota."))
	if !t.s.Elevated {
		b.WriteString("\n" + S("Changing DNS needs the installed service.", "Mengubah DNS memerlukan layanan yang terpasang."))
	}
	return b.String()
}

func setDNS(servers []string) func(t *turn) string {
	return func(t *turn) string {
		if servers == nil {
			t.act("set_dns", Args{"mode": "modem"})
			return ""
		}
		list := make([]any, len(servers))
		for i, s := range servers {
			list[i] = s
		}
		t.act("set_dns", Args{"mode": "custom", "servers": list})
		return ""
	}
}

func ansAttach(t *turn) string {
	s := t.s
	var b strings.Builder
	b.WriteString(S("On 4G/5G the modem opens a default data bearer while it registers. The FM350 keeps that **attach APN** in PDP context 0, filled in by the network; the app's data connection uses context 1 with your APN.\n",
		"Di jaringan 4G/5G, modem membuka bearer data bawaan saat mendaftar. FM350 menyimpan **APN attach** itu di konteks PDP 0, diisi oleh jaringan; koneksi data aplikasi memakai konteks 1 dengan APN Anda.\n"))
	if len(s.PDPDefs) > 0 {
		b.WriteString(S("**Defined contexts:**\n", "**Konteks terdefinisi:**\n"))
		for _, d := range s.PDPDefs {
			role := ""
			switch d.CID {
			case 0:
				role = S(" — attach (network)", " — attach (jaringan)")
			case 1:
				role = S(" — data (app)", " — data (aplikasi)")
			}
			fmt.Fprintf(&b, "• cid %d: %s %s%s\n", d.CID, nzs(d.APN, "–"), d.Type, role)
		}
	}
	b.WriteString(S("A different attach APN (e.g. “smartfren4g” next to “internet”) is normal and needs no change.", "APN attach yang berbeda (mis. “smartfren4g” di samping “internet”) itu normal dan tidak perlu diubah."))
	return b.String()
}

func ansAirplane(t *turn) string {
	if m := modemMissing(t); m != "" {
		return m
	}
	if t.s.RadioOn {
		return S("The radio is on. Airplane mode turns it off (no signal, no data) — useful to save power or to force a completely fresh registration when you turn it back on.",
			"Radio menyala. Mode pesawat mematikannya (tanpa sinyal, tanpa data) — berguna untuk hemat daya atau memaksa pendaftaran yang benar-benar baru saat dinyalakan kembali.")
	}
	return S("✈ The radio is off (airplane mode): no signal and no data until you turn it back on.", "✈ Radio mati (mode pesawat): tanpa sinyal dan tanpa data sampai dinyalakan kembali.")
}

func ansClock(t *turn) string {
	if m := modemMissing(t); m != "" {
		return m
	}
	ci, err := t.e().ModemClock()
	if err != nil {
		return S("The modem clock cannot be read: ", "Jam modem tidak dapat dibaca: ") + err.Error()
	}
	d := ci.DriftSeconds
	abs := d
	if abs < 0 {
		abs = -abs
	}
	b := F("Modem clock: %s (Windows: %s).", "Jam modem: %s (Windows: %s).", ci.Modem.Format("2006-01-02 15:04:05"), ci.PC.Format("15:04:05"))
	if ci.OK {
		b += " " + F("✅ Within %.0f s of Windows time.", "✅ Selisih %.0f dtk dari jam Windows.", abs)
	} else {
		b += " " + F("⚠️ Off by %s — SMS time stamps and logs look wrong. Set it to the Windows time below.",
			"⚠️ Meleset %s — waktu SMS dan log terlihat salah. Samakan dengan jam Windows di bawah.", durText(time.Duration(abs)*time.Second))
	}
	return b
}

func ansSchedules(t *turn) string {
	cfg := t.e().Config().Get()
	var b strings.Builder
	if len(cfg.Schedules) == 0 {
		b.WriteString(S("No schedules yet. On the Settings page you can plan actions such as reconnecting every night, airplane mode at night, a daily speed test or a balance check.\n",
			"Belum ada jadwal. Di halaman Pengaturan Anda bisa merencanakan tindakan seperti sambung ulang tiap malam, mode pesawat di malam hari, uji kecepatan harian atau cek pulsa.\n"))
	} else {
		b.WriteString(S("**Your schedules:**\n", "**Jadwal Anda:**\n"))
		for _, sc := range cfg.Schedules {
			st := "✅"
			if !sc.Enabled {
				st = "⏸"
			}
			fmt.Fprintf(&b, "%s %s %s — %s\n", st, sc.Time, scheduleDays(sc.Days), engine.ScheduleActionLabel(sc.Action))
		}
	}
	runs := t.e().ScheduleRuns()
	if len(runs) > 0 {
		b.WriteString(S("**Last runs:**\n", "**Terakhir dijalankan:**\n"))
		for i := len(runs) - 1; i >= 0 && i >= len(runs)-3; i-- {
			r := runs[i]
			mark := "✅"
			if !r.OK {
				mark = "❌"
			}
			fmt.Fprintf(&b, "%s %s — %s", mark, tglText(r.Time), engine.ScheduleActionLabel(r.Action))
			if r.Error != "" {
				b.WriteString(": " + r.Error)
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

func scheduleDays(days []int) string {
	if len(days) == 0 || len(days) == 7 {
		return S("every day", "setiap hari")
	}
	names := []string{S("Sunday", "Minggu"), S("Monday", "Senin"), S("Tuesday", "Selasa"), S("Wednesday", "Rabu"), S("Thursday", "Kamis"), S("Friday", "Jumat"), S("Saturday", "Sabtu")}
	var out []string
	for _, d := range days {
		if d >= 0 && d < 7 {
			out = append(out, names[d])
		}
	}
	return strings.Join(out, ", ")
}

func dynSchedules(t *turn) []Option {
	var out []Option
	for _, sc := range t.e().Config().Get().Schedules {
		if len(out) >= 4 {
			break
		}
		out = append(out, Option{ID: "net.schedule.run:" + sc.ID, Label: F("Run now: %s %s", "Jalankan sekarang: %s %s", engine.ScheduleActionLabel(sc.Action), sc.Time), Icon: "▶", Kind: KindAction})
	}
	return out
}

// ----------------------------------------------------------------------------
// troubleshooting

func ansFix(t *turn) string {
	s := t.s
	switch {
	case s.Port == "":
		return F("Status: %s. Start with **Modem not detected**.", "Status: %s. Mulai dari **Modem tidak terdeteksi**.", s.StateText)
	case !s.SIM.Ready:
		return F("Status: %s. Start with **SIM not detected / locked**.", "Status: %s. Mulai dari **SIM tidak terdeteksi / terkunci**.", s.StateText)
	case s.State == engine.StateConnected && !s.Net.Internet:
		return S("The modem is connected but the internet does not answer — start with **Connected but no internet**.", "Modem terhubung tetapi internet tidak merespons — mulai dari **Terhubung tanpa internet**.")
	}
	return F("Status: %s. Pick the problem, or run a full check-up.", "Status: %s. Pilih masalahnya, atau jalankan pemeriksaan lengkap.", s.StateText)
}

func ansDiagnose(t *turn) string {
	d := t.e().Diagnose(t.ctx)
	t.data = d
	var b strings.Builder
	icon := map[string]string{engine.CheckOK: "✅", engine.CheckInfo: "ℹ️", engine.CheckWarn: "⚠️", engine.CheckFail: "❌", engine.CheckSkip: "⏭"}
	b.WriteString(icon[d.Status] + " " + d.Summary + "\n")
	shown := 0
	for _, c := range d.Checks {
		if c.Status != engine.CheckFail && c.Status != engine.CheckWarn {
			continue
		}
		fmt.Fprintf(&b, "%s **%s**: %s", icon[c.Status], c.Title, c.Detail)
		if c.Fix != "" {
			b.WriteString(" ➡ " + c.Fix)
		}
		b.WriteString("\n")
		shown++
	}
	ok := 0
	for _, c := range d.Checks {
		if c.Status == engine.CheckOK {
			ok++
		}
	}
	if shown == 0 {
		fmt.Fprintf(&b, S("All %d checks passed.", "Semua %d pemeriksaan lolos."), ok)
	} else {
		fmt.Fprintf(&b, S("%d checks passed; the buttons below fix what was found.", "%d pemeriksaan lolos; tombol di bawah memperbaiki temuan."), ok)
	}
	return b.String()
}

// diagActionNode maps a diagnosis action to the question that handles it.
var diagActionNode = map[string]string{
	"install": "app.service", "unlock_pin": "sim.pin", "enter_puk": "sim.pin", "sim_menu": "fix.sim",
	"esim_notifications": "sim.esim.notify", "install_driver": "fix.driver", "stop_legacy": "fix.busy",
	"reconnect": "conn.reconnect", "restart_radio": "fix.radio", "reset_usb": "fix.usb", "airplane_off": "net.airplane.off",
	"set_apn": "sim.apn", "route_modem": "conn.route.modem", "connect": "conn.connect",
}

func dynDiagnose(t *turn) []Option {
	d, ok := t.data.(engine.Diagnosis)
	if !ok {
		return nil
	}
	var out []Option
	seen := map[string]bool{}
	for _, c := range d.Checks {
		id := diagActionNode[c.Action]
		if id == "" || seen[id] || (c.Status != engine.CheckFail && c.Status != engine.CheckWarn && c.Status != engine.CheckInfo) {
			continue
		}
		if o, ok := t.a.option(id); ok {
			seen[id] = true
			o.Icon = "🔧"
			out = append(out, o)
		}
	}
	return out
}

func ansNoInternet(t *turn) string {
	s := t.s
	var b strings.Builder
	b.WriteString(S("**Checks, in order:**\n", "**Pemeriksaan, berurutan:**\n"))
	if s.State != engine.StateConnected {
		fmt.Fprintf(&b, S("1. ❌ The modem is not connected (%s) — connect first.\n", "1. ❌ Modem belum terhubung (%s) — sambungkan dulu.\n"), s.StateText)
	} else {
		fmt.Fprintf(&b, S("1. ✅ Connected, IP %s.\n", "1. ✅ Terhubung, IP %s.\n"), nzs(s.Net.IP, s.PDP.IP))
	}
	if s.Net.Internet {
		fmt.Fprintf(&b, S("2. ✅ The internet answers right now (%.0f ms) — if a website fails, the problem is that site or a VPN.\n", "2. ✅ Internet merespons saat ini (%.0f ms) — bila satu situs gagal, masalahnya di situs itu atau VPN.\n"), s.Net.LatencyMs)
	} else {
		b.WriteString(S("2. ❌ The internet does not answer through the modem.\n", "2. ❌ Internet tidak merespons lewat modem.\n"))
	}
	if u := s.Usage; u.Blocked {
		b.WriteString(S("3. ⛔ The app's data limit blocks the connection (Data & quota).\n", "3. ⛔ Batas kuota aplikasi memblokir koneksi (Data & kuota).\n"))
	} else {
		b.WriteString(S("3. Check the operator balance: an exhausted package keeps the IP but stops the traffic — **Check balance & quota**.\n",
			"3. Cek pulsa ke operator: paket yang habis tetap memberi IP tetapi menghentikan lalu lintas — **Cek pulsa & kuota**.\n"))
	}
	fmt.Fprintf(&b, S("4. APN: %s — a wrong manual APN gives an IP without internet.\n", "4. APN: %s — APN manual yang salah memberi IP tanpa internet.\n"), nzs(t.e().Config().Get().APN, S("automatic", "otomatis")))
	if s.Net.CheckVia == "dns" || s.Net.CheckVia == "system" {
		b.WriteString(S("5. A VPN/firewall filters the modem: turn it off briefly to compare.\n", "5. VPN/firewall menyaring modem: matikan sebentar untuk membandingkan.\n"))
	}
	if !s.Net.ViaModem && s.Net.DefaultVia != "" {
		fmt.Fprintf(&b, S("6. Windows sends the traffic through %s, not the modem — see **Which connection does Windows use?**\n", "6. Windows mengirim lalu lintas lewat %s, bukan modem — lihat **Koneksi mana yang dipakai Windows?**\n"), s.Net.DefaultVia)
	}
	b.WriteString(S("➡ If everything looks right: **Reconnect** renews the IP and fixes most cases; a radio restart is the next step.",
		"➡ Bila semuanya tampak benar: **Sambung ulang** memperbarui IP dan memperbaiki sebagian besar kasus; mulai ulang radio adalah langkah berikutnya."))
	return b.String()
}

func ansDrops(t *turn) string {
	var b strings.Builder
	day := 0
	reasons := map[string]int{}
	for _, r := range t.e().RecoveryLog(50) {
		if time.Since(r.Time) < 24*time.Hour {
			day++
			reasons[r.Action.String()]++
		}
	}
	if day == 0 {
		b.WriteString(S("✅ No automatic recoveries in the last 24 hours.\n", "✅ Tidak ada pemulihan otomatis dalam 24 jam terakhir.\n"))
	} else {
		fmt.Fprintf(&b, S("⚠️ %s in the last 24 hours", "⚠️ %s dalam 24 jam terakhir"), counted(day, "automatic recovery", "automatic recoveries", "pemulihan otomatis"))
		var parts []string
		for k, v := range reasons {
			parts = append(parts, fmt.Sprintf("%s ×%d", k, v))
		}
		sort.Strings(parts)
		b.WriteString(" (" + strings.Join(parts, ", ") + ").\n")
	}
	if sc := t.s.Signal.Score; sc > 0 {
		fmt.Fprintf(&b, S("Signal now: %d/100 (%s).\n", "Sinyal sekarang: %d/100 (%s).\n"), sc, qualityText(t.s.Signal.Quality))
	}
	b.WriteString(S("**Usual causes and fixes:**\n1. Weak or changing signal → better position, USB extension cable (see **Signal over the last 24 hours**).\n2. 5G appearing and disappearing → try **5G mode → NSA only** or 4G only.\n3. Loose USB cable or a USB hub → plug the modem straight into the PC.\n4. Heat → airflow.\n5. Power: a dock, hub or laptop power saving can cut the USB power — plug the modem straight into the PC.\nThe service reconnects by itself after a drop — the recoveries above are that self-healing at work.",
		"**Penyebab umum dan perbaikannya:**\n1. Sinyal lemah atau berubah-ubah → posisi lebih baik, kabel USB ekstensi (lihat **Sinyal dalam 24 jam terakhir**).\n2. 5G muncul-hilang → coba **Mode 5G → Hanya NSA** atau 4G saja.\n3. Kabel USB longgar atau hub USB → colokkan modem langsung ke PC.\n4. Panas → beri aliran udara.\n5. Daya: dok, hub atau penghematan daya laptop bisa memutus daya USB — colokkan modem langsung ke PC.\nLayanan menyambung ulang sendiri setelah terputus — pemulihan di atas adalah penyembuhan otomatis itu."))
	return b.String()
}

func ansNotFound(t *turn) string {
	s := t.s
	d := s.Device
	var b strings.Builder
	switch {
	case s.Port != "":
		fmt.Fprintf(&b, S("✅ The modem is detected on %s", "✅ Modem terdeteksi di %s"), s.Port)
		if s.Modem.Model != "" {
			b.WriteString(" (" + strings.TrimSpace(s.Modem.Manufacturer+" "+s.Modem.Model) + ")")
		}
		b.WriteString(".\n")
	case d.Present && !d.DriverOK:
		b.WriteString(S("⚠️ Windows sees the modem but its serial driver is missing — install the driver (button below).\n", "⚠️ Windows melihat modem tetapi driver serialnya belum ada — pasang driver (tombol di bawah).\n"))
	case d.Present:
		b.WriteString(S("⚠️ Windows sees the modem but the app cannot open its AT port yet.\n", "⚠️ Windows melihat modem tetapi aplikasi belum bisa membuka port AT-nya.\n"))
	default:
		b.WriteString(S("❌ Windows does not see the modem on USB right now.\n", "❌ Windows tidak melihat modem di USB saat ini.\n"))
	}
	if len(s.Legacy) > 0 {
		fmt.Fprintf(&b, S("🔒 %d other program(s) hold the modem port — see **Is another program using the modem port?**\n", "🔒 %d program lain memegang port modem — lihat **Apakah program lain memakai port modem?**\n"), len(s.Legacy))
	}
	b.WriteString(S("**Steps:**\n1. Plug the modem straight into a USB 3 port (no hub), wait 30 s.\n2. Install the bundled driver if Windows shows an unknown device.\n3. Close other modem tools (old Fibocom Connect scripts, other modem apps) — only one program can use the port.\n4. Reset the USB device, or unplug and plug in again.\n5. Still nothing: try another port/cable; the modem's LED should light.",
		"**Langkah:**\n1. Colokkan modem langsung ke port USB 3 (tanpa hub), tunggu 30 dtk.\n2. Pasang driver bawaan bila Windows menampilkan perangkat tak dikenal.\n3. Tutup alat modem lain (skrip Fibocom Connect lama, aplikasi modem lain) — hanya satu program yang bisa memakai port.\n4. Reset perangkat USB, atau cabut lalu colokkan lagi.\n5. Masih tidak ada: coba port/kabel lain; LED modem seharusnya menyala."))
	return b.String()
}

func legacyStoppable(t *turn) bool {
	for _, p := range t.s.Legacy {
		if p.Stoppable {
			return true
		}
	}
	return false
}

func ansBusy(t *turn) string {
	l := t.s.Legacy
	if len(l) == 0 {
		if t.s.Port != "" {
			return S("✅ No other program holds the modem port — the app has it.", "✅ Tidak ada program lain yang memegang port modem — aplikasi memakainya.")
		}
		return S("No other program was found on the modem port.", "Tidak ditemukan program lain di port modem.")
	}
	var b strings.Builder
	b.WriteString(S("These programs keep the modem port open (only one program can use it):\n", "Program-program ini membuka port modem (hanya satu program yang bisa memakainya):\n"))
	for _, p := range l {
		fmt.Fprintf(&b, "• %s (PID %d)", nzs(p.Label, p.Name), p.PID)
		if !p.Stoppable {
			b.WriteString(S(" — close it yourself", " — tutup sendiri"))
		}
		b.WriteString("\n")
	}
	if legacyStoppable(t) {
		b.WriteString(S("The old Fibocom Connect scripts can be stopped from here.", "Skrip Fibocom Connect lama bisa dihentikan dari sini."))
	}
	return b.String()
}

func ansFixSIM(t *turn) string {
	var b strings.Builder
	b.WriteString(simLine(t.s) + "\n")
	b.WriteString(S("**Steps:**\n1. **Locked (PIN/PUK):** enter it on the SIM page.\n2. **No card:** the modem may be using an empty slot — open **SIM slots** and switch to the slot that holds your card (an eSIM card counts as a card).\n3. **eSIM card or chip without an enabled profile:** the card answers but has no active line — enable a profile under **eSIM profiles**.\n4. **Card failure:** power the modem off, re-seat the card (clean the contacts), and try again; a card that still fails needs a replacement from the operator.",
		"**Langkah:**\n1. **Terkunci (PIN/PUK):** masukkan di halaman SIM.\n2. **Tidak ada kartu:** modem mungkin memakai slot kosong — buka **Slot SIM** dan pindah ke slot yang berisi kartu Anda (kartu eSIM juga dihitung sebagai kartu).\n3. **Kartu atau chip eSIM tanpa profil aktif:** kartu menjawab tetapi tidak punya jalur aktif — aktifkan profil di **Profil eSIM**.\n4. **Kartu gagal:** matikan modem, pasang ulang kartu (bersihkan kontaknya), lalu coba lagi; kartu yang tetap gagal perlu diganti di operator."))
	if sl := t.s.Slots; sl != nil && len(sl.List) > 0 {
		b.WriteString("\n" + slotLines(sl))
	}
	return b.String()
}

func ansLastFail(t *turn) string {
	if m := modemMissing(t); m != "" {
		return m
	}
	r, err := t.e().LastFailure()
	if err != nil {
		return S("The modem cannot report the last failure: ", "Modem tidak dapat melaporkan kegagalan terakhir: ") + err.Error()
	}
	if strings.TrimSpace(r) == "" || strings.Contains(strings.ToUpper(r), "NONE") {
		b := S("The modem has no failure recorded for the last connection attempt — it ended normally.", "Modem tidak mencatat kegagalan pada percobaan koneksi terakhir — berakhir normal.")
		if t.s.LastError != "" {
			b += "\n" + S("The app's last error: ", "Kesalahan terakhir aplikasi: ") + t.s.LastError
		}
		return b
	}
	b := S("The network's last reject reason: ", "Alasan penolakan terakhir dari jaringan: ") + r
	if h := t.s.ErrorHelp; h != nil && h.Hint != "" {
		b += "\n➡ " + h.Hint
	}
	return b
}

// inventoryHighlights are the facts the summary names, in order.
var inventoryHighlights = []struct{ section, key string }{
	{"device", "model"}, {"device", "firmware"}, {"device", "temperature"}, {"device", "clock"},
	{"sim", "line_form"}, {"sim", "line_number"}, {"sim", "pin_attempts"}, {"sim", "slots"},
	{"network", "operator"}, {"network", "reg_cs"}, {"network", "reg_eps"}, {"network", "reg_5gs"}, {"network", "fiveg"}, {"network", "ims"},
	{"radio", "ca"}, {"data", "qos"}, {"messages", "sms_storage"}, {"diag", "last_failure"},
}

func ansInventory(t *turn) string {
	if m := modemMissing(t); m != "" {
		return m
	}
	if _, err := t.run(ToolByName("read_modem_inventory"), nil); err != nil {
		return S("The modem could not be read: ", "Modem tidak dapat dibaca: ") + err.Error()
	}
	inv, ok := t.e().LastInventory()
	if !ok {
		return S("The modem could not be read.", "Modem tidak dapat dibaca.")
	}
	var b strings.Builder
	fmt.Fprintf(&b, S("📋 **%d facts read** (%d AT commands, %s s): %d answered, %d empty, %d not offered by this modem, %d errors.\n\n",
		"📋 **%d data terbaca** (%d perintah AT, %s dtk): %d terjawab, %d kosong, %d tidak disediakan modem ini, %d galat.\n\n"),
		len(inv.Facts), inv.Commands, dec1(inv.Seconds), inv.Counts[modem.FactOK], inv.Counts[modem.FactEmpty], inv.Counts[modem.FactUnsupported], inv.Counts[modem.FactError])
	find := func(sec, key string) (modem.Fact, bool) {
		for _, f := range inv.Facts {
			if f.Section == sec && f.Key == key {
				return f, true
			}
		}
		return modem.Fact{}, false
	}
	for _, h := range inventoryHighlights {
		if f, ok := find(h.section, h.key); ok && (f.Status == modem.FactOK || f.Status == modem.FactEmpty) && f.Value.String() != "" {
			fmt.Fprintf(&b, "• **%s**: %s\n", f.Label.String(), preview(f.Value.String(), 140))
		}
	}
	var missing []string
	for _, f := range inv.Facts {
		if f.Status == modem.FactUnsupported {
			missing = append(missing, f.Label.String())
		}
	}
	if len(missing) > 0 {
		b.WriteString("\n" + S("Not offered by this modem: ", "Tidak disediakan modem ini: ") + strings.Join(missing, ", ") + ".")
	}
	b.WriteString("\n" + S("Every fact, with its AT command and the modem's own reply, is on **Diagnostics → Everything the modem reports**. Identifiers stay masked.",
		"Setiap data, beserta perintah AT dan jawaban asli modem, ada di **Diagnostik → Semua data modem**. Identitas tetap disamarkan."))
	return b.String()
}

func ansReport(t *turn) string {
	return S("Open **Diagnostics** → **Support report**: **Download report** saves a text file to your Downloads folder, **View** shows it with a **Copy** button. The report summarises the modem, firmware, SIM state, slots, signal, connection, settings, recent events and logs — identifiers (IMEI, ICCID, IMSI, EID, phone numbers) and IP addresses are masked and the text of messages is left out, so you can share it in a forum, an issue or a support chat. The same page opens the log folder.",
		"Buka **Diagnostik** → **Laporan dukungan**: **Unduh laporan** menyimpan berkas teks ke folder Unduhan, **Lihat** menampilkannya dengan tombol **Salin**. Laporan merangkum modem, firmware, status SIM, slot, sinyal, koneksi, pengaturan, peristiwa terakhir dan log — identitas (IMEI, ICCID, IMSI, EID, nomor telepon) dan alamat IP disamarkan serta isi pesan tidak disertakan, sehingga aman dibagikan di forum, isu GitHub atau obrolan dukungan. Halaman yang sama membuka folder log.")
}

// ----------------------------------------------------------------------------
// lessons

func yours(p *float64, unit string) string {
	if p == nil {
		return ""
	}
	return F(" Yours now: %s.", " Milik Anda sekarang: %s.", num(p, unit))
}

func serving(t *turn) *modem.Cell {
	if c := t.s.Signal.Serving; c != nil {
		return c
	}
	return &modem.Cell{}
}

func lessonRSRP(t *turn) string {
	return S("**RSRP** (Reference Signal Received Power) is how strongly the modem hears the tower's reference signal, in dBm. It runs from about −44 (very close) to −140 (barely there): above −80 excellent, −80…−90 good, −90…−100 fair, below −100 weak. Every 3 dB is double or half the power, so −95 is half as strong as −92.",
		"**RSRP** (Reference Signal Received Power) adalah seberapa kuat modem mendengar sinyal referensi BTS, dalam dBm. Rentangnya sekitar −44 (sangat dekat) sampai −140 (hampir tidak ada): di atas −80 sangat baik, −80…−90 baik, −90…−100 cukup, di bawah −100 lemah. Setiap 3 dB berarti dua kali atau setengah daya, jadi −95 setengah kekuatan −92.") + yours(serving(t).RSRP, "dBm")
}

func lessonSINR(t *turn) string {
	return S("**SINR** (Signal to Interference plus Noise Ratio) compares the wanted signal with interference and noise, in dB. It decides the modulation: high SINR lets the modem pack more bits per symbol (up to 256-QAM), low SINR forces robust but slow coding. Above 20 dB excellent, 13…20 good, 0…13 fair, below 0 weak. A strong RSRP with a low SINR means interference — moving or turning the modem helps more than going closer.",
		"**SINR** (Signal to Interference plus Noise Ratio) membandingkan sinyal yang diinginkan dengan gangguan dan derau, dalam dB. Ia menentukan modulasi: SINR tinggi membuat modem memuat lebih banyak bit per simbol (hingga 256-QAM), SINR rendah memaksa pengodean yang kokoh tetapi lambat. Di atas 20 dB sangat baik, 13…20 baik, 0…13 cukup, di bawah 0 lemah. RSRP kuat dengan SINR rendah berarti gangguan — memindah atau memutar modem lebih membantu daripada mendekat.") + yours(serving(t).SINR, "dB")
}

func lessonRSRQ(t *turn) string {
	return S("**RSRQ** (Reference Signal Received Quality) relates RSRP to the total received power (RSSI), in dB from about −3 to −20. It falls when the cell is busy or other cells interfere: above −10 excellent, −10…−15 good, −15…−20 fair, lower weak. Good RSRP with bad RSRQ usually means a congested cell — speed improves outside peak hours.",
		"**RSRQ** (Reference Signal Received Quality) membandingkan RSRP dengan total daya yang diterima (RSSI), dalam dB sekitar −3 sampai −20. Nilainya turun saat sel padat atau sel lain mengganggu: di atas −10 sangat baik, −10…−15 baik, −15…−20 cukup, di bawahnya lemah. RSRP baik dengan RSRQ buruk biasanya berarti sel padat — kecepatan membaik di luar jam sibuk.") + yours(serving(t).RSRQ, "dB")
}

func lessonCA(t *turn) string {
	b := S("**Carrier aggregation** combines several frequency blocks (component carriers) into one wider pipe — that is what “4G+” means. The primary carrier (PCC) carries the control signalling, the secondary ones (SCC) add bandwidth, e.g. B3 20 MHz + B40 20 MHz = 40 MHz. The operator switches extra carriers on when there is data to send.",
		"**Carrier aggregation** menggabungkan beberapa blok frekuensi (component carrier) menjadi satu pipa yang lebih lebar — itulah arti “4G+”. Carrier utama (PCC) membawa sinyal kontrol, carrier sekunder (SCC) menambah bandwidth, mis. B3 20 MHz + B40 20 MHz = 40 MHz. Operator mengaktifkan carrier tambahan saat ada data yang dikirim.")
	if sig := t.s.Signal; len(sig.CA) > 1 {
		b += F(" Yours now: %s (%.0f MHz).", " Milik Anda sekarang: %s (%.0f MHz).", sig.CABands, sig.TotalBWMHz)
	}
	return b
}

func lessonNSA(t *turn) string {
	b := S("**5G NSA** (non-standalone, EN-DC): the modem keeps an LTE link to the 4G core (EPC) as the anchor and adds a 5G NR carrier for speed. **5G SA** (standalone): the modem talks NR only, to a 5G core (5GC) — lower latency and new features, but the operator must run it. The FM350 supports both; the app tells them apart from the +CSCON core network report.",
		"**5G NSA** (non-standalone, EN-DC): modem mempertahankan link LTE ke inti 4G (EPC) sebagai jangkar dan menambah carrier 5G NR untuk kecepatan. **5G SA** (standalone): modem hanya memakai NR, ke inti 5G (5GC) — latensi lebih rendah dan fitur baru, tetapi operator harus menjalankannya. FM350 mendukung keduanya; aplikasi membedakannya dari laporan inti jaringan +CSCON.")
	if arch := fiveGArch(t.s); arch != "" {
		b += "\n" + arch
	}
	return b
}

func lessonAPN(t *turn) string {
	return S("An **APN** (Access Point Name) names the gateway in the operator's network that connects you to the internet (e.g. “internet”). The operator decides which APNs work for your SIM; a wrong one gives no connection or an IP without traffic. On 4G/5G there is also the attach APN the network sets while registering — on this modem it sits in context 0.",
		"**APN** (Access Point Name) adalah nama gerbang di jaringan operator yang menghubungkan Anda ke internet (mis. “internet”). Operator menentukan APN mana yang berlaku untuk SIM Anda; APN yang salah membuat tidak tersambung atau IP tanpa lalu lintas. Di 4G/5G juga ada APN attach yang diatur jaringan saat mendaftar — di modem ini berada di konteks 0.")
}

func lessonUSSD(t *turn) string {
	return S("**USSD** codes (*123#) open a live text session with the operator's menu system. They were built for the circuit-switched voice network of 2G/3G. On 4G/5G the same codes travel inside IMS (USSD over IMS), which phones use for VoLTE. A data modem without IMS registration — like the FM350 on a 4G/5G-only network — therefore cannot reach the USSD menu, while an SMS keyword service still works.",
		"Kode **USSD** (*123#) membuka sesi teks langsung dengan sistem menu operator. Kode ini dibuat untuk jaringan suara circuit-switched 2G/3G. Di 4G/5G kode yang sama berjalan di dalam IMS (USSD over IMS), yang dipakai ponsel untuk VoLTE. Modem data tanpa pendaftaran IMS — seperti FM350 di jaringan khusus 4G/5G — karena itu tidak dapat menjangkau menu USSD, sedangkan layanan kata kunci SMS tetap berjalan.")
}

func lessonESIM(t *turn) string {
	return S("An **eSIM** is a digital subscription (profile) downloaded into an **eUICC** — a secure chip that can hold several profiles, one enabled at a time. The eUICC comes as a removable eSIM card that sits in a normal SIM slot, or as a chip soldered on the device. A download uses an activation code (QR) that points to the operator's SM-DP+ server; the app acts as the Local Profile Assistant (GSMA SGP.22), talking to the eUICC through the modem's AT commands.",
		"**eSIM** adalah langganan digital (profil) yang diunduh ke **eUICC** — chip aman yang bisa menampung beberapa profil, satu aktif dalam satu waktu. eUICC hadir sebagai kartu eSIM yang bisa dicabut dan dipasang di slot SIM biasa, atau sebagai chip yang disolder di perangkat. Unduhan memakai kode aktivasi (QR) yang menunjuk server SM-DP+ operator; aplikasi bertindak sebagai Local Profile Assistant (GSMA SGP.22), berbicara dengan eUICC lewat perintah AT modem.")
}

func lessonBand(t *turn) string {
	b := S("A **band** is a frequency range the operator is licensed for. Low bands (B5/B8 around 850–900 MHz) reach far and through walls; mid bands (B1/B3 at 2100/1800 MHz, B40/n40 at 2300 MHz) combine range and capacity; high bands (n78 at 3500 MHz) are fast but short-range. The modem picks the band; a lock forces it.",
		"**Band** adalah rentang frekuensi yang dilisensikan untuk operator. Band rendah (B5/B8 sekitar 850–900 MHz) menjangkau jauh dan menembus dinding; band menengah (B1/B3 di 2100/1800 MHz, B40/n40 di 2300 MHz) menyeimbangkan jangkauan dan kapasitas; band tinggi (n78 di 3500 MHz) cepat tetapi jangkauannya pendek. Modem memilih band; kunci band memaksanya.")
	if c := t.s.Signal.Serving; c != nil && c.Band != "" {
		b += F(" Yours now: %s.", " Milik Anda sekarang: %s.", c.Band)
	}
	return b
}

func lessonIMS(t *turn) string {
	return S("**IMS** (IP Multimedia Subsystem) is the operator's system for services over IP: voice (VoLTE/VoNR), SMS over IP and USSD over IMS. Phones register to IMS on their own; data modems such as the FM350 normally do not, which is why voice calls and USSD are unavailable here on 4G/5G-only networks, while data and classic SMS work.",
		"**IMS** (IP Multimedia Subsystem) adalah sistem operator untuk layanan lewat IP: suara (VoLTE/VoNR), SMS lewat IP dan USSD lewat IMS. Ponsel mendaftar IMS sendiri; modem data seperti FM350 umumnya tidak, karena itu panggilan suara dan USSD tidak tersedia di sini pada jaringan khusus 4G/5G, sedangkan data dan SMS biasa berjalan.")
}

func lessonRRC(t *turn) string {
	return S("**RRC** (Radio Resource Control) is the signalling link with the tower. **Connected**: the tower has given the modem radio resources and data flows. **Idle**: the modem only listens for paging and saves power; it reconnects in a few tens of milliseconds when data is needed. Switching back and forth after a few seconds of silence is normal.",
		"**RRC** (Radio Resource Control) adalah link sinyal dengan BTS. **Terhubung**: BTS memberi modem sumber daya radio dan data mengalir. **Siaga**: modem hanya mendengarkan panggilan (paging) dan hemat daya; ia tersambung lagi dalam beberapa puluh milidetik saat ada data. Berpindah bolak-balik setelah beberapa detik sepi itu normal.")
}

func lessonPCI(t *turn) string {
	b := S("**PCI** (Physical Cell ID, 0–503 on LTE, 0–1007 on NR) tells neighbouring cells apart; **EARFCN/NR-ARFCN** is the channel number that fixes the exact frequency. Together with the band they identify which tower sector serves you — a changing PCI means the modem moved to another cell.",
		"**PCI** (Physical Cell ID, 0–503 di LTE, 0–1007 di NR) membedakan sel yang bertetangga; **EARFCN/NR-ARFCN** adalah nomor kanal yang menentukan frekuensi persisnya. Bersama band, keduanya mengenali sektor BTS mana yang melayani Anda — PCI yang berubah berarti modem pindah ke sel lain.")
	if c := t.s.Signal.Serving; c != nil && c.PCI > 0 {
		b += F(" Yours now: PCI %d, ARFCN %d.", " Milik Anda sekarang: PCI %d, ARFCN %d.", c.PCI, c.ARFCN)
	}
	return b
}

func lessonFUP(t *turn) string {
	return S("**FUP** (fair usage policy) is the operator's rule that slows a line down after a set amount of data — common on “unlimited” packages. The signal stays good but the speed drops to a fixed cap until the period is renewed. The app's data counter and forecast help you see it coming; the operator's balance SMS tells the official remaining quota.",
		"**FUP** (fair usage policy) adalah aturan operator yang memperlambat jalur setelah pemakaian data tertentu — umum pada paket “unlimited”. Sinyal tetap baik tetapi kecepatan turun ke batas tetap sampai periode diperbarui. Penghitung dan prakiraan kuota aplikasi membantu melihatnya lebih awal; SMS cek pulsa operator memberi sisa kuota resmi.")
}

// ----------------------------------------------------------------------------
// app

func ansApp(t *turn) string {
	s := t.s
	svc := S("running as a Windows service", "berjalan sebagai layanan Windows")
	if !s.Elevated {
		svc = S("running without the service", "berjalan tanpa layanan")
	}
	return F("Version %s, %s. Language: English/Indonesian.", "Versi %s, %s. Bahasa: Inggris/Indonesia.", appinfo.Version, svc)
}

func ansPages(t *turn) string {
	return S("• **Dashboard** — the live network core: connection, signal, speed, data.\n• **Signal** — cells, carrier aggregation, network mode, band lock, operator, 5G and radio controls.\n• **Data** — usage, plan, limits and forecast.\n• **Stats** — speed tests and the history of speed, latency and recoveries.\n• **SMS** — messages and the operator balance check.\n• **SIM & eSIM** — slots (card / eSIM card / built-in chip), PIN, eSIM profiles, SIM contacts.\n• **Diagnostics** — check-up, all modem data, AT terminal with its dictionary, report and log.\n• **Settings** — connection and APN, DNS and route, recovery, notifications, schedules, Smart AI, language and theme.\n• **Achievements** — your level, records and history.\n• **Smart AI** — these questions, plus the explorer of all of them.",
		"• **Dasbor** — inti jaringan langsung: koneksi, sinyal, kecepatan, kuota.\n• **Sinyal** — sel, carrier aggregation, mode jaringan, kunci band, operator, 5G dan kendali radio.\n• **Kuota** — pemakaian, paket, batas dan prakiraan.\n• **Statistik** — uji kecepatan serta riwayat kecepatan, latensi dan pemulihan.\n• **SMS** — pesan dan cek pulsa operator.\n• **SIM & eSIM** — slot (kartu / kartu eSIM / chip tertanam), PIN, profil eSIM, kontak SIM.\n• **Diagnostik** — pemeriksaan, semua data modem, terminal AT beserta kamusnya, laporan dan log.\n• **Pengaturan** — koneksi dan APN, DNS dan rute, pemulihan, notifikasi, jadwal, Smart AI, bahasa dan tema.\n• **Pencapaian** — level, rekor dan riwayat Anda.\n• **Smart AI** — pertanyaan-pertanyaan ini, plus penjelajah semuanya.")
}

func ansService(t *turn) string {
	s := t.s
	var b strings.Builder
	if s.Elevated {
		fmt.Fprintf(&b, S("✅ The service “%s” runs in the background (since %s): it connects when Windows starts, reconnects after drops, tracks data and keeps the tray icon.\n",
			"✅ Layanan “%s” berjalan di latar (sejak %s): menyambung saat Windows menyala, menyambung ulang setelah putus, menghitung kuota dan menjaga ikon tray.\n"), appinfo.ServiceDisplayName, tglText(s.StartedAt))
	} else {
		b.WriteString(S("⚠️ The app runs without its service: auto-connect at Windows start, network settings and driver installation are unavailable. Install it from the setup assistant (run the exe → Install, Windows asks for permission once).\n",
			"⚠️ Aplikasi berjalan tanpa layanannya: sambung otomatis saat Windows menyala, pengaturan jaringan dan pemasangan driver tidak tersedia. Pasang dari asisten penyiapan (jalankan exe → Pasang, Windows meminta izin sekali).\n"))
	}
	fmt.Fprintf(&b, S("Version %s.", "Versi %s."), appinfo.Version)
	return b.String()
}

func ansAV(t *turn) string {
	return S("The app is a normal, unpacked Go program: it installs a Windows service, talks to the modem's serial port and changes network settings — behaviour some antivirus heuristics flag in unknown programs (a false positive), especially for new builds that few people have run yet.\n**What you can do:**\n1. Check the file: its SHA-256 checksum is published next to the exe (`.sha256.txt`); compare it with `Get-FileHash` in PowerShell.\n2. If the build is signed, Properties → Digital Signatures shows the publisher.\n3. Report the false positive so the vendor whitelists it: Microsoft Defender — https://www.microsoft.com/en-us/wdsi/filesubmission ; Avira — https://www.avira.com/en/analysis/submit .\n4. Restore the file from quarantine only after these checks.\nThe app never disables or bypasses your antivirus.",
		"Aplikasi ini program Go biasa yang tidak dikemas (unpacked): ia memasang layanan Windows, berbicara dengan port serial modem dan mengubah pengaturan jaringan — perilaku yang ditandai sebagian heuristik antivirus pada program yang belum dikenal (false positive), terutama untuk build baru yang belum banyak dijalankan orang.\n**Yang bisa Anda lakukan:**\n1. Periksa berkasnya: checksum SHA-256 diterbitkan di samping exe (`.sha256.txt`); bandingkan dengan `Get-FileHash` di PowerShell.\n2. Bila build bertanda tangan, Properties → Digital Signatures menampilkan penerbitnya.\n3. Laporkan false positive agar vendor memasukkannya ke daftar aman: Microsoft Defender — https://www.microsoft.com/en-us/wdsi/filesubmission ; Avira — https://www.avira.com/en/analysis/submit .\n4. Pulihkan berkas dari karantina hanya setelah pemeriksaan ini.\nAplikasi tidak pernah mematikan atau melewati antivirus Anda.")
}

func ansGPU(t *turn) string {
	return S("The window is drawn by Microsoft Edge WebView2 on a graphics card, so the animations stay smooth without loading the processor. On a PC with two graphics adapters (integrated + discrete), Windows normally gives apps the power-saving one; this app picks the **fastest** one by default instead. Only this app is affected — the Windows graphics settings and other programs stay as they are.\nTo change it: **Settings → Language & theme → Graphics** — Fastest, Power saving or Follow Windows. The card lists every adapter and marks the one drawing right now; a new choice applies after **Restart the window**.",
		"Jendela digambar oleh Microsoft Edge WebView2 di kartu grafis, sehingga animasi tetap mulus tanpa membebani prosesor. Pada PC dengan dua adaptor grafis (terintegrasi + diskret), Windows biasanya memberi aplikasi adaptor yang hemat daya; aplikasi ini justru memilih yang **tercepat** secara bawaan. Hanya aplikasi ini yang terpengaruh — pengaturan grafis Windows dan program lain tetap seperti semula.\nUntuk mengubahnya: **Pengaturan → Bahasa & tema → Grafis** — Tercepat, Hemat daya atau Ikuti Windows. Kartu itu menampilkan setiap adaptor dan menandai yang sedang menggambar; pilihan baru berlaku setelah **Mulai ulang jendela**.")
}

func ansPrivacy(t *turn) string {
	return S("Everything stays on this PC: settings, data usage, SMS archive, statistics and achievements are stored under the app's data folder (the private part is readable only by administrators and the service). There is no telemetry and no account; to see whether the internet works, the app only opens and closes a connection to public servers such as 1.1.1.1. Identifiers (IMEI, IMSI, ICCID, EID, phone numbers) are masked on screen, in reports and in Smart AI answers; a stored SIM PIN or API key is encrypted with Windows DPAPI. Only if you turn on Claude does a question leave the PC: the question, a short live status and the results the app looks up go to Anthropic's API, masked as well and without IP addresses or the number of your cell, which would reveal where you are.",
		"Semuanya tetap di PC ini: pengaturan, pemakaian kuota, arsip SMS, statistik dan pencapaian disimpan di folder data aplikasi (bagian privat hanya bisa dibaca administrator dan layanan). Tidak ada telemetri dan tidak ada akun; untuk mengetahui apakah internet berfungsi, aplikasi hanya membuka lalu menutup sambungan ke server publik seperti 1.1.1.1. Identitas (IMEI, IMSI, ICCID, EID, nomor telepon) disamarkan di layar, laporan dan jawaban Smart AI; PIN SIM atau kunci API yang disimpan dienkripsi dengan Windows DPAPI. Hanya bila Anda menyalakan Claude, sebuah pertanyaan keluar dari PC: pertanyaannya, ringkasan status singkat dan hasil yang dicari aplikasi dikirim ke API Anthropic, juga dalam keadaan disamarkan serta tanpa alamat IP maupun nomor sel Anda, yang bisa mengungkap lokasi.")
}

func setLang(lang string) func(t *turn) string {
	return func(t *turn) string {
		r := t.act("set_language", Args{"language": lang})
		if lang == "id" {
			return r + "\nMulai sekarang aplikasi berbahasa Indonesia."
		}
		return r + "\nFrom now on the app speaks English."
	}
}

func ansClaude(t *turn) string {
	b := S("Smart AI answers every question here offline, from live modem data. Optionally, Claude (Anthropic's cloud AI) adds two things: you can **type any question** in the chat, and a “✨ Deeper answer” button appears under the answers. To turn it on: **Settings → Smart AI**, paste an API key from console.anthropic.com, press **Test key**, switch on **Use Claude (cloud)** and save. The model list comes from your account: new Claude models appear by themselves, and *Newest Opus* (or Sonnet, Haiku) always uses the latest one. Claude stays with the modem and this app, actions still ask for your confirmation, and phone numbers and identifiers are masked. Anthropic bills API usage to the key's account.",
		"Smart AI menjawab setiap pertanyaan di sini secara offline, dari data modem langsung. Sebagai opsi, Claude (AI cloud dari Anthropic) menambahkan dua hal: Anda bisa **mengetik pertanyaan apa pun** di obrolan, dan tombol “✨ Jawaban lebih dalam” muncul di bawah jawaban. Untuk menyalakannya: **Pengaturan → Smart AI**, tempel kunci API dari console.anthropic.com, tekan **Uji kunci**, nyalakan **Gunakan Claude (cloud)** lalu simpan. Daftar model diambil dari akun Anda: model Claude baru muncul sendiri, dan *Opus terbaru* (atau Sonnet, Haiku) selalu memakai yang paling baru. Claude tetap membahas modem dan aplikasi ini, tindakan tetap meminta konfirmasi Anda, dan nomor HP serta identitas disamarkan. Anthropic menagih pemakaian API ke akun pemilik kunci.")
	if t.a.cloudReady() {
		b += "\n" + S("✅ Claude is set up on this PC.", "✅ Claude sudah disiapkan di PC ini.")
	}
	return b
}

func ansUpdate(t *turn) string {
	return F("Run the new “%s” (double-click). The setup assistant sees the installed copy and offers **Update**; Windows asks for permission once, the service restarts with the new version and your settings, data and achievements are kept. Installed version: %s.",
		"Jalankan “%s” yang baru (klik dua kali). Asisten penyiapan melihat salinan terpasang dan menawarkan **Perbarui**; Windows meminta izin sekali, layanan dimulai ulang dengan versi baru dan pengaturan, data serta pencapaian Anda tetap tersimpan. Versi terpasang: %s.", appinfo.ExeName, appinfo.Version)
}

func ansLimits(t *turn) string {
	return S("**Not possible with this modem/firmware or network:**\n• GPS/GNSS location — the FM350-GL firmware answers +CME ERROR.\n• Voice calls / VoLTE — data modems do not register IMS.\n• USSD on 4G/5G-only networks (e.g. Smartfren) — it needs IMS; the app uses the operator's SMS service instead.\n• Telling a built-in eSIM chip from a removable eSIM card — both answer the same; you mark a chip yourself.\n• Changing the IMEI — illegal; the app refuses it.\n**Needs the service:** network settings (DNS, routes), driver installation, auto-connect at Windows start.",
		"**Tidak mungkin dengan modem/firmware atau jaringan ini:**\n• Lokasi GPS/GNSS — firmware FM350-GL menjawab +CME ERROR.\n• Panggilan suara / VoLTE — modem data tidak mendaftar IMS.\n• USSD di jaringan khusus 4G/5G (mis. Smartfren) — perlu IMS; aplikasi memakai layanan SMS operator sebagai gantinya.\n• Membedakan chip eSIM tertanam dari kartu eSIM yang bisa dicabut — keduanya menjawab sama; Anda sendiri yang menandai chip.\n• Mengubah IMEI — ilegal; aplikasi menolaknya.\n**Memerlukan layanan:** pengaturan jaringan (DNS, rute), pemasangan driver, sambung otomatis saat Windows menyala.")
}

// ----------------------------------------------------------------------------
// achievements

func ansAch(t *turn) string {
	l := t.s.Level
	return F("Level %d — %s • %d XP • %d of %d achievements.", "Level %d — %s • %d XP • %d dari %d pencapaian.", l.Level, l.Rank, l.XP, l.Unlocked, l.Total)
}

func ansLevel(t *turn) string {
	l := t.e().Achievements().Level
	need := l.NextXP - l.XP
	b := F("⭐ Level **%d** — %s. %d XP in total; %d XP to level %d.", "⭐ Level **%d** — %s. Total %d XP; %d XP lagi menuju level %d.", l.Level, l.Rank, l.XP, max(need, 0), l.Level+1)
	b += "\n" + F("Achievements unlocked: %d of %d. XP comes from achievements: connecting, data milestones, speed records, fixing problems, messages and exploring Smart AI questions.",
		"Pencapaian terbuka: %d dari %d. XP berasal dari pencapaian: tersambung, tonggak kuota, rekor kecepatan, memperbaiki masalah, pesan dan menjelajahi pertanyaan Smart AI.", l.Unlocked, l.Total)
	return b
}

func ansAchNext(t *turn) string {
	v := t.e().Achievements()
	var open []engine.Achievement
	for _, a := range v.Achievements {
		if !a.Unlocked && !a.Secret {
			open = append(open, a)
		}
	}
	if len(open) == 0 {
		return S("🎉 Every visible achievement is unlocked — some secret ones remain to be found.", "🎉 Semua pencapaian yang terlihat sudah terbuka — masih ada beberapa rahasia untuk ditemukan.")
	}
	sort.SliceStable(open, func(i, j int) bool { return open[i].Progress > open[j].Progress })
	var b strings.Builder
	b.WriteString(S("**Closest achievements:**\n", "**Pencapaian terdekat:**\n"))
	for i, a := range open {
		if i >= 4 {
			break
		}
		fmt.Fprintf(&b, "%s **%s** — %s (%.0f%%, +%d XP)\n", iconEmoji(a.Icon), a.Title, a.Desc, a.Progress*100, a.XP)
	}
	return b.String()
}

func ansAchRecent(t *turn) string {
	tl := t.e().Achievements().Timeline
	if len(tl) == 0 {
		return S("No history yet — it starts with your first connection.", "Belum ada riwayat — dimulai dari koneksi pertama Anda.")
	}
	var b strings.Builder
	b.WriteString(S("**Recent history:**\n", "**Riwayat terbaru:**\n"))
	for i, e := range tl {
		if i >= 6 {
			break
		}
		fmt.Fprintf(&b, "%s %s — %s", iconEmoji(e.Icon), tglText(e.Time), e.Title)
		if e.XP > 0 {
			fmt.Fprintf(&b, " (+%d XP)", e.XP)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func ansAchRecords(t *turn) string {
	r := t.e().Achievements().Records
	var b strings.Builder
	since := "–"
	if !r.Since.IsZero() {
		since = dayText(r.Since.Local().Format("2006-01-02"))
	}
	fmt.Fprintf(&b, S("**Track record since %s:**\n", "**Rekam jejak sejak %s:**\n"), since)
	fmt.Fprintf(&b, S("• %s on %s\n", "• %s dalam %s\n"), counted(r.Sessions, "session", "sessions", "sesi"), counted(r.ActiveDays, "active day", "active days", "hari aktif"))
	if r.BestDownMbps > 0 {
		fmt.Fprintf(&b, S("• Best download %s Mbps, upload %s Mbps\n", "• Unduh terbaik %s Mbps, unggah %s Mbps\n"), dec1(r.BestDownMbps), dec1(r.BestUpMbps))
	}
	if r.BestSignal > 0 {
		fmt.Fprintf(&b, S("• Best signal %d/100\n", "• Sinyal terbaik %d/100\n"), r.BestSignal)
	}
	if r.LongestSessionS > 0 {
		fmt.Fprintf(&b, S("• Longest session %s\n", "• Sesi terlama %s\n"), durText(time.Duration(r.LongestSessionS)*time.Second))
	}
	fmt.Fprintf(&b, "• %s, %s\n", counted(r.SpeedTests, "speed test", "speed tests", "uji kecepatan"), counted(r.Recoveries, "automatic recovery", "automatic recoveries", "pemulihan otomatis"))
	fmt.Fprintf(&b, S("• SMS: %d received, %d sent\n", "• SMS: %d diterima, %d dikirim\n"), r.SMSIn, r.SMSOut)
	fmt.Fprintf(&b, S("• Smart AI questions asked: %d", "• Pertanyaan Smart AI diajukan: %d"), r.AIQuestions)
	return b.String()
}

func ansAchAI(t *turn) string {
	tv := t.a.Tree()
	var b strings.Builder
	fmt.Fprintf(&b, S("🔍 You have discovered **%d of %d** questions (%s%%).\n", "🔍 Anda sudah menemukan **%d dari %d** pertanyaan (%s%%).\n"),
		tv.Progress.Discovered, tv.Progress.Total, dec1(tv.Progress.Percent))
	for _, c := range tv.Root.Children {
		bar := ""
		if c.Total > 0 {
			filled := c.Discovered * 10 / c.Total
			bar = strings.Repeat("■", filled) + strings.Repeat("□", 10-filled)
		}
		fmt.Fprintf(&b, "%s %s %s %d/%d\n", c.Icon, bar, c.Label, c.Discovered, c.Total)
	}
	b.WriteString(S("Every answer opens deeper questions — explore a topic to the end for an achievement.", "Setiap jawaban membuka pertanyaan yang lebih dalam — jelajahi satu topik sampai habis untuk pencapaian."))
	return b.String()
}
