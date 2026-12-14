// Package ai implements the Smart AI assistant: a local dialogue tree that
// always works offline, plus Claude (cloud) when the user adds an API key.
// Both use the same tool registry; tools that change anything require the
// user's confirmation in the UI before they run.
package ai

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/config"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/engine"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/esim"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/modem"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/usage"
)

type configPlan = config.Plan

// Risk levels.
const (
	RiskRead    = 0 // runs immediately
	RiskConfirm = 1 // asks the user first
	RiskDanger  = 2 // asks the user first, highlighted
)

// Tool is an operation the assistant can use.
type Tool struct {
	Name        string
	Description string         // for the model (English)
	Schema      map[string]any // JSON schema "properties"
	Required    []string
	Risk        int
	// Explain returns the confirmation text shown to the user.
	Explain func(in Args) string
	Run     func(ctx context.Context, e *engine.Engine, in Args) (any, error)
}

// Args is a decoded tool input.
type Args map[string]any

// Str returns a string argument.
func (a Args) Str(k string) string {
	switch v := a[k].(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	}
	return ""
}

// Num returns a numeric argument.
func (a Args) Num(k string) (float64, bool) {
	switch v := a[k].(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case string:
		f, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(v), ",", "."), 64)
		return f, err == nil
	}
	return 0, false
}

// Bool returns a boolean argument.
func (a Args) Bool(k string) (bool, bool) {
	switch v := a[k].(type) {
	case bool:
		return v, true
	case string:
		b, err := strconv.ParseBool(v)
		return b, err == nil
	}
	return false, false
}

// Ints returns an integer list argument.
func (a Args) Ints(k string) []int {
	var out []int
	switch v := a[k].(type) {
	case []any:
		for _, x := range v {
			if f, ok := x.(float64); ok {
				out = append(out, int(f))
			}
		}
	case []int:
		out = v
	case string:
		for _, p := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
			p = strings.TrimLeft(strings.ToLower(p), "bn")
			if n, err := strconv.Atoi(p); err == nil {
				out = append(out, n)
			}
		}
	}
	return out
}

func prop(typ, desc string) map[string]any { return map[string]any{"type": typ, "description": desc} }

func enumProp(desc string, vals ...string) map[string]any {
	return map[string]any{"type": "string", "description": desc, "enum": vals}
}

// ----------------------------------------------------------------------------
// Redaction (data sent to the cloud never contains identifiers)

// MaskID keeps only the last 4 characters of an identifier.
func MaskID(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= 4 {
		return strings.Repeat("•", len(s))
	}
	return strings.Repeat("•", 4) + s[len(s)-4:]
}

// MaskNumber hides the middle of a phone number (short codes stay visible).
func MaskNumber(s string) string {
	d := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			d++
		}
	}
	if d <= 6 { // operator short codes such as 3636 or 888
		return s
	}
	r := []rune(s)
	keepHead, keepTail := 4, 3
	if len(r) <= keepHead+keepTail {
		return s
	}
	for i := keepHead; i < len(r)-keepTail; i++ {
		if r[i] >= '0' && r[i] <= '9' {
			r[i] = '•'
		}
	}
	return string(r)
}

// ----------------------------------------------------------------------------
// Views returned to the model

type statusView struct {
	State       string   `json:"state"`
	StateText   string   `json:"stateText"`
	Progress    string   `json:"progress,omitempty"`
	LastError   string   `json:"lastError,omitempty"`
	ErrorHint   string   `json:"errorHint,omitempty"`
	Modem       string   `json:"modem,omitempty"`
	Firmware    string   `json:"firmware,omitempty"`
	SIM         string   `json:"sim"`
	SIMType     string   `json:"simType,omitempty"`
	Slot        string   `json:"slot,omitempty"`
	ESIMProfile string   `json:"esimProfile,omitempty"`
	HomeOp      string   `json:"homeOperator,omitempty"`
	Network     string   `json:"network,omitempty"`
	Tech        string   `json:"tech,omitempty"`
	Registered  bool     `json:"registered"`
	Roaming     bool     `json:"roaming"`
	SignalScore int      `json:"signalScore"`
	Quality     string   `json:"quality,omitempty"`
	RSRP        *float64 `json:"rsrpDbm,omitempty"`
	RSRQ        *float64 `json:"rsrqDb,omitempty"`
	SINR        *float64 `json:"sinrDb,omitempty"`
	NRRSRP      *float64 `json:"nrRsrpDbm,omitempty"`
	NRSINR      *float64 `json:"nrSinrDb,omitempty"`
	Band        string   `json:"band,omitempty"`
	CA          string   `json:"carrierAggregation,omitempty"`
	TempC       *float64 `json:"temperatureC,omitempty"`
	Internet    bool     `json:"internet"`
	LatencyMs   float64  `json:"latencyMs,omitempty"`
	CheckVia    string   `json:"internetCheckedVia,omitempty"` // modem | dns | system (dns/system: a VPN/firewall blocks direct modem sockets)
	RouteVia    string   `json:"windowsDefaultRouteVia,omitempty"`
	ViaModem    bool     `json:"windowsUsesModem"`
	DownMbps    float64  `json:"currentDownMbps"`
	UpMbps      float64  `json:"currentUpMbps"`
	SessionFor  string   `json:"sessionDuration,omitempty"`
	SessionData string   `json:"sessionData,omitempty"`
	Usage       string   `json:"usageSummary,omitempty"`
	UnreadSMS   int      `json:"unreadSms"`
	Recoveries  int      `json:"recoveriesSinceStart"`
	AutoConnect bool     `json:"autoConnect"`
	Elevated    bool     `json:"serviceElevated"`
	RRC         string   `json:"rrc,omitempty"`
	FiveGMode   string   `json:"fiveGMode,omitempty"`
	AttachAPN   string   `json:"attachApn,omitempty"`
	Level       string   `json:"playerLevel,omitempty"`
}

func buildStatus(e *engine.Engine) statusView {
	s := e.Snapshot()
	cfg := e.Config().Get()
	v := statusView{
		State: string(s.State), StateText: s.StateText, Progress: s.Progress, LastError: s.LastError,
		Modem: strings.TrimSpace(s.Modem.Manufacturer + " " + s.Modem.Model), Firmware: s.Modem.Firmware,
		SIM: s.SIM.Status, HomeOp: s.Operator.Home,
		Network: s.Operator.Serving, Tech: s.Signal.Tech, Registered: s.Signal.Registration.Registered,
		Roaming: s.Signal.Registration.Roaming, SignalScore: s.Signal.Score, Quality: s.Signal.Quality,
		CA: s.Signal.CABands, TempC: s.Signal.Temperature, Internet: s.Net.Internet, LatencyMs: s.Net.LatencyMs,
		CheckVia: s.Net.CheckVia, RouteVia: s.Net.DefaultVia, ViaModem: s.Net.ViaModem,
		DownMbps: math.Round(s.Rate.RxBps*8/1e5) / 10, UpMbps: math.Round(s.Rate.TxBps*8/1e5) / 10,
		UnreadSMS: s.UnreadSMS, Recoveries: s.Recovery.Total, AutoConnect: cfg.AutoConnect, Elevated: s.Elevated,
	}
	if s.ErrorHelp != nil {
		v.ErrorHint = strings.TrimSpace(s.ErrorHelp.Message + ". " + s.ErrorHelp.Hint)
	}
	if v.Network == "" {
		v.Network = s.Signal.Operator
	}
	if c := s.Signal.Serving; c != nil {
		v.RSRP, v.RSRQ, v.SINR, v.Band = c.RSRP, c.RSRQ, c.SINR, c.Band
	}
	if s.Signal.NR != nil {
		v.NRRSRP, v.NRSINR = s.Signal.NR.RSRP, s.Signal.NR.SINR
	}
	v.SIMType = lineFormText(s.SIM.Type)
	if s.Slots != nil {
		v.Slot = fmt.Sprintf("slot %d of %d: %s", s.Slots.Current+1, len(s.Slots.Slots), slotKindText(s.Slots.Kind))
	}
	if s.ESIM != nil && s.ESIM.Available {
		v.ESIMProfile = s.ESIM.Active
	}
	if s.Session != nil {
		v.SessionFor = (time.Since(s.Session.Start) / time.Second * time.Second).String()
		v.SessionData = usage.FormatBytes(int64(s.Session.Rx + s.Session.Tx))
	}
	if s.RRC != nil {
		v.RRC = rrcSummary(s.RRC)
	}
	if s.FiveG != nil {
		v.FiveGMode = s.FiveG.Mode
	}
	if a := attachAPN(s); a != "" {
		v.AttachAPN = a
	}
	v.Level = fmt.Sprintf("level %d (%s), %d/%d achievements", s.Level.Level, s.Level.Rank, s.Level.Unlocked, s.Level.Total)
	v.Usage = usageLine(s.Usage, cfg.Plan)
	return v
}

// slotKindText describes a slot kind for tool results (English, for Claude).
func slotKindText(kind string) string {
	switch kind {
	case modem.SlotCard:
		return "SIM card (classic UICC)"
	case modem.SlotESIMCard:
		return "SIM card that is an eSIM card (removable eUICC holding digital eSIM profiles)"
	case modem.SlotESIMChip:
		return "built-in eSIM chip (marked by the user; holds digital eSIM profiles)"
	case modem.SlotEmpty:
		return "no card"
	}
	return "not checked yet (has not been the active slot)"
}

// lineFormText describes the active line's form for tool results.
func lineFormText(form string) string {
	switch form {
	case modem.FormPhysical:
		return "physical SIM card"
	case modem.FormESIM:
		return "digital eSIM profile"
	}
	return "unknown"
}

// rrcSummary describes the radio links ("LTE FDD connected (EPC) + NR connected").
func rrcSummary(r *modem.RRCState) string {
	if r == nil || len(r.Links) == 0 {
		return ""
	}
	var p []string
	for _, l := range r.Links {
		st := S("idle", "siaga")
		if l.Connected {
			st = S("connected", "terhubung")
		}
		x := nzs(l.RAT, "?") + " " + st
		if l.CoreName != "" {
			x += " (" + l.CoreName + ")"
		}
		p = append(p, x)
	}
	return strings.Join(p, " + ")
}

// attachAPN returns the LTE attach APN (PDP context 0) when the modem lists it.
func attachAPN(s engine.Snapshot) string {
	for _, d := range s.PDPDefs {
		if d.CID == 0 && d.APN != "" {
			return d.APN
		}
	}
	return ""
}

// ----------------------------------------------------------------------------
// Parsing helpers

// ParseBytes understands "50 GB", "1,5gb", "500 MB", "2T".
func ParseBytes(s string) (int64, bool) {
	s = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), ",", "."))
	s = strings.ReplaceAll(s, " ", "")
	mult := float64(1)
	for _, u := range []struct {
		suf string
		m   float64
	}{{"tb", 1 << 40}, {"t", 1 << 40}, {"gb", 1 << 30}, {"g", 1 << 30}, {"mb", 1 << 20}, {"m", 1 << 20}, {"kb", 1 << 10}, {"k", 1 << 10}, {"b", 1}} {
		if strings.HasSuffix(s, u.suf) {
			mult = u.m
			s = strings.TrimSuffix(s, u.suf)
			break
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f < 0 {
		return 0, false
	}
	if mult == 1 && f < 10000 { // bare number: gigabytes
		mult = 1 << 30
	}
	return int64(f * mult), true
}

func findProfile(e *engine.Engine, ref string) (esim.Profile, error) {
	info, err := e.ESIMInfo(false)
	if err != nil {
		return esim.Profile{}, err
	}
	ref = strings.ToLower(strings.TrimSpace(ref))
	var hits []esim.Profile
	for _, p := range info.Profiles {
		id := strings.ToLower(p.ICCID)
		name := strings.ToLower(p.DisplayName() + " " + p.Provider + " " + p.Nickname)
		if ref != "" && (strings.HasSuffix(id, strings.TrimLeft(ref, "•")) || strings.Contains(name, ref)) {
			hits = append(hits, p)
		}
	}
	switch len(hits) {
	case 1:
		return hits[0], nil
	case 0:
		return esim.Profile{}, i18n.Errorf("eSIM profile %q not found", "profil eSIM %q tidak ditemukan", ref)
	}
	return esim.Profile{}, i18n.Errorf("more than one profile matches %q — give the last 4 digits of the ICCID", "lebih dari satu profil cocok dengan %q — sebutkan 4 digit terakhir ICCID", ref)
}

func modeLabel(id string) string {
	switch id {
	case "auto":
		return S("Automatic 5G/4G/3G (recommended)", "Otomatis 5G/4G/3G (disarankan)")
	case "nr_lte":
		return S("5G + 4G", "5G + 4G")
	case "lte":
		return S("4G LTE only", "4G LTE saja")
	case "nr":
		return S("5G only (SA)", "5G saja (SA)")
	case "lte_umts":
		return S("4G + 3G", "4G + 3G")
	case "umts":
		return S("3G only", "3G saja")
	}
	return id
}

func fiveGLabel(mode string) string {
	for _, m := range modem.FiveGModes {
		if m.Mode == mode {
			return m.Label.String()
		}
	}
	return mode
}

func routeLabel(p string) string {
	switch p {
	case "modem":
		return S("modem first", "modem diutamakan")
	case "other":
		return S("Wi-Fi/Ethernet first (modem as backup)", "Wi-Fi/Ethernet diutamakan (modem cadangan)")
	}
	return S("automatic (Windows decides)", "otomatis (Windows memilih)")
}

func smsService(e *engine.Engine, id string) (modem.SMSService, bool) {
	list := e.Snapshot().Operator.SMSServices
	for _, s := range list {
		if s.ID == id || id == "" {
			return s, true
		}
	}
	return modem.SMSService{}, false
}

// ----------------------------------------------------------------------------
// Registry

// Tools returns the assistant's tool set (stable order: keeps prompt caching valid).
func Tools() []*Tool { return registry }

// ToolByName looks a tool up.
func ToolByName(name string) *Tool {
	for _, t := range registry {
		if t.Name == name {
			return t
		}
	}
	return nil
}

var registry = []*Tool{
	{
		Name:        "get_status",
		Description: "Complete current modem & connection status: connection state, SIM, operator, technology (4G/5G), signal (score, RSRP, RSRQ, SINR, band, carrier aggregation), RRC link, 5G mode, temperature, internet & latency, Windows route, live speed, session, data summary, unread SMS.",
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			return buildStatus(e), nil
		},
	},
	{
		Name:        "run_diagnostics",
		Description: "Runs the full health check (USB, driver, AT port, SIM, eSIM, network, signal, data context, Windows adapter, route, DNS, internet through the modem, VPN, data limit). Returns checks with status ok/info/warn/fail, fix advice and fix action ids.",
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			return e.Diagnose(ctx), nil
		},
	},
	{
		Name:        "get_signal_details",
		Description: "Radio details: serving and neighbour cells (band, PCI, EARFCN, RSRP/RSRQ/SINR), carrier aggregation components, modem band capabilities, current band configuration and recent cell changes.",
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			s := e.Snapshot()
			return map[string]any{
				"tech": s.Signal.Tech, "score": s.Signal.Score, "quality": s.Signal.Quality,
				"serving": s.Signal.Serving, "nr": s.Signal.NR, "cells": s.Signal.Cells, "carrierAggregation": s.Signal.CA,
				"bandCapabilities": s.BandCaps, "bandConfig": s.BandConfig, "recentCellChanges": e.CellLog(15),
				"networkModes": modem.NetworkModes, "configuredMode": e.Config().Get().NetworkMode,
			}, nil
		},
	},
	{
		Name:        "get_radio_details",
		Description: "Advanced radio state read from the modem now: RRC connection per radio (LTE/NR, EPC or 5GC core — EPC with NR means 5G NSA), the 5G architecture option (SA/NSA, +E5GOPT), defined PDP contexts (cid 0 is the LTE attach APN) and the last network failure cause (+CEER).",
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			s, err := e.RadioDetails()
			if err != nil {
				return nil, err
			}
			fail, _ := e.LastFailure()
			return map[string]any{"rrc": s.RRC, "fiveG": s.FiveG, "pdpContexts": s.PDPDefs, "lastFailure": nzs(fail, "none")}, nil
		},
	},
	{
		Name:        "get_usage",
		Description: "Data usage: plan status (used, remaining, percent, forecast, daily budget), daily usage (30 days), monthly usage (12 months), recent sessions and all-time records.",
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			cfg := e.Config().Get()
			t := e.UsageTracker()
			return map[string]any{
				"plan": cfg.Plan, "status": t.Evaluate(cfg.Plan), "daily": t.Daily(30), "monthly": t.Monthly(12),
				"sessions": t.Sessions(10), "records": t.Records(), "summary": usageLine(t.Evaluate(cfg.Plan), cfg.Plan),
			}, nil
		},
	},
	{
		Name:        "get_history",
		Description: "Monitoring history for a time range: average/min/max signal score, RSRP, SINR, throughput, latency and packet loss, plus the recovery log and speed test results.",
		Schema:      map[string]any{"range": enumProp("Time range", "1h", "6h", "24h", "48h", "7d", "30d")},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			rng := in.Str("range")
			if rng == "" {
				rng = "24h"
			}
			return summarizeHistory(e.History(rng), e.RecoveryLog(10), e.SpeedTests(5)), nil
		},
	},
	{
		Name:        "list_sms",
		Description: "Latest SMS (inbox and sent). Phone numbers are partly masked.",
		Schema:      map[string]any{"limit": prop("integer", "Number of messages (1-30, default 10)"), "unread_only": prop("boolean", "Unread messages only")},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			n := 10
			if f, ok := in.Num("limit"); ok && f >= 1 && f <= 30 {
				n = int(f)
			}
			unread, _ := in.Bool("unread_only")
			var out []map[string]any
			for _, m := range e.SMSList("", 200) {
				if unread && !m.Unread {
					continue
				}
				out = append(out, map[string]any{"box": m.Box, "from_or_to": MaskNumber(m.Address), "time": m.Time.Format(time.RFC3339),
					"text": engine.MaskPhoneNumbers(m.Text), "unread": m.Unread, "status": m.Status})
				if len(out) >= n {
					break
				}
			}
			return map[string]any{"messages": out, "unreadTotal": e.Snapshot().UnreadSMS}, nil
		},
	},
	{
		Name:        "get_sim_info",
		Description: "SIM & eSIM information: SIM status, the active line's form (physical SIM card or digital eSIM profile), every slot with what it holds (SIM card, SIM card that is an eSIM card/eUICC, built-in eSIM chip, empty, not checked yet), home operator, PIN lock, eSIM profiles (name, operator, enabled, last 4 ICCID digits), pending eSIM notifications. Identifiers (IMSI/ICCID/EID/IMEI) are masked.",
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			s := e.Snapshot()
			out := map[string]any{"status": s.SIM.Status, "ready": s.SIM.Ready, "activeLine": lineFormText(s.SIM.Type), "homeOperator": s.Operator.Home,
				"pinEnabled": s.SIM.PINEnabled, "iccid": MaskID(s.SIM.ICCID)}
			if s.SIM.Number != "" {
				out["phoneNumber"] = MaskNumber(s.SIM.Number)
				out["phoneNumberSource"] = engine.NumberSourceText(s.SIM.NumberSource)
			} else if s.SIM.Ready {
				out["phoneNumber"] = "unknown: the SIM does not store it (normal for prepaid SIMs); get_phone_number lists the operator SMS that replies with it"
			}
			if s.SIM.PINRetries != nil {
				out["pinAttemptsLeft"] = *s.SIM.PINRetries
			}
			if s.SIM.PUKRetries != nil {
				out["pukAttemptsLeft"] = *s.SIM.PUKRetries
			}
			if sl := s.Slots; sl != nil {
				var list []map[string]any
				for _, x := range sl.List {
					list = append(list, map[string]any{"slot": x.Index + 1, "holds": slotKindText(x.Kind), "kind": x.Kind,
						"active": x.Active, "detectedNow": x.Live, "markedBuiltInByUser": x.Marked})
				}
				out["slots"] = map[string]any{"active": sl.Current + 1, "switchable": sl.Switchable, "list": list,
					"note": "A slot holds a card; an eSIM card (eUICC) is still a card. Digital eSIM profiles live inside an eUICC. A built-in eSIM chip cannot be detected over AT commands; the user can mark a slot as one."}
			}
			if info, err := e.ESIMInfo(false); err == nil {
				var ps []map[string]any
				for _, p := range info.Profiles {
					m := map[string]any{"name": p.DisplayName(), "provider": p.Provider, "enabled": p.Enabled, "iccidLast4": MaskID(p.ICCID), "class": p.Class}
					if ln, ok := e.LineNumberFor(p.ICCID); ok {
						m["phoneNumber"] = MaskNumber(ln.Number)
					}
					ps = append(ps, m)
				}
				out["esim"] = map[string]any{"available": true, "profiles": ps, "pendingNotifications": len(info.Notifications), "freeMemoryBytes": info.FreeNVM}
			} else {
				out["esim"] = map[string]any{"available": false, "reason": err.Error()}
			}
			return out, nil
		},
	},
	{
		Name:        "get_operator_info",
		Description: "SIM operator info: name, APN in use/suggested, operator USSD codes, operator self-service SMS queries (the working balance check when USSD is unavailable), USSD availability and roaming.",
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			ok, why := e.USSDAvailability()
			return map[string]any{"operator": e.Snapshot().Operator, "ussdAvailable": ok, "ussdNote": why}, nil
		},
	},
	{
		Name:        "get_settings",
		Description: "Current app settings (without secrets): auto-connect, APN, network mode & bands, DNS, route priority, watchdog, data plan, notifications, schedules, language, AI settings.",
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			v := e.Config().Get().Redacted()
			v.APNICCID = MaskID(v.APNICCID)
			return v, nil
		},
	},
	{
		Name:        "get_recent_events",
		Description: "Recent events (connection, recovery, data warnings, SMS, SIM, driver, schedules, achievements) to understand what happened. The text of messages is not included (see list_sms).",
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			var out []map[string]any
			for _, ev := range e.Events(30) {
				if strings.HasPrefix(ev.Type, "sms") || ev.Type == "ussd" {
					ev.Message = ""
				}
				out = append(out, map[string]any{"time": ev.Time.Format(time.RFC3339), "type": ev.Type, "level": ev.Level, "title": ev.Title, "message": ev.Message})
			}
			return out, nil
		},
	},
	{
		Name:        "get_achievements",
		Description: "The user's achievements: level, rank, unlocked achievements, progress toward the next ones, timeline and personal records.",
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			return e.Achievements(), nil
		},
	},
	{
		Name:        "get_modem_clock",
		Description: "Reads the modem's real-time clock and its difference to the Windows clock.",
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			return e.ModemClock()
		},
	},
	{
		Name: "read_modem_inventory",
		Description: "Reads everything the modem reports, with read-only AT commands (about 50 facts in sections: modem identity/firmware/temperature/clock, SIM & eSIM incl. the phone number as known and PIN/PUK attempts, " +
			"registration per domain (CS/PS/EPS/5GS), network mode, 5G option, RRC, IMS, UE mode, SMS domain, radio and cells, carrier aggregation, PDP contexts, granted QoS/AMBR, " +
			"SMS storage, phonebooks, last failure cause, and the Windows driver/port/adapter). Each fact has a status: ok, empty, unsupported (this modem does not offer it) or error. " +
			"Identifiers are masked. Takes about 5–15 s; a reading younger than 2 minutes is reused.",
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			inv, err := e.ModemInventory(2 * time.Minute)
			if err != nil {
				return nil, err
			}
			return inventoryForTool(inv), nil
		},
	},
	{
		Name:        "get_network_qos",
		Description: "The quality of service the network granted to the data connection (+CGEQOSRDP): the QoS class (QCI) and the aggregate maximum bit rate (AMBR) down/up — the speed ceiling the operator sets for this SIM whatever the signal. A fair-usage throttle shows up here as a low AMBR.",
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			q, err := e.NetworkQoS()
			if err != nil {
				return nil, err
			}
			out := map[string]any{"qci": q.QCI, "class": modem.QCIText(q.QCI)}
			if q.DLAMBR > 0 || q.ULAMBR > 0 {
				out["ceilingDown"], out["ceilingUp"] = modem.KbpsText(q.DLAMBR), modem.KbpsText(q.ULAMBR)
			}
			if q.DLGBRKbps > 0 || q.ULGBRKbps > 0 {
				out["guaranteedDown"], out["guaranteedUp"] = modem.KbpsText(q.DLGBRKbps), modem.KbpsText(q.ULGBRKbps)
			}
			if st := e.SpeedTests(1); len(st) > 0 {
				out["lastSpeedTest"] = map[string]any{"time": st[0].Time.Format(time.RFC3339), "downMbps": st[0].DownMbps, "upMbps": st[0].UpMbps}
			}
			return out, nil
		},
	},
	{
		Name:        "get_ims_status",
		Description: "IMS (VoLTE) registration (+CIREG) and IMS voice availability (+CAVIMS). Without IMS registration, USSD codes and calls cannot reach operators that have no 2G/3G network (e.g. Smartfren); data and SMS still work over LTE.",
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			st, err := e.IMSStatus()
			if err != nil {
				return nil, err
			}
			return map[string]any{"known": st.Known, "registered": st.Registered, "imsVoiceAvailable": st.Voice}, nil
		},
	},
	{
		Name:        "get_phone_number",
		Description: "The active line's own phone number as the app knows it (masked) and where it came from (stored on the SIM, the operator's reply, or entered by the user); a number quoted by an earlier operator reply that the user may confirm; and the operator SMS services that reply with the number. Most prepaid SIMs do not store their number; each SIM card and eSIM profile keeps its own.",
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			v := e.LineNumber()
			out := map[string]any{"simReady": v.Ready}
			if v.Number != "" {
				out["number"], out["source"] = MaskNumber(v.Number), v.SourceText
			} else {
				out["number"] = "unknown"
			}
			if sg := v.Suggestion; sg != nil {
				out["suggestion"] = map[string]any{"number": MaskNumber(sg.Number), "from": sg.From, "time": sg.At.Format(time.RFC3339),
					"note": "quoted by an earlier operator reply; the archive does not record which SIM received it, so the user confirms (use_reply_phone_number)"}
			}
			var svcs []map[string]any
			for _, sv := range v.Services {
				svcs = append(svcs, map[string]any{"service": sv.ID, "sms": sv.Text, "to": sv.To, "free": sv.Free})
			}
			out["askOperator"] = svcs
			return out, nil
		},
	},

	// ----- actions -----
	{
		Name: "connect", Description: "Connects the modem data connection.", Risk: RiskRead,
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			return okText(e.Connect(ctx), S("Connected.", "Koneksi tersambung."))
		},
	},
	{
		Name: "disconnect", Description: "Disconnects the modem data connection (Windows switches to Wi-Fi/Ethernet if available).", Risk: RiskConfirm,
		Explain: func(Args) string { return S("Disconnect the modem data connection?", "Putuskan koneksi data modem?") },
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			return okText(e.Disconnect(ctx), S("Disconnected.", "Koneksi diputus."))
		},
	},
	{
		Name: "reconnect", Description: "Reconnects with a fresh network registration (fixes a stuck connection; brief interruption).", Risk: RiskConfirm,
		Explain: func(Args) string {
			return S("Reconnect (offline for about 10–30 seconds)?", "Sambung ulang koneksi (terputus ±10–30 detik)?")
		},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			return okText(e.Reconnect(ctx), S("Reconnected.", "Sambung ulang berhasil."))
		},
	},
	{
		Name: "restart_radio", Description: "Restarts the modem radio and reconnects (fixes stuck signal/registration).", Risk: RiskConfirm,
		Explain: func(Args) string {
			return S("Restart the modem radio and reconnect?", "Mulai ulang radio modem dan sambung kembali?")
		},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			return okText(e.RestartRadio(ctx), S("Radio restarted.", "Radio dimulai ulang."))
		},
	},
	{
		Name: "reboot_modem", Description: "Reboots the modem module (detected again after about 30 s).", Risk: RiskDanger,
		Explain: func(Args) string {
			return S("Reboot the modem? The connection drops for about 30–60 seconds.", "Reboot modem? Koneksi terputus ±30–60 detik.")
		},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			return okText(e.RebootModem(), S("The modem is rebooting.", "Modem sedang reboot."))
		},
	},
	{
		Name: "reset_usb", Description: "Restarts the modem's USB device through Windows (when the modem does not respond).", Risk: RiskDanger,
		Explain: func(Args) string {
			return S("Restart the modem's USB device?", "Mulai ulang perangkat USB milik modem?")
		},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			return okText(e.ResetUSB(), S("USB device restarted.", "Perangkat USB dimulai ulang."))
		},
	},
	{
		Name: "set_airplane_mode", Description: "Airplane mode: turns the modem radio off (true) or back on (false).", Risk: RiskConfirm,
		Schema: map[string]any{"on": prop("boolean", "true = radio off")}, Required: []string{"on"},
		Explain: func(a Args) string {
			if on, _ := a.Bool("on"); on {
				return S("Turn airplane mode on (radio off, modem internet stops)?", "Aktifkan mode pesawat (radio mati, internet modem terputus)?")
			}
			return S("Turn airplane mode off (radio on)?", "Matikan mode pesawat (radio menyala)?")
		},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			on, _ := in.Bool("on")
			return okText(e.SetAirplane(on), S("Airplane mode changed.", "Mode pesawat diubah."))
		},
	},
	{
		Name: "run_speed_test", Description: "Download/upload/ping test through the modem only (Cloudflare server). Uses data: full up to ~380 MB, light up to ~80 MB.", Risk: RiskConfirm,
		Schema: map[string]any{"mode": enumProp("full or light", "full", "light")},
		Explain: func(a Args) string {
			m := a.Str("mode")
			label := S("quick", "ringan")
			if m != "light" {
				m, label = "full", S("full", "lengkap")
			}
			return F("Run a %s speed test (uses up to %s of data)?", "Jalankan uji kecepatan %s (memakai kuota hingga %s)?", label, usage.FormatBytes(engine.SpeedTestEstimate(m)))
		},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			return e.SpeedTest(ctx, in.Str("mode"))
		},
	},
	{
		Name: "send_sms", Description: "Sends an SMS from the modem's number.", Risk: RiskConfirm,
		Schema:   map[string]any{"to": prop("string", "Recipient number"), "text": prop("string", "Message text"), "delivery_report": prop("boolean", "Request a delivery report")},
		Required: []string{"to", "text"},
		Explain: func(a Args) string {
			return F("Send an SMS to %s:\n“%s”", "Kirim SMS ke %s:\n“%s”", a.Str("to"), a.Str("text"))
		},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			rep, _ := in.Bool("delivery_report")
			r, err := e.SMSSend(in.Str("to"), in.Str("text"), rep)
			if err != nil {
				return nil, err
			}
			return map[string]any{"sent": true, "parts": r.Info.Parts, "encoding": r.Info.Encoding}, nil
		},
	},
	{
		Name: "send_ussd", Description: "Sends a USSD code to the operator or answers an open USSD menu. Only works when the network offers USSD (check get_operator_info first). Some codes buy packages — make sure the code is right.", Risk: RiskConfirm,
		Schema: map[string]any{"code": prop("string", "USSD code such as *123# or a menu answer such as 1")}, Required: []string{"code"},
		Explain: func(a Args) string {
			return F("Send USSD %s to the operator?", "Kirim USSD %s ke operator?", a.Str("code"))
		},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			if ok, why := e.USSDAvailability(); !ok {
				return nil, fmt.Errorf("%s", why)
			}
			return e.USSD(in.Str("code"))
		},
	},
	{
		Name: "operator_sms_query", Description: "Checks balance/data quota through the operator's free self-service SMS (e.g. Smartfren: \"CEK\" to 995) and waits up to 90 s for the reply. This is the working alternative when USSD is unavailable.", Risk: RiskConfirm,
		Schema: map[string]any{"service": prop("string", "Service id from get_operator_info smsServices (empty = first)")},
		Explain: func(a Args) string {
			return F("Send %q to %s (free) and wait for the operator's reply?", "Kirim %q ke %s (gratis) dan tunggu balasan operator?",
				svcField(a, true), svcField(a, false))
		},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			return e.OperatorSMSQuery(ctx, in.Str("service"))
		},
	},
	{
		Name: "set_network_mode", Description: "Sets the network mode and optionally locks bands. Modes: auto, nr_lte, lte, nr, lte_umts, umts. Empty band list = all bands. Applied at once (reconnects if connected).", Risk: RiskConfirm,
		Schema: map[string]any{
			"mode":       enumProp("Network mode", "auto", "nr_lte", "lte", "nr", "lte_umts", "umts"),
			"lte_bands":  map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "LTE bands, e.g. [1,3,40]"},
			"nr_bands":   map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "NR bands, e.g. [40,78]"},
			"umts_bands": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "3G bands"},
		},
		Required: []string{"mode"},
		Explain: func(a Args) string {
			s := F("Change the network mode to %s", "Ubah mode jaringan ke %s", modeLabel(a.Str("mode")))
			if b := a.Ints("lte_bands"); len(b) > 0 {
				s += F(", LTE bands %v", ", band LTE %v", b)
			}
			if b := a.Ints("nr_bands"); len(b) > 0 {
				s += F(", NR bands %v", ", band NR %v", b)
			}
			if len(a.Ints("lte_bands"))+len(a.Ints("nr_bands"))+len(a.Ints("umts_bands")) == 0 {
				s += S(" (all bands)", " (semua band)")
			}
			return s + S("? The connection reconnects.", "? Koneksi akan disambung ulang.")
		},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			return okText(e.SetNetworkMode(in.Str("mode"), in.Ints("umts_bands"), in.Ints("lte_bands"), in.Ints("nr_bands")), S("Network mode applied.", "Mode jaringan diterapkan."))
		},
	},
	{
		Name: "set_5g_mode", Description: "Sets the 5G architecture (+E5GOPT): auto (SA + NSA, recommended), nsa (5G with LTE anchor only), sa (standalone preferred), lte (no 5G). The modem re-registers; the connection returns automatically.", Risk: RiskConfirm,
		Schema: map[string]any{"mode": enumProp("5G mode", "auto", "nsa", "sa", "lte")}, Required: []string{"mode"},
		Explain: func(a Args) string {
			return F("Switch the 5G mode to “%s”? The modem re-registers (a few seconds offline).", "Ubah mode 5G ke “%s”? Modem mendaftar ulang (terputus beberapa detik).", fiveGLabel(a.Str("mode")))
		},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			fg, err := e.Set5GMode(ctx, in.Str("mode"))
			if err != nil {
				return nil, err
			}
			return F("5G mode is now: %s.", "Mode 5G sekarang: %s.", fiveGLabel(fg.Mode)), nil
		},
	},
	{
		Name: "set_operator_auto", Description: "Returns network (operator) selection to automatic.", Risk: RiskConfirm,
		Explain: func(Args) string {
			return S("Return operator selection to automatic?", "Kembalikan pemilihan operator ke otomatis?")
		},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			return okText(e.SetOperator(""), S("Operator selection is automatic.", "Pemilihan operator otomatis."))
		},
	},
	{
		Name: "sync_modem_clock", Description: "Sets the modem's real-time clock to the Windows time (time stamps of SMS and logs become correct).", Risk: RiskConfirm,
		Explain: func(Args) string {
			return S("Set the modem clock to the Windows time?", "Atur jam modem sesuai jam Windows?")
		},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			return e.SyncModemClock()
		},
	},
	{
		Name: "set_language", Description: "Switches the app language: en (English) or id (Indonesian).", Risk: RiskRead,
		Schema: map[string]any{"language": enumProp("Language", "en", "id")}, Required: []string{"language"},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			lang := i18n.Normalize(in.Str("language"))
			if _, err := e.Config().Update(func(c *config.Config) error { c.Language = lang; return nil }); err != nil {
				return nil, err
			}
			i18n.Set(lang)
			return S("Language set to English.", "Bahasa diubah ke Bahasa Indonesia."), nil
		},
	},
	{
		Name: "run_schedule", Description: "Runs one of the user's saved schedules now.", Risk: RiskConfirm,
		Schema: map[string]any{"id": prop("string", "Schedule id")}, Required: []string{"id"},
		Explain: func(a Args) string {
			return F("Run the schedule “%s” now?", "Jalankan jadwal “%s” sekarang?", scheduleName(a.Str("id")))
		},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			return okText(e.RunScheduleNow(in.Str("id")), S("Schedule started — the result appears in the notifications.", "Jadwal dijalankan — hasilnya muncul di notifikasi."))
		},
	},
	{
		Name: "set_data_plan", Description: "Sets the data plan / limit: limit (e.g. \"50 GB\"; 0 = monitor only), period (monthly/weekly/daily), monthly cycle start day (1-28), action when used up (notify/disconnect), optional daily limit.", Risk: RiskConfirm,
		Schema: map[string]any{
			"limit":        prop("string", "Limit, e.g. \"50 GB\" or \"0\""),
			"period":       enumProp("Period", "monthly", "weekly", "daily"),
			"start_day":    prop("integer", "Monthly cycle start day (1-28)"),
			"action":       enumProp("When the limit is reached", "notify", "disconnect"),
			"daily_limit":  prop("string", "Daily limit, e.g. \"2 GB\" (0 = none)"),
			"name":         prop("string", "Plan name"),
			"count_upload": prop("boolean", "Count uploads toward the limit (default true)"),
		},
		Required: []string{"limit"},
		Explain: func(a Args) string {
			l, _ := ParseBytes(a.Str("limit"))
			lim := usage.FormatBytes(l)
			if l == 0 {
				lim = S("no limit (monitor only)", "tanpa batas (hanya pantau)")
			}
			s := F("Set the data plan: limit %s", "Atur paket data: batas %s", lim)
			if p := a.Str("period"); p != "" {
				s += F(", period %s", ", periode %s", periodLabel(p))
			}
			if d, ok := a.Num("start_day"); ok {
				s += F(", starting day %d", ", mulai tanggal %d", int(d))
			}
			if a.Str("action") == "disconnect" {
				s += S(", disconnect when used up", ", putuskan saat habis")
			}
			return s + "?"
		},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			limit, ok := ParseBytes(in.Str("limit"))
			if !ok {
				return nil, i18n.Err("unknown limit format (example: 50 GB)", "format batas kuota tidak dikenal (contoh: 50 GB)")
			}
			_, err := e.Config().Update(func(c *config.Config) error {
				c.Plan.Enabled = true
				c.Plan.LimitBytes = limit
				if p := in.Str("period"); p != "" {
					c.Plan.Period = p
				}
				if d, ok := in.Num("start_day"); ok {
					c.Plan.CycleStartDay = int(d)
				}
				if a := in.Str("action"); a != "" {
					c.Plan.Action = a
				}
				if dl := in.Str("daily_limit"); dl != "" {
					if v, ok := ParseBytes(dl); ok {
						c.Plan.DailyLimitBytes = v
					}
				}
				if n := in.Str("name"); n != "" {
					c.Plan.Name = n
				}
				if b, ok := in.Bool("count_upload"); ok {
					c.Plan.CountUpload = b
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
			cfg := e.Config().Get()
			return map[string]any{"saved": true, "summary": usageLine(e.UsageTracker().Evaluate(cfg.Plan), cfg.Plan)}, nil
		},
	},
	{
		Name: "set_apn", Description: "Sets a manual APN for the active SIM (empty apn = automatic from the operator). Applied with a reconnect.", Risk: RiskConfirm,
		Schema: map[string]any{"apn": prop("string", "APN, empty = automatic"), "user": prop("string", "User name (optional)"),
			"password": prop("string", "Password (optional)"), "auth": enumProp("Authentication", "none", "pap", "chap")},
		Required: []string{"apn"},
		Explain: func(a Args) string {
			if a.Str("apn") == "" {
				return S("Use the automatic APN from the operator?", "Gunakan APN otomatis dari operator?")
			}
			return F("Use the APN \"%s\" for this SIM?", "Gunakan APN \"%s\" untuk SIM ini?", a.Str("apn"))
		},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			_, err := e.Config().Update(func(c *config.Config) error {
				c.APN, c.APNUser, c.APNAuth = in.Str("apn"), in.Str("user"), nzs(in.Str("auth"), "none")
				if _, ok := in["password"]; ok {
					c.APNPassword = config.Secret(in.Str("password"))
				}
				return nil
			})
			return okText(err, S("APN saved and applied.", "APN disimpan dan diterapkan."))
		},
	},
	{
		Name: "set_dns", Description: "Sets the modem adapter's DNS: modem mode (from the operator) or custom with a list of IPv4 servers.", Risk: RiskConfirm,
		Schema:   map[string]any{"mode": enumProp("modem or custom", "modem", "custom"), "servers": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "e.g. [\"1.1.1.1\",\"8.8.8.8\"]"}},
		Required: []string{"mode"},
		Explain: func(a Args) string {
			if a.Str("mode") == "custom" {
				return F("Use the DNS servers %v?", "Gunakan DNS %v?", a["servers"])
			}
			return S("Use the operator's DNS servers?", "Gunakan DNS dari operator?")
		},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			var servers []string
			if l, ok := in["servers"].([]any); ok {
				for _, v := range l {
					if s, ok := v.(string); ok {
						servers = append(servers, s)
					}
				}
			}
			_, err := e.Config().Update(func(c *config.Config) error { c.DNSMode, c.CustomDNS = in.Str("mode"), servers; return nil })
			return okText(err, S("DNS applied.", "DNS diterapkan."))
		},
	},
	{
		Name: "set_route_priority", Description: "Windows internet priority: auto (Windows decides), modem (modem first), other (Wi-Fi/Ethernet first, modem as backup).", Risk: RiskConfirm,
		Schema: map[string]any{"priority": enumProp("Priority", "auto", "modem", "other")}, Required: []string{"priority"},
		Explain: func(a Args) string {
			return F("Change the internet route priority to “%s”?", "Ubah prioritas rute internet ke “%s”?", routeLabel(a.Str("priority")))
		},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			_, err := e.Config().Update(func(c *config.Config) error { c.RoutePriority = in.Str("priority"); return nil })
			return okText(err, S("Route priority applied.", "Prioritas rute diterapkan."))
		},
	},
	{
		Name: "set_auto_connect", Description: "Turns automatic connection (at Windows start and after drops) on or off.", Risk: RiskConfirm,
		Schema: map[string]any{"enabled": prop("boolean", "true = on")}, Required: []string{"enabled"},
		Explain: func(a Args) string {
			if on, _ := a.Bool("enabled"); on {
				return S("Turn auto-connect on?", "Aktifkan sambung otomatis?")
			}
			return S("Turn auto-connect off?", "Nonaktifkan sambung otomatis?")
		},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			on, _ := in.Bool("enabled")
			_, err := e.Config().Update(func(c *config.Config) error { c.AutoConnect, c.AutoReconnect = on, on; return nil })
			return okText(err, S("Auto-connect setting saved.", "Pengaturan sambung otomatis disimpan."))
		},
	},
	{
		Name: "usage_override", Description: "Keeps the connection going although this cycle's data limit was reached.", Risk: RiskConfirm,
		Explain: func(Args) string {
			return S("Continue past the data limit for this cycle?", "Lanjutkan koneksi melewati batas kuota untuk siklus ini?")
		},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			e.UsageOverride()
			return S("The data limit is ignored for this cycle.", "Batas kuota diabaikan untuk siklus ini."), nil
		},
	},
	{
		Name: "switch_sim_slot", Description: "Switches the active SIM slot (e.g. from the eSIM card in slot 1 to the SIM card in slot 2). Slots count from 1. If the target slot has no usable card the modem returns to the previous slot automatically.", Risk: RiskDanger,
		Schema: map[string]any{"slot": prop("integer", "Slot number (1 or 2)")}, Required: []string{"slot"},
		Explain: func(a Args) string {
			n, _ := a.Num("slot")
			return F("Switch to %s? Offline for about a minute; if the slot has no usable card the modem switches back by itself.",
				"Pindah ke %s? Koneksi terputus ±1 menit; bila slot tidak berisi kartu yang bisa dipakai, modem kembali otomatis.", slotName(int(n)-1))
		},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			n, ok := in.Num("slot")
			if !ok || n < 1 {
				return nil, i18n.Err("invalid slot number", "nomor slot tidak valid")
			}
			return okText(e.SwitchSlot(ctx, int(n)-1), F("The modem now uses slot %d.", "Modem sekarang memakai slot %d.", int(n)))
		},
	},
	{
		Name: "set_slot_kind", Description: "Marks a SIM slot as a built-in eSIM chip (builtin_chip=true) or returns it to automatic detection (false, the default: the slot is identified as a SIM card, or as an eSIM card when the card is an eUICC). Only the label changes. A soldered eUICC answers exactly like a removable eSIM card, so the modem cannot report it — use this only when the user says the slot is a built-in chip. Slots count from 1.", Risk: RiskRead,
		Schema:   map[string]any{"slot": prop("integer", "Slot number (1 or 2)"), "builtin_chip": prop("boolean", "true = built-in eSIM chip, false = automatic detection")},
		Required: []string{"slot", "builtin_chip"},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			n, ok := in.Num("slot")
			chip, ok2 := in.Bool("builtin_chip")
			if !ok || !ok2 || n < 1 {
				return nil, i18n.Err("invalid slot number or value", "nomor slot atau nilai tidak valid")
			}
			sl, err := e.SetSlotMark(int(n)-1, chip)
			if err != nil {
				return nil, err
			}
			return F("Saved: %s.", "Disimpan: %s.", sl.SlotLabel(int(n)-1)), nil
		},
	},
	{
		Name: "esim_enable_profile", Description: "Enables another eSIM profile (by name/operator or the last 4 ICCID digits). The old profile is restored automatically if the new one fails.", Risk: RiskDanger,
		Schema: map[string]any{"profile": prop("string", "Profile/operator name or the last 4 ICCID digits")}, Required: []string{"profile"},
		Explain: func(a Args) string {
			return F("Enable the eSIM profile “%s”? Offline for about a minute.", "Aktifkan profil eSIM “%s”? Koneksi terputus ±1 menit.", a.Str("profile"))
		},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			p, err := findProfile(e, in.Str("profile"))
			if err != nil {
				return nil, err
			}
			return okText(e.ESIMEnable(ctx, p.ICCID), F("Profile %s is active.", "Profil %s aktif.", p.DisplayName()))
		},
	},
	{
		Name: "esim_send_notifications", Description: "Sends pending eSIM notifications to the operator servers (recommended after installing/switching/deleting profiles).", Risk: RiskRead,
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			s, f, err := e.ESIMProcessNotifications()
			if err != nil {
				return nil, err
			}
			return map[string]any{"sent": s, "failed": f}, nil
		},
	},
	{
		Name: "install_driver", Description: "Installs the modem serial driver bundled with the app (MediaTek USB serial).", Risk: RiskConfirm,
		Explain: func(Args) string { return S("Install the modem serial driver?", "Pasang driver serial modem?") },
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			out, err := e.InstallDriver()
			if err != nil {
				return nil, err
			}
			return map[string]any{"installed": true, "output": lastLine(out)}, nil
		},
	},
	{
		Name: "stop_legacy_scripts", Description: "Stops old \"Fibocom Connect\" scripts that hold the modem port.", Risk: RiskConfirm,
		Explain: func(Args) string {
			return S("Stop the old Fibocom Connect scripts that are still running?", "Hentikan skrip Fibocom Connect lama yang masih berjalan?")
		},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			n, err := e.StopLegacyScripts()
			if err != nil {
				return nil, err
			}
			return map[string]any{"stopped": n}, nil
		},
	},
	{
		Name: "refresh_phone_number", Description: "Reads the active SIM again: its own number (+CNUM), PIN/PUK attempts left and identity.", Risk: RiskRead,
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			sim, err := e.RefreshLineNumber()
			if err != nil {
				return nil, err
			}
			var msg string
			switch {
			case sim.Number == "":
				msg = S("The SIM was read again: it does not store its own number (normal for prepaid SIMs).", "SIM dibaca ulang: SIM tidak menyimpan nomornya sendiri (wajar untuk kartu prabayar).")
			case sim.NumberSource == engine.NumberFromSIM:
				msg = F("The SIM reports its number: %s.", "SIM melaporkan nomornya: %s.", MaskNumber(sim.Number))
			default:
				msg = F("The SIM does not store its number; the app knows it %s: %s.", "SIM tidak menyimpan nomornya; aplikasi mengetahuinya %s: %s.",
					engine.NumberSourceText(sim.NumberSource), MaskNumber(sim.Number))
			}
			if sim.PINRetries != nil && sim.PUKRetries != nil {
				msg += " " + F("PIN attempts left: %d, PUK attempts left: %d.", "Sisa percobaan PIN: %d, PUK: %d.", *sim.PINRetries, *sim.PUKRetries)
			}
			return msg, nil
		},
	},
	{
		Name: "use_reply_phone_number", Description: "Saves the phone number quoted by an earlier operator reply (SMS inbox) as the active SIM's number. Only when the user confirms that this SIM received that reply.", Risk: RiskConfirm,
		Explain: func(Args) string {
			return F("Save %s (from the operator's reply) as this SIM's phone number?", "Simpan %s (dari balasan operator) sebagai nomor HP SIM ini?", suggestedNumber())
		},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			ln, err := e.UseSuggestedNumber()
			if err != nil {
				return nil, err
			}
			return F("Saved: this SIM's number is %s. The SIM & eSIM page shows it in full.", "Disimpan: nomor SIM ini %s. Halaman SIM & eSIM menampilkannya utuh.", MaskNumber(ln.Number)), nil
		},
	},
	{
		Name: "set_phone_number", Description: "Saves the phone number the user gives for the active SIM (international or national form, e.g. +62881… or 0881…); an empty number forgets it. Each SIM card and eSIM profile keeps its own number.", Risk: RiskConfirm,
		Schema: map[string]any{"number": prop("string", "Phone number, empty = forget")}, Required: []string{"number"},
		Explain: func(a Args) string {
			if strings.TrimSpace(a.Str("number")) == "" {
				return S("Forget the phone number saved for this SIM?", "Hapus nomor HP yang tersimpan untuk SIM ini?")
			}
			return F("Save %s as this SIM's phone number?", "Simpan %s sebagai nomor HP SIM ini?", a.Str("number"))
		},
		Run: func(ctx context.Context, e *engine.Engine, in Args) (any, error) {
			ln, err := e.SetLineNumber(in.Str("number"))
			if err != nil {
				return nil, err
			}
			if ln.Number == "" {
				return S("The saved number was removed.", "Nomor tersimpan dihapus."), nil
			}
			return F("Saved: this SIM's number is %s.", "Disimpan: nomor SIM ini %s.", MaskNumber(ln.Number)), nil
		},
	},
}

// inventoryForTool shapes the inventory for tool results: facts grouped by
// section, in the active language (identifiers are masked already).
func inventoryForTool(inv engine.Inventory) map[string]any {
	type fact struct {
		Key     string `json:"key"`
		Label   string `json:"label"`
		Value   string `json:"value"`
		Status  string `json:"status"`
		Command string `json:"command,omitempty"`
	}
	bySec := map[string][]fact{}
	for _, f := range inv.Facts {
		bySec[f.Section] = append(bySec[f.Section], fact{Key: f.Key, Label: f.Label.String(), Value: f.Value.String(), Status: f.Status, Command: f.Command})
	}
	var secs []map[string]any
	for _, s := range inv.Sections {
		if len(bySec[s.ID]) == 0 {
			continue
		}
		secs = append(secs, map[string]any{"section": s.Title.String(), "facts": bySec[s.ID]})
	}
	return map[string]any{"readAt": inv.Time.Format(time.RFC3339), "seconds": inv.Seconds, "atCommands": inv.Commands, "counts": inv.Counts, "sections": secs}
}

// svcField returns the SMS text (text=true) or the short code of a service.
func svcField(a Args, text bool) string {
	for _, s := range currentSMSServices() {
		if s.ID == a.Str("service") || a.Str("service") == "" {
			if text {
				return s.Text
			}
			return s.To
		}
	}
	if text {
		return "CEK"
	}
	return S("the operator", "operator")
}

// currentSMSServices is set by the assistant so confirmation texts can name
// the service (the tool registry has no engine reference).
var currentSMSServices = func() []modem.SMSService { return nil }

// scheduleName resolves schedule ids for confirmation texts.
var scheduleName = func(id string) string { return id }

// bindEngine lets confirmation texts name live things (SMS services,
// schedules).
func bindEngine(e *engine.Engine) {
	currentSMSServices = func() []modem.SMSService { return e.Snapshot().Operator.SMSServices }
	scheduleName = func(id string) string {
		for _, s := range e.Config().Get().Schedules {
			if s.ID == id {
				return engine.ScheduleActionLabel(s.Action) + " " + s.Time
			}
		}
		return id
	}
	slotName = func(slot int) string {
		if sl := e.Snapshot().Slots; sl != nil {
			return sl.SlotLabel(slot)
		}
		return F("Slot %d", "Slot %d", slot+1)
	}
	suggestedNumber = func() string {
		if sg := e.LineNumber().Suggestion; sg != nil {
			return MaskNumber(sg.Number)
		}
		return S("the quoted number", "nomor yang disebut")
	}
}

// suggestedNumber names the number an earlier operator reply quotes, masked.
var suggestedNumber = func() string { return S("the quoted number", "nomor yang disebut") }

// slotName labels a slot with what it holds, for confirmation texts.
var slotName = func(slot int) string { return F("Slot %d", "Slot %d", slot+1) }

func periodLabel(p string) string {
	switch p {
	case "weekly":
		return S("weekly", "mingguan")
	case "daily":
		return S("daily", "harian")
	}
	return S("monthly", "bulanan")
}

func okText(err error, msg string) (any, error) {
	if err != nil {
		return nil, err
	}
	return msg, nil
}

func nzs(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// ----------------------------------------------------------------------------
// History summary

type seriesStat struct {
	Avg float64 `json:"avg"`
	Min float64 `json:"min"`
	Max float64 `json:"max"`
	N   int     `json:"samples"`
}

func seriesOf(vals []float64) *seriesStat {
	if len(vals) == 0 {
		return nil
	}
	s := seriesStat{Min: math.Inf(1), Max: math.Inf(-1), N: len(vals)}
	var sum float64
	for _, v := range vals {
		sum += v
		s.Min = math.Min(s.Min, v)
		s.Max = math.Max(s.Max, v)
	}
	s.Avg = math.Round(sum/float64(len(vals))*10) / 10
	return &s
}

func summarizeHistory(h engine.History, rec []engine.RecoveryRecord, speeds []engine.SpeedResult) map[string]any {
	var score, rsrp, sinr, down, up, lat, loss []float64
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
	for _, p := range h.Rate {
		down = append(down, math.Round(p.Rx*8/1e5)/10)
		up = append(up, math.Round(p.Tx*8/1e5)/10)
	}
	for _, p := range h.Latency {
		if p.Ms > 0 {
			lat = append(lat, p.Ms)
		}
		loss = append(loss, p.Loss*100)
	}
	type kv struct {
		k string
		v int
	}
	var tl []kv
	for k, v := range techs {
		tl = append(tl, kv{k, v})
	}
	sort.Slice(tl, func(i, j int) bool { return tl[i].v > tl[j].v })
	var techShare []string
	for _, t := range tl {
		techShare = append(techShare, fmt.Sprintf("%s %.0f%%", t.k, 100*float64(t.v)/float64(max(1, len(h.Signal)))))
	}
	return map[string]any{
		"range": h.Range, "resolution": h.Resolution, "signalScore": seriesOf(score), "rsrpDbm": seriesOf(rsrp), "sinrDb": seriesOf(sinr),
		"downMbps": seriesOf(down), "upMbps": seriesOf(up), "latencyMs": seriesOf(lat), "packetLossPercent": seriesOf(loss),
		"technologyShare": techShare, "recentRecoveries": rec, "recentSpeedTests": speeds,
	}
}
