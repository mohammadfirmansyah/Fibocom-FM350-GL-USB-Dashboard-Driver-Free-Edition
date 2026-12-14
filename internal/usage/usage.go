// Package usage accounts mobile data per hour/day/month/session, evaluates
// data plan limits and forecasts consumption.
package usage

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/config"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/store"
)

// Bucket is received/sent byte totals.
type Bucket struct {
	Rx uint64 `json:"rx"`
	Tx uint64 `json:"tx"`
}

// Total returns rx+tx.
func (b Bucket) Total() uint64 { return b.Rx + b.Tx }

func (b *Bucket) add(rx, tx uint64) { b.Rx += rx; b.Tx += tx }

// Session is one data connection.
type Session struct {
	ID       int64     `json:"id"`
	Start    time.Time `json:"start"`
	End      time.Time `json:"end,omitempty"`
	Rx       uint64    `json:"rx"`
	Tx       uint64    `json:"tx"`
	Operator string    `json:"operator,omitempty"`
	Tech     string    `json:"tech,omitempty"`
	IP       string    `json:"ip,omitempty"`
	Reason   i18n.Text `json:"reason,omitzero"` // why it ended
}

type db struct {
	Version  int               `json:"version"`
	Hours    map[string]Bucket `json:"hours"`  // "2006-01-02T15"
	Days     map[string]Bucket `json:"days"`   // "2006-01-02"
	Months   map[string]Bucket `json:"months"` // "2006-01"
	Total    Bucket            `json:"total"`
	Sessions []Session         `json:"sessions"`
	Notified map[string]int    `json:"notified"` // cycle id → highest warn % notified (100 = limit)
	DayNoted map[string]bool   `json:"dayNoted"` // day → daily limit notified
	Blocked  string            `json:"blocked"`  // cycle id blocked by limit (disconnect action)
	Override string            `json:"override"` // cycle id where user chose to continue
	Since    time.Time         `json:"since"`
}

// Tracker is the thread-safe usage database.
type Tracker struct {
	mu    sync.Mutex
	d     db
	path  string
	dirty bool
	cur   *Session
	techs map[string]int // how often each technology was seen in the open session
	now   func() time.Time
}

// Open loads the usage database.
func Open(path string) *Tracker {
	t := &Tracker{path: path, now: time.Now}
	_ = store.Load(path, &t.d)
	t.init()
	// a session left open by a crash is closed at its last known point
	for i := range t.d.Sessions {
		if t.d.Sessions[i].End.IsZero() {
			t.d.Sessions[i].End = t.d.Sessions[i].Start
			t.d.Sessions[i].Reason = i18n.T("ended abnormally", "berakhir tidak normal")
		}
	}
	// versions up to 2026.12.5 also listed attempts that broke off at once
	n := len(t.d.Sessions)
	t.d.Sessions = slices.DeleteFunc(t.d.Sessions, Session.empty)
	t.dirty = t.dirty || len(t.d.Sessions) != n
	return t
}

// empty reports a link that broke off before anything passed through it.
func (s Session) empty() bool {
	return !s.End.IsZero() && s.End.Sub(s.Start) < 5*time.Second && s.Rx+s.Tx == 0
}

func (t *Tracker) init() {
	if t.d.Hours == nil {
		t.d.Hours = map[string]Bucket{}
	}
	if t.d.Days == nil {
		t.d.Days = map[string]Bucket{}
	}
	if t.d.Months == nil {
		t.d.Months = map[string]Bucket{}
	}
	if t.d.Notified == nil {
		t.d.Notified = map[string]int{}
	}
	if t.d.DayNoted == nil {
		t.d.DayNoted = map[string]bool{}
	}
	if t.d.Since.IsZero() {
		t.d.Since = time.Now()
	}
	t.d.Version = 1
}

// Save persists the database when changed.
func (t *Tracker) Save() error {
	t.mu.Lock()
	if !t.dirty {
		t.mu.Unlock()
		return nil
	}
	t.prune()
	snap := t.snapshotLocked()
	t.dirty = false
	t.mu.Unlock()
	return store.Save(t.path, snap)
}

func (t *Tracker) snapshotLocked() db {
	c := t.d
	c.Hours = copyMap(t.d.Hours)
	c.Days = copyMap(t.d.Days)
	c.Months = copyMap(t.d.Months)
	c.Sessions = append([]Session(nil), t.d.Sessions...)
	c.Notified = map[string]int{}
	for k, v := range t.d.Notified {
		c.Notified[k] = v
	}
	c.DayNoted = map[string]bool{}
	for k, v := range t.d.DayNoted {
		c.DayNoted[k] = v
	}
	return c
}

func copyMap(m map[string]Bucket) map[string]Bucket {
	o := make(map[string]Bucket, len(m))
	for k, v := range m {
		o[k] = v
	}
	return o
}

func (t *Tracker) prune() {
	now := t.now()
	hcut := now.Add(-8 * 24 * time.Hour).Format("2006-01-02T15")
	for k := range t.d.Hours {
		if k < hcut {
			delete(t.d.Hours, k)
		}
	}
	dcut := now.AddDate(-2, 0, 0).Format("2006-01-02")
	for k := range t.d.Days {
		if k < dcut {
			delete(t.d.Days, k)
		}
	}
	for k := range t.d.DayNoted {
		if k < now.AddDate(0, 0, -3).Format("2006-01-02") {
			delete(t.d.DayNoted, k)
		}
	}
	if len(t.d.Sessions) > 500 {
		t.d.Sessions = t.d.Sessions[len(t.d.Sessions)-500:]
	}
}

// Add records traffic observed at time ts.
func (t *Tracker) Add(rx, tx uint64, ts time.Time) {
	if rx == 0 && tx == 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	h := t.d.Hours[ts.Format("2006-01-02T15")]
	h.add(rx, tx)
	t.d.Hours[ts.Format("2006-01-02T15")] = h
	d := t.d.Days[ts.Format("2006-01-02")]
	d.add(rx, tx)
	t.d.Days[ts.Format("2006-01-02")] = d
	m := t.d.Months[ts.Format("2006-01")]
	m.add(rx, tx)
	t.d.Months[ts.Format("2006-01")] = m
	t.d.Total.add(rx, tx)
	if t.cur != nil {
		t.cur.Rx += rx
		t.cur.Tx += tx
		t.d.Sessions[len(t.d.Sessions)-1] = *t.cur
	}
	t.dirty = true
}

// StartSession opens a session (closing any open one).
func (t *Tracker) StartSession(operator, tech, ip string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.endLocked(i18n.T("new session", "sesi baru"))
	s := Session{ID: t.now().UnixMilli(), Start: t.now(), Operator: operator, Tech: tech, IP: ip}
	t.d.Sessions = append(t.d.Sessions, s)
	t.cur = &t.d.Sessions[len(t.d.Sessions)-1]
	t.techs = map[string]int{}
	t.dirty = true
}

// NoteNetwork records the network in use while a session runs. The session
// keeps the technology used most, because at its start the network has often
// not added 5G yet, and the operator's name if it was not known at the start.
func (t *Tracker) NoteNetwork(operator, tech string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.cur == nil {
		return
	}
	before := *t.cur
	if t.cur.Operator == "" {
		t.cur.Operator = operator
	}
	if tech != "" {
		t.techs[tech]++
		if t.techs[tech] > t.techs[t.cur.Tech] {
			t.cur.Tech = tech
		}
	}
	if *t.cur != before {
		t.d.Sessions[len(t.d.Sessions)-1] = *t.cur
		t.dirty = true
	}
}

// Retech replaces the technology of the finished sessions fix selects and
// returns how many changed.
func (t *Tracker) Retech(fix func(Session) (tech string, ok bool)) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	n := 0
	for i := range t.d.Sessions {
		s := &t.d.Sessions[i]
		if s.End.IsZero() {
			continue
		}
		if tech, ok := fix(*s); ok && tech != s.Tech {
			s.Tech = tech
			n++
			t.dirty = true
		}
	}
	return n
}

// EndSession closes the current session.
func (t *Tracker) EndSession(reason i18n.Text) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.endLocked(reason)
}

func (t *Tracker) endLocked(reason i18n.Text) {
	if t.cur == nil {
		return
	}
	t.cur.End = t.now()
	t.cur.Reason = reason
	last := len(t.d.Sessions) - 1
	t.d.Sessions[last] = *t.cur
	if t.cur.empty() {
		t.d.Sessions = t.d.Sessions[:last]
	}
	t.cur = nil
	t.dirty = true
}

// CurrentSession returns the open session, if any.
func (t *Tracker) CurrentSession() (Session, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.cur == nil {
		return Session{}, false
	}
	return *t.cur, true
}

// Sessions returns the most recent sessions (newest first).
func (t *Tracker) Sessions(n int) []Session {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]Session, 0, n)
	for i := len(t.d.Sessions) - 1; i >= 0 && len(out) < n; i-- {
		out = append(out, t.d.Sessions[i])
	}
	return out
}

// ----------------------------------------------------------------------------
// Billing cycle

// Cycle is the active billing period.
type Cycle struct {
	ID    string    `json:"id"`
	Start time.Time `json:"start"`
	End   time.Time `json:"end"` // exclusive
}

func dayStart(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// CurrentCycle computes the cycle containing now.
func CurrentCycle(p config.Plan, now time.Time) Cycle {
	today := dayStart(now)
	switch p.Period {
	case "daily":
		return Cycle{ID: "d" + today.Format("20060102"), Start: today, End: today.AddDate(0, 0, 1)}
	case "weekly":
		off := (int(today.Weekday()) - p.WeekStartDay + 7) % 7
		s := today.AddDate(0, 0, -off)
		return Cycle{ID: "w" + s.Format("20060102"), Start: s, End: s.AddDate(0, 0, 7)}
	case "custom":
		base, err := time.ParseInLocation("2006-01-02", p.CustomStart, now.Location())
		days := p.CustomDays
		if days < 1 {
			days = 30
		}
		if err != nil {
			base = today
		}
		if today.Before(base) {
			return Cycle{ID: "c" + base.Format("20060102"), Start: base, End: base.AddDate(0, 0, days)}
		}
		n := int(today.Sub(base).Hours()/24) / days
		s := base.AddDate(0, 0, n*days)
		return Cycle{ID: "c" + s.Format("20060102"), Start: s, End: s.AddDate(0, 0, days)}
	}
	day := p.CycleStartDay
	if day < 1 || day > 28 {
		day = 1
	}
	s := time.Date(now.Year(), now.Month(), day, 0, 0, 0, 0, now.Location())
	if today.Before(s) {
		s = s.AddDate(0, -1, 0)
	}
	return Cycle{ID: "m" + s.Format("20060102"), Start: s, End: s.AddDate(0, 1, 0)}
}

func (t *Tracker) sumRange(from, to time.Time) Bucket {
	var b Bucket
	// whole days from the day map
	for d := dayStart(from); d.Before(to); d = d.AddDate(0, 0, 1) {
		b.add(t.d.Days[d.Format("2006-01-02")].Rx, t.d.Days[d.Format("2006-01-02")].Tx)
	}
	return b
}

// Status is the plan evaluation shown on the dashboard.
type Status struct {
	Cycle        Cycle   `json:"cycle"`
	Used         Bucket  `json:"used"`
	UsedCounted  int64   `json:"usedCounted"` // bytes counted toward the limit (incl. offset)
	Limit        int64   `json:"limit"`
	Remaining    int64   `json:"remaining"`
	Percent      float64 `json:"percent"`
	Today        Bucket  `json:"today"`
	DailyLimit   int64   `json:"dailyLimit"`
	DailyPercent float64 `json:"dailyPercent"`
	DaysLeft     float64 `json:"daysLeft"`
	ElapsedPct   float64 `json:"elapsedPercent"`
	Projected    int64   `json:"projected"`   // forecast at cycle end
	DailyBudget  int64   `json:"dailyBudget"` // recommended per day for the rest of the cycle
	AvgPerDay    int64   `json:"avgPerDay"`   // average so far this cycle
	ExhaustAt    string  `json:"exhaustAt"`   // forecast date the limit is reached ("" = not before cycle end)
	Blocked      bool    `json:"blocked"`     // limit reached and action = disconnect
	Overridden   bool    `json:"overridden"`  // user chose to continue past the limit
	Month        Bucket  `json:"month"`       // calendar month
	Total        Bucket  `json:"total"`       // lifetime
	Since        string  `json:"since"`
	Level        string  `json:"level"` // ok | warn | critical | exceeded
	Message      string  `json:"message"`
}

func counted(p config.Plan, b Bucket) int64 {
	if p.CountUpload {
		return int64(b.Total())
	}
	return int64(b.Rx)
}

// Evaluate computes the plan status.
func (t *Tracker) Evaluate(p config.Plan) Status {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	c := CurrentCycle(p, now)
	used := t.sumRange(c.Start, c.End)
	st := Status{Cycle: c, Used: used, Limit: p.LimitBytes, DailyLimit: p.DailyLimitBytes,
		Today: t.d.Days[now.Format("2006-01-02")], Month: t.d.Months[now.Format("2006-01")],
		Total: t.d.Total, Since: t.d.Since.Format("2006-01-02")}
	st.UsedCounted = counted(p, used)
	if p.OffsetCycle == c.ID {
		st.UsedCounted += p.OffsetBytes
		if st.UsedCounted < 0 {
			st.UsedCounted = 0
		}
	}
	total := c.End.Sub(c.Start).Seconds()
	elapsed := now.Sub(c.Start).Seconds()
	st.ElapsedPct = math.Min(100, 100*elapsed/total)
	st.DaysLeft = math.Max(0, c.End.Sub(now).Hours()/24)
	// The average counts the days the app has seen: what was used before it was
	// installed is unknown, unless the user matched the counter with the
	// operator's figure, which covers the whole cycle. The first day counts as
	// a full one, so a busy first hour does not foretell a huge month.
	seen := c.Start
	if p.OffsetCycle != c.ID && t.d.Since.After(seen) {
		seen = t.d.Since
	}
	days := math.Max(now.Sub(seen).Hours()/24, math.Min(1, total/86400/7))
	st.AvgPerDay = int64(float64(st.UsedCounted) / days)
	st.Projected = st.UsedCounted + int64(float64(st.AvgPerDay)*st.DaysLeft)
	if p.LimitBytes > 0 {
		st.Remaining = p.LimitBytes - st.UsedCounted
		st.Percent = 100 * float64(st.UsedCounted) / float64(p.LimitBytes)
		if st.DaysLeft > 0 && st.Remaining > 0 {
			st.DailyBudget = int64(float64(st.Remaining) / math.Max(st.DaysLeft, 1))
		}
		if st.AvgPerDay > 0 && st.Remaining > 0 {
			daysToExhaust := float64(st.Remaining) / float64(st.AvgPerDay)
			if daysToExhaust < st.DaysLeft {
				st.ExhaustAt = now.Add(time.Duration(daysToExhaust * 24 * float64(time.Hour))).Format("2006-01-02")
			}
		}
	}
	if p.DailyLimitBytes > 0 {
		st.DailyPercent = 100 * float64(counted(p, st.Today)) / float64(p.DailyLimitBytes)
	}
	st.Blocked = t.d.Blocked == c.ID && t.d.Override != c.ID
	st.Overridden = t.d.Override == c.ID
	st.Level, st.Message = "ok", ""
	if p.Enabled && p.LimitBytes > 0 {
		warn := 80
		if len(p.WarnPercents) > 0 {
			warn = p.WarnPercents[0]
		}
		switch {
		case st.Percent >= 100:
			st.Level = "exceeded"
			st.Message = i18n.F("The %s is used up (%s of %s)", "Kuota %s habis (%s dari %s)", planName(p), FormatBytes(st.UsedCounted), FormatBytes(p.LimitBytes))
		case st.Percent >= 90:
			st.Level = "critical"
			st.Message = i18n.F("%s of data left (%.0f%% used)", "Kuota tersisa %s (%.0f%% terpakai)", FormatBytes(st.Remaining), st.Percent)
		case st.Percent >= float64(warn):
			st.Level = "warn"
			st.Message = i18n.F("%.0f%% of the data used", "Kuota terpakai %.0f%%", st.Percent)
		case st.ExhaustAt != "":
			st.Message = i18n.S("At the current pace the data will run out on ", "Dengan pemakaian saat ini, kuota diperkirakan habis pada ") + st.ExhaustAt
		}
	}
	return st
}

func planName(p config.Plan) string {
	if p.Name != "" {
		return i18n.F("“%s” plan", "paket %s", p.Name)
	}
	return i18n.S("data plan", "paket data")
}

// Alert is a limit event to notify / act on.
type Alert struct {
	Kind    string    `json:"kind"` // warn | limit | daily
	Percent int       `json:"percent"`
	Message string    `json:"message"` // Text in the language active when it fired
	Action  string    `json:"action"`  // notify | disconnect
	Text    i18n.Text `json:"-"`       // the message in both languages
}

func newAlert(kind string, percent int, action string, msg i18n.Text) Alert {
	return Alert{Kind: kind, Percent: percent, Action: action, Message: msg.String(), Text: msg}
}

// CheckAlerts returns newly crossed thresholds (each reported once per cycle).
func (t *Tracker) CheckAlerts(p config.Plan) []Alert {
	if !p.Enabled {
		return nil
	}
	st := t.Evaluate(p)
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []Alert
	c := st.Cycle
	if p.LimitBytes > 0 {
		prev := t.d.Notified[c.ID]
		warns := append([]int(nil), p.WarnPercents...)
		sort.Ints(warns)
		for _, w := range warns {
			if st.Percent >= float64(w) && prev < w && st.Percent < 100 {
				out = append(out, newAlert("warn", w, "notify",
					i18n.Tf("Data usage reached %d%% of %s (%s left).", "Pemakaian data mencapai %d%% dari %s (sisa %s).", w, FormatBytes(p.LimitBytes), FormatBytes(st.Remaining))))
				t.d.Notified[c.ID] = w
				t.dirty = true
			}
		}
		if st.Percent >= 100 && prev < 100 {
			msg := i18n.Tf("Data limit %s reached (%s).", "Batas data %s tercapai (%s).", FormatBytes(p.LimitBytes), FormatBytes(st.UsedCounted))
			if p.Action == "disconnect" && t.d.Override != c.ID {
				msg = i18n.Tf("%s The modem was disconnected automatically, as set in Settings.", "%s Koneksi modem diputus otomatis sesuai pengaturan.", msg)
				t.d.Blocked = c.ID
			}
			out = append(out, newAlert("limit", 100, p.Action, msg))
			t.d.Notified[c.ID] = 100
			t.dirty = true
		}
	}
	if p.DailyLimitBytes > 0 {
		day := t.now().Format("2006-01-02")
		if counted(p, st.Today) >= p.DailyLimitBytes && !t.d.DayNoted[day] {
			t.d.DayNoted[day] = true
			t.dirty = true
			msg := i18n.Tf("Daily limit %s reached.", "Batas harian %s tercapai.", FormatBytes(p.DailyLimitBytes))
			if p.DailyAction == "disconnect" {
				msg = i18n.Tf("%s Disconnected until tomorrow.", "%s Koneksi diputus sampai besok.", msg)
			}
			out = append(out, newAlert("daily", 100, p.DailyAction, msg))
		}
	}
	return out
}

// DailyBlocked reports whether today's daily limit with disconnect action is reached.
func (t *Tracker) DailyBlocked(p config.Plan) bool {
	if !p.Enabled || p.DailyLimitBytes <= 0 || p.DailyAction != "disconnect" {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	day := t.now().Format("2006-01-02")
	return counted(p, t.d.Days[day]) >= p.DailyLimitBytes && t.d.Override != "d"+day
}

// Override lets the connection continue past the limit for the current cycle (and today).
func (t *Tracker) Override(p config.Plan) {
	c := CurrentCycle(p, t.now())
	t.mu.Lock()
	t.d.Override = c.ID
	if t.d.Blocked == c.ID {
		t.d.Blocked = ""
	}
	t.dirty = true
	t.mu.Unlock()
}

// ResetCycleNotices clears notifications so thresholds are re-evaluated (e.g. after a plan change).
func (t *Tracker) ResetCycleNotices(p config.Plan) {
	c := CurrentCycle(p, t.now())
	t.mu.Lock()
	delete(t.d.Notified, c.ID)
	if t.d.Blocked == c.ID {
		t.d.Blocked = ""
	}
	t.dirty = true
	t.mu.Unlock()
}

// ----------------------------------------------------------------------------
// History

// Point is a labelled bucket for charts.
type Point struct {
	Label string `json:"label"`
	Rx    uint64 `json:"rx"`
	Tx    uint64 `json:"tx"`
}

// Hourly returns the last n hours (oldest first).
func (t *Tracker) Hourly(n int) []Point {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now().Truncate(time.Hour)
	out := make([]Point, 0, n)
	for i := n - 1; i >= 0; i-- {
		h := now.Add(-time.Duration(i) * time.Hour)
		b := t.d.Hours[h.Format("2006-01-02T15")]
		out = append(out, Point{Label: h.Format("2006-01-02T15:00"), Rx: b.Rx, Tx: b.Tx})
	}
	return out
}

// Daily returns the last n days (oldest first).
func (t *Tracker) Daily(n int) []Point {
	t.mu.Lock()
	defer t.mu.Unlock()
	today := dayStart(t.now())
	out := make([]Point, 0, n)
	for i := n - 1; i >= 0; i-- {
		d := today.AddDate(0, 0, -i)
		b := t.d.Days[d.Format("2006-01-02")]
		out = append(out, Point{Label: d.Format("2006-01-02"), Rx: b.Rx, Tx: b.Tx})
	}
	return out
}

// Monthly returns the last n calendar months (oldest first).
func (t *Tracker) Monthly(n int) []Point {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	out := make([]Point, 0, n)
	for i := n - 1; i >= 0; i-- {
		m := first.AddDate(0, -i, 0)
		b := t.d.Months[m.Format("2006-01")]
		out = append(out, Point{Label: m.Format("2006-01"), Rx: b.Rx, Tx: b.Tx})
	}
	return out
}

// ResetAll clears all accounting data.
func (t *Tracker) ResetAll() {
	t.mu.Lock()
	cur := t.cur
	t.d = db{}
	t.init()
	t.cur = nil
	if cur != nil {
		s := *cur
		s.Rx, s.Tx = 0, 0
		t.d.Sessions = append(t.d.Sessions, s)
		t.cur = &t.d.Sessions[len(t.d.Sessions)-1]
	}
	t.dirty = true
	t.mu.Unlock()
}

// FormatBytes renders a byte count (binary units, Indonesian decimal comma).
func FormatBytes(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	units := []string{"B", "KB", "MB", "GB", "TB"}
	v := float64(n)
	i := 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	num := fmt.Sprintf("%.0f", v)
	if i >= 2 && v < 100 {
		// at most two decimals, no trailing zeros ("76.07 MB", "1.5 GB",
		// "80 MB"); Indonesian uses a decimal comma ("76,07 MB")
		num = strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
		if i18n.IsID() {
			num = strings.Replace(num, ".", ",", 1)
		}
	}
	s := num + " " + units[i]
	if neg {
		s = "-" + s
	}
	return s
}

// Records summarizes the usage history for achievements and the timeline.
type Records struct {
	Total            Bucket    `json:"total"`
	Since            time.Time `json:"since"`
	ActiveDays       int       `json:"activeDays"` // days with traffic in the kept history
	BestDay          string    `json:"bestDay"`
	BestDayBytes     uint64    `json:"bestDayBytes"`
	BestMonth        string    `json:"bestMonth"`
	BestMonthBytes   uint64    `json:"bestMonthBytes"`
	Sessions         int       `json:"sessions"`
	FirstSession     time.Time `json:"firstSession"`
	LongestSessionS  float64   `json:"longestSessionSeconds"`
	LongestSessionAt time.Time `json:"longestSessionAt"`
	BiggestSession   uint64    `json:"biggestSessionBytes"`
}

// Records returns all-time usage records.
func (t *Tracker) Records() Records {
	t.mu.Lock()
	defer t.mu.Unlock()
	r := Records{Total: t.d.Total, Since: t.d.Since, Sessions: len(t.d.Sessions)}
	for day, b := range t.d.Days {
		if b.Total() == 0 {
			continue
		}
		r.ActiveDays++
		if b.Total() > r.BestDayBytes {
			r.BestDay, r.BestDayBytes = day, b.Total()
		}
	}
	for m, b := range t.d.Months {
		if b.Total() > r.BestMonthBytes {
			r.BestMonth, r.BestMonthBytes = m, b.Total()
		}
	}
	now := t.now()
	for _, s := range t.d.Sessions { // the open session is the last one
		if r.FirstSession.IsZero() || s.Start.Before(r.FirstSession) {
			r.FirstSession = s.Start
		}
		end := s.End
		if end.IsZero() {
			end = now
		}
		if d := end.Sub(s.Start).Seconds(); d > r.LongestSessionS {
			r.LongestSessionS, r.LongestSessionAt = d, s.Start
		}
		if tot := s.Rx + s.Tx; tot > r.BiggestSession {
			r.BiggestSession = tot
		}
	}
	return r
}
