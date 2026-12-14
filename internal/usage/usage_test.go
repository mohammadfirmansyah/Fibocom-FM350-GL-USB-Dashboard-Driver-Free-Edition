package usage

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/config"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

func TestFormatBytes(t *testing.T) {
	i18n.Set(i18n.ID)
	defer i18n.Set(i18n.EN)
	cases := []struct {
		in   int64
		want string
	}{
		{0, "0 B"},
		{512, "512 B"},
		{2048, "2 KB"},
		{79_764_000, "76,07 MB"},
		{80 << 20, "80 MB"},
		{3 << 29, "1,5 GB"},
		{150 << 20, "150 MB"},
		{5 << 30, "5 GB"},
		{-3 << 20, "-3 MB"},
	}
	for _, c := range cases {
		if got := FormatBytes(c.in); got != c.want {
			t.Errorf("FormatBytes(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestFormatBytesEnglish(t *testing.T) {
	i18n.Set(i18n.EN)
	if got := FormatBytes(79_764_000); got != "76.07 MB" {
		t.Errorf("FormatBytes EN = %q, want 76.07 MB", got)
	}
}

// A session starts before the network has added 5G; what counts is the
// technology used most.
func TestSessionKeepsTheTechnologyUsedMost(t *testing.T) {
	tr := Open(filepath.Join(t.TempDir(), "usage.json"))
	tr.NoteNetwork("Operator", "4G") // no session: ignored
	tr.StartSession("Operator", "4G+", "")
	tech := func() string { s, _ := tr.CurrentSession(); return s.Tech }
	for i, x := range []struct{ seen, want string }{{"", "4G+"}, {"4G+", "4G+"}, {"5G NSA", "4G+"}, {"5G NSA", "5G NSA"}, {"5G NSA", "5G NSA"}, {"4G+", "5G NSA"}, {"4G+", "5G NSA"}, {"4G+", "4G+"}} {
		tr.NoteNetwork("Operator", x.seen)
		if tech() != x.want {
			t.Fatalf("step %d: %q, want %q", i, tech(), x.want)
		}
	}
	if n := tr.Retech(func(Session) (string, bool) { return "x", true }); n != 0 {
		t.Fatal("an open session was changed")
	}
	tr.Add(1, 1, time.Now())
	tr.EndSession(i18n.T("done", "selesai"))
	tr.StartSession("Operator", "5G NSA", "")
	if tech() != "5G NSA" {
		t.Fatal("counts carried over to the next session")
	}
	tr.Add(1, 1, time.Now())
	tr.EndSession(i18n.T("done", "selesai"))
	if n := tr.Retech(func(s Session) (string, bool) { return "4G", s.Tech == "4G+" }); n != 1 || tr.Sessions(2)[1].Tech != "4G" {
		t.Fatalf("changed %d: %+v", n, tr.Sessions(2))
	}
}

// The app is usually installed in the middle of a cycle. The forecast counts
// the days it has seen, not the ones before.
func TestForecastCountsTheDaysSeen(t *testing.T) {
	now := time.Date(2026, 12, 14, 18, 0, 0, 0, time.Local)
	plan := config.Plan{Enabled: true, Period: "monthly", CycleStartDay: 1, LimitBytes: 100 << 30}
	open := func(since time.Time, used uint64) *Tracker {
		tr := Open(filepath.Join(t.TempDir(), "usage.json"))
		tr.now = func() time.Time { return now }
		tr.d.Since = since
		tr.d.Days["2026-12-14"] = Bucket{Rx: used}
		return tr
	}
	const gb = int64(1) << 30
	day := func(n int64) string { return now.AddDate(0, 0, int(n)).Format("2006-01-02") }

	// installed this morning: today counts as one full day
	st := open(now.Add(-12*time.Hour), 4<<30).Evaluate(plan)
	if st.AvgPerDay != 4*gb || st.Projected < 72*gb || st.Projected > 74*gb || st.ExhaustAt != "" {
		t.Errorf("first day: avg %d, projected %d, exhausted %q", st.AvgPerDay, st.Projected, st.ExhaustAt)
	}
	// four days ago
	if st = open(now.AddDate(0, 0, -4), 40<<30).Evaluate(plan); st.AvgPerDay != 10*gb || st.ExhaustAt != day(6) {
		t.Errorf("four days: avg %d, exhausted %q, want %q", st.AvgPerDay, st.ExhaustAt, day(6))
	}
	// before the cycle began: the whole cycle counts
	if st = open(now.AddDate(0, -2, 0), 27<<30).Evaluate(plan); st.AvgPerDay < 195*gb/100 || st.AvgPerDay > 197*gb/100 {
		t.Errorf("whole cycle: avg %d", st.AvgPerDay)
	}
	// matched with the operator's figure, which covers the whole cycle
	matched := plan
	matched.OffsetCycle, matched.OffsetBytes = CurrentCycle(plan, now).ID, 23*gb
	if st = open(now.Add(-12*time.Hour), 4<<30).Evaluate(matched); st.UsedCounted != 27*gb || st.AvgPerDay > 2*gb {
		t.Errorf("matched: used %d, avg %d", st.UsedCounted, st.AvgPerDay)
	}
	// a daily plan is judged by the hours of the day
	daily := config.Plan{Enabled: true, Period: "daily", LimitBytes: 10 << 30}
	if st = open(now.AddDate(0, 0, -30), 6<<30).Evaluate(daily); st.Projected != 8*gb {
		t.Errorf("daily: projected %d, want 8 GB", st.Projected)
	}
}

// An attempt that breaks off before anything passes is not a session, and the
// open session is counted once.
func TestEmptySessionsAreNotListed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "usage.json")
	tr := Open(path)
	now := time.Now().Add(-time.Hour)
	tr.now = func() time.Time { return now }
	end := func(after time.Duration) { now = now.Add(after); tr.EndSession(i18n.T("done", "selesai")) }
	tr.StartSession("", "4G+", "")
	tr.NoteNetwork("Operator", "4G+")
	tr.Add(100, 10, now)
	end(2 * time.Second) // short, but data passed
	tr.StartSession("Operator", "4G", "")
	end(time.Second) // nothing happened
	tr.StartSession("Operator", "4G", "")
	end(time.Minute) // stayed up, idle
	tr.StartSession("Operator", "4G", "")
	if got := tr.Records().Sessions; got != 3 {
		t.Fatalf("%d sessions, want 3", got)
	}
	if s := tr.Sessions(9); s[2].Operator != "Operator" || s[2].Rx != 100 {
		t.Fatalf("first session %+v", s[2])
	}
	// the list of an older version is cleaned when it is opened
	tr.d.Sessions = []Session{{ID: 1, Start: now, End: now}, {ID: 2, Start: now, End: now.Add(time.Minute)}}
	tr.cur, tr.dirty = nil, true
	if err := tr.Save(); err != nil {
		t.Fatal(err)
	}
	if s := Open(path).Sessions(9); len(s) != 1 || s[0].ID != 2 {
		t.Fatalf("after opening: %+v", s)
	}
}
