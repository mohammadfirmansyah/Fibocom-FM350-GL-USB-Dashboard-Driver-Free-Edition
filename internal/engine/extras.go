package engine

import (
	"context"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/config"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/logx"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/modem"
)

// ----------------------------------------------------------------------------
// 5G architecture (SA / NSA)

// Set5GMode changes the 5G option (+E5GOPT). The modem re-registers, so the
// data connection may drop for a few seconds; the watchdog reconnects.
func (e *Engine) Set5GMode(ctx context.Context, mode string) (modem.FiveGOption, error) {
	if e.maintenance.Load() {
		return modem.FiveGOption{}, ErrMaintenance
	}
	m := e.modem()
	if m == nil {
		return modem.FiveGOption{}, ErrNoModem
	}
	e.opMu.Lock()
	defer e.opMu.Unlock()
	e.setProgress(i18n.T("Applying the 5G mode", "Menerapkan mode 5G"))
	defer e.setProgress(i18n.Text{})
	fg, err := m.Set5GOption(mode)
	if err != nil {
		return fg, err
	}
	e.updateSnap(func(s *Snapshot) { s.FiveG = &fg })
	logx.Infof("engine", "5G option set to %s (%d)", fg.Mode, fg.Value)
	e.emit(Event{Type: "info", Level: "success", title: i18n.T("5G mode changed", "Mode 5G diubah"),
		msg: i18n.T("The modem re-registers on the network; the connection returns automatically.", "Modem mendaftar ulang ke jaringan; koneksi kembali otomatis.")})
	e.resetRecovery()
	e.poke(e.pdpPoke)
	return fg, nil
}

// ----------------------------------------------------------------------------
// Modem clock

// ClockInfo compares the modem clock with Windows.
type ClockInfo struct {
	Modem        time.Time `json:"modem"`
	PC           time.Time `json:"pc"`
	DriftSeconds float64   `json:"driftSeconds"` // modem − PC
	OK           bool      `json:"ok"`           // within 2 minutes
}

// ModemClock reads the modem's real-time clock.
func (e *Engine) ModemClock() (ClockInfo, error) {
	m := e.modem()
	if m == nil {
		return ClockInfo{}, ErrNoModem
	}
	t, err := m.Clock()
	if err != nil {
		return ClockInfo{}, err
	}
	now := time.Now()
	d := t.Sub(now).Seconds()
	return ClockInfo{Modem: t, PC: now, DriftSeconds: math.Round(d), OK: math.Abs(d) <= 120}, nil
}

// SyncModemClock sets the modem clock to the Windows time.
func (e *Engine) SyncModemClock() (ClockInfo, error) {
	m := e.modem()
	if m == nil {
		return ClockInfo{}, ErrNoModem
	}
	if err := m.SetClock(time.Now()); err != nil {
		return ClockInfo{}, err
	}
	return e.ModemClock()
}

// ----------------------------------------------------------------------------
// Phonebook, failure cause, PDP definitions

// Phonebook reads the SIM (or another) phonebook.
func (e *Engine) Phonebook(storage string) (modem.Phonebook, error) {
	if e.maintenance.Load() {
		return modem.Phonebook{}, ErrMaintenance
	}
	m := e.modem()
	if m == nil {
		return modem.Phonebook{}, ErrNoModem
	}
	if !e.Snapshot().SIM.Ready {
		return modem.Phonebook{}, i18n.Err("the SIM is not ready", "SIM belum siap")
	}
	return m.ReadPhonebook(storage)
}

// LastFailure returns the modem's report on the last failed network
// procedure (+CEER), "" when there is none.
func (e *Engine) LastFailure() (string, error) {
	m := e.modem()
	if m == nil {
		return "", ErrNoModem
	}
	return m.LastFailure()
}

// RadioDetails refreshes the RRC state, 5G option and PDP definitions now.
func (e *Engine) RadioDetails() (Snapshot, error) {
	m := e.modem()
	if m == nil {
		return e.Snapshot(), ErrNoModem
	}
	if rrc, err := m.QueryRRC(); err == nil {
		e.updateSnap(func(s *Snapshot) { s.RRC = &rrc })
	}
	if fg, err := m.Query5GOption(); err == nil {
		e.updateSnap(func(s *Snapshot) { s.FiveG = &fg })
	}
	if defs, err := m.PDPDefinitions(); err == nil {
		e.updateSnap(func(s *Snapshot) { s.PDPDefs = defs })
	}
	return e.Snapshot(), nil
}

// ----------------------------------------------------------------------------
// Scheduler

// ScheduleRun is one execution of a scheduled action.
type ScheduleRun struct {
	Time   time.Time `json:"time"`
	ID     string    `json:"id"`
	Action string    `json:"action"`
	OK     bool      `json:"ok"`
	Error  string    `json:"error,omitempty"`
	Manual bool      `json:"manual,omitempty"`
}

var sched struct {
	sync.Mutex
	last map[string]string // schedule id → minute it last ran
	runs []ScheduleRun
}

// ScheduleActionLabel names an action in the active language.
func ScheduleActionLabel(a string) string { return scheduleActionText(a).String() }

// scheduleActionText names an action in both languages.
func scheduleActionText(a string) i18n.Text {
	switch a {
	case "connect":
		return i18n.T("Connect", "Hubungkan")
	case "disconnect":
		return i18n.T("Disconnect", "Putuskan")
	case "reconnect":
		return i18n.T("Reconnect", "Sambung ulang")
	case "airplane_on":
		return i18n.T("Airplane mode on", "Mode pesawat aktif")
	case "airplane_off":
		return i18n.T("Airplane mode off", "Mode pesawat mati")
	case "restart_radio":
		return i18n.T("Restart radio", "Mulai ulang radio")
	case "reboot_modem":
		return i18n.T("Reboot modem", "Mulai ulang modem")
	case "speedtest":
		return i18n.T("Quick speed test", "Uji kecepatan cepat")
	case "operator_query":
		return i18n.T("Check balance via operator", "Cek pulsa lewat operator")
	case "sync_clock":
		return i18n.T("Sync modem clock", "Sinkronkan jam modem")
	}
	return i18n.Same(a)
}

func (e *Engine) schedulerLoop() {
	t := time.NewTicker(20 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-e.ctx.Done():
			return
		case now := <-t.C:
			e.checkSchedules(now)
		}
	}
}

func (e *Engine) checkSchedules(now time.Time) {
	cfg := e.cfg.Get()
	if len(cfg.Schedules) == 0 {
		return
	}
	minute := now.Format("2006-01-02T15:04")
	hm := now.Format("15:04")
	wd := int(now.Weekday())
	for _, s := range cfg.Schedules {
		if !s.Enabled || s.Time != hm || (len(s.Days) > 0 && !slices.Contains(s.Days, wd)) {
			continue
		}
		sched.Lock()
		if sched.last == nil {
			sched.last = map[string]string{}
		}
		if sched.last[s.ID] == minute {
			sched.Unlock()
			continue
		}
		sched.last[s.ID] = minute
		sched.Unlock()
		go e.runSchedule(s, false)
	}
}

// RunScheduleNow runs a saved schedule immediately.
func (e *Engine) RunScheduleNow(id string) error {
	for _, s := range e.cfg.Get().Schedules {
		if s.ID == id {
			go e.runSchedule(s, true)
			return nil
		}
	}
	return i18n.Errorf("schedule %q not found", "jadwal %q tidak ditemukan", id)
}

func (e *Engine) runSchedule(s config.Schedule, manual bool) {
	ctx, cancel := context.WithTimeout(e.ctx, 4*time.Minute)
	defer cancel()
	var err error
	switch s.Action {
	case "connect":
		err = e.Connect(ctx)
	case "disconnect":
		err = e.Disconnect(ctx)
	case "reconnect":
		err = e.Reconnect(ctx)
	case "airplane_on":
		err = e.SetAirplane(true)
	case "airplane_off":
		err = e.SetAirplane(false)
	case "restart_radio":
		err = e.RestartRadio(ctx)
	case "reboot_modem":
		err = e.RebootModem()
	case "speedtest":
		_, err = e.SpeedTest(ctx, "light")
	case "operator_query":
		_, err = e.OperatorSMSQuery(ctx, "")
	case "sync_clock":
		_, err = e.SyncModemClock()
	default:
		err = i18n.Errorf("unknown action %q", "aksi %q tidak dikenal", s.Action)
	}
	run := ScheduleRun{Time: time.Now(), ID: s.ID, Action: s.Action, OK: err == nil, Manual: manual}
	if err != nil {
		run.Error = err.Error()
		logx.Warnf("scheduler", "%s (%s) failed: %v", s.ID, s.Action, err)
	} else {
		logx.Infof("scheduler", "%s (%s) done", s.ID, s.Action)
	}
	sched.Lock()
	sched.runs = append(sched.runs, run)
	if len(sched.runs) > 100 {
		sched.runs = sched.runs[len(sched.runs)-100:]
	}
	sched.Unlock()
	lvl, title := "success", i18n.Tf("Scheduled: %s — done", "Terjadwal: %s — selesai", scheduleActionText(s.Action))
	if err != nil {
		lvl, title = "warn", i18n.Tf("Scheduled: %s — failed", "Terjadwal: %s — gagal", scheduleActionText(s.Action))
	}
	e.emit(Event{Type: "schedule", Level: lvl, title: title, msg: i18n.ErrText(err), Notify: err != nil, Data: run})
}

// ScheduleRuns returns recent scheduled executions (newest first).
func (e *Engine) ScheduleRuns() []ScheduleRun {
	sched.Lock()
	defer sched.Unlock()
	out := make([]ScheduleRun, len(sched.runs))
	for i, r := range sched.runs {
		out[len(out)-1-i] = r
	}
	return out
}
