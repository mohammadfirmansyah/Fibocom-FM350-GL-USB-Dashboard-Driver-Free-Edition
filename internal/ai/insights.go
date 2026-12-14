package ai

import (
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/engine"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/usage"
)

// computeInsights derives proactive suggestions from live state and history.
// Each one links to the template question that explains or fixes it.
func computeInsights(e *engine.Engine) []Insight {
	s := e.Snapshot()
	cfg := e.Config().Get()
	var out []Insight
	add := func(id, level, title, text, node string) {
		out = append(out, Insight{ID: id, Level: level, Title: title, Text: text, Node: node})
	}

	if !s.Elevated {
		add("not-installed", "warn", S("The app is not installed as a service", "Aplikasi belum terpasang sebagai layanan"),
			S("Without the service there is no auto-connect at Windows start and network settings cannot be changed.",
				"Tanpa layanan, sambung otomatis saat Windows menyala dan pengaturan jaringan tidak tersedia."), "app.service")
	}
	if len(s.Legacy) > 0 {
		add("legacy", "warn", S("Another program holds the modem port", "Program lain memakai port modem"),
			S("An old Fibocom Connect script or a serial tool keeps the modem port open.", "Skrip Fibocom Connect lama atau alat serial membuka port modem."), "fix.busy")
	}

	// usage
	if cfg.Plan.Enabled && s.Usage.Limit > 0 {
		u := s.Usage
		switch {
		case u.Blocked:
			add("quota-blocked", "warn", S("Data limit reached — connection blocked", "Kuota habis — koneksi diblokir"), u.Message, "data.limit")
		case u.Level == "critical" || u.Level == "exceeded":
			add("quota-critical", "warn", S("Data almost used up", "Kuota hampir habis"), u.Message, "data.forecast")
		case u.ExhaustAt != "":
			add("quota-forecast", "info", S("Data forecast", "Prakiraan kuota"),
				F("At %s/day the data runs out around %s (before the cycle ends). Keep to about %s/day to make it last.",
					"Dengan rata-rata %s/hari, kuota habis sekitar %s (sebelum siklus berakhir). Batasi ±%s/hari agar cukup.",
					usage.FormatBytes(u.AvgPerDay), u.ExhaustAt, usage.FormatBytes(u.DailyBudget)), "data.forecast")
		}
	} else if s.State == engine.StateConnected && s.Usage.UsedCounted > 1<<30 {
		add("no-plan", "tip", S("Set your data limit", "Atur batas kuota"),
			S("Enter your package size so Smart AI can warn you before the data runs out.",
				"Masukkan besar paket data Anda agar Smart AI memperingatkan sebelum kuota habis."), "data.plan")
	}

	// signal & radio
	if s.State == engine.StateConnected && s.Signal.Score > 0 {
		sig := s.Signal
		if sig.Score < cfg.SignalWarnScore {
			add("weak-signal", "warn", S("Weak signal", "Sinyal lemah"),
				F("Signal score %d/100. Place the modem higher or near a window, or use a USB extension cable.",
					"Skor sinyal %d/100. Posisikan modem lebih tinggi/dekat jendela atau gunakan kabel USB ekstensi.", sig.Score), "sig.improve")
		} else if c := sig.Serving; c != nil && c.SINR != nil && *c.SINR < 2 && c.RSRP != nil && *c.RSRP > -100 {
			add("noisy", "info", S("Strong signal with a lot of interference", "Sinyal kuat tetapi banyak gangguan"),
				F("SINR %.0f dB. Turning or moving the modem, or locking another band, can raise the speed.",
					"SINR %.0f dB. Mengubah arah/posisi modem atau mengunci band lain dapat menaikkan kecepatan.", *c.SINR), "sig.improve")
		}
	}
	if t := s.Signal.Temperature; t != nil && *t >= cfg.TempWarnCelsius {
		add("hot", "warn", S("Modem is hot", "Modem panas"),
			F("Temperature %.0f °C — the modem may slow down to protect itself. Give it airflow.", "Suhu %.0f °C — modem bisa melambat untuk melindungi diri. Beri sirkulasi udara.", *t), "sig.temp")
	}

	// stability: recoveries in the last hour
	recent := 0
	for _, r := range e.RecoveryLog(30) {
		if time.Since(r.Time) < time.Hour {
			recent++
		}
	}
	if recent >= 3 {
		add("unstable", "warn", S("Unstable connection", "Koneksi tidak stabil"),
			F("%d automatic recoveries in the last hour. Check the modem position, its cable and USB port, or try 4G-only mode.",
				"%d pemulihan otomatis dalam 1 jam terakhir. Periksa posisi modem, kabel dan port USB-nya, atau coba mode 4G saja.", recent), "fix.drops")
	}
	if s.State == engine.StateConnected && !s.Net.Internet && s.PDP.Active {
		add("no-internet", "warn", S("Connected without internet", "Terhubung tanpa internet"),
			S("The modem has an IP address but the internet does not answer — your data plan may be used up.",
				"Modem sudah mendapat alamat IP tetapi internet tidak menjawab — mungkin paket data Anda habis."), "fix.noint")
	}

	// SIM / eSIM / SMS / clock
	if p := s.SIM.PINRetries; p != nil && *p > 0 && *p < 3 {
		add("pin-attempts", "warn", F("Only %d PIN attempt(s) left", "Sisa %d percobaan PIN", *p),
			S("Wrong PINs were entered before. Another wrong PIN brings the card closer to a PUK block — enter it carefully.",
				"Sebelumnya PIN salah dimasukkan. PIN salah berikutnya mendekatkan kartu ke blokir PUK — masukkan dengan hati-hati."), "sim.pin")
	}
	if s.ESIM != nil && s.ESIM.Available && s.ESIM.Notifications > 0 {
		add("esim-notif", "tip", S("Pending eSIM notifications", "Notifikasi eSIM tertunda"),
			F("%d eSIM notification(s) should be sent to the operator (after installing/switching profiles).",
				"%d notifikasi eSIM perlu dikirim ke operator (setelah pasang/ganti profil).", s.ESIM.Notifications), "sim.esim.notify")
	}
	if st := s.SMSStorage; st != nil && st.Total > 0 && st.Used >= st.Total-3 && !cfg.SMSArchive {
		add("sms-full", "warn", S("SMS memory almost full", "Memori SMS hampir penuh"),
			F("%d/%d used — turn on the SMS archive or delete old messages.", "%d/%d terpakai — aktifkan arsip SMS atau hapus pesan lama.", st.Used, st.Total), "msg.storage")
	}
	if s.UnreadSMS > 0 {
		add("sms-unread", "info", F("%d unread SMS", "%d SMS belum dibaca", s.UnreadSMS),
			S("New messages from the operator or contacts.", "Pesan baru dari operator atau kontak."), "msg.inbox")
	}
	if s.Signal.Registration.Roaming && !cfg.Roaming {
		add("roaming", "info", S("Roaming detected", "Roaming terdeteksi"),
			S("Data roaming is off in the settings — the modem will not connect automatically.",
				"Data roaming dinonaktifkan di pengaturan — modem tidak akan menyambung otomatis."), "sim.status")
	}
	return out
}
