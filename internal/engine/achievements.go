package engine

import (
	"errors"
	"maps"
	"math"
	"os"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/logx"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/modem"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/store"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/usage"
)

// Achievements turn the app's history into a track record: every unlock is
// earned from real modem/usage events, stored with its time and shown on a
// timeline. Nothing is granted for opening a page.

// AchDef defines one achievement.
type AchDef struct {
	ID     string
	Group  string // connection | signal | speed | data | messages | care | sim | ai | app
	Tier   string // bronze | silver | gold | platinum
	XP     int
	Icon   string
	Title  i18n.Text
	Desc   i18n.Text
	Goal   float64 // progress goal (0 = yes/no)
	Metric string  // counter/best key the goal is measured on
	Unit   string
	Secret bool
}

func ach(id, group, tier string, xp int, icon string, title, desc i18n.Text) AchDef {
	return AchDef{ID: id, Group: group, Tier: tier, XP: xp, Icon: icon, Title: title, Desc: desc}
}

func (d AchDef) goal(metric string, goal float64, unit string) AchDef {
	d.Metric, d.Goal, d.Unit = metric, goal, unit
	return d
}

func (d AchDef) secret() AchDef { d.Secret = true; return d }

var achCatalog = []AchDef{
	// connection
	ach("first_link", "connection", "bronze", 50, "link", i18n.T("First Contact", "Kontak Pertama"), i18n.T("Connect to the internet through the modem for the first time.", "Terhubung ke internet lewat modem untuk pertama kali.")),
	ach("uptime_24h", "connection", "silver", 150, "shield", i18n.T("Iron Link", "Tautan Baja"), i18n.T("Stay connected for 24 hours in one session.", "Tetap terhubung 24 jam dalam satu sesi.")).goal("session_hours", 24, "h"),
	ach("uptime_7d", "connection", "gold", 400, "shield", i18n.T("Unbreakable", "Tak Tergoyahkan"), i18n.T("Stay connected for 7 days in one session.", "Tetap terhubung 7 hari dalam satu sesi.")).goal("session_hours", 168, "h"),
	ach("days_7", "connection", "bronze", 80, "calendar", i18n.T("Daily Rider", "Pemakai Setia"), i18n.T("Use the modem on 7 different days.", "Memakai modem pada 7 hari berbeda.")).goal("active_days", 7, "d"),
	ach("days_30", "connection", "silver", 200, "calendar", i18n.T("Regular", "Langganan"), i18n.T("Use the modem on 30 different days.", "Memakai modem pada 30 hari berbeda.")).goal("active_days", 30, "d"),
	ach("days_100", "connection", "gold", 500, "calendar", i18n.T("Centurion", "Seratus Hari"), i18n.T("Use the modem on 100 different days.", "Memakai modem pada 100 hari berbeda.")).goal("active_days", 100, "d"),
	ach("night_owl", "connection", "bronze", 40, "moon", i18n.T("Night Owl", "Burung Hantu"), i18n.T("Be online between 02:00 and 04:00.", "Online antara pukul 02.00 dan 04.00.")).secret(),
	// signal
	ach("signal_75", "signal", "bronze", 60, "signal", i18n.T("Clear Skies", "Langit Cerah"), i18n.T("Reach a signal score of 75 or more.", "Mencapai skor sinyal 75 atau lebih.")).goal("best_signal", 75, "pts"),
	ach("signal_90", "signal", "silver", 150, "signal", i18n.T("Perfect Lock", "Kunci Sempurna"), i18n.T("Reach a signal score of 90 or more.", "Mencapai skor sinyal 90 atau lebih.")).goal("best_signal", 90, "pts"),
	ach("five_g", "signal", "silver", 120, "bolt", i18n.T("Next Gen", "Generasi Berikutnya"), i18n.T("Get a 5G NR connection.", "Mendapat koneksi 5G NR.")),
	ach("five_g_sa", "signal", "gold", 300, "bolt", i18n.T("Standalone", "Mandiri"), i18n.T("Connect over 5G SA (standalone core).", "Terhubung lewat 5G SA (inti standalone).")).secret(),
	ach("carrier_agg", "signal", "silver", 120, "layers", i18n.T("Stacked Bands", "Band Bertumpuk"), i18n.T("Use carrier aggregation with 2 or more carriers.", "Memakai carrier aggregation dengan 2 carrier atau lebih.")).goal("best_carriers", 2, ""),
	ach("carrier_agg3", "signal", "gold", 250, "layers", i18n.T("Triple Stack", "Tumpukan Tiga"), i18n.T("Use 3 or more aggregated carriers.", "Memakai 3 carrier gabungan atau lebih.")).goal("best_carriers", 3, ""),
	// speed
	ach("speed_first", "speed", "bronze", 40, "gauge", i18n.T("Stopwatch", "Stopwatch"), i18n.T("Run your first speed test.", "Menjalankan uji kecepatan pertama.")),
	ach("speed_5x", "speed", "bronze", 60, "gauge", i18n.T("Benchmarker", "Penguji Sejati"), i18n.T("Run 5 speed tests.", "Menjalankan 5 uji kecepatan.")).goal("speedtests", 5, ""),
	ach("speed_50", "speed", "bronze", 80, "rocket", i18n.T("Fast Lane", "Jalur Cepat"), i18n.T("Measure 50 Mbps or more download.", "Mengukur unduhan 50 Mbps atau lebih.")).goal("best_down", 50, "Mbps"),
	ach("speed_100", "speed", "silver", 160, "rocket", i18n.T("Hyperdrive", "Hiperdrive"), i18n.T("Measure 100 Mbps or more download.", "Mengukur unduhan 100 Mbps atau lebih.")).goal("best_down", 100, "Mbps"),
	ach("speed_300", "speed", "gold", 400, "rocket", i18n.T("Lightspeed", "Kecepatan Cahaya"), i18n.T("Measure 300 Mbps or more download.", "Mengukur unduhan 300 Mbps atau lebih.")).goal("best_down", 300, "Mbps"),
	ach("ping_30", "speed", "silver", 120, "target", i18n.T("Quick Reflexes", "Refleks Kilat"), i18n.T("Get a ping of 30 ms or less in a speed test.", "Mendapat ping 30 ms atau kurang saat uji kecepatan.")),
	// data
	ach("data_1g", "data", "bronze", 50, "database", i18n.T("First Gigabyte", "Gigabita Pertama"), i18n.T("Transfer 1 GB in total.", "Mentransfer total 1 GB.")).goal("total_gb", 1, "GB"),
	ach("data_10g", "data", "silver", 120, "database", i18n.T("Data Hauler", "Pengangkut Data"), i18n.T("Transfer 10 GB in total.", "Mentransfer total 10 GB.")).goal("total_gb", 10, "GB"),
	ach("data_100g", "data", "gold", 300, "database", i18n.T("Bandwidth Baron", "Raja Bandwidth"), i18n.T("Transfer 100 GB in total.", "Mentransfer total 100 GB.")).goal("total_gb", 100, "GB"),
	ach("data_1t", "data", "platinum", 1000, "crown", i18n.T("Terabyte Titan", "Titan Terabita"), i18n.T("Transfer 1 TB in total.", "Mentransfer total 1 TB.")).goal("total_gb", 1024, "GB"),
	ach("plan_set", "data", "bronze", 40, "flag", i18n.T("Quartermaster", "Juru Logistik"), i18n.T("Set up your data plan or limit.", "Mengatur paket atau batas kuota data.")),
	// messages & operator
	ach("sms_in", "messages", "bronze", 30, "inbox", i18n.T("Incoming Transmission", "Transmisi Masuk"), i18n.T("Receive an SMS.", "Menerima SMS.")),
	ach("sms_out", "messages", "bronze", 30, "send", i18n.T("Outgoing Signal", "Sinyal Keluar"), i18n.T("Send an SMS.", "Mengirim SMS.")),
	ach("operator_query", "messages", "bronze", 50, "receipt", i18n.T("Intel Report", "Laporan Intel"), i18n.T("Check balance or quota with the operator service.", "Mengecek pulsa atau kuota lewat layanan operator.")),
	// care
	ach("diag_clean", "care", "silver", 100, "check", i18n.T("All Systems Go", "Semua Sistem Siap"), i18n.T("Run diagnostics with every check passing.", "Menjalankan diagnosa dengan semua pemeriksaan lolos.")),
	ach("auto_recover", "care", "silver", 100, "heart", i18n.T("Self-Healing", "Pulih Sendiri"), i18n.T("Automatic recovery restored the connection.", "Pemulihan otomatis memulihkan koneksi.")),
	ach("recover_10", "care", "gold", 250, "heart", i18n.T("Phoenix", "Phoenix"), i18n.T("10 successful automatic recoveries.", "10 pemulihan otomatis berhasil.")).goal("recoveries", 10, ""),
	ach("scheduler", "care", "bronze", 50, "clock", i18n.T("Autopilot", "Pilot Otomatis"), i18n.T("Create a scheduled action.", "Membuat aksi terjadwal.")),
	// SIM
	ach("esim_profile", "sim", "silver", 150, "chip", i18n.T("Digital SIM", "SIM Digital"), i18n.T("Use an eSIM profile.", "Memakai profil eSIM.")),
	ach("slot_switch", "sim", "bronze", 60, "swap", i18n.T("Switch Hitter", "Ganti Slot"), i18n.T("Switch the active SIM slot.", "Mengganti slot SIM aktif.")),
	// Smart AI
	ach("ai_first", "ai", "bronze", 30, "spark", i18n.T("Briefing", "Pengarahan"), i18n.T("Ask Smart AI your first question.", "Mengajukan pertanyaan pertama ke Smart AI.")),
	ach("ai_25", "ai", "silver", 120, "spark", i18n.T("Field Analyst", "Analis Lapangan"), i18n.T("Discover 25 Smart AI topics.", "Menjelajahi 25 topik Smart AI.")).goal("ai_discovered", 25, ""),
	ach("ai_all", "ai", "platinum", 600, "crown", i18n.T("Know-It-All", "Serba Tahu"), i18n.T("Discover every Smart AI topic.", "Menjelajahi semua topik Smart AI.")).goal("ai_discovered_pct", 100, "%"),
	// the glossary: every term opened in Smart AI counts
	ach("gloss_10", "ai", "bronze", 60, "book", i18n.T("Word Collector", "Pengumpul Kata"), i18n.T("Learn 10 glossary terms.", "Mempelajari 10 istilah glosarium.")).goal("ai_glossary", 10, ""),
	ach("gloss_50", "ai", "silver", 150, "book", i18n.T("Walking Dictionary", "Kamus Berjalan"), i18n.T("Learn 50 glossary terms.", "Mempelajari 50 istilah glosarium.")).goal("ai_glossary", 50, ""),
	ach("gloss_all", "ai", "gold", 400, "crown", i18n.T("Glossary Master", "Master Glosarium"), i18n.T("Learn every word of the glossary; the AT commands count apart.", "Mempelajari semua kata glosarium; perintah AT dihitung terpisah.")).goal("ai_glossary_pct", 100, "%"),
	ach("at_10", "ai", "silver", 120, "terminal", i18n.T("Modem Whisperer", "Pembisik Modem"), i18n.T("Learn 10 AT commands.", "Mempelajari 10 perintah AT.")).goal("ai_commands", 10, ""),
	ach("at_all", "ai", "gold", 400, "terminal", i18n.T("Fluent in AT", "Fasih Bahasa AT"), i18n.T("Learn every AT command of the dictionary.", "Mempelajari semua perintah AT di kamusnya.")).goal("ai_commands_pct", 100, "%"),
	ach("quiz_first", "ai", "bronze", 40, "target", i18n.T("Pop Quiz", "Kuis Kilat"), i18n.T("Finish your first word quiz.", "Menyelesaikan kuis kata pertama.")),
	ach("quiz_perfect", "ai", "silver", 120, "target", i18n.T("Straight A's", "Nilai Sempurna"), i18n.T("Answer every question of a word quiz correctly.", "Menjawab benar semua soal sebuah kuis kata.")),
	ach("quiz_10", "ai", "gold", 250, "crown", i18n.T("Quiz Champion", "Juara Kuis"), i18n.T("Finish 10 word quizzes without a mistake.", "Menyelesaikan 10 kuis kata dengan nilai sempurna.")).goal("quiz_perfect", 10, ""),
}

var achByID = func() map[string]*AchDef {
	m := map[string]*AchDef{}
	for i := range achCatalog {
		m[achCatalog[i].ID] = &achCatalog[i]
	}
	return m
}()

// rank names per level band
var ranks = []struct {
	from  int
	title i18n.Text
}{
	{1, i18n.T("Recruit", "Rekrut")},
	{3, i18n.T("Operator", "Operator")},
	{5, i18n.T("Specialist", "Spesialis")},
	{7, i18n.T("Commander", "Komandan")},
	{9, i18n.T("Legend", "Legenda")},
}

// xpForLevel is the total XP needed to reach a level (L1 = 0, L2 = 100,
// L3 = 300, L4 = 600 …).
func xpForLevel(l int) int { return 50 * (l - 1) * l }

// LevelInfo is the player progress shown in the HUD.
type LevelInfo struct {
	Level    int    `json:"level"`
	XP       int    `json:"xp"`
	LevelXP  int    `json:"levelXp"`
	NextXP   int    `json:"nextXp"`
	Rank     string `json:"rank"`
	Unlocked int    `json:"unlocked"`
	Total    int    `json:"total"`
}

func levelOf(xp, unlocked int) LevelInfo {
	l := 1
	for xpForLevel(l+1) <= xp && l < 99 {
		l++
	}
	li := LevelInfo{Level: l, XP: xp, LevelXP: xpForLevel(l), NextXP: xpForLevel(l + 1), Unlocked: unlocked, Total: len(achCatalog)}
	li.Rank = rankOf(l).String()
	return li
}

// rankOf is the rank name of a level, in both languages.
func rankOf(level int) i18n.Text {
	t := ranks[0].title
	for _, r := range ranks {
		if level >= r.from {
			t = r.title
		}
	}
	return t
}

// Achievement is the API view of one achievement.
type Achievement struct {
	ID         string    `json:"id"`
	Group      string    `json:"group"`
	Tier       string    `json:"tier"`
	XP         int       `json:"xp"`
	Icon       string    `json:"icon"`
	Title      string    `json:"title"`
	Desc       string    `json:"desc"`
	Secret     bool      `json:"secret"`
	Unlocked   bool      `json:"unlocked"`
	UnlockedAt time.Time `json:"unlockedAt,omitempty"`
	Value      float64   `json:"value"`
	Goal       float64   `json:"goal"`
	Unit       string    `json:"unit,omitempty"`
	Progress   float64   `json:"progress"` // 0..1
}

// TimelineEntry is one line of the app's history.
type TimelineEntry struct {
	Time   time.Time `json:"time"`
	Kind   string    `json:"kind"` // achievement | level | milestone
	Icon   string    `json:"icon"`
	Tier   string    `json:"tier,omitempty"`
	Title  string    `json:"title"`
	Detail string    `json:"detail,omitempty"`
	XP     int       `json:"xp,omitempty"`
}

type timelineRec struct {
	Time   time.Time `json:"time"`
	Kind   string    `json:"kind"`
	Ref    string    `json:"ref,omitempty"` // achievement id
	Level  int       `json:"level,omitempty"`
	Icon   string    `json:"icon,omitempty"`
	Title  i18n.Text `json:"title"`
	Detail i18n.Text `json:"detail"`
}

// AchRecords are personal bests.
type AchRecords struct {
	BestSignal       int       `json:"bestSignal"`
	BestSignalAt     time.Time `json:"bestSignalAt,omitempty"`
	BestDownMbps     float64   `json:"bestDownMbps"`
	BestDownAt       time.Time `json:"bestDownAt,omitempty"`
	BestUpMbps       float64   `json:"bestUpMbps"`
	BestPingMs       float64   `json:"bestPingMs"`
	BestCarriers     int       `json:"bestCarriers"`
	LongestSessionS  float64   `json:"longestSessionSeconds"`
	LongestSessionAt time.Time `json:"longestSessionAt,omitempty"`
	BestDay          string    `json:"bestDay,omitempty"`
	BestDayBytes     uint64    `json:"bestDayBytes"`
	TotalBytes       uint64    `json:"totalBytes"`
	ActiveDays       int       `json:"activeDays"`
	Sessions         int       `json:"sessions"`
	SpeedTests       int       `json:"speedTests"`
	Recoveries       int       `json:"recoveries"`
	SMSIn            int       `json:"smsIn"`
	SMSOut           int       `json:"smsOut"`
	AIQuestions      int       `json:"aiQuestions"`
	Since            time.Time `json:"since,omitempty"`
}

// AchievementsView is GET /api/achievements.
type AchievementsView struct {
	Level        LevelInfo       `json:"level"`
	Achievements []Achievement   `json:"achievements"`
	Timeline     []TimelineEntry `json:"timeline"`
	Records      AchRecords      `json:"records"`
}

type achData struct {
	Version  int                  `json:"version"`
	Since    time.Time            `json:"since"`
	Unlocked map[string]time.Time `json:"unlocked"`
	Counters map[string]float64   `json:"counters"`
	Best     map[string]float64   `json:"best"`
	BestAt   map[string]time.Time `json:"bestAt"`
	Timeline []timelineRec        `json:"timeline"`
	Backfill bool                 `json:"backfilled"`
}

type achStore struct {
	mu        sync.Mutex
	saveMu    sync.Mutex // one file write at a time
	path      string
	d         achData
	dirty     bool
	lastScore int // the signal score before this one, see steady
}

// achVersion of the stored data. 2: a signal record takes two readings in a
// row; records of version 1 are looked at once more (see singleReading).
const achVersion = 2

func openAchievements(path string) *achStore {
	s := &achStore{path: path}
	if err := store.Load(path, &s.d); err != nil && !errors.Is(err, os.ErrNotExist) {
		logx.Warnf("achievements", "unreadable, starting fresh: %v", err)
		s.d = achData{}
	}
	if s.d.Unlocked == nil {
		s.d.Unlocked = map[string]time.Time{}
	}
	if s.d.Counters == nil {
		s.d.Counters = map[string]float64{}
	}
	if s.d.Best == nil {
		s.d.Best = map[string]float64{}
	}
	if s.d.BestAt == nil {
		s.d.BestAt = map[string]time.Time{}
	}
	if s.d.Since.IsZero() {
		s.d.Since, s.d.Version = time.Now(), achVersion
		s.d.Timeline = append(s.d.Timeline, timelineRec{Time: s.d.Since, Kind: "milestone", Icon: "flag",
			Title: i18n.T("Dashboard started tracking", "Dashboard mulai mencatat"), Detail: i18n.T("Your track record begins here.", "Rekam jejak Anda dimulai di sini.")})
		s.dirty = true
	}
	return s
}

func (s *achStore) save() error {
	// one at a time, and the copy is taken inside: a save that starts later
	// always writes the newer state
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	s.mu.Lock()
	if !s.dirty {
		s.mu.Unlock()
		return nil
	}
	// a deep copy: the maps keep changing while the copy is written
	d := s.d
	d.Timeline = append([]timelineRec(nil), s.d.Timeline...)
	d.Unlocked = maps.Clone(s.d.Unlocked)
	d.Counters = maps.Clone(s.d.Counters)
	d.Best = maps.Clone(s.d.Best)
	d.BestAt = maps.Clone(s.d.BestAt)
	s.dirty = false
	s.mu.Unlock()
	return store.Save(s.path, d)
}

func (s *achStore) xpLocked() int {
	xp := 0
	for id := range s.d.Unlocked {
		if d := achByID[id]; d != nil {
			xp += d.XP
		}
	}
	return xp
}

// unlock records an achievement; it returns the definition and level change
// when it was newly unlocked.
func (s *achStore) unlock(id string, at time.Time) (def *AchDef, before, after LevelInfo, ok bool) {
	def = achByID[id]
	if def == nil {
		return nil, LevelInfo{}, LevelInfo{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, done := s.d.Unlocked[id]; done {
		return def, LevelInfo{}, LevelInfo{}, false
	}
	before = levelOf(s.xpLocked(), len(s.d.Unlocked))
	if at.IsZero() || at.After(time.Now()) {
		at = time.Now()
	}
	s.d.Unlocked[id] = at
	after = levelOf(s.xpLocked(), len(s.d.Unlocked))
	s.d.Timeline = append(s.d.Timeline, timelineRec{Time: at, Kind: "achievement", Ref: id, Icon: def.Icon, Title: def.Title, Detail: def.Desc})
	if after.Level > before.Level {
		s.d.Timeline = append(s.d.Timeline, levelLine(after.Level, at))
	}
	sort.SliceStable(s.d.Timeline, func(i, j int) bool { return s.d.Timeline[i].Time.Before(s.d.Timeline[j].Time) })
	if len(s.d.Timeline) > 400 {
		s.d.Timeline = s.d.Timeline[len(s.d.Timeline)-400:]
	}
	s.dirty = true
	return def, before, after, true
}

// steady returns the lower of this signal score and the one before it. A
// single reading can be half the truth: while the radio changes cells the
// modem may report the strong 5G part without its weaker 4G anchor.
func (s *achStore) steady(score int) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	low := min(score, s.lastScore)
	s.lastScore = score
	return low
}

// singleReading looks once at a signal record kept by an earlier version,
// which accepted a single reading. It returns the minute of the record when
// the record stands far above what that minute measured on average.
func (s *achStore) singleReading(minutes []SignalPoint) []int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.d.Version >= achVersion {
		return nil
	}
	s.d.Version, s.dirty = achVersion, true
	at, ok := s.d.BestAt["best_signal"]
	if !ok {
		return nil
	}
	m := at.Unix() - at.Unix()%60
	for _, p := range minutes {
		if p.T == m && p.Score > 0 && s.d.Best["best_signal"] > float64(p.Score)+15 {
			return []int64{m}
		}
	}
	return nil
}

// withdrawSignal corrects a signal record that came from a minute removed from
// the history (see statsStore.correct) or from a single reading: the best
// real minute takes its place,
// and medals that only the false reading had earned are withdrawn. The note in
// the history says so.
func (s *achStore) withdrawSignal(removed []int64, pts []SignalPoint) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	minute := func(t time.Time) int64 { return t.Unix() - t.Unix()%60 }
	at, ok := s.d.BestAt["best_signal"]
	if !ok || !slices.Contains(removed, minute(at)) {
		return false
	}
	var top SignalPoint
	for _, p := range pts {
		if p.Score > top.Score {
			top = p
		}
	}
	delete(s.d.Best, "best_signal")
	delete(s.d.BestAt, "best_signal")
	if top.Score > 0 {
		s.d.Best["best_signal"], s.d.BestAt["best_signal"] = float64(top.Score), time.Unix(top.T, 0)
	}
	gone := map[string]bool{}
	for id, t := range s.d.Unlocked {
		if d := achByID[id]; d != nil && d.Metric == "best_signal" && minute(t) == minute(at) && float64(top.Score) < d.Goal {
			gone[id] = true
			delete(s.d.Unlocked, id)
		}
	}
	// the level lines are written again from the medals that remain
	ids := slices.Collect(maps.Keys(s.d.Unlocked))
	sort.Slice(ids, func(i, j int) bool {
		a, b := s.d.Unlocked[ids[i]], s.d.Unlocked[ids[j]]
		return a.Before(b) || a.Equal(b) && ids[i] < ids[j]
	})
	var lines []timelineRec
	for _, r := range s.d.Timeline {
		if r.Kind != "level" && !gone[r.Ref] {
			lines = append(lines, r)
		}
	}
	xp, level := 0, 1
	for _, id := range ids {
		if d := achByID[id]; d != nil {
			xp += d.XP
		}
		if l := levelOf(xp, 0).Level; l > level {
			level = l
			lines = append(lines, levelLine(l, s.d.Unlocked[id]))
		}
	}
	lines = append(lines, timelineRec{Time: time.Now(), Kind: "milestone", Icon: "info",
		Title: i18n.T("Signal record corrected", "Rekor sinyal dikoreksi"),
		Detail: i18n.T("It came from one reading while the radio restarted, not from a real measurement. Medals that only it had earned were taken back.",
			"Rekornya berasal dari satu pembacaan saat radio dinyalakan ulang, bukan dari pengukuran yang sebenarnya. Medali yang hanya berasal darinya ditarik kembali.")})
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].Time.Before(lines[j].Time) })
	s.d.Timeline, s.dirty = lines, true
	return true
}

func levelLine(level int, at time.Time) timelineRec {
	return timelineRec{Time: at, Kind: "level", Level: level, Icon: "star", Title: i18n.Tf("Reached level %d", "Mencapai level %d", level)}
}

// correctHistory applies the corrections of the stored history to everything
// derived from it: the signal record and the technology of past sessions.
func (e *Engine) correctHistory() {
	e.stats.mu.Lock()
	removed, minutes := e.stats.removed, append([]SignalPoint(nil), e.stats.d.SignalMin...)
	pts := append(append([]SignalPoint(nil), e.stats.d.SignalHour...), minutes...)
	e.stats.mu.Unlock()
	if e.ach.withdrawSignal(append(e.ach.singleReading(minutes), removed...), pts) {
		logx.Infof("achievements", "signal record corrected: it came from one reading while the radio restarted, not from a measurement")
	}
	// before the history: once that is saved the false minute is gone
	if err := e.ach.save(); err != nil {
		logx.Warnf("achievements", "save: %v", err)
		return
	}
	// the cell history knows better than the label taken when a session began
	if n := e.usage.Retech(func(s usage.Session) (string, bool) {
		tech := e.stats.techDuring(s.Start, s.End)
		return tech, tech != "" || s.Tech == "2G"
	}); n > 0 {
		logx.Infof("usage", "technology of %d past sessions corrected", n)
		_ = e.usage.Save()
	}
	if len(removed) > 0 {
		logx.Infof("stats", "impossible signal readings removed from the history")
	}
	_ = e.stats.save()
}

func (s *achStore) add(key string, n float64) float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.d.Counters[key] += n
	s.dirty = true
	return s.d.Counters[key]
}

func (s *achStore) setCounter(key string, v float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.d.Counters[key] != v {
		s.d.Counters[key] = v
		s.dirty = true
	}
}

// best keeps a maximum (or a minimum when lower is better).
func (s *achStore) best(key string, v float64, at time.Time, lowerBetter bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.d.Best[key]
	if ok && (lowerBetter && v >= cur || !lowerBetter && v <= cur) {
		return false
	}
	s.d.Best[key] = v
	s.d.BestAt[key] = at
	s.dirty = true
	return true
}

// ----------------------------------------------------------------------------
// Engine side

// unlockAch unlocks and announces an achievement (silent during backfill).
func (e *Engine) unlockAch(id string, at time.Time, announce bool) {
	def, before, after, ok := e.ach.unlock(id, at)
	if !ok {
		return
	}
	_ = e.ach.save()
	e.refreshLevel()
	if !announce {
		return
	}
	logx.Infof("achievements", "unlocked %s", id)
	e.emit(Event{Type: "achievement", Level: "success", Notify: true,
		title: i18n.Tf("Achievement unlocked: %s", "Pencapaian terbuka: %s", def.Title),
		msg:   i18n.Tf("%s  +%d XP", "%s  +%d XP", def.Desc, def.XP),
		Data:  map[string]any{"id": def.ID, "tier": def.Tier, "icon": def.Icon, "xp": def.XP, "title": def.Title.String(), "level": after}})
	if after.Level > before.Level {
		e.emit(Event{Type: "level", Level: "success", Notify: true,
			title: i18n.Tf("Level %d — %s", "Level %d — %s", after.Level, rankOf(after.Level)),
			msg:   i18n.T("New rank reached. Keep exploring!", "Pangkat baru tercapai. Terus jelajahi!"),
			Data:  after})
	}
}

func (e *Engine) refreshLevel() {
	e.ach.mu.Lock()
	li := levelOf(e.ach.xpLocked(), len(e.ach.d.Unlocked))
	e.ach.mu.Unlock()
	e.updateSnap(func(s *Snapshot) { s.Level = li })
}

// achieveCount increments a counter and unlocks count-based achievements.
func (e *Engine) achieveCount(key string, n int) {
	if e.ach == nil {
		return
	}
	v := e.ach.add(key, float64(n))
	switch key {
	case "sms_in":
		e.unlockAch("sms_in", time.Time{}, true)
	case "sms_out":
		e.unlockAch("sms_out", time.Time{}, true)
	case "operator_query":
		e.unlockAch("operator_query", time.Time{}, true)
	case "ai_questions":
		e.unlockAch("ai_first", time.Time{}, true)
	case "recoveries":
		e.unlockAch("auto_recover", time.Time{}, true)
		if v >= 10 {
			e.unlockAch("recover_10", time.Time{}, true)
		}
	case "speedtests":
		e.unlockAch("speed_first", time.Time{}, true)
		if v >= 5 {
			e.unlockAch("speed_5x", time.Time{}, true)
		}
	case "slot_switch":
		e.unlockAch("slot_switch", time.Time{}, true)
	case "quizzes":
		e.unlockAch("quiz_first", time.Time{}, true)
	case "quiz_perfect":
		e.unlockAch("quiz_perfect", time.Time{}, true)
		if v >= 10 {
			e.unlockAch("quiz_10", time.Time{}, true)
		}
	}
	_ = e.ach.save()
}

// AchieveAI records Smart AI usage: a question asked and discovery progress.
func (e *Engine) AchieveAI(discovered, total int, newQuestion bool) {
	if newQuestion {
		e.achieveCount("ai_questions", 1)
	}
	e.ach.setCounter("ai_discovered", float64(discovered))
	pct := 0.0
	if total > 0 {
		pct = math.Floor(float64(discovered) * 100 / float64(total))
	}
	e.ach.setCounter("ai_discovered_pct", pct)
	if discovered >= 25 {
		e.unlockAch("ai_25", time.Time{}, true)
	}
	if total > 0 && discovered >= total {
		e.unlockAch("ai_all", time.Time{}, true)
	}
	_ = e.ach.save()
}

// GlossaryCount is how much of the glossary is learned: its words and,
// apart from them, the AT commands.
type GlossaryCount struct{ Words, AllWords, Commands, AllCommands int }

// AchieveGlossary records the glossary terms learned in Smart AI.
func (e *Engine) AchieveGlossary(c GlossaryCount) {
	percent := func(part, whole int) float64 {
		if whole <= 0 {
			return 0
		}
		return math.Floor(float64(part) * 100 / float64(whole))
	}
	learned := c.Words + c.Commands
	e.ach.setCounter("ai_glossary", float64(learned))
	e.ach.setCounter("ai_glossary_pct", percent(c.Words, c.AllWords))
	e.ach.setCounter("ai_commands", float64(c.Commands))
	e.ach.setCounter("ai_commands_pct", percent(c.Commands, c.AllCommands))
	if learned >= 10 {
		e.unlockAch("gloss_10", time.Time{}, true)
	}
	if learned >= 50 {
		e.unlockAch("gloss_50", time.Time{}, true)
	}
	if c.AllWords > 0 && c.Words >= c.AllWords {
		e.unlockAch("gloss_all", time.Time{}, true)
	}
	if c.Commands >= 10 {
		e.unlockAch("at_10", time.Time{}, true)
	}
	if c.AllCommands > 0 && c.Commands >= c.AllCommands {
		e.unlockAch("at_all", time.Time{}, true)
	}
	_ = e.ach.save()
}

// AchieveQuiz records a word quiz played to the end.
func (e *Engine) AchieveQuiz(perfect bool) {
	e.achieveCount("quizzes", 1)
	if perfect {
		e.achieveCount("quiz_perfect", 1)
	}
}

func (e *Engine) onStateForAchievements(st State) {
	if e.ach == nil || st != StateConnected {
		return
	}
	e.unlockAch("first_link", time.Time{}, true)
	if h := time.Now().Hour(); h >= 2 && h < 4 {
		e.unlockAch("night_owl", time.Time{}, true)
	}
}

func slicesReverse[T any](s []T) {
	for i, j := 0, len(s)-1; i < j; i, j = i+1, j-1 {
		s[i], s[j] = s[j], s[i]
	}
}

func is5G(sig modem.Signal) bool {
	return sig.NR != nil || strings.Contains(strings.ToUpper(sig.Tech), "5G")
}

func (e *Engine) onSignalForAchievements(sig modem.Signal) {
	if e.ach == nil {
		return
	}
	if sig.Score <= 0 {
		e.ach.steady(0)
		return
	}
	now := time.Now()
	// a record needs a measured signal strength: while the radio restarts the
	// modem may know some values and not yet the others
	measured := sig.Serving != nil && (sig.Serving.RSRP != nil || sig.Serving.RSCP != nil) || sig.NR != nil && sig.NR.RSRP != nil
	score := 0
	if measured {
		score = sig.Score
	}
	if score = e.ach.steady(score); score > 0 && e.ach.best("best_signal", float64(score), now, false) {
		if score >= 75 {
			e.unlockAch("signal_75", now, true)
		}
		if score >= 90 {
			e.unlockAch("signal_90", now, true)
		}
	}
	if is5G(sig) {
		e.unlockAch("five_g", now, true)
		if strings.Contains(strings.ToUpper(sig.Tech), "SA") && !strings.Contains(strings.ToUpper(sig.Tech), "NSA") {
			e.unlockAch("five_g_sa", now, true)
		}
	}
	if n := len(sig.CA); n > 0 {
		if e.ach.best("best_carriers", float64(n), now, false) {
			if n >= 2 {
				e.unlockAch("carrier_agg", now, true)
			}
			if n >= 3 {
				e.unlockAch("carrier_agg3", now, true)
			}
		}
	}
}

func (e *Engine) onSpeedTestForAchievements(r SpeedResult) {
	if e.ach == nil || r.Error != "" || r.DownMbps <= 0 {
		return
	}
	e.achieveCount("speedtests", 1)
	e.ach.best("best_up", r.UpMbps, r.Time, false)
	if e.ach.best("best_down", r.DownMbps, r.Time, false) {
		for _, t := range []struct {
			id string
			v  float64
		}{{"speed_50", 50}, {"speed_100", 100}, {"speed_300", 300}} {
			if r.DownMbps >= t.v {
				e.unlockAch(t.id, r.Time, true)
			}
		}
	}
	if r.PingMs > 0 {
		e.ach.best("best_ping", r.PingMs, r.Time, true)
		if r.PingMs <= 30 {
			e.unlockAch("ping_30", r.Time, true)
		}
	}
	_ = e.ach.save()
}

// checkUsageAchievements evaluates data/day/session achievements (called
// periodically from the persist loop).
func (e *Engine) checkUsageAchievements(announce bool) {
	if e.ach == nil {
		return
	}
	rec := e.usage.Records()
	gb := float64(rec.Total.Total()) / (1 << 30)
	e.ach.setCounter("total_gb", math.Floor(gb*100)/100)
	e.ach.setCounter("active_days", float64(rec.ActiveDays))
	e.ach.best("longest_session", rec.LongestSessionS, rec.LongestSessionAt, false)
	hours := rec.LongestSessionS / 3600
	if s, ok := e.usage.CurrentSession(); ok {
		if h := time.Since(s.Start).Hours(); h > hours {
			hours = h
		}
	}
	e.ach.setCounter("session_hours", math.Floor(hours*10)/10)
	for _, t := range []struct {
		id string
		v  float64
	}{{"data_1g", 1}, {"data_10g", 10}, {"data_100g", 100}, {"data_1t", 1024}} {
		if gb >= t.v {
			e.unlockAch(t.id, time.Time{}, announce)
		}
	}
	for _, t := range []struct {
		id string
		v  int
	}{{"days_7", 7}, {"days_30", 30}, {"days_100", 100}} {
		if rec.ActiveDays >= t.v {
			e.unlockAch(t.id, time.Time{}, announce)
		}
	}
	if hours >= 24 {
		e.unlockAch("uptime_24h", time.Time{}, announce)
	}
	if hours >= 168 {
		e.unlockAch("uptime_7d", time.Time{}, announce)
	}
	cfg := e.cfg.Get()
	if cfg.Plan.Enabled && (cfg.Plan.LimitBytes > 0 || cfg.Plan.DailyLimitBytes > 0) {
		e.unlockAch("plan_set", time.Time{}, announce)
	}
	if len(cfg.Schedules) > 0 {
		e.unlockAch("scheduler", time.Time{}, announce)
	}
	if s := e.Snapshot(); s.ESIM != nil && s.ESIM.Active != "" {
		e.unlockAch("esim_profile", time.Time{}, announce)
	}
	_ = e.ach.save()
}

// backfillAchievements unlocks what the existing history already proves,
// with the original dates, without notifications. Runs once.
func (e *Engine) backfillAchievements() {
	if e.ach == nil {
		return
	}
	e.ach.mu.Lock()
	done := e.ach.d.Backfill
	e.ach.mu.Unlock()
	if done {
		e.refreshLevel()
		return
	}
	rec := e.usage.Records()
	if !rec.FirstSession.IsZero() {
		e.unlockAch("first_link", rec.FirstSession, false)
		e.ach.best("longest_session", rec.LongestSessionS, rec.LongestSessionAt, false)
	}
	// speed tests (the store returns newest first; walk oldest first so the
	// unlock dates are the dates the goals were first met)
	tests := e.stats.speedTests(0)
	slicesReverse(tests)
	n := 0
	for _, r := range tests {
		if r.Error != "" || r.DownMbps <= 0 {
			continue
		}
		n++
		if n == 1 {
			e.unlockAch("speed_first", r.Time, false)
		}
		if n == 5 {
			e.unlockAch("speed_5x", r.Time, false)
		}
		e.ach.best("best_up", r.UpMbps, r.Time, false)
		if e.ach.best("best_down", r.DownMbps, r.Time, false) {
			for _, t := range []struct {
				id string
				v  float64
			}{{"speed_50", 50}, {"speed_100", 100}, {"speed_300", 300}} {
				if r.DownMbps >= t.v {
					e.unlockAch(t.id, r.Time, false)
				}
			}
		}
		if r.PingMs > 0 {
			e.ach.best("best_ping", r.PingMs, r.Time, true)
			if r.PingMs <= 30 {
				e.unlockAch("ping_30", r.Time, false)
			}
		}
	}
	e.ach.setCounter("speedtests", float64(n))
	// recoveries
	nr := 0
	recs := e.stats.recoveries(0)
	slicesReverse(recs)
	for _, r := range recs {
		if r.OK {
			nr++
			if nr == 1 {
				e.unlockAch("auto_recover", r.Time, false)
			}
			if nr == 10 {
				e.unlockAch("recover_10", r.Time, false)
			}
		}
	}
	e.ach.setCounter("recoveries", float64(nr))
	// signal history
	e.stats.mu.Lock()
	pts := append(append([]SignalPoint(nil), e.stats.d.SignalHour...), e.stats.d.SignalMin...)
	e.stats.mu.Unlock()
	for _, p := range pts {
		t := time.Unix(p.T, 0)
		if e.ach.best("best_signal", float64(p.Score), t, false) {
			if p.Score >= 75 {
				e.unlockAch("signal_75", t, false)
			}
			if p.Score >= 90 {
				e.unlockAch("signal_90", t, false)
			}
		}
		if strings.Contains(strings.ToUpper(p.Tech), "5G") {
			e.unlockAch("five_g", t, false)
		}
	}
	// messages
	in, out := 0, 0
	var firstIn, firstOut time.Time
	for _, it := range e.sms.list("", 0) {
		switch it.Box {
		case BoxInbox:
			in++
			if firstIn.IsZero() || it.Time.Before(firstIn) {
				firstIn = it.Time
			}
		case BoxSent:
			out++
			if firstOut.IsZero() || it.Time.Before(firstOut) {
				firstOut = it.Time
			}
		}
	}
	if in > 0 {
		e.unlockAch("sms_in", firstIn, false)
	}
	if out > 0 {
		e.unlockAch("sms_out", firstOut, false)
	}
	e.ach.setCounter("sms_in", float64(in))
	e.ach.setCounter("sms_out", float64(out))
	e.checkUsageAchievements(false)
	e.ach.mu.Lock()
	e.ach.d.Backfill = true
	e.ach.dirty = true
	e.ach.mu.Unlock()
	_ = e.ach.save()
	e.refreshLevel()
}

// Achievements returns the catalog with progress, the timeline and records.
func (e *Engine) Achievements() AchievementsView {
	e.checkUsageAchievements(true)
	s := e.ach
	s.mu.Lock()
	defer s.mu.Unlock()
	v := AchievementsView{Level: levelOf(s.xpLocked(), len(s.d.Unlocked))}
	metric := func(k string) float64 {
		if x, ok := s.d.Counters[k]; ok {
			return x
		}
		return s.d.Best[k]
	}
	for _, d := range achCatalog {
		a := Achievement{ID: d.ID, Group: d.Group, Tier: d.Tier, XP: d.XP, Icon: d.Icon, Title: d.Title.String(),
			Desc: d.Desc.String(), Secret: d.Secret, Goal: d.Goal, Unit: d.Unit}
		if t, ok := s.d.Unlocked[d.ID]; ok {
			a.Unlocked, a.UnlockedAt, a.Progress = true, t, 1
			a.Value = d.Goal
			if d.Metric != "" {
				a.Value = math.Max(metric(d.Metric), d.Goal)
			}
		} else if d.Metric != "" && d.Goal > 0 {
			a.Value = metric(d.Metric)
			a.Progress = math.Min(a.Value/d.Goal, 0.99)
		}
		if a.Secret && !a.Unlocked {
			a.Title, a.Desc = "???", i18n.S("Secret achievement — keep using the modem to reveal it.", "Pencapaian rahasia — terus pakai modem untuk membukanya.")
		}
		v.Achievements = append(v.Achievements, a)
	}
	for i := len(s.d.Timeline) - 1; i >= 0 && len(v.Timeline) < 200; i-- {
		r := s.d.Timeline[i]
		t := TimelineEntry{Time: r.Time, Kind: r.Kind, Icon: r.Icon, Title: r.Title.String(), Detail: r.Detail.String()}
		if d := achByID[r.Ref]; d != nil {
			t.Tier, t.XP = d.Tier, d.XP
		}
		v.Timeline = append(v.Timeline, t)
	}
	rec := AchRecords{
		BestSignal: int(s.d.Best["best_signal"]), BestSignalAt: s.d.BestAt["best_signal"],
		BestDownMbps: s.d.Best["best_down"], BestDownAt: s.d.BestAt["best_down"], BestUpMbps: s.d.Best["best_up"],
		BestPingMs: s.d.Best["best_ping"], BestCarriers: int(s.d.Best["best_carriers"]),
		LongestSessionS: s.d.Best["longest_session"], LongestSessionAt: s.d.BestAt["longest_session"],
		SpeedTests: int(s.d.Counters["speedtests"]), Recoveries: int(s.d.Counters["recoveries"]),
		SMSIn: int(s.d.Counters["sms_in"]), SMSOut: int(s.d.Counters["sms_out"]), AIQuestions: int(s.d.Counters["ai_questions"]),
		Since: s.d.Since,
	}
	ur := e.usage.Records()
	rec.BestDay, rec.BestDayBytes, rec.TotalBytes, rec.ActiveDays, rec.Sessions = ur.BestDay, ur.BestDayBytes, ur.Total.Total(), ur.ActiveDays, ur.Sessions
	if !ur.Since.IsZero() && ur.Since.Before(rec.Since) {
		rec.Since = ur.Since
	}
	v.Records = rec
	return v
}
