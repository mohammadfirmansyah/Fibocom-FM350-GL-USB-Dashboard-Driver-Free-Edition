// Package config holds the persistent, validated application configuration.
// Secrets (APN password, Claude API key) are stored DPAPI-encrypted.
package config

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/appinfo"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/store"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/winapi"
)

// Secret is a string persisted encrypted with machine-scope DPAPI.
type Secret string

const secretPrefix = "dpapi:"

// MarshalJSON encrypts the secret.
func (s Secret) MarshalJSON() ([]byte, error) {
	if s == "" {
		return []byte(`""`), nil
	}
	enc, err := winapi.Protect([]byte(s))
	if err != nil {
		return nil, i18n.Errorf("encrypting a secret failed: %w", "enkripsi rahasia gagal: %w", err)
	}
	return json.Marshal(secretPrefix + base64.StdEncoding.EncodeToString(enc))
}

// UnmarshalJSON decrypts the secret (plain values are accepted for migration).
func (s *Secret) UnmarshalJSON(b []byte) error {
	var v string
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	if !strings.HasPrefix(v, secretPrefix) {
		*s = Secret(v)
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(v, secretPrefix))
	if err != nil {
		return err
	}
	plain, err := winapi.Unprotect(raw)
	if err != nil {
		*s = "" // undecryptable (other machine): drop instead of failing the whole config
		return nil
	}
	*s = Secret(plain)
	return nil
}

// Plan is the mobile data plan / limit configuration.
type Plan struct {
	Enabled         bool   `json:"enabled"`
	Name            string `json:"name"`
	LimitBytes      int64  `json:"limitBytes"`    // 0 = unlimited (tracking only)
	Period          string `json:"period"`        // monthly | weekly | daily | custom
	CycleStartDay   int    `json:"cycleStartDay"` // monthly: 1..28
	WeekStartDay    int    `json:"weekStartDay"`  // weekly: 0=Sunday .. 6
	CustomStart     string `json:"customStart"`   // custom: YYYY-MM-DD
	CustomDays      int    `json:"customDays"`    // custom: length in days
	WarnPercents    []int  `json:"warnPercents"`  // e.g. 80, 90
	Action          string `json:"action"`        // notify | disconnect
	DailyLimitBytes int64  `json:"dailyLimitBytes"`
	DailyAction     string `json:"dailyAction"` // notify | disconnect
	OffsetBytes     int64  `json:"offsetBytes"` // manual correction added to the current cycle
	OffsetCycle     string `json:"offsetCycle"` // cycle id the offset applies to
	CountUpload     bool   `json:"countUpload"` // count upload toward the quota (operators do)
}

// Notify selects desktop notifications.
type Notify struct {
	Connection bool `json:"connection"`
	SMS        bool `json:"sms"`
	Quota      bool `json:"quota"`
	Signal     bool `json:"signal"`
	Recovery   bool `json:"recovery"`
	Temp       bool `json:"temperature"`
}

// AI configures the Smart AI assistant.
type AI struct {
	Enabled       bool   `json:"enabled"`
	CloudEnabled  bool   `json:"cloudEnabled"` // use Claude when an API key is set
	APIKey        Secret `json:"apiKey"`
	Model         string `json:"model"`
	Effort        string `json:"effort"` // low | medium | high | xhigh | max
	AutoHeal      bool   `json:"autoHeal"`
	BandOptimizer bool   `json:"bandOptimizer"` // allow automatic band tuning with rollback
	AllowActions  bool   `json:"allowActions"`  // Claude may propose actions (always confirmed)
}

// Schedule is a timed action. Time is local "HH:MM"; Days lists weekdays
// (0 = Sunday … 6 = Saturday), empty = every day.
type Schedule struct {
	ID      string `json:"id"`
	Enabled bool   `json:"enabled"`
	Action  string `json:"action"`
	Time    string `json:"time"`
	Days    []int  `json:"days"`
	Note    string `json:"note,omitempty"`
}

// MaxSchedules and MaxScheduleNote bound the schedule list (the settings
// page enforces the same limits).
const (
	MaxSchedules    = 24
	MaxScheduleNote = 60 // characters
)

// ScheduleActions lists the actions a schedule may run.
var ScheduleActions = []string{
	"connect", "disconnect", "reconnect", "airplane_on", "airplane_off",
	"restart_radio", "reboot_modem", "speedtest", "operator_query", "sync_clock",
}

// CurrentVersion of the configuration format. Version 2 switched the default
// language to English and the Smart AI to the local engine.
const CurrentVersion = 2

// APNSet is a manual APN remembered for one SIM / eSIM profile.
type APNSet struct {
	APN      string `json:"apn"`
	User     string `json:"user"`
	Password Secret `json:"password"`
	Auth     string `json:"auth"`
}

// Config is the full configuration.
type Config struct {
	Version int `json:"version"`

	// connection
	AutoConnect   bool   `json:"autoConnect"`
	AutoReconnect bool   `json:"autoReconnect"`
	APN           string `json:"apn"` // "" = automatic from SIM
	APNUser       string `json:"apnUser"`
	APNPassword   Secret `json:"apnPassword"`
	APNAuth       string `json:"apnAuth"`  // none | pap | chap
	APNICCID      string `json:"apnIccid"` // SIM the manual APN above belongs to
	// manual APNs of other SIMs/eSIM profiles (by ICCID), swapped in automatically
	APNBySIM map[string]APNSet `json:"apnBySim,omitempty"`
	PDPType  string            `json:"pdpType"` // IPV4V6 | IP | IPV6
	// SimSlot is the SIM slot chosen by the user (nil = leave the modem's choice)
	SimSlot *int `json:"simSlot,omitempty"`
	// SlotCfgBackup is the original +GTESIMCFG value, saved before the app
	// changes it to allow slot switching (restored if the eSIM needs it)
	SlotCfgBackup string `json:"slotCfgBackup,omitempty"`
	// SlotKinds remembers what was found in each SIM slot while it was
	// active ("0", "1" → card | esim_card), so inactive slots keep a label.
	SlotKinds map[string]string `json:"slotKinds,omitempty"`
	// SlotMarks holds the user's marking of a slot as a built-in eSIM chip
	// ("1" → esim_chip). A soldered eUICC cannot be told apart from a
	// removable eSIM card over AT commands, so only the user can say so.
	SlotMarks   map[string]string `json:"slotMarks,omitempty"`
	NetworkMode string            `json:"networkMode"`
	BandsUMTS   []int             `json:"bandsUmts"`
	BandsLTE    []int             `json:"bandsLte"`
	BandsNR     []int             `json:"bandsNr"`
	Operator    string            `json:"operator"` // manual PLMN, "" = automatic
	Roaming     bool              `json:"roaming"`  // allow data while roaming

	// device
	PortPattern  string `json:"portPattern"`
	PortOverride string `json:"portOverride"`

	// network
	DNSMode       string   `json:"dnsMode"` // modem | custom
	CustomDNS     []string `json:"customDns"`
	RoutePriority string   `json:"routePriority"` // auto | modem | other
	MTU           int      `json:"mtu"`           // 0 = default

	// watchdog
	PingTargets     []string `json:"pingTargets"`
	WatchdogSeconds int      `json:"watchdogSeconds"`
	RecoveryEnabled bool     `json:"recoveryEnabled"`
	USBResetAllowed bool     `json:"usbResetAllowed"`
	TempWarnCelsius float64  `json:"tempWarnCelsius"`
	SignalWarnScore int      `json:"signalWarnScore"`
	PollSeconds     int      `json:"pollSeconds"`
	SpeedTestServer string   `json:"speedTestServer"`

	// SIM
	SimPIN        Secret `json:"simPin"` // remembered PIN for automatic unlock (optional)
	AutoUnlockPIN bool   `json:"autoUnlockPin"`

	Plan   Plan   `json:"plan"`
	Notify Notify `json:"notify"`
	AI     AI     `json:"ai"`

	// SMS
	SMSArchive        bool `json:"smsArchive"`
	SMSDeleteAfterArc bool `json:"smsDeleteAfterArchive"`

	// Schedules are timed actions run by the service (engine/extras.go).
	Schedules []Schedule `json:"schedules"`

	// UI
	Language  string `json:"language"` // en (default) | id
	Theme     string `json:"theme"`    // system | light | dark
	SetupDone bool   `json:"setupDone"`
}

// Default returns the default configuration.
func Default() Config {
	return Config{
		Version:         CurrentVersion,
		AutoConnect:     true,
		AutoReconnect:   true,
		APNAuth:         "none",
		PDPType:         "IPV4V6",
		NetworkMode:     "auto",
		PortPattern:     "*MD AT*",
		DNSMode:         "modem",
		RoutePriority:   "auto",
		PingTargets:     []string{"1.1.1.1", "8.8.8.8", "9.9.9.9"},
		WatchdogSeconds: 20,
		RecoveryEnabled: true,
		USBResetAllowed: true,
		TempWarnCelsius: 70,
		SignalWarnScore: 25,
		PollSeconds:     3,
		Plan: Plan{
			Period: "monthly", CycleStartDay: 1, WarnPercents: []int{80, 90},
			Action: "notify", DailyAction: "notify", CustomDays: 30, CountUpload: true,
		},
		Notify: Notify{Connection: true, SMS: true, Quota: true, Signal: false, Recovery: true, Temp: true},
		AI: AI{
			// the local engine answers by default; Claude is an opt-in extra
			Enabled: true, CloudEnabled: false, Model: "claude-opus-5-5", Effort: "medium",
			AutoHeal: true, BandOptimizer: false, AllowActions: true,
		},
		SMSArchive: true,
		Language:   "en",
		Theme:      "system",
	}
}

// migrate upgrades configurations written by older versions.
func (c *Config) migrate() {
	if c.Version < 2 {
		// English became the default language and the local Smart AI engine
		// the default; earlier files only held the old defaults
		c.Language = "en"
		c.AI.CloudEnabled = false
	}
	c.Version = CurrentVersion
}

// ValidClock reports whether s is a 24-hour "HH:MM" time.
func ValidClock(s string) bool {
	if len(s) != 5 || s[2] != ':' {
		return false
	}
	h, m := int(s[0]-'0')*10+int(s[1]-'0'), int(s[3]-'0')*10+int(s[4]-'0')
	return s[0] >= '0' && s[0] <= '2' && s[1] >= '0' && s[1] <= '9' && s[3] >= '0' && s[3] <= '5' && s[4] >= '0' && s[4] <= '9' && h < 24 && m < 60
}

// Normalize fills missing values and clamps invalid ones.
func (c *Config) Normalize() {
	d := Default()
	if c.Version == 0 {
		c.Version = 1
	}
	c.APN = strings.TrimSpace(c.APN)
	switch strings.ToLower(c.APNAuth) {
	case "pap", "chap", "none":
		c.APNAuth = strings.ToLower(c.APNAuth)
	default:
		c.APNAuth = "none"
	}
	switch strings.ToUpper(c.PDPType) {
	case "IP", "IPV6", "IPV4V6":
		c.PDPType = strings.ToUpper(c.PDPType)
	default:
		c.PDPType = d.PDPType
	}
	for k, v := range c.APNBySIM {
		v.APN = strings.TrimSpace(v.APN)
		if v.APN == "" || k == "" {
			delete(c.APNBySIM, k)
			continue
		}
		switch strings.ToLower(v.Auth) {
		case "pap", "chap", "none":
			v.Auth = strings.ToLower(v.Auth)
		default:
			v.Auth = "none"
		}
		c.APNBySIM[k] = v
	}
	if c.SimSlot != nil && (*c.SimSlot < 0 || *c.SimSlot > 3) {
		c.SimSlot = nil
	}
	for k, v := range c.SlotKinds {
		if !validSlotKey(k) || (v != "card" && v != "esim_card") {
			delete(c.SlotKinds, k)
		}
	}
	for k, v := range c.SlotMarks {
		if !validSlotKey(k) || v != "esim_chip" {
			delete(c.SlotMarks, k)
		}
	}
	if c.NetworkMode == "" {
		c.NetworkMode = d.NetworkMode
	}
	if strings.TrimSpace(c.PortPattern) == "" {
		c.PortPattern = d.PortPattern
	}
	if c.DNSMode != "custom" {
		c.DNSMode = "modem"
	}
	var dns []string
	for _, s := range c.CustomDNS {
		if ip := net.ParseIP(strings.TrimSpace(s)); ip != nil && ip.To4() != nil {
			dns = append(dns, ip.String())
		}
	}
	c.CustomDNS = dns
	if c.DNSMode == "custom" && len(c.CustomDNS) == 0 {
		c.DNSMode = "modem"
	}
	switch c.RoutePriority {
	case "auto", "modem", "other":
	default:
		c.RoutePriority = "auto"
	}
	if c.MTU != 0 && (c.MTU < 576 || c.MTU > 1500) {
		c.MTU = 0
	}
	if len(c.PingTargets) == 0 {
		c.PingTargets = d.PingTargets
	}
	if c.WatchdogSeconds < 5 || c.WatchdogSeconds > 600 {
		c.WatchdogSeconds = d.WatchdogSeconds
	}
	if c.PollSeconds < 1 || c.PollSeconds > 60 {
		c.PollSeconds = d.PollSeconds
	}
	if c.TempWarnCelsius < 40 || c.TempWarnCelsius > 110 {
		c.TempWarnCelsius = d.TempWarnCelsius
	}
	if c.SignalWarnScore < 0 || c.SignalWarnScore > 100 {
		c.SignalWarnScore = d.SignalWarnScore
	}
	p := &c.Plan
	switch p.Period {
	case "monthly", "weekly", "daily", "custom":
	default:
		p.Period = "monthly"
	}
	if p.CycleStartDay < 1 || p.CycleStartDay > 28 {
		p.CycleStartDay = 1
	}
	if p.WeekStartDay < 0 || p.WeekStartDay > 6 {
		p.WeekStartDay = 1
	}
	if p.CustomDays < 1 || p.CustomDays > 366 {
		p.CustomDays = 30
	}
	if p.Action != "disconnect" {
		p.Action = "notify"
	}
	if p.DailyAction != "disconnect" {
		p.DailyAction = "notify"
	}
	if p.LimitBytes < 0 {
		p.LimitBytes = 0
	}
	if p.DailyLimitBytes < 0 {
		p.DailyLimitBytes = 0
	}
	var warns []int
	for _, w := range p.WarnPercents {
		if w > 0 && w < 100 {
			warns = append(warns, w)
		}
	}
	p.WarnPercents = warns
	// the levels come from the Models API per model (new ones included);
	// requests use the nearest level the chosen model accepts
	if !effortChoice.MatchString(c.AI.Effort) {
		c.AI.Effort = "medium"
	}
	// a model id as the Models API lists it, or "auto:<line>" (the newest
	// model of a line, see ai/models.go)
	c.AI.Model = strings.TrimSpace(c.AI.Model)
	if !modelChoice.MatchString(c.AI.Model) {
		c.AI.Model = d.AI.Model
	}
	if c.Language != "id" {
		c.Language = "en"
	}
	var sch []Schedule
	seen := map[string]bool{}
	for i, s := range c.Schedules {
		if len(sch) >= MaxSchedules || !ValidClock(s.Time) || !slices.Contains(ScheduleActions, s.Action) {
			continue
		}
		if s.ID == "" || seen[s.ID] {
			s.ID = fmt.Sprintf("s%d-%s", i+1, strings.ReplaceAll(s.Time, ":", ""))
		}
		seen[s.ID] = true
		var days []int
		for _, d := range s.Days {
			if d >= 0 && d <= 6 && !slices.Contains(days, d) {
				days = append(days, d)
			}
		}
		slices.Sort(days)
		s.Days = days
		if r := []rune(s.Note); len(r) > MaxScheduleNote {
			s.Note = string(r[:MaxScheduleNote])
		}
		sch = append(sch, s)
	}
	c.Schedules = sch
	switch c.Theme {
	case "light", "dark", "system":
	default:
		c.Theme = "system"
	}
}

// View is the configuration as exposed to the UI (secrets replaced by flags).
type View struct {
	Config
	APNPasswordSet bool `json:"apnPasswordSet"`
	APIKeySet      bool `json:"apiKeySet"`
	SimPINSet      bool `json:"simPinSet"`
}

// Redacted returns a UI-safe copy.
func (c Config) Redacted() View {
	v := View{Config: c, APNPasswordSet: c.APNPassword != "", APIKeySet: c.AI.APIKey != "", SimPINSet: c.SimPIN != ""}
	v.APNPassword, v.AI.APIKey, v.SimPIN = "", "", ""
	v.APNBySIM = nil // per-SIM secrets are never sent to the UI
	return v
}

// SwapAPNForSIM keeps manual APNs per SIM: when the active SIM (ICCID)
// changes, the manual APN of the previous SIM is put aside and the one saved
// for the new SIM (if any) becomes active; otherwise the APN is automatic.
// It reports whether anything changed.
func (c *Config) SwapAPNForSIM(iccid string) bool {
	if iccid == "" || iccid == c.APNICCID {
		return false
	}
	if c.APN != "" && c.APNICCID == "" { // legacy value: belongs to the current SIM
		c.APNICCID = iccid
		return true
	}
	if c.APNBySIM == nil {
		c.APNBySIM = map[string]APNSet{}
	}
	if c.APN != "" && c.APNICCID != "" {
		c.APNBySIM[c.APNICCID] = APNSet{APN: c.APN, User: c.APNUser, Password: c.APNPassword, Auth: c.APNAuth}
	}
	next, ok := c.APNBySIM[iccid]
	if ok {
		delete(c.APNBySIM, iccid)
	}
	c.APN, c.APNUser, c.APNPassword, c.APNAuth = next.APN, next.User, next.Password, next.Auth
	if c.APNAuth == "" {
		c.APNAuth = "none"
	}
	c.APNICCID = iccid
	if len(c.APNBySIM) == 0 {
		c.APNBySIM = nil
	}
	return true
}

// MarshalJSON of View must not encrypt blank secrets: they are blank already.

// Store guards the live configuration.
type Store struct {
	mu   sync.RWMutex
	cfg  Config
	path string
	subs []func(old, cur Config)
}

// Open loads (or creates) the configuration file.
func Open(path string) (*Store, error) {
	s := &Store{path: path, cfg: Default()}
	var c Config
	err := store.Load(path, &c)
	switch {
	case err == nil:
		old := c.Version
		c.migrate()
		c.Normalize()
		s.cfg = c
		if old != c.Version {
			_ = store.Save(path, s.cfg)
		}
	case errors.Is(err, os.ErrNotExist):
		s.cfg.Normalize()
		if err := store.Save(path, s.cfg); err != nil {
			return s, err
		}
	default:
		s.cfg.Normalize()
		return s, i18n.Errorf("the settings file is damaged, using the defaults: %w", "konfigurasi rusak, memakai bawaan: %w", err)
	}
	return s, nil
}

// OpenDefault opens the configuration at the standard location.
func OpenDefault() (*Store, error) { return Open(appinfo.ConfigFile()) }

// Get returns a copy of the configuration.
func (s *Store) Get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return clone(s.cfg)
}

// clone deep-copies slices, maps and pointers so callers cannot alias the
// stored configuration.
func clone(c Config) Config {
	c.BandsUMTS = append([]int(nil), c.BandsUMTS...)
	c.BandsLTE = append([]int(nil), c.BandsLTE...)
	c.BandsNR = append([]int(nil), c.BandsNR...)
	c.CustomDNS = append([]string(nil), c.CustomDNS...)
	c.PingTargets = append([]string(nil), c.PingTargets...)
	c.Plan.WarnPercents = append([]int(nil), c.Plan.WarnPercents...)
	if c.Schedules != nil {
		sch := make([]Schedule, len(c.Schedules))
		for i, s := range c.Schedules {
			s.Days = append([]int(nil), s.Days...)
			sch[i] = s
		}
		c.Schedules = sch
	}
	if c.APNBySIM != nil {
		m := make(map[string]APNSet, len(c.APNBySIM))
		for k, v := range c.APNBySIM {
			m[k] = v
		}
		c.APNBySIM = m
	}
	if c.SimSlot != nil {
		v := *c.SimSlot
		c.SimSlot = &v
	}
	c.SlotKinds = cloneStrings(c.SlotKinds)
	c.SlotMarks = cloneStrings(c.SlotMarks)
	return c
}

func cloneStrings(m map[string]string) map[string]string {
	if m == nil {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// validSlotKey accepts the slot indexes the modem can report ("0" … "3").
func validSlotKey(k string) bool { return len(k) == 1 && k[0] >= '0' && k[0] <= '3' }

// Update applies fn to a copy, normalizes, persists and notifies subscribers.
func (s *Store) Update(fn func(c *Config) error) (Config, error) {
	s.mu.Lock()
	old := clone(s.cfg)
	cur := clone(s.cfg)
	if err := fn(&cur); err != nil {
		s.mu.Unlock()
		return old, err
	}
	cur.Normalize()
	if err := store.Save(s.path, cur); err != nil {
		s.mu.Unlock()
		return old, i18n.Errorf("saving the settings: %w", "menyimpan konfigurasi: %w", err)
	}
	s.cfg = cur
	subs := append([]func(old, cur Config){}, s.subs...)
	s.mu.Unlock()
	for _, f := range subs {
		f(old, cur)
	}
	return cur, nil
}

// Subscribe registers a change callback.
func (s *Store) Subscribe(fn func(old, cur Config)) {
	s.mu.Lock()
	s.subs = append(s.subs, fn)
	s.mu.Unlock()
}

// modelChoice is a Claude model id (as the Models API lists it) or an
// "auto:<line>" choice.
var effortChoice = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,15}$`)

var modelChoice = regexp.MustCompile(`^[a-z0-9][a-z0-9.:@_-]{1,99}$`)
