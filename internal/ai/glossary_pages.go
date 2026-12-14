package ai

// The same word means something different on every page. On the Signal page
// RSRP is a chart with a goal; on the dashboard it is a bar in the Radio
// panel; in the installer "SMS" is the archive that an update keeps. So the
// glossary has a meaning per page (pages_*.go), written in the words of that
// page: which card, switch or value it is, what to do with it there, and
// what is good. The general definition stays for "All words", for
// conversations with Smart AI and where a page has no meaning of its own.

import (
	"strings"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

// pageDefs: term → what it means on that page.
type pageDefs map[string]i18n.Text

// glossaryPages holds the meanings per page. "settings.network" is one
// section of Settings; the words of the header above all its sections are
// under "settings".
var glossaryPages = map[string]pageDefs{
	"home":                defsHome,
	"ai":                  defsAI,
	"signal":              defsSignal,
	"usage":               defsUsage,
	"sms":                 defsSMS,
	"sim":                 defsSIM,
	"stats":               defsStats,
	"achievements":        defsAchievements,
	"diagnostics":         defsDiagnostics,
	"settings":            defsSettings,
	"settings.connection": defsSetConnection,
	"settings.network":    defsSetNetwork,
	"settings.watchdog":   defsSetWatchdog,
	"settings.notify":     defsSetNotify,
	"settings.schedules":  defsSetSchedules,
	"settings.ai":         defsSetAI,
	"settings.sim":        defsSetSIM,
	"settings.sms":        defsSetSMS,
	"settings.appearance": defsSetAppearance,
	"settings.advanced":   defsSetAdvanced,
	"settings.app":        defsSetApp,
	"setup":               defsSetup,
}

// glossPageNames are the pages as the tabs call them.
var glossPageNames = map[string]i18n.Text{
	"home": T("Dashboard", "Dasbor"), "ai": T("Smart AI", "Smart AI"), "signal": T("Signal", "Sinyal"), "usage": T("Data", "Kuota"),
	"sms": T("SMS", "SMS"), "sim": T("SIM & eSIM", "SIM & eSIM"), "stats": T("Stats", "Statistik"), "achievements": T("Achievements", "Pencapaian"),
	"diagnostics": T("Diagnostics", "Diagnostik"), "settings": T("Settings", "Pengaturan"), "setup": T("Setup", "Pemasangan"),
	"settings.connection": T("Settings → Connection & APN", "Pengaturan → Koneksi & APN"),
	"settings.network":    T("Settings → Windows network", "Pengaturan → Jaringan Windows"),
	"settings.watchdog":   T("Settings → Watchdog & recovery", "Pengaturan → Pemantau & pemulihan"),
	"settings.notify":     T("Settings → Notifications & tray", "Pengaturan → Notifikasi & tray"),
	"settings.schedules":  T("Settings → Schedules", "Pengaturan → Jadwal"),
	"settings.ai":         T("Settings → Smart AI", "Pengaturan → Smart AI"),
	"settings.sim":        T("Settings → SIM", "Pengaturan → SIM"),
	"settings.sms":        T("Settings → SMS", "Pengaturan → SMS"),
	"settings.appearance": T("Settings → Language & theme", "Pengaturan → Bahasa & tema"),
	"settings.advanced":   T("Settings → Advanced", "Pengaturan → Lanjutan"),
	"settings.app":        T("Settings → App", "Pengaturan → Aplikasi"),
}

// pageDef returns what a term means on a page.
func pageDef(page, id string) (i18n.Text, bool) {
	if d, ok := glossaryPages[page][id]; ok {
		return d, true
	}
	if zone, _, section := strings.Cut(page, "."); section {
		d, ok := glossaryPages[zone][id]
		return d, ok
	}
	return i18n.Text{}, false
}

// pageMeanings are the meanings of one term on every page that has one, in
// a language.
func pageMeanings(id, lang string) map[string]string {
	var out map[string]string
	for page, defs := range glossaryPages {
		if d, ok := defs[id]; ok {
			if out == nil {
				out = map[string]string{}
			}
			out[page] = d.In(lang)
		}
	}
	return out
}

// askedFrom splits "gloss.net.dns@settings.network": a lesson opened from a
// page starts with what the word means there.
func askedFrom(nodeID string) (node, page string) {
	node, page, _ = strings.Cut(nodeID, "@")
	if glossaryPages[page] == nil {
		page = ""
	}
	return node, page
}
