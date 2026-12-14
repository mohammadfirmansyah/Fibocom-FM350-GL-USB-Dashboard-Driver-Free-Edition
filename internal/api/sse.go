package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/ai"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/appinfo"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/driverpkg"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/engine"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/logx"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/modem"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/privacy"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/usage"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/winapi"
)

// sseWriter writes Server-Sent Events.
type sseWriter struct {
	mu sync.Mutex
	w  http.ResponseWriter
	f  http.Flusher
}

func newSSE(w http.ResponseWriter) (*sseWriter, bool) {
	f, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return nil, false
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	s := &sseWriter{w: w, f: f}
	_, _ = fmt.Fprint(w, "retry: 3000\n\n")
	f.Flush()
	return s, true
}

func (s *sseWriter) send(event string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := fmt.Fprintf(s.w, "event: %s\ndata: %s\n\n", event, b); err != nil {
		return err
	}
	s.f.Flush()
	return nil
}

func (s *sseWriter) comment(c string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := fmt.Fprintf(s.w, ": %s\n\n", c); err != nil {
		return err
	}
	s.f.Flush()
	return nil
}

// events streams the live state: "snapshot" (on change, at most 1/s),
// "event" (engine events incl. progress) and "insights" (Smart AI).
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	sse, ok := newSSE(w)
	if !ok {
		return
	}
	ch, unsub := s.e.Subscribe()
	defer unsub()
	_ = sse.send("hello", map[string]any{"version": appinfo.Version, "mode": s.opt.Mode, "time": time.Now()})
	snap := s.e.Snapshot()
	last, lastLang := snap.Updated, snap.Lang
	lastSent := time.Now()
	if sse.send("snapshot", snap) != nil {
		return
	}
	lastIns, _ := json.Marshal(s.ai.Insights())
	_ = sse.send("insights", json.RawMessage(lastIns))

	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	insTick := time.NewTicker(10 * time.Second)
	defer insTick.Stop()
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev := <-ch:
			if sse.send("event", ev) != nil {
				return
			}
		case <-tick.C:
			snap := s.e.Snapshot()
			langChanged := snap.Lang != lastLang
			if !langChanged && snap.Updated.Equal(last) && time.Since(lastSent) < 5*time.Second {
				continue
			}
			last, lastSent, lastLang = snap.Updated, time.Now(), snap.Lang
			if sse.send("snapshot", snap) != nil {
				return
			}
			if langChanged { // the texts of the insights follow at once too
				lastIns, _ = json.Marshal(s.ai.Insights())
				if sse.send("insights", json.RawMessage(lastIns)) != nil {
					return
				}
			}
		case <-insTick.C:
			b, _ := json.Marshal(s.ai.Insights())
			if !bytes.Equal(b, lastIns) {
				lastIns = b
				if sse.send("insights", json.RawMessage(b)) != nil {
					return
				}
			}
		case <-ping.C:
			if sse.comment("ping") != nil {
				return
			}
		}
	}
}

// aiChat answers one template question (nodeId, e.g. "sig.now" or
// "deep:sig.now"), or a message the user typed (text, answered by Claude
// while the cloud mode is on), and streams the answer as "chat" events,
// then "end". A request without a known question gets the boundary answer
// and the main menu.
func (s *Server) aiChat(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ConversationID string `json:"conversationId"`
		NodeID         string `json:"nodeId"`
		Text           string `json:"text"`
		Mode           string `json:"mode"` // auto | local | claude
	}
	if err := decode(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if len(req.NodeID) > 200 {
		writeError(w, badRequest("unknown question", "pertanyaan tidak dikenal"))
		return
	}
	if len(req.Text) > 4*ai.MaxChatRunes || (req.Text != "" && ai.CleanChatText(req.Text) == "") {
		writeError(w, badRequest("the message is empty or too long", "pesan kosong atau terlalu panjang"))
		return
	}
	sse, ok := newSSE(w)
	if !ok {
		return
	}
	// stop generating when the window closes, but let actions already
	// confirmed finish on their own deadlines
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	emit := func(ev ai.ChatEvent) { _ = sse.send("chat", ev) }
	stop := keepAlive(sse)
	var id string
	var err error
	if req.Text != "" {
		id, err = s.ai.Chat(ctx, req.ConversationID, req.Text, req.Mode, emit)
	} else {
		id, err = s.ai.Ask(ctx, req.ConversationID, strings.TrimSpace(req.NodeID), req.Mode, emit)
	}
	stop()
	if err != nil {
		emit(ai.ChatEvent{Type: "error", ConversationID: id, Text: err.Error(), Time: time.Now()})
	}
	_ = sse.send("end", map[string]any{"conversationId": id})
}

// aiConfirm approves/declines a proposed action and streams the follow-up.
func (s *Server) aiConfirm(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ConversationID string `json:"conversationId"`
		ConfirmID      string `json:"confirmId"`
		Approve        bool   `json:"approve"`
	}
	if err := decode(r, &req); err != nil {
		writeError(w, err)
		return
	}
	sse, ok := newSSE(w)
	if !ok {
		return
	}
	// the action itself must not die with the request
	ctx, cancel := s.opCtx(10 * time.Minute)
	defer cancel()
	emit := func(ev ai.ChatEvent) { _ = sse.send("chat", ev) }
	stop := keepAlive(sse)
	err := s.ai.Confirm(ctx, req.ConversationID, req.ConfirmID, req.Approve, emit)
	stop()
	if err != nil {
		emit(ai.ChatEvent{Type: "error", ConversationID: req.ConversationID, Text: err.Error(), Time: time.Now()})
	}
	_ = sse.send("end", map[string]any{"conversationId": req.ConversationID})
}

// keepAlive sends SSE comments while a long step (tool, thinking) runs.
func keepAlive(sse *sseWriter) func() {
	done := make(chan struct{})
	go func() {
		t := time.NewTicker(15 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				if sse.comment("working") != nil {
					return
				}
			}
		}
	}()
	return func() { close(done) }
}

// ----------------------------------------------------------------------------
// Support report

// report produces a plain-text support report in the active language. People
// attach it to public issues, so identifiers and addresses are masked and the
// text of messages is left out.
func (s *Server) report(w http.ResponseWriter, r *http.Request) {
	snap := s.e.Snapshot()
	cfg := s.e.Config().Get()
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	tr := i18n.S
	yes := func(v bool) string {
		if v {
			return tr("yes", "ya")
		}
		return tr("no", "tidak")
	}
	line("%s — %s", appinfo.ProductName, tr("support report", "laporan dukungan"))
	line("%s: %s", tr("Created", "Dibuat"), time.Now().Format(time.RFC1123))
	line("%s: %s (build %s, %s) • %s %s", tr("Version", "Versi"), appinfo.Version, appinfo.BuildTime, appinfo.Commit, tr("mode", "mode"), s.opt.Mode)
	line("Windows: %s • admin=%s • SYSTEM=%s", winapi.WindowsVersion(), yes(winapi.IsElevated()), yes(winapi.IsLocalSystem()))
	line("")
	line("== %s ==", tr("Status", "Status"))
	line("%s: %s (%s) %s %s", tr("State", "Status"), snap.StateText, snap.State, tr("since", "sejak"), snap.Since.Format("15:04:05"))
	if snap.LastError != "" {
		line("%s: %s", tr("Last error", "Galat terakhir"), snap.LastError)
	}
	line("%s: %s=%s • %s • port %s (%s) • %s %s [%s] • driver %s ok=%s", tr("Device", "Perangkat"), tr("present", "hadir"), yes(snap.Device.Present), snap.Device.USBID,
		snap.Port, snap.Device.ATPortName, tr("adapter", "adaptor"), snap.Device.AdapterName, snap.Device.NetMode, snap.Device.DriverVersion, yes(snap.Device.DriverOK))
	for _, p := range snap.Device.Problems {
		line("%s: %s — %s", tr("Device problem", "Masalah perangkat"), p.Name, p.ProblemText)
	}
	line("Modem: %s %s • firmware %s", snap.Modem.Manufacturer, snap.Modem.Model, snap.Modem.Firmware)
	line("SIM: %s • %s=%s • %s %s • operator %s", snap.SIM.Status, tr("ready", "siap"), yes(snap.SIM.Ready), tr("line", "jalur"), modem.FormLabel(snap.SIM.Type), snap.Operator.Home)
	if sl := snap.Slots; sl != nil {
		var parts []string
		for _, in := range sl.List {
			p := sl.SlotLabel(in.Index)
			if in.Active {
				p += " [" + tr("active", "aktif") + "]"
			}
			if in.Marked {
				p += " [" + tr("marked by the user", "ditandai pengguna") + "]"
			}
			parts = append(parts, p)
		}
		line("%s: %s • %s=%s • eUICC=%s • +SIMTYPE %s • +GTESIMCFG %s", tr("Slots", "Slot"), strings.Join(parts, "; "), tr("switchable", "bisa dipindah"),
			yes(sl.Switchable), yes(sl.IsEUICC), modem.SimTypeSetting(sl.SimType), sl.ESIMCfg)
	}
	if snap.ESIM != nil {
		line("eSIM: %s=%s • %s %d • %s %q • %s %d", tr("available", "tersedia"), yes(snap.ESIM.Available), tr("profiles", "profil"), snap.ESIM.Profiles,
			tr("active", "aktif"), snap.ESIM.Active, tr("notifications", "notifikasi"), snap.ESIM.Notifications)
	}
	sig := snap.Signal
	line("%s: %s • %s %d (%s) • operator %s • roaming=%s", tr("Signal", "Sinyal"), sig.Tech, tr("score", "skor"), sig.Score, sig.Quality, sig.Operator, yes(sig.Registration.Roaming))
	if c := sig.Serving; c != nil {
		line("%s: band %s • PCI %d • %s", tr("Cell", "Sel"), c.Band, c.PCI, cellMetrics(c.RSRP, c.RSRQ, c.SINR))
	}
	if snap.FiveG != nil {
		line("5G: %s (+E5GOPT=%d)", snap.FiveG.Mode, snap.FiveG.Value)
	}
	line("PDP: %s=%s • IP %s • DNS %v", tr("active", "aktif"), yes(snap.PDP.Active), snap.PDP.IP, snap.PDP.DNS)
	for _, d := range snap.PDPDefs {
		line("  cid %d: %s %q", d.CID, d.Type, d.APN)
	}
	line("Windows: %s %q (if %d) • %s=%s • internet=%s • %s %q", tr("adapter", "adaptor"), snap.Net.Alias, snap.Net.IfIndex, tr("configured", "terkonfigurasi"),
		yes(snap.Net.Configured), yes(snap.Net.Internet), tr("default route via", "rute default via"), snap.Net.DefaultVia)
	u := snap.Usage
	line("%s: %s %s %s • %s %s → %s", tr("Data", "Kuota"), usage.FormatBytes(u.UsedCounted), tr("of", "dari"), usage.FormatBytes(u.Limit), tr("cycle", "siklus"),
		u.Cycle.Start.Format("2006-01-02"), u.Cycle.End.Format("2006-01-02"))
	line("%s: %d %s • %s %d", tr("Recovery", "Pemulihan"), snap.Recovery.Total, tr("successful since start", "berhasil sejak mulai"), tr("failures in a row", "kegagalan beruntun"), snap.Recovery.Failures)
	line("")
	line("== %s ==", tr("Settings (no secrets)", "Pengaturan (tanpa rahasia)"))
	apnMode := tr("automatic", "otomatis")
	if cfg.APN != "" {
		apnMode = "manual"
	}
	line("Auto-connect=%s • auto-reconnect=%s • APN %q (%s) • PDP %s • %s %s • band LTE %v NR %v", yes(cfg.AutoConnect), yes(cfg.AutoReconnect),
		cfg.APN, apnMode, cfg.PDPType, tr("mode", "mode"), cfg.NetworkMode, cfg.BandsLTE, cfg.BandsNR)
	line("DNS %s %v • %s %s • MTU %d • watchdog %ds • %s=%s • reset USB=%s", cfg.DNSMode, cfg.CustomDNS, tr("route priority", "prioritas rute"), cfg.RoutePriority, cfg.MTU,
		cfg.WatchdogSeconds, tr("recovery", "pemulihan"), yes(cfg.RecoveryEnabled), yes(cfg.USBResetAllowed))
	line("%s: %s=%s • %s %s • %s %s • %s %s", tr("Plan", "Paket"), tr("on", "aktif"), yes(cfg.Plan.Enabled), tr("limit", "batas"), usage.FormatBytes(cfg.Plan.LimitBytes),
		tr("period", "periode"), cfg.Plan.Period, tr("action", "aksi"), cfg.Plan.Action)
	line("%s: %s", tr("Language", "Bahasa"), cfg.Language)
	line("")
	s.diagMu.Lock()
	d := s.lastDiag
	s.diagMu.Unlock()
	if d != nil {
		line("== %s (%s) ==", tr("Last check-up", "Diagnosa terakhir"), d.Time.Format("15:04:05"))
		for _, c := range d.Checks {
			line("[%s] %s — %s", strings.ToUpper(c.Status), c.Title, c.Detail)
		}
		line("")
	}
	line("== %s ==", tr("Recent events", "Peristiwa terbaru"))
	for _, ev := range s.e.Events(60) {
		line("%s", reportEvent(ev))
	}
	line("")
	line("== %s ==", tr("Recent log", "Log terbaru"))
	for _, e := range logx.Recent(400) {
		line("%s [%s] %s %s", e.Time.Format("01-02 15:04:05"), e.Level, e.Source, e.Message)
	}
	out := privacy.Text(b.String(), driverpkg.Version, snap.Device.DriverVersion)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="fm350-%s-%s.txt"`, tr("report", "laporan"), time.Now().Format("20060102-150405")))
	_, _ = w.Write([]byte(out))
}

// reportEvent is the line of an event in the support report. Who sent a
// message and what it says (a code, a balance) stays private.
func reportEvent(ev engine.Event) string {
	title, msg := ev.Title, ev.Message
	if strings.HasPrefix(ev.Type, "sms") || ev.Type == "ussd" {
		title, msg = i18n.S("Message", "Pesan"), i18n.S("sender and text left out", "pengirim dan isi tidak disertakan")
	}
	return fmt.Sprintf("%s %-11s %-7s %s — %s", ev.Time.Format("01-02 15:04:05"), ev.Type, ev.Level, title, msg)
}

func cellMetrics(rsrp, rsrq, sinr *float64) string {
	f := func(p *float64, unit string) string {
		if p == nil {
			return "–"
		}
		return fmt.Sprintf("%.0f %s", *p, unit)
	}
	return "RSRP " + f(rsrp, "dBm") + " • RSRQ " + f(rsrq, "dB") + " • SINR " + f(sinr, "dB")
}
