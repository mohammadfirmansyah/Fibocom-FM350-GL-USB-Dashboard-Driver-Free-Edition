// Package engine is the heart of the service: it detects the modem, owns
// the AT port, keeps the data connection up (auto-connect, watchdog,
// recovery), accounts usage, enforces limits and exposes operations.
package engine

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/appinfo"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/at"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/config"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/device"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/esim"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/logx"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/modem"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/usage"
)

// State of the modem/connection.
type State string

// States.
const (
	StateStarting      State = "starting"
	StateNoDevice      State = "no_device"
	StateDriver        State = "driver"
	StatePortBusy      State = "port_busy"
	StatePortError     State = "port_error"
	StateInitializing  State = "initializing"
	StateSimError      State = "sim_error"
	StateDisconnected  State = "disconnected"
	StateConnecting    State = "connecting"
	StateConnected     State = "connected"
	StateDisconnecting State = "disconnecting"
	StateRecovering    State = "recovering"
	StateBlocked       State = "blocked"
	StateMaintenance   State = "maintenance"
)

var stateText = map[State]i18n.Text{
	StateStarting:      i18n.T("Starting service", "Memulai layanan"),
	StateNoDevice:      i18n.T("Modem not detected", "Modem tidak terdeteksi"),
	StateDriver:        i18n.T("Modem driver problem", "Driver modem bermasalah"),
	StatePortBusy:      i18n.T("Modem port in use by another program", "Port modem dipakai program lain"),
	StatePortError:     i18n.T("Modem port cannot be opened", "Port modem tidak dapat dibuka"),
	StateInitializing:  i18n.T("Preparing modem", "Menyiapkan modem"),
	StateSimError:      i18n.T("SIM problem", "Masalah SIM"),
	StateDisconnected:  i18n.T("Not connected", "Tidak terhubung"),
	StateConnecting:    i18n.T("Connecting", "Menghubungkan"),
	StateConnected:     i18n.T("Connected", "Terhubung"),
	StateDisconnecting: i18n.T("Disconnecting", "Memutuskan"),
	StateRecovering:    i18n.T("Recovering connection", "Memulihkan koneksi"),
	StateBlocked:       i18n.T("Blocked by data limit", "Diblokir batas kuota"),
	StateMaintenance:   i18n.T("SIM/modem maintenance", "Pemeliharaan SIM/modem"),
}

// StateLabel returns the state name in the active language.
func StateLabel(st State) string { return stateText[st].String() }

// NetStatus is the Windows-side connection state.
type NetStatus struct {
	IfIndex     uint32    `json:"ifIndex"`
	Alias       string    `json:"alias"`
	IP          string    `json:"ip"`
	Gateway     string    `json:"gateway"`
	DNS         []string  `json:"dns"`
	Configured  bool      `json:"configured"`
	Internet    bool      `json:"internet"`
	LatencyMs   float64   `json:"latencyMs"`
	LastCheck   time.Time `json:"lastCheck"`
	CheckVia    string    `json:"checkVia,omitempty"` // modem | dns | system (how the last check reached the internet)
	DefaultVia  string    `json:"defaultVia"`         // interface alias carrying the default route
	ViaModem    bool      `json:"viaModem"`
	Fallback    string    `json:"fallback,omitempty"` // other interface available (Wi-Fi/Ethernet)
	MAC         string    `json:"mac"`
	LinkSpeedMb float64   `json:"linkSpeedMbps"`
}

// Rate is the live throughput.
type Rate struct {
	RxBps    float64 `json:"rxBps"`
	TxBps    float64 `json:"txBps"`
	PeakRx   float64 `json:"peakRxBps"`
	PeakTx   float64 `json:"peakTxBps"`
	RxBytes  uint64  `json:"rxBytes"` // adapter counters
	TxBytes  uint64  `json:"txBytes"`
	Sessions int     `json:"-"`
}

// RecoveryInfo describes the watchdog/recovery state.
type RecoveryInfo struct {
	Failures  int       `json:"failures"`
	Level     int       `json:"level"`
	Attempts  int       `json:"attempts"`
	LastLevel string    `json:"lastAction,omitempty"` // last step, in the active language
	NextAt    time.Time `json:"nextAt,omitempty"`
	Total     int       `json:"total"` // successful recoveries since start
	last      i18n.Text // LastLevel in both languages
}

// Snapshot is the complete observable state.
type Snapshot struct {
	Lang       string                `json:"lang"` // active interface language (the tray follows it)
	State      State                 `json:"state"`
	StateText  string                `json:"stateText"`
	Since      time.Time             `json:"since"`
	Progress   string                `json:"progress,omitempty"`
	Device     device.Info           `json:"device"`
	Port       string                `json:"port"`
	Modem      modem.Info            `json:"modem"`
	SIM        modem.SimInfo         `json:"sim"`
	Slots      *modem.SlotState      `json:"slots,omitempty"`
	Signal     modem.Signal          `json:"signal"`
	PDP        modem.PDPInfo         `json:"pdp"`
	Net        NetStatus             `json:"net"`
	Rate       Rate                  `json:"rate"`
	Session    *usage.Session        `json:"session,omitempty"`
	Usage      usage.Status          `json:"usage"`
	BandCaps   modem.BandCaps        `json:"bandCaps"`
	BandConfig modem.BandConfig      `json:"bandConfig"`
	RadioOn    bool                  `json:"radioOn"`
	Recovery   RecoveryInfo          `json:"recovery"`
	LastError  string                `json:"lastError,omitempty"`
	ErrorHelp  *modem.ErrorHelp      `json:"errorHelp,omitempty"`
	UnreadSMS  int                   `json:"unreadSms"`
	SMSStorage *modem.SMSStorage     `json:"smsStorage,omitempty"`
	ESIM       *ESIMSummary          `json:"esim,omitempty"`
	SpeedTest  *SpeedProgress        `json:"speedTest,omitempty"` // running speed test
	Legacy     []LegacyProcess       `json:"legacy,omitempty"`
	RRC        *modem.RRCState       `json:"rrc,omitempty"`     // radio connection (+CSCON)
	FiveG      *modem.FiveGOption    `json:"fiveG,omitempty"`   // 5G SA/NSA option (+E5GOPT)
	PDPDefs    []modem.PDPDefinition `json:"pdpDefs,omitempty"` // defined contexts; cid 0 = LTE attach APN
	Level      LevelInfo             `json:"level"`             // achievements: player level & XP
	Version    string                `json:"version"`
	StartedAt  time.Time             `json:"startedAt"`
	Elevated   bool                  `json:"elevated"`
	Operator   OperatorInfo          `json:"operator"`
	Updated    time.Time             `json:"updated"`
}

// OperatorInfo combines SIM home operator and serving network.
type OperatorInfo struct {
	Home    string           `json:"home"`
	Serving string           `json:"serving"`
	Country string           `json:"country"`
	APN     string           `json:"apn"` // APN in use / suggested
	APNAuto bool             `json:"apnAuto"`
	USSD    []modem.USSDCode `json:"ussd"`
	// SMSServices are operator self-service queries answered by SMS (the
	// fallback when USSD cannot reach the operator).
	SMSServices []modem.SMSService `json:"smsServices"`
	Roaming     bool               `json:"roaming"`
}

// ESIMSummary is the cached eUICC overview.
type ESIMSummary struct {
	Available     bool      `json:"available"`
	EID           string    `json:"eid"`
	Active        string    `json:"active"` // display name of the enabled profile
	ActiveICCID   string    `json:"activeIccid"`
	Profiles      int       `json:"profiles"`
	Notifications int       `json:"notifications"`
	Updated       time.Time `json:"updated"`
}

// Event is a notification for UI/tray/AI.
type Event struct {
	ID      int64     `json:"id"`
	Time    time.Time `json:"time"`
	Type    string    `json:"type"`  // state, connect, disconnect, sms, quota, recovery, signal, temperature, sim, esim, driver, info
	Level   string    `json:"level"` // info, success, warn, error
	Title   string    `json:"title"`
	Message string    `json:"message"`
	Notify  bool      `json:"notify"` // show a desktop notification
	Data    any       `json:"data,omitempty"`
	// title and msg keep the texts in both languages. When set they replace
	// Title and Message in the active language each time the event is read,
	// so the log follows a language switch.
	title, msg i18n.Text
}

// localized renders the texts kept in both languages in the active one.
func (ev Event) localized() Event {
	if !ev.title.IsZero() {
		ev.Title = ev.title.String()
	}
	if !ev.msg.IsZero() {
		ev.Message = ev.msg.String()
	}
	return ev
}

// Engine orchestrates everything.
type Engine struct {
	cfg     *config.Store
	usage   *usage.Tracker
	sms     *smsStore
	stats   *statsStore
	esim    *esim.Manager
	ach     *achStore
	numbers *numberStore // subscriber numbers per SIM / eSIM profile

	mu      sync.RWMutex
	snap    Snapshot
	progT   i18n.Text // snap.Progress in both languages (under mu)
	lastErr error     // snap.LastError as an error, re-rendered per language (under mu)

	portMu sync.RWMutex
	port   *at.Port
	mdm    *modem.Modem

	opMu sync.Mutex // serializes connection-affecting operations

	evMu    sync.Mutex
	events  []Event
	subs    map[int]chan Event
	nextSub int
	evID    int64

	wake     chan struct{}
	pdpPoke  chan struct{} // watchdog: re-evaluate auto-connect now
	pollPoke chan struct{} // poll loop: re-read the PDP context now
	smsPoke  chan int
	ctx      context.Context
	cancel   context.CancelFunc
	wg       sync.WaitGroup
	started  time.Time
	elevated bool
	service  bool // running as the Windows service (the canonical port owner)
	noModem  bool // preview mode: never touch the modem port

	lastOpenErr string // last port-open failure logged (throttles the log)
	lastBusyLog string // last port-busy holder list logged

	userDisconnected atomic.Bool
	maintenance      atomic.Bool
	busy             atomic.Bool // connect / disconnect / recovery in progress
	ussdActive       atomic.Bool
	speedRunning     atomic.Bool

	smsMu   sync.Mutex // serializes SMS storage access
	ussdMu  sync.Mutex
	ussdLog []USSDEntry

	esimMu    sync.Mutex
	esimCache *esim.Info

	speedMu     sync.Mutex
	speedCancel context.CancelFunc

	slotApplied bool // preferred SIM slot enforced once per service start

	trafficMu    sync.Mutex
	lastCounters struct {
		ok     bool
		ifIdx  uint32
		rx, tx uint64
		t      time.Time
	}

	recMu      sync.Mutex
	rec        RecoveryInfo
	okSince    time.Time
	pinTried   map[string]bool
	driverTry  map[string]time.Time
	lastNotice map[string]time.Time
	lowSince   time.Time
}

// Options configure the engine.
type Options struct {
	Elevated bool // can change Windows network settings / install drivers
	Service  bool // the engine runs inside the Windows service
	NoModem  bool // preview/UI mode: do not open the modem port at all
}

// New creates an engine.
func New(cfg *config.Store, opts Options) *Engine {
	e := &Engine{
		cfg:        cfg,
		usage:      usage.Open(appinfo.UsageFile()),
		sms:        openSMSStore(appinfo.SMSFile()),
		stats:      openStatsStore(appinfo.StatsFile()),
		subs:       map[int]chan Event{},
		wake:       make(chan struct{}, 1),
		pdpPoke:    make(chan struct{}, 1),
		pollPoke:   make(chan struct{}, 1),
		smsPoke:    make(chan int, 32),
		started:    time.Now(),
		elevated:   opts.Elevated,
		service:    opts.Service,
		noModem:    opts.NoModem,
		pinTried:   map[string]bool{},
		driverTry:  map[string]time.Time{},
		lastNotice: map[string]time.Time{},
	}
	e.esim = esim.NewManager(e.currentPort)
	e.snap = Snapshot{State: StateStarting, StateText: StateLabel(StateStarting), Since: time.Now(),
		Version: appinfo.Version, StartedAt: e.started, Elevated: opts.Elevated}
	e.ach = openAchievements(appinfo.AchievementsFile())
	e.numbers = openNumberStore(appinfo.NumbersFile())
	e.correctHistory()
	return e
}

// setSIM stores a fresh SIM reading and remembers the number the SIM reports.
func (e *Engine) setSIM(sim modem.SimInfo) {
	e.updateSnap(func(s *Snapshot) { s.SIM = sim })
	e.rememberSIMNumber(sim)
}

// Start launches the background loops.
func (e *Engine) Start(parent context.Context) {
	e.ctx, e.cancel = context.WithCancel(parent)
	cfg := e.cfg.Get()
	e.updateSnap(func(s *Snapshot) { s.Usage = e.usage.Evaluate(cfg.Plan) })
	e.cfg.Subscribe(e.onConfigChange)
	loops := []func(){e.deviceLoop, e.trafficLoop, e.persistLoop, e.watchdogLoop, e.smsLoop, e.schedulerLoop}
	for _, f := range loops {
		e.wg.Add(1)
		go func(f func()) {
			defer e.wg.Done()
			defer func() {
				if r := recover(); r != nil {
					logx.Errorf("engine", "panic in loop: %v", r)
				}
			}()
			f()
		}(f)
	}
	logx.Infof("engine", "engine started (version %s, elevated=%v)", appinfo.Version, e.elevated)
}

// Stop shuts down loops and persists data. The modem connection is left up
// (Windows keeps routing through it) unless disconnect is requested.
func (e *Engine) Stop() {
	if e.cancel != nil {
		e.cancel()
	}
	e.wg.Wait()
	e.usage.EndSession(i18n.T("service stopped", "layanan dihentikan"))
	_ = e.usage.Save()
	_ = e.stats.save()
	_ = e.sms.save()
	e.closePort()
	logx.Infof("engine", "engine stopped")
}

func (e *Engine) currentPort() *at.Port {
	e.portMu.RLock()
	defer e.portMu.RUnlock()
	return e.port
}

func (e *Engine) modem() *modem.Modem {
	e.portMu.RLock()
	defer e.portMu.RUnlock()
	return e.mdm
}

// ModemReady reports whether the modem's AT port is open, i.e. whether a
// stored setting takes effect at once or when the modem comes back.
func (e *Engine) ModemReady() bool { return e.modem() != nil }

// Snapshot returns the current state.
func (e *Engine) Snapshot() Snapshot {
	e.mu.RLock()
	s := e.snap
	progT, lastErr := e.progT, e.lastErr
	e.mu.RUnlock()
	// texts kept for display follow the active language, so a language
	// switch shows at once
	s.StateText = StateLabel(s.State)
	s.Progress = progT.String()
	s.Level.Rank = rankOf(s.Level.Level).String()
	if lastErr != nil {
		h := modem.ExplainError(lastErr)
		s.LastError, s.ErrorHelp = lastErr.Error(), &h
	}
	s.Lang = i18n.Lang()
	// the active line is a digital eSIM when the slot holds an eUICC (eSIM
	// card or built-in chip), a physical SIM when it holds a classic card
	s.SIM.Type = ""
	if s.Slots != nil && s.SIM.Status != "NOT INSERTED" {
		s.SIM.Type = s.Slots.Form
	}
	e.applyLineNumber(&s.SIM)
	if sess, ok := e.usage.CurrentSession(); ok {
		s.Session = &sess
	}
	s.Recovery = e.recoveryInfo()
	s.UnreadSMS = e.sms.unread()
	return s
}

func (e *Engine) updateSnap(fn func(s *Snapshot)) {
	e.mu.Lock()
	fn(&e.snap)
	e.snap.Updated = time.Now()
	e.mu.Unlock()
}

func (e *Engine) state() State {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.snap.State
}

// setState changes the state and emits a state event on change.
func (e *Engine) setState(st State, progress i18n.Text) {
	e.mu.Lock()
	prev := e.snap.State
	e.progT = progress
	e.snap.Progress = progress.String()
	if prev != st {
		e.snap.State = st
		e.snap.StateText = StateLabel(st)
		e.snap.Since = time.Now()
	}
	e.snap.Updated = time.Now()
	e.mu.Unlock()
	if prev != st {
		logx.Infof("engine", "status: %s → %s", prev, st)
		e.emit(Event{Type: "state", Level: "info", title: stateText[st], Data: map[string]any{"from": prev, "to": st}})
		e.onStateForAchievements(st)
	}
}

func (e *Engine) setProgress(p i18n.Text) {
	e.updateSnap(func(s *Snapshot) { e.progT, s.Progress = p, p.String() })
	e.emit(Event{Type: "progress", Level: "info", title: p})
}

func (e *Engine) setError(err error) {
	if err == nil {
		e.updateSnap(func(s *Snapshot) { e.lastErr, s.LastError, s.ErrorHelp = nil, "", nil })
		return
	}
	h := modem.ExplainError(err)
	e.updateSnap(func(s *Snapshot) { e.lastErr, s.LastError, s.ErrorHelp = err, err.Error(), &h })
}

// emit records and broadcasts an event.
func (e *Engine) emit(ev Event) {
	ev = ev.localized()
	e.evMu.Lock()
	e.evID++
	ev.ID = e.evID
	if ev.Time.IsZero() {
		ev.Time = time.Now()
	}
	if ev.Type != "progress" && !strings.HasSuffix(ev.Type, "_progress") {
		e.events = append(e.events, ev)
		if len(e.events) > 300 {
			e.events = e.events[len(e.events)-300:]
		}
	}
	subs := make([]chan Event, 0, len(e.subs))
	for _, ch := range e.subs {
		subs = append(subs, ch)
	}
	e.evMu.Unlock()
	for _, ch := range subs {
		select {
		case ch <- ev:
		default:
		}
	}
}

// explainText is the explanation of an error and its hint, in both languages.
func explainText(err error) i18n.Text {
	in := func(lang string) string {
		h := modem.ExplainErrorIn(lang, err)
		if h.Hint != "" {
			return h.Message + ". " + h.Hint
		}
		return h.Message
	}
	return i18n.Text{EN: in(i18n.EN), ID: in(i18n.ID)}
}

// notify emits a user-facing notification, rate limited per key.
func (e *Engine) notify(key, typ, level string, title, msg i18n.Text, minGap time.Duration) {
	e.evMu.Lock()
	last := e.lastNotice[key]
	if minGap > 0 && time.Since(last) < minGap {
		e.evMu.Unlock()
		return
	}
	e.lastNotice[key] = time.Now()
	e.evMu.Unlock()
	e.emit(Event{Type: typ, Level: level, title: title, msg: msg, Notify: true})
}

// Subscribe returns a channel of live events.
func (e *Engine) Subscribe() (<-chan Event, func()) {
	ch := make(chan Event, 64)
	e.evMu.Lock()
	id := e.nextSub
	e.nextSub++
	e.subs[id] = ch
	e.evMu.Unlock()
	return ch, func() {
		e.evMu.Lock()
		delete(e.subs, id)
		e.evMu.Unlock()
	}
}

// Events returns recent events (newest last), in the active language.
func (e *Engine) Events(n int) []Event {
	e.evMu.Lock()
	defer e.evMu.Unlock()
	if n <= 0 || n > len(e.events) {
		n = len(e.events)
	}
	out := make([]Event, 0, n)
	for _, ev := range e.events[len(e.events)-n:] {
		out = append(out, ev.localized())
	}
	return out
}

func (e *Engine) poke(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

func (e *Engine) sleep(d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-e.ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// Suspend persists data before the computer sleeps.
func (e *Engine) Suspend() {
	_ = e.usage.Save()
	_ = e.stats.save()
	_ = e.sms.save()
	logx.Infof("engine", "computer is going to sleep: data saved")
}

// Resume re-checks the modem and the connection right after the computer
// wakes up (the modem is often re-enumerated or the PDP context dropped).
func (e *Engine) Resume() {
	logx.Infof("engine", "computer woke up: checking the modem and the connection")
	e.trafficMu.Lock()
	e.lastCounters.ok = false // counters may have been reset by the driver
	e.trafficMu.Unlock()
	e.resetRecovery()
	e.poke(e.wake)
	e.poke(e.pollPoke)
	e.poke(e.pdpPoke)
}

// Config returns the configuration store.
func (e *Engine) Config() *config.Store { return e.cfg }

// UsageTracker exposes usage accounting.
func (e *Engine) UsageTracker() *usage.Tracker { return e.usage }
