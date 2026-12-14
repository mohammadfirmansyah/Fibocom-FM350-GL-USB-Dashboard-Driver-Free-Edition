package ai

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/engine"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/modem"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/usage"
)

// S and F pick the active language (short forms for the many answer texts).
func S(en, id string) string { return i18n.S(en, id) }

// F formats in the active language.
func F(en, id string, a ...any) string { return i18n.F(en, id, a...) }

// T builds a bilingual text.
func T(en, id string) i18n.Text { return i18n.T(en, id) }

// minusNumber finds a hyphen that stands for a minus: before a digit, at the
// start of a word.
var minusNumber = regexp.MustCompile(`(^|[\s(\[≈:…])-(\d)`)

// trueMinus writes negative numbers with a real minus sign, like the texts
// around them. Code between backticks stays as it is.
func trueMinus(s string) string {
	parts := strings.Split(s, "`")
	for i := 0; i < len(parts); i += 2 {
		parts[i] = minusNumber.ReplaceAllString(parts[i], "${1}−${2}")
	}
	return strings.Join(parts, "`")
}

// dec1 formats with one decimal (decimal comma in Indonesian).
func dec1(f float64) string {
	s := fmt.Sprintf("%.1f", f)
	if i18n.IsID() {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}

// durText renders a duration the way the dashboard does ("2 h 5 min").
func durText(d time.Duration) string {
	s := int64(d.Seconds())
	if s < 0 {
		s = 0
	}
	days, hrs, mins, secs := s/86400, s%86400/3600, s%3600/60, s%60
	switch {
	case days > 0:
		return F("%d d %d h", "%d hari %d jam", days, hrs)
	case hrs > 0:
		return F("%d h %d min", "%d jam %d mnt", hrs, mins)
	case mins > 0:
		return F("%d min %d s", "%d mnt %d dtk", mins, secs)
	}
	return F("%d s", "%d dtk", secs)
}

var (
	monthsEN = [...]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
	monthsID = [...]string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}
)

func monthName(m time.Month) string {
	if i18n.IsID() {
		return monthsID[m-1]
	}
	return monthsEN[m-1]
}

// tglText formats a local time as "04 Dec 08:56".
func tglText(t time.Time) string {
	if t.IsZero() {
		return "–"
	}
	t = t.Local()
	return fmt.Sprintf("%02d %s %s", t.Day(), monthName(t.Month()), t.Format("15:04"))
}

// dayText turns "2006-01-02" into "02 Jan 2006" (other text is returned as is).
func dayText(label string) string {
	d, err := time.ParseInLocation("2006-01-02", label, time.Local)
	if err != nil {
		if m, err := time.ParseInLocation("2006-01", label, time.Local); err == nil {
			return monthName(m.Month()) + " " + m.Format("2006")
		}
		return label
	}
	return fmt.Sprintf("%02d %s %d", d.Day(), monthName(d.Month()), d.Year())
}

// qualityText names a signal quality class in the active language.
func qualityText(q string) string { return modem.QualityText(q) }

// preview shortens text to n runes on one line.
func preview(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// num formats an optional measurement ("–" when missing).
func num(p *float64, unit string) string {
	if p == nil {
		return "–"
	}
	return fmt.Sprintf("%.0f %s", *p, unit)
}

func onOff(b bool) string {
	if b {
		return S("ON", "AKTIF")
	}
	return S("OFF", "MATI")
}

// bandList names the bands of one generation: "LTE B1, B3, B40".
func bandList(gen, prefix string, v []int) string {
	if len(v) == 0 {
		return gen + " " + S("all bands", "semua band")
	}
	p := make([]string, len(v))
	for i, b := range v {
		p[i] = fmt.Sprintf("%s%d", prefix, b)
	}
	return gen + " " + strings.Join(p, ", ")
}

// counted writes a number with its noun: "1 session", "3 sessions".
// Indonesian nouns keep their form.
func counted(n int, one, many, id string) string {
	switch {
	case i18n.IsID():
		return fmt.Sprintf("%d %s", n, id)
	case n == 1:
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// iconEmoji gives the icons of the achievements a form that fits in a text.
func iconEmoji(icon string) string {
	if e, ok := map[string]string{"link": "🔗", "shield": "🛡", "calendar": "📅", "moon": "🌙", "signal": "📶", "bolt": "⚡", "layers": "📚", "gauge": "⏱",
		"rocket": "🚀", "target": "🎯", "database": "💾", "crown": "👑", "flag": "🚩", "inbox": "📥", "send": "📤", "receipt": "🧾", "check": "✅", "heart": "💚",
		"clock": "⏰", "chip": "💳", "swap": "🔁", "spark": "✨", "book": "📖", "terminal": "⌨", "star": "⭐", "info": "ℹ"}[icon]; ok {
		return e
	}
	return "🏅"
}

func operatorName(s engine.Snapshot) string {
	return nzs(s.Operator.Serving, nzs(s.Signal.Operator, S("the network", "jaringan")))
}

func techName(s engine.Snapshot) string { return nzs(s.Signal.Tech, S("cellular", "seluler")) }

func internetLine(s engine.Snapshot) string {
	if s.Net.Internet {
		return F("Internet is working (latency %.0f ms).", "Internet berjalan (latensi %.0f ms).", s.Net.LatencyMs)
	}
	return S("The internet through the modem is not answering yet — the watchdog is on it.",
		"Internet lewat modem belum merespons — watchdog sedang memantau.")
}

func signalBrief(sig modem.Signal) string {
	var p []string
	if c := sig.Serving; c != nil {
		if c.Band != "" {
			p = append(p, c.Band)
		}
		if c.RSRP != nil {
			p = append(p, fmt.Sprintf("RSRP %.0f dBm", *c.RSRP))
		}
		if c.SINR != nil {
			p = append(p, fmt.Sprintf("SINR %.0f dB", *c.SINR))
		}
	}
	if sig.CABands != "" {
		p = append(p, "CA "+sig.CABands)
	}
	if len(p) == 0 {
		return ""
	}
	return ", " + strings.Join(p, ", ")
}

// signalAdvice gives the most useful tip for the current radio values.
func signalAdvice(sig modem.Signal) string {
	c := sig.Serving
	switch {
	case sig.Score >= 70:
		return S("The signal is good — nothing to change.", "Kondisi sinyal bagus — tidak perlu diubah.")
	case c != nil && c.RSRP != nil && *c.RSRP < -105:
		return S("The signal is weak. Move the modem higher or closer to a window, use a USB extension cable so it sits away from the laptop, or try 4G-only mode if 5G keeps dropping.",
			"Sinyal lemah. Pindahkan modem lebih tinggi/dekat jendela, gunakan kabel USB ekstensi agar modem jauh dari laptop, atau coba mode 4G saja bila 5G sering hilang.")
	case c != nil && c.SINR != nil && *c.SINR < 3:
		return S("Strength is fine but there is a lot of interference (low SINR). Turn or move the modem; locking a cleaner band (e.g. B1/B3) sometimes helps.",
			"Kekuatan cukup tetapi banyak gangguan (SINR rendah). Ubah posisi/arah modem; mengunci band yang lebih bersih (mis. B1/B3) kadang membantu.")
	case sig.Score > 0 && sig.Score < 40:
		return S("Quality is fair to low; speed may go up and down. Try another position for the modem.",
			"Kualitas sedang-rendah; kecepatan bisa naik turun. Coba ubah posisi modem.")
	}
	return ""
}

// stat summarizes a series.
type stat struct {
	avg, min, max float64
	n             int
}

func statOf(v []float64) stat {
	if len(v) == 0 {
		return stat{}
	}
	s := stat{min: math.Inf(1), max: math.Inf(-1), n: len(v)}
	sum := 0.0
	for _, x := range v {
		sum += x
		s.min = math.Min(s.min, x)
		s.max = math.Max(s.max, x)
	}
	s.avg = sum / float64(len(v))
	return s
}

// statusText is the overview answer (also used by the root greeting).
func statusText(a *Assistant, s engine.Snapshot) string {
	cfg := a.e.Config().Get()
	var b strings.Builder
	switch s.State {
	case engine.StateConnected:
		fmt.Fprintf(&b, S("✅ Connected to %s • %s • IP %s.\n", "✅ Terhubung ke %s • %s • IP %s.\n"), operatorName(s), techName(s), nzs(s.Net.IP, s.PDP.IP))
		b.WriteString(internetLine(s) + "\n")
		if s.Net.DefaultVia != "" && !s.Net.ViaModem {
			fmt.Fprintf(&b, S("Windows currently uses %s for the internet; the modem stands by as backup.\n",
				"Windows saat ini memakai %s untuk internet; modem siap sebagai cadangan.\n"), s.Net.DefaultVia)
		}
	default:
		b.WriteString(S("Status: ", "Status: ") + s.StateText)
		if s.Progress != "" {
			b.WriteString(" — " + s.Progress)
		}
		b.WriteString(".\n")
		if s.LastError != "" && s.ErrorHelp != nil {
			b.WriteString(S("Last problem: ", "Kendala terakhir: ") + s.ErrorHelp.Message)
			if s.ErrorHelp.Hint != "" {
				b.WriteString(" " + s.ErrorHelp.Hint)
			}
			b.WriteString("\n")
		}
	}
	if s.Signal.Score > 0 {
		fmt.Fprintf(&b, S("📶 Signal %d/100 (%s)%s.\n", "📶 Sinyal %d/100 (%s)%s.\n"), s.Signal.Score, qualityText(s.Signal.Quality), signalBrief(s.Signal))
	}
	if s.Session != nil {
		fmt.Fprintf(&b, S("⏱ Session %s, data %s.\n", "⏱ Sesi %s, data %s.\n"), durText(time.Since(s.Session.Start)), usage.FormatBytes(int64(s.Session.Rx+s.Session.Tx)))
	}
	b.WriteString(S("📊 Data: ", "📊 Kuota: ") + usageLine(s.Usage, cfg.Plan) + ".\n")
	if s.Signal.Temperature != nil {
		fmt.Fprintf(&b, S("🌡 Modem temperature %.0f °C.\n", "🌡 Suhu modem %.0f °C.\n"), *s.Signal.Temperature)
	}
	if s.UnreadSMS > 0 {
		fmt.Fprintf(&b, S("✉ %d unread SMS.\n", "✉ %d SMS belum dibaca.\n"), s.UnreadSMS)
	}
	if ins := a.Insights(); len(ins) > 0 {
		b.WriteString("💡 " + ins[0].Title + ": " + ins[0].Text)
	}
	return strings.TrimSpace(b.String())
}

// topDays returns the n busiest days of the given points (most first).
func topDays(pts []usage.Point, n int) []usage.Point {
	out := make([]usage.Point, 0, len(pts))
	for _, p := range pts {
		if p.Rx+p.Tx > 0 {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rx+out[i].Tx > out[j].Rx+out[j].Tx })
	if len(out) > n {
		out = out[:n]
	}
	return out
}
