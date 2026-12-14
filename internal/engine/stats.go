package engine

import (
	"errors"
	"math"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/logx"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/modem"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/store"
)

// SignalPoint is a (possibly averaged) signal sample.
type SignalPoint struct {
	T      int64    `json:"t"` // unix seconds
	Score  int      `json:"score"`
	RSRP   *float64 `json:"rsrp,omitempty"`
	RSRQ   *float64 `json:"rsrq,omitempty"`
	SINR   *float64 `json:"sinr,omitempty"`
	NRRSRP *float64 `json:"nrRsrp,omitempty"`
	NRSINR *float64 `json:"nrSinr,omitempty"`
	Temp   *float64 `json:"temp,omitempty"`
	Tech   string   `json:"tech,omitempty"`
}

// RatePoint is a throughput sample in bytes per second.
type RatePoint struct {
	T      int64   `json:"t"`
	Rx     float64 `json:"rx"`
	Tx     float64 `json:"tx"`
	PeakRx float64 `json:"peakRx,omitempty"`
	PeakTx float64 `json:"peakTx,omitempty"`
}

// LatencyPoint aggregates watchdog probes.
type LatencyPoint struct {
	T    int64   `json:"t"`
	Ms   float64 `json:"ms"`   // median-ish latency of successful probes (0 = none)
	Loss float64 `json:"loss"` // share of failed checks 0..1
}

// CellChange records a serving cell / carrier change.
type CellChange struct {
	Time   time.Time `json:"time"`
	Tech   string    `json:"tech"`
	Band   string    `json:"band"`
	PCI    int       `json:"pci"`
	ARFCN  int       `json:"arfcn"`
	ENB    int64     `json:"enb,omitempty"`
	CellID int64     `json:"cellId,omitempty"`
	CA     string    `json:"ca,omitempty"`
	RSRP   *float64  `json:"rsrp,omitempty"`
}

// RecoveryRecord is one watchdog recovery attempt.
type RecoveryRecord struct {
	Time   time.Time `json:"time"`
	Action i18n.Text `json:"action"`
	OK     bool      `json:"ok"`
}

type statsData struct {
	SignalMin  []SignalPoint    `json:"signalMin"`
	SignalHour []SignalPoint    `json:"signalHour"`
	RateMin    []RatePoint      `json:"rateMin"`
	RateHour   []RatePoint      `json:"rateHour"`
	LatMin     []LatencyPoint   `json:"latencyMin"`
	LatHour    []LatencyPoint   `json:"latencyHour"`
	Cells      []CellChange     `json:"cells"`
	Recoveries []RecoveryRecord `json:"recoveries"`
	SpeedTests []SpeedResult    `json:"speedTests"`
}

const (
	keepMinutes = 48 * 60
	keepHours   = 60 * 24
	keepLiveSig = 400 // ~20 min at 3 s
	keepLiveRt  = 600 // 10 min at 1 s
	keepCells   = 300
	keepRecov   = 200
	keepSpeed   = 100
)

type avgAcc struct {
	sum float64
	n   int
}

func (a *avgAcc) add(v *float64) {
	if v != nil && !math.IsNaN(*v) {
		a.sum += *v
		a.n++
	}
}

func (a avgAcc) val() *float64 {
	if a.n == 0 {
		return nil
	}
	v := math.Round(a.sum/float64(a.n)*10) / 10
	return &v
}

type sigAcc struct {
	bucket                                 int64
	score                                  avgAcc
	rsrp, rsrq, sinr, nrRsrp, nrSinr, temp avgAcc
	tech                                   map[string]int
}

func (a *sigAcc) add(p SignalPoint) {
	s := float64(p.Score)
	a.score.add(&s)
	a.rsrp.add(p.RSRP)
	a.rsrq.add(p.RSRQ)
	a.sinr.add(p.SINR)
	a.nrRsrp.add(p.NRRSRP)
	a.nrSinr.add(p.NRSINR)
	a.temp.add(p.Temp)
	if p.Tech != "" {
		if a.tech == nil {
			a.tech = map[string]int{}
		}
		a.tech[p.Tech]++
	}
}

func (a *sigAcc) point() (SignalPoint, bool) {
	if a.score.n == 0 {
		return SignalPoint{}, false
	}
	p := SignalPoint{T: a.bucket, RSRP: a.rsrp.val(), RSRQ: a.rsrq.val(), SINR: a.sinr.val(),
		NRRSRP: a.nrRsrp.val(), NRSINR: a.nrSinr.val(), Temp: a.temp.val()}
	if v := a.score.val(); v != nil {
		p.Score = int(math.Round(*v))
	}
	best := 0
	for t, n := range a.tech {
		if n > best {
			best, p.Tech = n, t
		}
	}
	return p, true
}

type rateAcc struct {
	bucket         int64
	rx, tx         float64
	n              int
	peakRx, peakTx float64
}

func (a *rateAcc) add(rx, tx float64) {
	a.rx += rx
	a.tx += tx
	a.n++
	a.peakRx = math.Max(a.peakRx, rx)
	a.peakTx = math.Max(a.peakTx, tx)
}

func (a *rateAcc) point() (RatePoint, bool) {
	if a.n == 0 {
		return RatePoint{}, false
	}
	return RatePoint{T: a.bucket, Rx: math.Round(a.rx / float64(a.n)), Tx: math.Round(a.tx / float64(a.n)),
		PeakRx: math.Round(a.peakRx), PeakTx: math.Round(a.peakTx)}, true
}

type latAcc struct {
	bucket    int64
	sum       float64
	ok, total int
}

func (a *latAcc) add(ms float64, ok bool) {
	a.total++
	if ok {
		a.ok++
		a.sum += ms
	}
}

func (a *latAcc) point() (LatencyPoint, bool) {
	if a.total == 0 {
		return LatencyPoint{}, false
	}
	p := LatencyPoint{T: a.bucket, Loss: math.Round(float64(a.total-a.ok)/float64(a.total)*1000) / 1000}
	if a.ok > 0 {
		p.Ms = math.Round(a.sum/float64(a.ok)*10) / 10
	}
	return p, true
}

type statsStore struct {
	mu   sync.Mutex
	path string
	d    statsData

	sigMin, sigHour   sigAcc
	rateMin, rateHour rateAcc
	latMin, latHour   latAcc

	liveSig  []SignalPoint
	liveRate []RatePoint
	lastCell string
	dirty    bool

	removed []int64 // minutes taken out by correct() when the file was opened
}

func openStatsStore(path string) *statsStore {
	s := &statsStore{path: path}
	if err := store.Load(path, &s.d); err != nil && !errors.Is(err, os.ErrNotExist) {
		logx.Warnf("stats", "statistics unreadable, starting fresh: %v", err)
		s.d = statsData{}
	}
	s.removed = s.correct()
	if n := len(s.d.Cells); n > 0 {
		c := s.d.Cells[n-1]
		s.lastCell = cellKey(c.Tech, c.Band, c.PCI, c.ARFCN)
	}
	return s
}

// impossible reports a stored point with a value no radio can measure.
func (p SignalPoint) impossible() bool {
	out := func(v *float64, lo, hi float64) bool { return v != nil && (*v < lo || *v > hi) }
	return out(p.RSRP, -157, -20) || out(p.RSRQ, -44, 20) || out(p.SINR, -23, 40) || out(p.NRRSRP, -157, -20) || out(p.NRSINR, -24, 40)
}

// correct repairs history written up to version 2026.12.5, which stored the
// modem's placeholders as if they were measured: a SINR of 4096 dB and the
// technology 2G, both sent right after the radio restarts. Such minutes are
// removed, the hours they spoiled are averaged again from the minutes that
// remain, and the label comes from the band that served. It returns the
// minutes that held no measurement.
func (s *statsStore) correct() (removed []int64) {
	var minutes []SignalPoint
	spoiled := map[int64]bool{}
	for _, p := range s.d.SignalMin {
		if p.impossible() {
			removed = append(removed, p.T)
			spoiled[p.T-p.T%3600] = true
			continue
		}
		minutes = append(minutes, p)
	}
	var hours []SignalPoint
	for _, h := range s.d.SignalHour {
		if !spoiled[h.T] && !h.impossible() {
			hours = append(hours, h)
			continue
		}
		s.dirty = true
		if h.impossible() { // its minutes may be gone already: none of them counts
			for m := h.T; m < h.T+3600; m += 60 {
				removed = append(removed, m)
			}
		}
		a := sigAcc{bucket: h.T}
		for _, p := range minutes {
			if p.T >= h.T && p.T < h.T+3600 {
				a.add(p)
			}
		}
		if p, ok := a.point(); ok {
			hours = append(hours, p)
		}
	}
	if len(removed) > 0 {
		s.d.SignalMin, s.d.SignalHour, s.dirty = minutes, hours, true
	}
	for _, pts := range [][]SignalPoint{s.d.SignalMin, s.d.SignalHour} {
		for i := range pts {
			if pts[i].Tech == "2G" {
				pts[i].Tech, s.dirty = "", true
			}
		}
	}
	for i := range s.d.Cells {
		c := &s.d.Cells[i]
		if c.Tech != "2G" {
			continue
		}
		switch s.dirty = true; {
		case strings.HasPrefix(c.Band, "n"):
			c.Tech = "5G"
		case strings.Contains(c.CA, " + "):
			c.Tech = "4G+"
		default:
			c.Tech = "4G"
		}
	}
	return removed
}

// techDuring returns the technology that served longest between two times,
// according to the cell history ("" = nothing recorded).
func (s *statsStore) techDuring(from, to time.Time) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	served := map[string]time.Duration{}
	for i, c := range s.d.Cells {
		start, end := c.Time, to
		if i+1 < len(s.d.Cells) && s.d.Cells[i+1].Time.Before(to) {
			end = s.d.Cells[i+1].Time
		}
		if start.Before(from) {
			start = from
		}
		if d := end.Sub(start); d > 0 {
			served[c.Tech] += d
		}
	}
	best := ""
	for t, d := range served {
		if best == "" || d > served[best] {
			best = t
		}
	}
	return best
}

func cellKey(tech, band string, pci, arfcn int) string {
	return tech + "|" + band + "|" + itoa(pci) + "|" + itoa(arfcn)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func trimTail[T any](s []T, n int) []T {
	if len(s) > n {
		return append([]T(nil), s[len(s)-n:]...)
	}
	return s
}

func signalPoint(sig modem.Signal, t time.Time) SignalPoint {
	p := SignalPoint{T: t.Unix(), Score: sig.Score, Tech: sig.Tech, Temp: sig.Temperature}
	if c := sig.Serving; c != nil {
		p.RSRP, p.RSRQ, p.SINR = c.RSRP, c.RSRQ, c.SINR
		if c.RAT == "UMTS" {
			p.RSRP, p.RSRQ = c.RSCP, c.ECNO
		}
	}
	if sig.NR != nil {
		p.NRRSRP, p.NRSINR = sig.NR.RSRP, sig.NR.SINR
	}
	return p
}

func (s *statsStore) addSignal(sig modem.Signal) {
	if sig.Score <= 0 && sig.Serving == nil {
		return
	}
	now := time.Now()
	p := signalPoint(sig, now)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.liveSig = append(s.liveSig, p)
	if len(s.liveSig) > keepLiveSig*2 {
		s.liveSig = trimTail(s.liveSig, keepLiveSig)
	}
	minute, hour := now.Truncate(time.Minute).Unix(), now.Truncate(time.Hour).Unix()
	if s.sigMin.bucket != minute {
		if pt, ok := s.sigMin.point(); ok {
			s.d.SignalMin = trimTail(append(s.d.SignalMin, pt), keepMinutes)
			s.dirty = true
		}
		s.sigMin = sigAcc{bucket: minute}
	}
	if s.sigHour.bucket != hour {
		if pt, ok := s.sigHour.point(); ok {
			s.d.SignalHour = trimTail(append(s.d.SignalHour, pt), keepHours)
			s.dirty = true
		}
		s.sigHour = sigAcc{bucket: hour}
	}
	s.sigMin.add(p)
	s.sigHour.add(p)

	if c := sig.Serving; c != nil && c.PCI > 0 {
		k := cellKey(sig.Tech, c.Band, c.PCI, c.ARFCN)
		if k != s.lastCell {
			s.lastCell = k
			s.d.Cells = trimTail(append(s.d.Cells, CellChange{Time: now, Tech: sig.Tech, Band: c.Band, PCI: c.PCI,
				ARFCN: c.ARFCN, ENB: c.ENB, CellID: c.CellID, CA: sig.CABands, RSRP: c.RSRP}), keepCells)
			s.dirty = true
		}
	}
}

func (s *statsStore) addRate(rx, tx float64, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.liveRate = append(s.liveRate, RatePoint{T: now.Unix(), Rx: math.Round(rx), Tx: math.Round(tx)})
	if len(s.liveRate) > keepLiveRt*2 {
		s.liveRate = trimTail(s.liveRate, keepLiveRt)
	}
	minute, hour := now.Truncate(time.Minute).Unix(), now.Truncate(time.Hour).Unix()
	if s.rateMin.bucket != minute {
		if pt, ok := s.rateMin.point(); ok {
			s.d.RateMin = trimTail(append(s.d.RateMin, pt), keepMinutes)
			s.dirty = true
		}
		s.rateMin = rateAcc{bucket: minute}
	}
	if s.rateHour.bucket != hour {
		if pt, ok := s.rateHour.point(); ok {
			s.d.RateHour = trimTail(append(s.d.RateHour, pt), keepHours)
			s.dirty = true
		}
		s.rateHour = rateAcc{bucket: hour}
	}
	s.rateMin.add(rx, tx)
	s.rateHour.add(rx, tx)
}

func (s *statsStore) addLatency(ms float64, ok bool) {
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	minute, hour := now.Truncate(time.Minute).Unix(), now.Truncate(time.Hour).Unix()
	if s.latMin.bucket != minute {
		if pt, ok := s.latMin.point(); ok {
			s.d.LatMin = trimTail(append(s.d.LatMin, pt), keepMinutes)
			s.dirty = true
		}
		s.latMin = latAcc{bucket: minute}
	}
	if s.latHour.bucket != hour {
		if pt, ok := s.latHour.point(); ok {
			s.d.LatHour = trimTail(append(s.d.LatHour, pt), keepHours)
			s.dirty = true
		}
		s.latHour = latAcc{bucket: hour}
	}
	s.latMin.add(ms, ok)
	s.latHour.add(ms, ok)
}

func (s *statsStore) addRecovery(action i18n.Text, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.d.Recoveries = trimTail(append(s.d.Recoveries, RecoveryRecord{Time: time.Now(), Action: action, OK: ok}), keepRecov)
	s.dirty = true
}

func (s *statsStore) addSpeedTest(r SpeedResult) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.d.SpeedTests = trimTail(append(s.d.SpeedTests, r), keepSpeed)
	s.dirty = true
}

func (s *statsStore) save() error {
	s.mu.Lock()
	if !s.dirty {
		s.mu.Unlock()
		return nil
	}
	d := statsData{
		SignalMin: append([]SignalPoint(nil), s.d.SignalMin...), SignalHour: append([]SignalPoint(nil), s.d.SignalHour...),
		RateMin: append([]RatePoint(nil), s.d.RateMin...), RateHour: append([]RatePoint(nil), s.d.RateHour...),
		LatMin: append([]LatencyPoint(nil), s.d.LatMin...), LatHour: append([]LatencyPoint(nil), s.d.LatHour...),
		Cells: append([]CellChange(nil), s.d.Cells...), Recoveries: append([]RecoveryRecord(nil), s.d.Recoveries...),
		SpeedTests: append([]SpeedResult(nil), s.d.SpeedTests...),
	}
	s.dirty = false
	s.mu.Unlock()
	if err := store.Save(s.path, d); err != nil {
		s.mu.Lock()
		s.dirty = true
		s.mu.Unlock()
		return err
	}
	return nil
}

// History is a time series bundle for the monitor charts.
type History struct {
	Range      string         `json:"range"`
	Resolution string         `json:"resolution"` // raw | minute | hour
	Signal     []SignalPoint  `json:"signal"`
	Rate       []RatePoint    `json:"rate"`
	Latency    []LatencyPoint `json:"latency"`
}

func since[T any](pts []T, from int64, ts func(T) int64) []T {
	out := []T{}
	for _, p := range pts {
		if ts(p) >= from {
			out = append(out, p)
		}
	}
	return out
}

// history returns series for a range: live (≈10 min raw), 1h/6h/24h/48h
// (minute averages) or 7d/30d/60d (hour averages).
func (s *statsStore) history(rng string) History {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	h := History{Range: rng}
	sigT := func(p SignalPoint) int64 { return p.T }
	rateT := func(p RatePoint) int64 { return p.T }
	latT := func(p LatencyPoint) int64 { return p.T }
	switch rng {
	case "live":
		from := now.Add(-10 * time.Minute).Unix()
		h.Resolution = "raw"
		h.Signal = since(s.liveSig, from, sigT)
		h.Rate = since(s.liveRate, from, rateT)
		h.Latency = since(s.d.LatMin, now.Add(-time.Hour).Unix(), latT)
		if p, ok := s.latMin.point(); ok {
			h.Latency = append(h.Latency, p)
		}
	case "7d", "30d", "60d":
		days := map[string]int{"7d": 7, "30d": 30, "60d": 60}[rng]
		from := now.Add(-time.Duration(days) * 24 * time.Hour).Unix()
		h.Resolution = "hour"
		h.Signal = since(s.d.SignalHour, from, sigT)
		h.Rate = since(s.d.RateHour, from, rateT)
		h.Latency = since(s.d.LatHour, from, latT)
		if p, ok := s.sigHour.point(); ok {
			h.Signal = append(h.Signal, p)
		}
		if p, ok := s.rateHour.point(); ok {
			h.Rate = append(h.Rate, p)
		}
		if p, ok := s.latHour.point(); ok {
			h.Latency = append(h.Latency, p)
		}
	default:
		dur := map[string]time.Duration{"1h": time.Hour, "6h": 6 * time.Hour, "24h": 24 * time.Hour, "48h": 48 * time.Hour}[rng]
		if dur == 0 {
			rng, dur = "1h", time.Hour
			h.Range = rng
		}
		from := now.Add(-dur).Unix()
		h.Resolution = "minute"
		h.Signal = since(s.d.SignalMin, from, sigT)
		h.Rate = since(s.d.RateMin, from, rateT)
		h.Latency = since(s.d.LatMin, from, latT)
		if p, ok := s.sigMin.point(); ok {
			h.Signal = append(h.Signal, p)
		}
		if p, ok := s.rateMin.point(); ok {
			h.Rate = append(h.Rate, p)
		}
		if p, ok := s.latMin.point(); ok {
			h.Latency = append(h.Latency, p)
		}
	}
	return h
}

func lastN[T any](s []T, n int) []T {
	if n <= 0 || n > len(s) {
		n = len(s)
	}
	out := make([]T, n)
	for i := 0; i < n; i++ { // newest first
		out[i] = s[len(s)-1-i]
	}
	return out
}

func (s *statsStore) cells(n int) []CellChange {
	s.mu.Lock()
	defer s.mu.Unlock()
	return lastN(s.d.Cells, n)
}

func (s *statsStore) recoveries(n int) []RecoveryRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	return lastN(s.d.Recoveries, n)
}

func (s *statsStore) speedTests(n int) []SpeedResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	return lastN(s.d.SpeedTests, n)
}

func (s *statsStore) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.d = statsData{}
	s.sigMin, s.sigHour = sigAcc{}, sigAcc{}
	s.rateMin, s.rateHour = rateAcc{}, rateAcc{}
	s.latMin, s.latHour = latAcc{}, latAcc{}
	s.liveSig, s.liveRate, s.lastCell = nil, nil, ""
	s.dirty = true
}

// ----------------------------------------------------------------------------
// Engine accessors

// History returns monitor time series.
func (e *Engine) History(rng string) History { return e.stats.history(rng) }

// CellLog returns recent serving cell changes (newest first).
func (e *Engine) CellLog(n int) []CellChange { return e.stats.cells(n) }

// RecoveryLog returns recent recovery attempts (newest first).
func (e *Engine) RecoveryLog(n int) []RecoveryRecord { return e.stats.recoveries(n) }

// SpeedTests returns recent speed test results (newest first).
func (e *Engine) SpeedTests(n int) []SpeedResult {
	out := e.stats.speedTests(n)
	for i := range out {
		out[i] = out[i].localized()
	}
	return out
}

// ResetStatistics clears monitor history (usage accounting is separate).
func (e *Engine) ResetStatistics() error {
	e.stats.reset()
	return e.stats.save()
}
