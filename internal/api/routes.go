package api

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/appinfo"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/config"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/driverpkg"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/engine"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/esim"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/logx"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/modem"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/winapi"
)

type apiFunc func(r *http.Request) (any, error)

// h adapts an apiFunc to the JSON envelope.
func h(fn apiFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v, err := fn(r)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, envelope{OK: true, Data: v})
	}
}

func writeError(w http.ResponseWriter, err error) {
	code, tag := classify(err)
	env := envelope{Error: err.Error(), Code: tag}
	if hp := modem.ExplainError(err); hp.Hint != "" {
		env.Help = hp
	}
	writeJSON(w, code, env)
}

// classify maps errors to an HTTP status and a stable code for the UI.
func classify(err error) (int, string) {
	var he *httpError
	switch {
	case errors.As(err, &he):
		return he.code, ""
	case errors.Is(err, engine.ErrBusy):
		return http.StatusConflict, "busy"
	case errors.Is(err, engine.ErrMaintenance):
		return http.StatusConflict, "maintenance"
	case errors.Is(err, engine.ErrSpeedRunning):
		return http.StatusConflict, "speed_running"
	case errors.Is(err, engine.ErrNoModem), errors.Is(err, esim.ErrNoModem):
		return http.StatusServiceUnavailable, "no_modem"
	case errors.Is(err, esim.ErrNotEUICC):
		return http.StatusUnprocessableEntity, "not_euicc"
	case errors.Is(err, engine.ErrQuotaBlocked):
		return http.StatusForbidden, "quota_blocked"
	case errors.Is(err, engine.ErrNeedsConfirm):
		return http.StatusPreconditionRequired, "needs_confirm"
	case errors.Is(err, winapi.ErrElevationCancelled):
		return http.StatusForbidden, "elevation_cancelled"
	case errors.Is(err, context.Canceled):
		return http.StatusRequestTimeout, "cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		return http.StatusGatewayTimeout, "timeout"
	}
	return http.StatusUnprocessableEntity, ""
}

// opCtx is used for operations that must not be aborted when the browser
// closes (SIM/eSIM maintenance, driver install): bound to the server's
// lifetime with a generous timeout instead of the request.
func (s *Server) opCtx(d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(s.ctx, d)
}

func qInt(r *http.Request, key string, def, lo, hi int) int {
	v, err := strconv.Atoi(r.URL.Query().Get(key))
	if err != nil {
		return def
	}
	return max(lo, min(hi, v))
}

func done(msg string) map[string]any { return map[string]any{"message": msg} }

// routes registers every endpoint.
func (s *Server) routes(m *http.ServeMux) {
	// ---- general
	m.HandleFunc("GET /api/ping", h(func(r *http.Request) (any, error) {
		return map[string]any{"product": appinfo.ProductName, "version": appinfo.Version, "mode": s.opt.Mode}, nil
	}))
	m.HandleFunc("GET /api/info", h(s.info))
	m.HandleFunc("GET /api/state", h(func(r *http.Request) (any, error) { return s.e.Snapshot(), nil }))
	m.HandleFunc("GET /api/events", s.events)
	m.HandleFunc("GET /api/events/recent", h(func(r *http.Request) (any, error) {
		return s.e.Events(qInt(r, "n", 100, 1, 300)), nil
	}))
	m.HandleFunc("GET /api/logs", h(func(r *http.Request) (any, error) {
		return map[string]any{"entries": logx.Recent(qInt(r, "n", 500, 1, 3000)), "file": logx.Path()}, nil
	}))
	m.HandleFunc("GET /api/report", s.report)

	// ---- configuration
	m.HandleFunc("GET /api/config", h(func(r *http.Request) (any, error) {
		return s.e.Config().Get().Redacted(), nil
	}))
	m.HandleFunc("POST /api/config", h(s.postConfig))
	m.HandleFunc("POST /api/config/defaults", h(s.resetConfig))

	// ---- connection & radio
	m.HandleFunc("POST /api/connect", h(func(r *http.Request) (any, error) {
		ctx, cancel := s.opCtx(3 * time.Minute)
		defer cancel()
		return done(i18n.S("Connected", "Terhubung")), s.e.Connect(ctx)
	}))
	m.HandleFunc("POST /api/disconnect", h(func(r *http.Request) (any, error) {
		ctx, cancel := s.opCtx(time.Minute)
		defer cancel()
		return done(i18n.S("Disconnected", "Koneksi diputus")), s.e.Disconnect(ctx)
	}))
	m.HandleFunc("POST /api/reconnect", h(func(r *http.Request) (any, error) {
		ctx, cancel := s.opCtx(3 * time.Minute)
		defer cancel()
		return done(i18n.S("Reconnected", "Tersambung ulang")), s.e.Reconnect(ctx)
	}))
	m.HandleFunc("POST /api/radio/airplane", h(func(r *http.Request) (any, error) {
		var req struct {
			On bool `json:"on"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		msg := i18n.S("Airplane mode off", "Mode pesawat dimatikan")
		if req.On {
			msg = i18n.S("Airplane mode on", "Mode pesawat aktif")
		}
		return done(msg), s.e.SetAirplane(req.On)
	}))
	m.HandleFunc("POST /api/radio/restart", h(func(r *http.Request) (any, error) {
		ctx, cancel := s.opCtx(2 * time.Minute)
		defer cancel()
		return done(i18n.S("Radio restarted", "Radio dimulai ulang")), s.e.RestartRadio(ctx)
	}))
	m.HandleFunc("POST /api/modem/reboot", h(func(r *http.Request) (any, error) {
		return done(i18n.S("The modem is rebooting; it is detected again in about 30 seconds", "Modem dimulai ulang; terdeteksi kembali dalam ±30 detik")), s.e.RebootModem()
	}))
	m.HandleFunc("POST /api/modem/reset-usb", h(func(r *http.Request) (any, error) {
		return done(i18n.S("The modem's USB device was reset", "Perangkat USB modem direset")), s.e.ResetUSB()
	}))

	// ---- usage & statistics
	m.HandleFunc("GET /api/usage", h(s.usage))
	m.HandleFunc("POST /api/usage/override", h(func(r *http.Request) (any, error) {
		s.e.UsageOverride()
		return done(i18n.S("The connection continues past the data limit for this cycle", "Koneksi dilanjutkan melewati batas kuota untuk siklus ini")), nil
	}))
	m.HandleFunc("POST /api/usage/correct", h(s.usageCorrect))
	m.HandleFunc("POST /api/usage/reset", h(func(r *http.Request) (any, error) {
		var req struct {
			Confirm bool `json:"confirm"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		if !req.Confirm {
			return nil, badRequest("confirmation is required to delete all usage data", "konfirmasi diperlukan untuk menghapus seluruh data pemakaian")
		}
		t := s.e.UsageTracker()
		t.ResetAll()
		_ = t.Save()
		logx.Infof("usage", "all usage data deleted by the user")
		return done(i18n.S("Usage data deleted", "Data pemakaian dihapus")), nil
	}))
	m.HandleFunc("GET /api/history", h(func(r *http.Request) (any, error) {
		rng := r.URL.Query().Get("range")
		if rng == "" {
			rng = "live"
		}
		return s.e.History(rng), nil
	}))
	m.HandleFunc("GET /api/cells", h(func(r *http.Request) (any, error) { return s.e.CellLog(qInt(r, "n", 100, 1, 300)), nil }))
	m.HandleFunc("GET /api/recoveries", h(func(r *http.Request) (any, error) { return s.e.RecoveryLog(qInt(r, "n", 100, 1, 200)), nil }))
	m.HandleFunc("GET /api/speedtests", h(func(r *http.Request) (any, error) { return s.e.SpeedTests(qInt(r, "n", 50, 1, 100)), nil }))
	m.HandleFunc("POST /api/speedtest", h(s.speedTest))
	m.HandleFunc("POST /api/speedtest/cancel", h(func(r *http.Request) (any, error) {
		s.e.SpeedTestCancel()
		return done(i18n.S("Speed test stopped", "Uji kecepatan dihentikan")), nil
	}))
	m.HandleFunc("POST /api/stats/reset", h(func(r *http.Request) (any, error) {
		return done(i18n.S("Statistics history deleted", "Riwayat statistik dihapus")), s.e.ResetStatistics()
	}))

	// ---- SMS & USSD
	m.HandleFunc("GET /api/sms", h(func(r *http.Request) (any, error) {
		return s.e.SMSList(r.URL.Query().Get("box"), qInt(r, "limit", 500, 1, 5000)), nil
	}))
	m.HandleFunc("GET /api/sms/conversations", h(func(r *http.Request) (any, error) { return s.e.SMSConversations(), nil }))
	m.HandleFunc("GET /api/sms/item", h(func(r *http.Request) (any, error) {
		it, ok := s.e.SMSGet(r.URL.Query().Get("id"))
		if !ok {
			return nil, &httpError{http.StatusNotFound, i18n.S("message not found", "pesan tidak ditemukan")}
		}
		return it, nil
	}))
	m.HandleFunc("POST /api/sms/send", h(func(r *http.Request) (any, error) {
		var req struct {
			Number string `json:"number"`
			Text   string `json:"text"`
			Report bool   `json:"report"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		return s.e.SMSSend(req.Number, req.Text, req.Report)
	}))
	m.HandleFunc("POST /api/sms/read", h(func(r *http.Request) (any, error) {
		var req struct {
			IDs []string `json:"ids"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		return map[string]any{"marked": s.e.SMSMarkRead(req.IDs)}, nil
	}))
	m.HandleFunc("POST /api/sms/delete", h(func(r *http.Request) (any, error) {
		var req struct {
			IDs []string `json:"ids"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		if len(req.IDs) == 0 {
			return nil, badRequest("no message selected", "tidak ada pesan yang dipilih")
		}
		n, err := s.e.SMSDelete(req.IDs)
		return map[string]any{"deleted": n}, err
	}))
	m.HandleFunc("POST /api/sms/delete-all", h(func(r *http.Request) (any, error) {
		var req struct {
			Box     string `json:"box"`
			Confirm bool   `json:"confirm"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		if !req.Confirm {
			return nil, badRequest("confirmation required", "konfirmasi diperlukan")
		}
		n, err := s.e.SMSDeleteAll(req.Box)
		return map[string]any{"deleted": n}, err
	}))
	m.HandleFunc("POST /api/sms/refresh", h(func(r *http.Request) (any, error) {
		return done(i18n.S("SMS refreshed", "SMS diperbarui")), s.e.SMSRefresh()
	}))
	m.HandleFunc("POST /api/sms/analyze", h(func(r *http.Request) (any, error) {
		var req struct {
			Text string `json:"text"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		return s.e.SMSAnalyze(req.Text), nil
	}))
	m.HandleFunc("POST /api/sms/center", h(func(r *http.Request) (any, error) {
		var req struct {
			Number string `json:"number"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		return done(i18n.S("SMS centre number saved", "Nomor pusat SMS disimpan")), s.e.SMSSetCenter(req.Number)
	}))
	m.HandleFunc("POST /api/ussd", h(func(r *http.Request) (any, error) {
		var req struct {
			Code string `json:"code"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		return s.e.USSD(req.Code)
	}))
	m.HandleFunc("GET /api/ussd/availability", h(func(r *http.Request) (any, error) {
		ok, why := s.e.USSDAvailability()
		svcs := s.e.Snapshot().Operator.SMSServices
		if svcs == nil {
			svcs = []modem.SMSService{}
		}
		return map[string]any{"available": ok, "reason": why, "smsServices": svcs}, nil
	}))
	// operator self-service by SMS (the balance check when USSD is unavailable)
	m.HandleFunc("POST /api/ussd/sms", h(func(r *http.Request) (any, error) {
		var req struct {
			ID string `json:"id"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		ctx, cancel := s.opCtx(3 * time.Minute)
		defer cancel()
		return s.e.OperatorSMSQuery(ctx, strings.TrimSpace(req.ID))
	}))
	m.HandleFunc("POST /api/ussd/cancel", h(func(r *http.Request) (any, error) {
		return done(i18n.S("USSD session closed", "Sesi USSD ditutup")), s.e.USSDCancel()
	}))
	m.HandleFunc("GET /api/ussd/history", h(func(r *http.Request) (any, error) { return s.e.USSDHistory(), nil }))

	// ---- network selection
	m.HandleFunc("GET /api/network/modes", h(s.networkModes))
	m.HandleFunc("POST /api/network/mode", h(func(r *http.Request) (any, error) {
		var req struct {
			Mode string `json:"mode"`
			UMTS []int  `json:"umts"`
			LTE  []int  `json:"lte"`
			NR   []int  `json:"nr"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		if err := s.e.SetNetworkMode(req.Mode, req.UMTS, req.LTE, req.NR); err != nil {
			return nil, err
		}
		if !s.e.ModemReady() {
			return done(i18n.S("Network mode saved — it is applied when the modem is ready", "Mode jaringan disimpan — diterapkan saat modem siap")), nil
		}
		return done(i18n.S("Network mode applied", "Mode jaringan diterapkan")), nil
	}))
	m.HandleFunc("POST /api/operators/scan", h(func(r *http.Request) (any, error) {
		ctx, cancel := s.opCtx(4 * time.Minute)
		defer cancel()
		return s.e.ScanOperators(ctx)
	}))
	m.HandleFunc("POST /api/operator", h(func(r *http.Request) (any, error) {
		var req struct {
			PLMN string `json:"plmn"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		if err := s.e.SetOperator(req.PLMN); err != nil {
			return nil, err
		}
		msg := i18n.S("Automatic operator selection", "Pemilihan operator otomatis")
		if p := strings.TrimSpace(req.PLMN); p != "" {
			msg = i18n.F("Operator %s selected", "Operator %s dipilih", p)
		}
		if !s.e.ModemReady() {
			msg += i18n.S(" — applied when the modem is ready", " — diterapkan saat modem siap")
		}
		return done(msg), nil
	}))

	m.HandleFunc("POST /api/network/5g", h(func(r *http.Request) (any, error) {
		var req struct {
			Mode string `json:"mode"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		ctx, cancel := s.opCtx(2 * time.Minute)
		defer cancel()
		fg, err := s.e.Set5GMode(ctx, req.Mode)
		return map[string]any{"fiveG": fg, "message": i18n.S("5G mode applied", "Mode 5G diterapkan")}, err
	}))
	m.HandleFunc("GET /api/radio/details", h(func(r *http.Request) (any, error) {
		snap, err := s.e.RadioDetails()
		return map[string]any{"rrc": snap.RRC, "fiveG": snap.FiveG, "pdpDefs": snap.PDPDefs}, err
	}))

	// ---- modem extras
	m.HandleFunc("GET /api/modem/clock", h(func(r *http.Request) (any, error) { return s.e.ModemClock() }))
	m.HandleFunc("POST /api/modem/clock/sync", h(func(r *http.Request) (any, error) {
		ci, err := s.e.SyncModemClock()
		return map[string]any{"clock": ci, "message": i18n.S("The modem clock now follows the Windows time", "Jam modem kini mengikuti jam Windows")}, err
	}))
	// everything the modem reports, read with read-only AT commands (identifiers masked)
	m.HandleFunc("GET /api/modem/inventory", h(func(r *http.Request) (any, error) {
		if r.URL.Query().Get("cached") == "1" {
			if v, ok := s.e.LastInventory(); ok {
				return v, nil
			}
			return map[string]any{"facts": []any{}, "sections": []any{}, "counts": map[string]int{}}, nil
		}
		return s.e.ModemInventory(2 * time.Minute)
	}))
	m.HandleFunc("POST /api/modem/inventory", h(func(r *http.Request) (any, error) { return s.e.ModemInventory(0) }))
	m.HandleFunc("GET /api/modem/failure", h(func(r *http.Request) (any, error) {
		rep, err := s.e.LastFailure()
		return map[string]any{"report": rep}, err
	}))
	m.HandleFunc("GET /api/schedules/runs", h(func(r *http.Request) (any, error) {
		runs := s.e.ScheduleRuns()
		if runs == nil {
			runs = []engine.ScheduleRun{}
		}
		return runs, nil
	}))
	m.HandleFunc("POST /api/schedules/run", h(func(r *http.Request) (any, error) {
		var req struct {
			ID string `json:"id"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		return done(i18n.S("Schedule started — the result appears in the notifications", "Jadwal dijalankan — hasilnya muncul di notifikasi")), s.e.RunScheduleNow(req.ID)
	}))
	m.HandleFunc("GET /api/achievements", h(func(r *http.Request) (any, error) { return s.e.Achievements(), nil }))

	// ---- SIM
	m.HandleFunc("GET /api/sim/slots", h(func(r *http.Request) (any, error) { return s.e.SimSlots() }))
	// a slot holds a card (an eSIM card is a card too); only the user can say
	// that a slot is wired to a built-in eSIM chip
	m.HandleFunc("POST /api/sim/slot-mark", h(func(r *http.Request) (any, error) {
		var req struct {
			Slot *int `json:"slot"`
			Chip bool `json:"chip"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		if req.Slot == nil {
			return nil, badRequest("no slot selected", "slot belum dipilih")
		}
		return s.e.SetSlotMark(*req.Slot, req.Chip)
	}))
	// the active line's own phone number: read from the SIM (+CNUM), learned
	// from an operator reply that quotes it, or typed by the user
	m.HandleFunc("GET /api/sim/number", h(func(r *http.Request) (any, error) { return s.e.LineNumber(), nil }))
	m.HandleFunc("POST /api/sim/number", h(func(r *http.Request) (any, error) {
		var req struct {
			Number string `json:"number"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		if _, err := s.e.SetLineNumber(req.Number); err != nil {
			return nil, err
		}
		return s.e.LineNumber(), nil
	}))
	m.HandleFunc("POST /api/sim/number/use-reply", h(func(r *http.Request) (any, error) {
		if _, err := s.e.UseSuggestedNumber(); err != nil {
			return nil, err
		}
		return s.e.LineNumber(), nil
	}))
	m.HandleFunc("POST /api/sim/number/refresh", h(func(r *http.Request) (any, error) {
		if _, err := s.e.RefreshLineNumber(); err != nil {
			return nil, err
		}
		return s.e.LineNumber(), nil
	}))
	m.HandleFunc("GET /api/sim/phonebook", h(func(r *http.Request) (any, error) {
		pb, err := s.e.Phonebook(r.URL.Query().Get("storage"))
		if err != nil {
			return nil, err
		}
		for i := range pb.Contacts { // numbers are personal data: shown masked
			pb.Contacts[i].Number = engine.MaskPhoneNumbers(pb.Contacts[i].Number)
		}
		if pb.Contacts == nil {
			pb.Contacts = []modem.Contact{}
		}
		return pb, nil
	}))
	m.HandleFunc("POST /api/sim/slot", h(func(r *http.Request) (any, error) {
		var req struct {
			Slot *int `json:"slot"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		if req.Slot == nil {
			return nil, badRequest("no slot selected", "slot belum dipilih")
		}
		ctx, cancel := s.opCtx(5 * time.Minute)
		defer cancel()
		if err := s.e.SwitchSlot(ctx, *req.Slot); err != nil {
			return nil, err
		}
		return done(i18n.F("The modem now uses slot %d", "Modem sekarang memakai slot %d", *req.Slot+1)), nil
	}))
	m.HandleFunc("POST /api/sim/pin", h(func(r *http.Request) (any, error) {
		var req struct {
			PIN      string `json:"pin"`
			Remember bool   `json:"remember"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		return done(i18n.S("SIM unlocked", "SIM terbuka")), s.e.UnlockPIN(req.PIN, req.Remember)
	}))
	m.HandleFunc("POST /api/sim/puk", h(func(r *http.Request) (any, error) {
		var req struct {
			PUK    string `json:"puk"`
			NewPIN string `json:"newPin"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		return done(i18n.S("SIM unlocked with the new PIN", "SIM terbuka dengan PIN baru")), s.e.EnterPUK(req.PUK, req.NewPIN)
	}))
	m.HandleFunc("POST /api/sim/pin-lock", h(func(r *http.Request) (any, error) {
		var req struct {
			Enable bool   `json:"enable"`
			PIN    string `json:"pin"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		msg := i18n.S("PIN lock turned off", "Kunci PIN dimatikan")
		if req.Enable {
			msg = i18n.S("PIN lock turned on", "Kunci PIN diaktifkan")
		}
		return done(msg), s.e.SetPINLock(req.Enable, req.PIN)
	}))
	m.HandleFunc("POST /api/sim/pin-change", h(func(r *http.Request) (any, error) {
		var req struct {
			Old string `json:"oldPin"`
			New string `json:"newPin"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		return done(i18n.S("PIN changed", "PIN diganti")), s.e.ChangePIN(req.Old, req.New)
	}))

	// ---- eSIM
	m.HandleFunc("GET /api/esim", h(func(r *http.Request) (any, error) {
		info, err := s.e.ESIMInfo(r.URL.Query().Get("refresh") == "1")
		if err != nil {
			return info, err
		}
		info.Profiles = slices.Clone(info.Profiles) // the cache keeps no numbers
		for i := range info.Profiles {
			if ln, ok := s.e.LineNumberFor(info.Profiles[i].ICCID); ok {
				info.Profiles[i].Number, info.Profiles[i].NumberSource = ln.Number, ln.Source
			}
		}
		return info, nil
	}))
	type iccidReq struct {
		ICCID string `json:"iccid"`
		Name  string `json:"name"`
	}
	esimOp := func(fn func(ctx context.Context, req iccidReq) error, msg i18n.Text) http.HandlerFunc {
		return h(func(r *http.Request) (any, error) {
			var req iccidReq
			if err := decode(r, &req); err != nil {
				return nil, err
			}
			if strings.TrimSpace(req.ICCID) == "" {
				return nil, badRequest("no eSIM profile selected", "profil eSIM belum dipilih")
			}
			ctx, cancel := s.opCtx(5 * time.Minute)
			defer cancel()
			return done(msg.String()), fn(ctx, req)
		})
	}
	m.HandleFunc("POST /api/esim/enable", esimOp(func(ctx context.Context, q iccidReq) error { return s.e.ESIMEnable(ctx, q.ICCID) }, i18n.T("eSIM profile enabled", "Profil eSIM diaktifkan")))
	m.HandleFunc("POST /api/esim/disable", esimOp(func(ctx context.Context, q iccidReq) error { return s.e.ESIMDisable(ctx, q.ICCID) }, i18n.T("eSIM profile disabled", "Profil eSIM dinonaktifkan")))
	m.HandleFunc("POST /api/esim/delete", esimOp(func(ctx context.Context, q iccidReq) error { return s.e.ESIMDelete(ctx, q.ICCID) }, i18n.T("eSIM profile deleted", "Profil eSIM dihapus")))
	m.HandleFunc("POST /api/esim/nickname", esimOp(func(ctx context.Context, q iccidReq) error { return s.e.ESIMNickname(q.ICCID, q.Name) }, i18n.T("Profile name saved", "Nama profil disimpan")))
	m.HandleFunc("POST /api/esim/download", h(func(r *http.Request) (any, error) {
		var req struct {
			esim.DownloadRequest
			Enable bool `json:"enable"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		if strings.TrimSpace(req.ActivationCode) == "" && strings.TrimSpace(req.SMDP) == "" {
			return nil, badRequest("enter the activation code (QR content, LPA:1$…) or the SM-DP+ address", "masukkan kode aktivasi (isi QR, LPA:1$…) atau alamat SM-DP+")
		}
		ctx, cancel := s.opCtx(10 * time.Minute)
		defer cancel()
		return s.e.ESIMDownload(ctx, req.DownloadRequest, req.Enable)
	}))
	m.HandleFunc("POST /api/esim/discover", h(func(r *http.Request) (any, error) {
		var req struct {
			Address string `json:"address"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		list, err := s.e.ESIMDiscover(req.Address)
		if list == nil {
			list = []string{}
		}
		return map[string]any{"addresses": list}, err
	}))
	m.HandleFunc("POST /api/esim/notifications/process", h(func(r *http.Request) (any, error) {
		sent, failed, err := s.e.ESIMProcessNotifications()
		return map[string]any{"sent": sent, "failed": failed}, err
	}))
	m.HandleFunc("POST /api/esim/notifications/remove", h(func(r *http.Request) (any, error) {
		var req struct {
			Seq int64 `json:"sequence"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		return done(i18n.S("Notification removed", "Notifikasi dihapus")), s.e.ESIMRemoveNotification(req.Seq)
	}))
	m.HandleFunc("POST /api/esim/smdp", h(func(r *http.Request) (any, error) {
		var req struct {
			Address string `json:"address"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		return done(i18n.S("Default SM-DP+ address saved", "Alamat SM-DP+ bawaan disimpan")), s.e.ESIMSetDefaultSMDP(req.Address)
	}))

	// ---- maintenance
	m.HandleFunc("POST /api/at", h(func(r *http.Request) (any, error) {
		var req struct {
			Command   string `json:"command"`
			Confirmed bool   `json:"confirmed"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		res, err := s.e.RawAT(req.Command, req.Confirmed)
		if err != nil && res.Final != "" {
			return res, nil // the modem answered (e.g. ERROR): show it as a result
		}
		return res, err
	}))
	m.HandleFunc("POST /api/diagnose", h(func(r *http.Request) (any, error) {
		ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
		defer cancel()
		d := s.e.Diagnose(ctx)
		s.diagMu.Lock()
		s.lastDiag = &d
		s.diagMu.Unlock()
		return d, nil
	}))
	m.HandleFunc("GET /api/diagnose/last", h(func(r *http.Request) (any, error) {
		s.diagMu.Lock()
		defer s.diagMu.Unlock()
		return s.lastDiag, nil
	}))
	m.HandleFunc("POST /api/driver/install", h(func(r *http.Request) (any, error) {
		msg, err := s.e.InstallDriver()
		return done(msg), err
	}))
	m.HandleFunc("GET /api/legacy", h(func(r *http.Request) (any, error) { return engine.FindLegacy(), nil }))
	m.HandleFunc("POST /api/legacy/stop", h(func(r *http.Request) (any, error) {
		n, err := s.e.StopLegacyScripts()
		return map[string]any{"stopped": n}, err
	}))

	// ---- Smart AI
	m.HandleFunc("GET /api/ai/status", h(func(r *http.Request) (any, error) { return s.ai.Status(), nil }))
	m.HandleFunc("GET /api/ai/insights", h(func(r *http.Request) (any, error) { return s.ai.Insights(), nil }))
	m.HandleFunc("GET /api/ai/tree", h(func(r *http.Request) (any, error) { return s.ai.Tree(), nil }))
	// every technical term the interface links to its explanation (terms.js)
	m.HandleFunc("GET /api/ai/glossary", h(func(r *http.Request) (any, error) { return s.ai.Glossary(r.URL.Query().Get("lang")), nil }))
	m.HandleFunc("POST /api/ai/glossary/quiz", h(func(r *http.Request) (any, error) {
		var req struct {
			Right []string `json:"right"`
			Total int      `json:"total"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		res, err := s.ai.FinishQuiz(req.Right, req.Total)
		if err != nil {
			return nil, &httpError{http.StatusBadRequest, err.Error()}
		}
		return res, nil
	}))
	m.HandleFunc("GET /api/ai/history", h(func(r *http.Request) (any, error) { return s.ai.History(r.URL.Query().Get("id")), nil }))
	m.HandleFunc("POST /api/ai/reset", h(func(r *http.Request) (any, error) {
		var req struct {
			ID string `json:"conversationId"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		s.ai.Reset(req.ID)
		return done(i18n.S("Conversation cleared", "Percakapan dihapus")), nil
	}))
	m.HandleFunc("POST /api/ai/test", h(func(r *http.Request) (any, error) {
		var req struct {
			APIKey string `json:"apiKey"`
			Model  string `json:"model"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		res, err := s.ai.TestCloud(ctx, strings.TrimSpace(req.APIKey), strings.TrimSpace(req.Model))
		if err != nil {
			return nil, &httpError{http.StatusUnprocessableEntity, err.Error()}
		}
		msg := i18n.F("API key valid — %s is ready", "Kunci API valid — %s siap dipakai", res.Model)
		if res.Note != "" {
			msg = i18n.S("API key valid. ", "Kunci API valid. ") + res.Note
		}
		return map[string]any{"model": res.Model, "message": msg, "note": res.Note, "models": res.Models}, nil
	}))
	// the Claude models offered in Settings, as the API lists them for the
	// key (GET: the kept list, refreshed in the background when old; POST:
	// fetched now, with a typed key when one is given)
	m.HandleFunc("GET /api/ai/models", h(func(r *http.Request) (any, error) {
		return s.ai.Models(r.Context(), false, ""), nil
	}))
	m.HandleFunc("POST /api/ai/models", h(func(r *http.Request) (any, error) {
		var req struct {
			APIKey string `json:"apiKey"`
		}
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		key := strings.TrimSpace(req.APIKey)
		if len(key) > 400 || strings.ContainsAny(key, " \t\r\n\"'") {
			return nil, badRequest("invalid API key", "kunci API tidak valid")
		}
		ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
		defer cancel()
		return s.ai.Models(ctx, true, key), nil
	}))
	m.HandleFunc("POST /api/ai/chat", s.aiChat)
	m.HandleFunc("POST /api/ai/confirm", s.aiConfirm)
}

// ----------------------------------------------------------------------------
// Handlers with more logic

// Info describes the running service.
type Info struct {
	Product      string    `json:"product"`
	Version      string    `json:"version"`
	BuildTime    string    `json:"buildTime"`
	Commit       string    `json:"commit"`
	Mode         string    `json:"mode"`
	PID          int       `json:"pid"`
	Elevated     bool      `json:"elevated"`
	LocalSystem  bool      `json:"localSystem"`
	Windows      string    `json:"windows"`
	DataDir      string    `json:"dataDir"`
	LogFile      string    `json:"logFile"`
	Exe          string    `json:"exe"`
	InstalledExe string    `json:"installedExe"`
	Installed    bool      `json:"installed"`
	Port         int       `json:"port"`
	Started      time.Time `json:"started"`
	UptimeSec    int64     `json:"uptimeSec"`
	Driver       string    `json:"driverVersion"`
	Model        string    `json:"aiModel"`
}

func (s *Server) info(r *http.Request) (any, error) {
	return Info{
		Product: appinfo.ProductName, Version: appinfo.Version, BuildTime: appinfo.BuildTime, Commit: appinfo.Commit,
		Mode: s.opt.Mode, PID: pid(), Elevated: winapi.IsElevated(), LocalSystem: winapi.IsLocalSystem(),
		Windows: winapi.WindowsVersion(), DataDir: appinfo.DataDir(), LogFile: logx.Path(),
		Exe: appinfo.ExePath(), InstalledExe: appinfo.InstalledExe(), Installed: appinfo.IsInstalledCopy(),
		Port: s.port, Started: s.started, UptimeSec: int64(time.Since(s.started).Seconds()),
		Driver: driverpkg.Version, Model: s.e.Config().Get().AI.Model,
	}, nil
}

// lockedKeys cannot be changed through the generic configuration endpoint
// (they have dedicated operations or are maintained by the service).
var lockedKeys = []string{"version", "apnBySim", "simSlot", "slotCfgBackup", "apnIccid",
	"apnPasswordSet", "apiKeySet", "simPinSet", "plan.offsetCycle"}

func (s *Server) postConfig(r *http.Request) (any, error) {
	var patch map[string]json.RawMessage
	if err := decode(r, &patch); err != nil {
		return nil, err
	}
	if len(patch) == 0 {
		return nil, badRequest("no settings were sent", "tidak ada pengaturan yang dikirim")
	}
	flag := func(k string) bool {
		raw, ok := patch[k]
		delete(patch, k)
		var b bool
		return ok && json.Unmarshal(raw, &b) == nil && b
	}
	clearAPN, clearKey, clearPIN := flag("clearApnPassword"), flag("clearApiKey"), flag("clearSimPin")
	for _, k := range lockedKeys {
		delete(patch, k)
	}
	if err := normSecret(patch, "apnPassword"); err != nil {
		return nil, err
	}
	if err := normSecret(patch, "simPin"); err != nil {
		return nil, err
	}
	if raw, ok := patch["ai"]; ok {
		var sub map[string]json.RawMessage
		if err := json.Unmarshal(raw, &sub); err != nil {
			return nil, badRequest("invalid 'ai' section", "bagian 'ai' tidak valid")
		}
		if err := normSecret(sub, "apiKey"); err != nil {
			return nil, err
		}
		if raw, ok := sub["apiKey"]; ok {
			var k string
			_ = json.Unmarshal(raw, &k)
			if err := checkAPIKey(k); err != nil {
				return nil, err
			}
		}
		patch["ai"], _ = json.Marshal(sub)
	}
	if raw, ok := patch["plan"]; ok {
		var sub map[string]json.RawMessage
		if err := json.Unmarshal(raw, &sub); err != nil {
			return nil, badRequest("invalid 'plan' section", "bagian 'plan' tidak valid")
		}
		delete(sub, "offsetCycle")
		delete(sub, "offsetBytes") // use /api/usage/correct
		patch["plan"], _ = json.Marshal(sub)
	}
	buf, _ := json.Marshal(patch)
	cur, err := s.e.Config().Update(func(c *config.Config) error {
		if err := json.Unmarshal(buf, c); err != nil {
			return badRequest("invalid setting value: %s", "nilai pengaturan tidak valid: %s", jsonProblem(err))
		}
		if clearAPN {
			c.APNPassword = ""
		}
		if clearKey {
			c.AI.APIKey = ""
		}
		if clearPIN {
			c.SimPIN = ""
			c.AutoUnlockPIN = false
		}
		return validate(c)
	})
	if err != nil {
		return nil, err
	}
	logx.Infof("api", "settings updated: %s", strings.Join(keys(patch), ", "))
	return cur.Redacted(), nil
}

func keys(m map[string]json.RawMessage) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// normSecret treats an empty secret as "unchanged" and rejects encoded blobs.
func normSecret(m map[string]json.RawMessage, k string) error {
	raw, ok := m[k]
	if !ok {
		return nil
	}
	var v string
	if err := json.Unmarshal(raw, &v); err != nil {
		return badRequest("%s must be text", "%s harus berupa teks", k)
	}
	v = strings.TrimSpace(v)
	switch {
	case v == "":
		delete(m, k)
	case strings.HasPrefix(v, "dpapi:"):
		return badRequest("invalid %s value", "nilai %s tidak valid", k)
	default:
		m[k], _ = json.Marshal(v)
	}
	return nil
}

// validate rejects values Normalize would silently drop, so the user gets
// an explanation instead of a lost setting.
func validate(c *config.Config) error {
	for _, d := range c.CustomDNS {
		if ip := net.ParseIP(strings.TrimSpace(d)); ip == nil || ip.To4() == nil {
			return badRequest("invalid DNS address: %q (use IPv4, e.g. 1.1.1.1)", "alamat DNS tidak valid: %q (gunakan IPv4, mis. 1.1.1.1)", d)
		}
	}
	if c.DNSMode == "custom" && len(c.CustomDNS) == 0 {
		return badRequest("enter at least one DNS address for the custom DNS mode", "isi minimal satu alamat DNS untuk mode DNS kustom")
	}
	if c.MTU != 0 && (c.MTU < 576 || c.MTU > 1500) {
		return badRequest("the MTU must be 576–1500 (0 = default)", "MTU harus 576–1500 (0 = bawaan)")
	}
	for _, t := range c.PingTargets {
		t = strings.TrimSpace(t)
		if t == "" || strings.ContainsAny(t, " /\\:@") && net.ParseIP(t) == nil {
			return badRequest("invalid ping target: %q", "target ping tidak valid: %q", t)
		}
	}
	if c.APN != "" && (len(c.APN) > 100 || strings.ContainsAny(c.APN, "\" \r\n")) {
		return badRequest("invalid APN name", "nama APN tidak valid")
	}
	if strings.ContainsAny(c.APNUser+string(c.APNPassword), "\"\r\n") {
		return badRequest("the APN username/password must not contain quotes", "nama pengguna/kata sandi APN tidak boleh mengandung tanda kutip")
	}
	if c.Plan.LimitBytes < 0 || c.Plan.DailyLimitBytes < 0 {
		return badRequest("the data limit must not be negative", "batas kuota tidak boleh negatif")
	}
	if c.Plan.Period == "custom" && c.Plan.CustomStart != "" {
		if _, err := time.Parse("2006-01-02", c.Plan.CustomStart); err != nil {
			return badRequest("the cycle start date must be in YYYY-MM-DD format", "tanggal mulai siklus harus berformat YYYY-MM-DD")
		}
	}
	if c.SpeedTestServer != "" && !strings.HasPrefix(strings.ToLower(c.SpeedTestServer), "https://") &&
		!strings.HasPrefix(strings.ToLower(c.SpeedTestServer), "http://") {
		return badRequest("the speed test server must be an http(s) URL", "server uji kecepatan harus berupa URL http(s)")
	}
	return validateSchedules(c.Schedules)
}

// validateSchedules explains schedule values Normalize would drop.
func validateSchedules(list []config.Schedule) error {
	if len(list) > config.MaxSchedules {
		return badRequest("at most %d schedules are allowed", "maksimal %d jadwal", config.MaxSchedules)
	}
	for i, sc := range list {
		n := i + 1
		if !slices.Contains(config.ScheduleActions, sc.Action) {
			return badRequest("schedule %d: unknown action %q", "jadwal %d: aksi tidak dikenal %q", n, sc.Action)
		}
		if !config.ValidClock(sc.Time) {
			return badRequest("schedule %d: the time must be HH:MM (00:00–23:59)", "jadwal %d: jam harus berformat HH:MM (00:00–23:59)", n)
		}
		for _, d := range sc.Days {
			if d < 0 || d > 6 {
				return badRequest("schedule %d: invalid weekday %d (0 = Sunday … 6 = Saturday)", "jadwal %d: hari tidak valid %d (0 = Minggu … 6 = Sabtu)", n, d)
			}
		}
		if utf8.RuneCountInString(sc.Note) > config.MaxScheduleNote {
			return badRequest("schedule %d: the note is longer than %d characters", "jadwal %d: catatan lebih dari %d karakter", n, config.MaxScheduleNote)
		}
	}
	return nil
}

// checkAPIKey rejects obviously malformed keys (pasted with spaces, cut off).
func checkAPIKey(k string) error {
	if len(k) < 20 || strings.ContainsAny(k, " \t\r\n\"'") {
		return badRequest("invalid Claude API key — copy it again from the Claude Console (it starts with \"sk-ant-\")", "kunci API Claude tidak valid — salin ulang dari Claude Console (diawali \"sk-ant-\")")
	}
	return nil
}

func (s *Server) resetConfig(r *http.Request) (any, error) {
	var req struct {
		Section string `json:"section"` // all | network | watchdog | notify | ai
	}
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	d := config.Default()
	cur, err := s.e.Config().Update(func(c *config.Config) error {
		switch req.Section {
		case "network":
			c.DNSMode, c.CustomDNS, c.RoutePriority, c.MTU = d.DNSMode, d.CustomDNS, d.RoutePriority, d.MTU
			c.NetworkMode, c.BandsUMTS, c.BandsLTE, c.BandsNR, c.Operator = d.NetworkMode, nil, nil, nil, ""
		case "watchdog":
			c.PingTargets, c.WatchdogSeconds, c.RecoveryEnabled, c.USBResetAllowed = d.PingTargets, d.WatchdogSeconds, d.RecoveryEnabled, d.USBResetAllowed
			c.TempWarnCelsius, c.SignalWarnScore, c.PollSeconds = d.TempWarnCelsius, d.SignalWarnScore, d.PollSeconds
		case "notify":
			c.Notify = d.Notify
		case "ai":
			key := c.AI.APIKey
			c.AI = d.AI
			c.AI.APIKey = key
		case "all":
			keep := *c
			*c = d
			// identity-bound values and secrets survive a reset
			c.APNBySIM, c.APNICCID, c.SimSlot, c.SlotCfgBackup = keep.APNBySIM, keep.APNICCID, keep.SimSlot, keep.SlotCfgBackup
			c.AI.APIKey, c.SetupDone = keep.AI.APIKey, keep.SetupDone
		default:
			return badRequest("unknown settings section: %q", "bagian pengaturan tidak dikenal: %q", req.Section)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return cur.Redacted(), nil
}

// usageView is everything the usage page needs.
type usageView struct {
	Plan     config.Plan `json:"plan"`
	Status   any         `json:"status"`
	Hourly   any         `json:"hourly"`
	Daily    any         `json:"daily"`
	Monthly  any         `json:"monthly"`
	Sessions any         `json:"sessions"`
	Current  any         `json:"current,omitempty"`
	TestCost struct {
		Full  int64 `json:"full"`
		Light int64 `json:"light"`
	} `json:"speedTestCost"`
}

func (s *Server) usage(r *http.Request) (any, error) {
	cfg := s.e.Config().Get()
	t := s.e.UsageTracker()
	v := usageView{Plan: cfg.Plan, Status: t.Evaluate(cfg.Plan), Hourly: t.Hourly(48), Daily: t.Daily(qInt(r, "days", 31, 7, 400)),
		Monthly: t.Monthly(12), Sessions: t.Sessions(qInt(r, "sessions", 30, 1, 500))}
	if cur, ok := t.CurrentSession(); ok {
		v.Current = cur
	}
	v.TestCost.Full, v.TestCost.Light = engine.SpeedTestEstimate("full"), engine.SpeedTestEstimate("light")
	return v, nil
}

// usageCorrect aligns the counter with the operator's figure (e.g. from a
// USSD/SMS balance check) by storing an offset for the current cycle.
func (s *Server) usageCorrect(r *http.Request) (any, error) {
	var req struct {
		Used      *int64 `json:"usedBytes"`
		Remaining *int64 `json:"remainingBytes"`
		Clear     bool   `json:"clear"`
	}
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	cfg := s.e.Config().Get()
	st := s.e.UsageTracker().Evaluate(cfg.Plan)
	raw := int64(st.Used.Rx)
	if cfg.Plan.CountUpload {
		raw = int64(st.Used.Total())
	}
	var offset int64
	switch {
	case req.Clear:
		offset = 0
	case req.Used != nil:
		if *req.Used < 0 {
			return nil, badRequest("the usage must not be negative", "pemakaian tidak boleh negatif")
		}
		offset = *req.Used - raw
	case req.Remaining != nil:
		if cfg.Plan.LimitBytes <= 0 {
			return nil, badRequest("set a data limit first to use the remaining quota as the reference", "atur batas kuota lebih dulu untuk memakai sisa kuota sebagai acuan")
		}
		if *req.Remaining < 0 || *req.Remaining > cfg.Plan.LimitBytes {
			return nil, badRequest("the remaining quota must be between 0 and the plan limit", "sisa kuota harus antara 0 dan batas paket")
		}
		offset = cfg.Plan.LimitBytes - *req.Remaining - raw
	default:
		return nil, badRequest("enter the usage or the remaining quota reported by the operator", "isi pemakaian atau sisa kuota menurut operator")
	}
	_, err := s.e.Config().Update(func(c *config.Config) error {
		c.Plan.OffsetBytes, c.Plan.OffsetCycle = offset, st.Cycle.ID
		if offset == 0 {
			c.Plan.OffsetCycle = ""
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	cfg = s.e.Config().Get()
	return s.e.UsageTracker().Evaluate(cfg.Plan), nil
}

func (s *Server) networkModes(r *http.Request) (any, error) {
	snap := s.e.Snapshot()
	caps := snap.BandCaps
	var modes []modem.NetworkMode
	for _, m := range modem.NetworkModes {
		if !caps.Valid || slices.Contains(caps.RATs, m.RAT) {
			m.Label = m.Name() // in the active language
			modes = append(modes, m)
		}
	}
	cfg := s.e.Config().Get()
	return map[string]any{
		"modes": modes, "caps": caps, "current": snap.BandConfig,
		"configured": map[string]any{"mode": cfg.NetworkMode, "umts": cfg.BandsUMTS, "lte": cfg.BandsLTE, "nr": cfg.BandsNR, "operator": cfg.Operator},
	}, nil
}

type speedOutcome struct {
	res engine.SpeedResult
	err error
}

// speedTest starts a test in the background; early failures (not connected,
// quota) are returned directly, progress and the result arrive as events.
func (s *Server) speedTest(r *http.Request) (any, error) {
	var req struct {
		Mode string `json:"mode"`
	}
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	ch := make(chan speedOutcome, 1)
	go func() {
		res, err := s.e.SpeedTest(s.ctx, req.Mode)
		ch <- speedOutcome{res, err}
	}()
	select {
	case o := <-ch:
		if o.err != nil {
			return nil, o.err
		}
		return map[string]any{"started": true, "finished": true, "result": o.res}, nil
	case <-time.After(1500 * time.Millisecond):
		return map[string]any{"started": true, "finished": false}, nil
	}
}
