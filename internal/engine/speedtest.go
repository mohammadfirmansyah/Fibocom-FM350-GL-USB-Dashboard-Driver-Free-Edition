package engine

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptrace"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/logx"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/netcfg"
)

// SpeedResult is one completed speed test.
type SpeedResult struct {
	Time         time.Time `json:"time"`
	Server       string    `json:"server"`
	DownMbps     float64   `json:"downMbps"`
	UpMbps       float64   `json:"upMbps"`
	PeakDownMbps float64   `json:"peakDownMbps"`
	PeakUpMbps   float64   `json:"peakUpMbps"`
	PingMs       float64   `json:"pingMs"`
	JitterMs     float64   `json:"jitterMs"`
	LoadedPingMs float64   `json:"loadedPingMs,omitempty"`
	BytesDown    int64     `json:"bytesDown"`
	BytesUp      int64     `json:"bytesUp"`
	Tech         string    `json:"tech"`
	Band         string    `json:"band"`
	CA           string    `json:"ca,omitempty"`
	Score        int       `json:"score"`
	Operator     string    `json:"operator"`
	Mode         string    `json:"mode"` // full | light
	Error        string    `json:"error,omitempty"`
	Note         string    `json:"note,omitempty"` // e.g. measured through Windows' path (VPN)
	// ErrorText and NoteText keep Error and Note in both languages; reads
	// re-render Error and Note from them in the active language.
	ErrorText i18n.Text `json:"errorText,omitzero"`
	NoteText  i18n.Text `json:"noteText,omitzero"`
}

func (r *SpeedResult) setError(t i18n.Text) { r.ErrorText, r.Error = t, t.String() }

func (r *SpeedResult) setNote(t i18n.Text) { r.NoteText, r.Note = t, t.String() }

// localized re-renders Error and Note in the active language.
func (r SpeedResult) localized() SpeedResult {
	if !r.ErrorText.IsZero() {
		r.Error = r.ErrorText.String()
	}
	if !r.NoteText.IsZero() {
		r.Note = r.NoteText.String()
	}
	return r
}

// SpeedProgress is the live state of a running test.
type SpeedProgress struct {
	Phase    string  `json:"phase"` // ping | download | upload | done | error
	Percent  int     `json:"percent"`
	Mbps     float64 `json:"mbps"`
	PingMs   float64 `json:"pingMs,omitempty"`
	DownMbps float64 `json:"downMbps,omitempty"`
	UpMbps   float64 `json:"upMbps,omitempty"`
	Server   string  `json:"server,omitempty"`
}

// ErrSpeedRunning is returned when a test is already running.
var ErrSpeedRunning = i18n.NewError("a speed test is already running", "uji kecepatan sedang berjalan")

const cfSpeed = "https://speed.cloudflare.com"

type speedPlan struct {
	downDur, upDur   time.Duration
	downCap, upCap   int64
	downConn, upConn int
}

var speedPlans = map[string]speedPlan{
	"full":  {downDur: 12 * time.Second, upDur: 10 * time.Second, downCap: 300 << 20, upCap: 80 << 20, downConn: 4, upConn: 3},
	"light": {downDur: 6 * time.Second, upDur: 5 * time.Second, downCap: 60 << 20, upCap: 20 << 20, downConn: 3, upConn: 2},
}

// SpeedTestEstimate returns the maximum data a test mode can use.
func SpeedTestEstimate(mode string) int64 {
	p, ok := speedPlans[mode]
	if !ok {
		p = speedPlans["full"]
	}
	return p.downCap + p.upCap
}

// SpeedTestCancel aborts a running test.
func (e *Engine) SpeedTestCancel() {
	e.speedMu.Lock()
	if e.speedCancel != nil {
		e.speedCancel()
	}
	e.speedMu.Unlock()
}

// SpeedTest measures latency, download and upload through the modem only
// (sockets are bound to the modem's IP, so Wi-Fi/Ethernet are never used).
func (e *Engine) SpeedTest(ctx context.Context, mode string) (SpeedResult, error) {
	plan, ok := speedPlans[mode]
	if !ok {
		mode, plan = "full", speedPlans["full"]
	}
	snap := e.Snapshot()
	if snap.State != StateConnected || snap.Net.IP == "" {
		return SpeedResult{}, i18n.Err("the modem is not connected to the internet yet", "modem belum terhubung ke internet")
	}
	if e.quotaBlocked() {
		return SpeedResult{}, ErrQuotaBlocked
	}
	if cfg := e.cfg.Get(); cfg.Plan.Enabled {
		if st := snap.Usage; st.Limit > 0 && st.Remaining < plan.downCap+plan.upCap {
			return SpeedResult{}, i18n.Errorf("the data left (%s) is not enough for a speed test (up to %s); choose the light mode or raise the limit",
				"sisa kuota (%s) tidak cukup untuk uji kecepatan (hingga %s); pilih mode ringan atau naikkan batas",
				humanBytes(max(st.Remaining, 0)), humanBytes(plan.downCap+plan.upCap))
		}
	}
	if !e.speedRunning.CompareAndSwap(false, true) {
		return SpeedResult{}, ErrSpeedRunning
	}
	defer e.speedRunning.Store(false)
	ctx, cancel := context.WithCancel(ctx)
	e.speedMu.Lock()
	e.speedCancel = cancel
	e.speedMu.Unlock()
	defer func() {
		cancel()
		e.speedMu.Lock()
		e.speedCancel = nil
		e.speedMu.Unlock()
	}()

	res := SpeedResult{Time: time.Now(), Mode: mode, Tech: snap.Signal.Tech, Score: snap.Signal.Score,
		Operator: nz(snap.Operator.Serving, snap.Signal.Operator), CA: snap.Signal.CABands}
	if snap.Signal.Serving != nil {
		res.Band = snap.Signal.Serving.Band
	}
	progress := func(p SpeedProgress) {
		pp := p
		e.updateSnap(func(s *Snapshot) { s.SpeedTest = &pp })
		e.emit(Event{Type: "speedtest_progress", Level: "info", title: i18n.Same(p.Phase), Data: p})
	}
	defer e.updateSnap(func(s *Snapshot) { s.SpeedTest = nil })

	bindIP := snap.Net.IP
	client := boundClient(bindIP, plan.downConn+2)
	defer func() { client.CloseIdleConnections() }()
	cfg := e.cfg.Get()
	custom := strings.HasPrefix(strings.ToLower(cfg.SpeedTestServer), "http")
	downURL := cfSpeed + "/__down?bytes=25000000"
	pingURL := cfSpeed + "/__down?bytes=0"
	if custom {
		downURL, pingURL = cfg.SpeedTestServer, cfg.SpeedTestServer
	}

	// 1) latency
	progress(SpeedProgress{Phase: "ping"})
	pings, server, err := measurePing(ctx, client, pingURL, 9, custom)
	if err != nil && ctx.Err() == nil && (netcfg.IsPolicyBlock(err) || vpnActive()) {
		// a VPN filter (e.g. Cloudflare WARP) or firewall forbids sockets
		// bound to the modem address, or drops their packets silently
		if routesViaModem(snap.Net.IfIndex) {
			logx.Infof("speedtest", "direct connection through the modem is blocked by a VPN/firewall; measuring through the Windows route (which uses the modem)")
			client.CloseIdleConnections()
			bindIP = ""
			client = boundClient(bindIP, plan.downConn+2)
			res.setNote(i18n.T("Measured through the Windows route (VPN active) because a direct test through the modem is blocked; the VPN lowers the result a little.", "Diukur lewat rute Windows (VPN aktif) karena uji langsung lewat modem diblokir; VPN sedikit menurunkan hasilnya."))
			pings, server, err = measurePing(ctx, client, pingURL, 9, custom)
		} else {
			err = i18n.Err("blocked by a VPN/firewall on this computer (e.g. Cloudflare WARP) while Windows uses another network: pause the VPN or make the modem the main route", "diblokir VPN/firewall di komputer ini (mis. Cloudflare WARP) dan Windows sedang memakai jaringan lain — matikan VPN sementara atau jadikan modem rute utama")
		}
	}
	if err != nil {
		err = i18n.Errorf("the test server cannot be reached through the modem: %w", "server uji tidak terjangkau melalui modem: %w", err)
		res.setError(i18n.ErrText(err))
		progress(SpeedProgress{Phase: "error"})
		return res, err
	}
	res.Server = server
	res.PingMs, res.JitterMs = pingStats(pings)
	progress(SpeedProgress{Phase: "ping", PingMs: res.PingMs, Server: server, Percent: 5})

	// 2) download (with loaded latency probes)
	loadedCtx, stopLoaded := context.WithCancel(ctx)
	loadedCh := make(chan []float64, 1)
	go func() {
		c2 := boundClient(bindIP, 1)
		defer c2.CloseIdleConnections()
		var v []float64
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-loadedCtx.Done():
				loadedCh <- v
				return
			case <-t.C:
				if ms, _, err := oneRTT(loadedCtx, c2, pingURL, custom); err == nil {
					v = append(v, ms)
				}
			}
		}
	}()
	down, peakDown, bytesDown, derr := e.transfer(ctx, client, plan.downDur, plan.downCap, plan.downConn, true, downURL, func(mbps float64, frac float64) {
		progress(SpeedProgress{Phase: "download", Mbps: mbps, PingMs: res.PingMs, Server: server, Percent: 5 + int(frac*50)})
	})
	stopLoaded()
	if lp := <-loadedCh; len(lp) > 0 {
		sort.Float64s(lp)
		res.LoadedPingMs = round1(lp[len(lp)/2])
	}
	res.DownMbps, res.PeakDownMbps, res.BytesDown = round1(down), round1(peakDown), bytesDown
	if derr != nil && ctx.Err() != nil {
		res.setError(i18n.T("cancelled", "dibatalkan"))
		progress(SpeedProgress{Phase: "error"})
		return res, i18n.Err("speed test cancelled", "uji kecepatan dibatalkan")
	}

	// 3) upload (Cloudflare only)
	if !custom {
		up, peakUp, bytesUp, uerr := e.transfer(ctx, client, plan.upDur, plan.upCap, plan.upConn, false, cfSpeed+"/__up", func(mbps float64, frac float64) {
			progress(SpeedProgress{Phase: "upload", Mbps: mbps, PingMs: res.PingMs, DownMbps: res.DownMbps, Server: server, Percent: 55 + int(frac*45)})
		})
		res.UpMbps, res.PeakUpMbps, res.BytesUp = round1(up), round1(peakUp), bytesUp
		if uerr != nil && ctx.Err() != nil {
			res.setError(i18n.T("cancelled", "dibatalkan"))
			progress(SpeedProgress{Phase: "error"})
			return res, i18n.Err("speed test cancelled", "uji kecepatan dibatalkan")
		}
	}
	if res.DownMbps == 0 && derr != nil {
		res.setError(i18n.ErrText(derr))
	}
	progress(SpeedProgress{Phase: "done", Percent: 100, PingMs: res.PingMs, DownMbps: res.DownMbps, UpMbps: res.UpMbps, Server: server})
	e.stats.addSpeedTest(res)
	_ = e.stats.save()
	e.onSpeedTestForAchievements(res)
	logx.Infof("speedtest", "↓ %.1f Mbps ↑ %.1f Mbps ping %.0f ms (%s, %s)", res.DownMbps, res.UpMbps, res.PingMs, res.Server, res.Tech)
	e.emit(Event{Type: "speedtest", Level: "success", title: i18n.T("Speed test finished", "Uji kecepatan selesai"),
		msg: i18n.Tf("Download %s Mbps • Upload %s Mbps • Ping %.0f ms", "Unduh %s Mbps • Unggah %s Mbps • Ping %.0f ms", i18n.Num(res.DownMbps, 1), i18n.Num(res.UpMbps, 1), res.PingMs), Data: res})
	return res, nil
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

func humanBytes(n int64) i18n.Text {
	switch {
	case n >= 1<<30:
		v := i18n.Num(float64(n)/(1<<30), 2)
		return i18n.T(v.EN+" GB", v.ID+" GB")
	case n >= 1<<20:
		return i18n.Same(fmt.Sprintf("%.0f MB", float64(n)/(1<<20)))
	case n >= 1<<10:
		return i18n.Same(fmt.Sprintf("%.0f KB", float64(n)/(1<<10)))
	}
	return i18n.Same(fmt.Sprintf("%d B", n))
}

// boundClient returns an HTTP client whose connections originate from ip
// (Windows' own routing when ip is empty).
func boundClient(ip string, conns int) *http.Client {
	d := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 15 * time.Second}
	if ip != "" {
		d.LocalAddr = &net.TCPAddr{IP: net.ParseIP(ip)}
	}
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			return d.DialContext(ctx, "tcp4", addr)
		},
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
		MaxIdleConnsPerHost:   conns,
		MaxConnsPerHost:       conns,
		DisableCompression:    true,
		ForceAttemptHTTP2:     false,
		TLSNextProto:          nil,
	}
	return &http.Client{Transport: tr}
}

func oneRTT(ctx context.Context, c *http.Client, url string, custom bool) (float64, http.Header, error) {
	method := http.MethodGet
	if custom {
		method = http.MethodHead
	}
	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return 0, nil, err
	}
	var wrote, first time.Time
	req = req.WithContext(httptrace.WithClientTrace(req.Context(), &httptrace.ClientTrace{
		WroteRequest:         func(httptrace.WroteRequestInfo) { wrote = time.Now() },
		GotFirstResponseByte: func() { first = time.Now() },
	}))
	resp, err := c.Do(req)
	if err != nil {
		return 0, nil, err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	resp.Body.Close()
	if resp.StatusCode >= 400 {
		return 0, nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if wrote.IsZero() || first.IsZero() {
		return 0, resp.Header, i18n.Err("the timing could not be measured", "waktu tidak terukur")
	}
	return float64(first.Sub(wrote).Microseconds()) / 1000, resp.Header, nil
}

func measurePing(ctx context.Context, c *http.Client, url string, n int, custom bool) ([]float64, string, error) {
	var out []float64
	server := "Cloudflare"
	if custom {
		server = hostOf(url)
	}
	var lastErr error
	for i := 0; i < n; i++ {
		ms, h, err := oneRTT(ctx, c, url, custom)
		if err != nil {
			lastErr = err
			if ctx.Err() != nil {
				return nil, server, ctx.Err()
			}
			continue
		}
		if i == 0 && h != nil && !custom {
			colo := h.Get("cf-meta-colo")
			if colo == "" {
				if ray := h.Get("cf-ray"); strings.Contains(ray, "-") {
					colo = ray[strings.LastIndex(ray, "-")+1:]
				}
			}
			if colo != "" {
				server = "Cloudflare " + strings.ToUpper(colo)
				if city := h.Get("cf-meta-city"); city != "" {
					server += " (" + city + ")"
				}
			}
		}
		if i > 0 || custom { // the first request includes the TLS handshake
			out = append(out, ms)
		}
	}
	if len(out) == 0 {
		if lastErr == nil {
			lastErr = i18n.Err("no answer", "tidak ada jawaban")
		}
		return nil, server, lastErr
	}
	return out, server, nil
}

func hostOf(u string) string {
	s := u
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	if i := strings.IndexAny(s, "/?"); i >= 0 {
		s = s[:i]
	}
	return s
}

func pingStats(v []float64) (median, jitter float64) {
	if len(v) == 0 {
		return 0, 0
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	median = s[len(s)/2]
	if len(v) > 1 {
		var sum float64
		for i := 1; i < len(v); i++ {
			sum += math.Abs(v[i] - v[i-1])
		}
		jitter = sum / float64(len(v)-1)
	}
	return round1(median), round1(jitter)
}

type countingReader struct {
	n      *atomic.Int64
	left   int64
	buf    []byte
	cancel <-chan struct{}
}

func (r *countingReader) Read(p []byte) (int, error) {
	select {
	case <-r.cancel:
		return 0, context.Canceled
	default:
	}
	if r.left <= 0 {
		return 0, io.EOF
	}
	n := len(p)
	if int64(n) > r.left {
		n = int(r.left)
	}
	if n > len(r.buf) {
		n = len(r.buf)
	}
	copy(p, r.buf[:n])
	r.left -= int64(n)
	r.n.Add(int64(n))
	return n, nil
}

// transfer runs parallel downloads (or uploads) until the duration or byte
// cap is reached and returns the steady-state and peak throughput in Mbps.
func (e *Engine) transfer(ctx context.Context, c *http.Client, dur time.Duration, capBytes int64, conns int, download bool,
	url string, report func(mbps, frac float64)) (avg, peak float64, total int64, err error) {
	ctx, cancel := context.WithTimeout(ctx, dur+5*time.Second)
	defer cancel()
	var n atomic.Int64
	var errMu sync.Mutex
	var firstE error
	setErr := func(err error) {
		errMu.Lock()
		if firstE == nil {
			firstE = err
		}
		errMu.Unlock()
	}
	payload := make([]byte, 256<<10)
	_, _ = rand.Read(payload)
	var wg sync.WaitGroup
	for i := 0; i < conns; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			buf := make([]byte, 64<<10)
			for ctx.Err() == nil && n.Load() < capBytes {
				var req *http.Request
				var rerr error
				if download {
					req, rerr = http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
				} else {
					size := int64(8 << 20)
					body := &countingReader{n: &n, left: size, buf: payload, cancel: ctx.Done()}
					req, rerr = http.NewRequestWithContext(ctx, http.MethodPost, url, body)
					if req != nil {
						req.ContentLength = size
						req.Header.Set("Content-Type", "application/octet-stream")
					}
				}
				if rerr != nil {
					setErr(rerr)
					return
				}
				resp, derr := c.Do(req)
				if derr != nil {
					if ctx.Err() == nil {
						setErr(derr)
						time.Sleep(300 * time.Millisecond)
					}
					continue
				}
				if download {
					for {
						k, rerr := resp.Body.Read(buf)
						n.Add(int64(k))
						if rerr != nil || ctx.Err() != nil || n.Load() >= capBytes {
							break
						}
					}
				} else {
					_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
				}
				resp.Body.Close()
			}
		}()
	}

	start := time.Now()
	warm := 1500 * time.Millisecond
	var warmBytes int64 = -1
	var warmAt time.Time
	last, lastT := int64(0), start
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	var windows []float64
loop:
	for {
		select {
		case <-ctx.Done():
			break loop
		case now := <-tick.C:
			cur := n.Load()
			el := now.Sub(start)
			inst := float64(cur-last) * 8 / now.Sub(lastT).Seconds() / 1e6
			last, lastT = cur, now
			windows = append(windows, inst)
			if warmBytes < 0 && el >= warm {
				warmBytes, warmAt = cur, now
			}
			frac := math.Min(1, math.Max(el.Seconds()/dur.Seconds(), float64(cur)/float64(capBytes)))
			// smooth the display over the last second
			disp := inst
			if k := len(windows); k >= 4 {
				disp = (windows[k-1] + windows[k-2] + windows[k-3] + windows[k-4]) / 4
			}
			report(round1(disp), frac)
			if el >= dur || cur >= capBytes {
				break loop
			}
		}
	}
	end := time.Now()
	total = n.Load()
	cancel()
	wg.Wait()
	switch {
	case warmBytes >= 0 && end.Sub(warmAt) > 500*time.Millisecond:
		avg = float64(total-warmBytes) * 8 / end.Sub(warmAt).Seconds() / 1e6
	case end.Sub(start) > 0:
		avg = float64(total) * 8 / end.Sub(start).Seconds() / 1e6
	}
	for i := 3; i < len(windows); i++ { // 1 s rolling peak
		v := (windows[i] + windows[i-1] + windows[i-2] + windows[i-3]) / 4
		peak = math.Max(peak, v)
	}
	peak = math.Max(peak, avg)
	if total == 0 {
		errMu.Lock()
		err = firstE
		errMu.Unlock()
		if err == nil {
			err = i18n.Err("no data was transferred", "tidak ada data yang ditransfer")
		}
	}
	return avg, peak, total, err
}
