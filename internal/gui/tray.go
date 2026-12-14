package gui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/appinfo"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/iconart"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/logx"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/setup"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/usage"
)

const trayMutex = `Local\FM350Dashboard.Tray`

// TrayAutostart reports the per-user tray autostart preference (default on).
func TrayAutostart() bool { return setup.TrayAutostart() }

// SetTrayAutostart stores the per-user preference.
func SetTrayAutostart(on bool) error { return setup.SetTrayAutostart(on) }

// snapLite is the part of the service snapshot the tray needs.
type snapLite struct {
	Lang      string `json:"lang"`
	State     string `json:"state"`
	StateText string `json:"stateText"`
	Progress  string `json:"progress"`
	RadioOn   bool   `json:"radioOn"`
	UnreadSMS int    `json:"unreadSms"`
	LastError string `json:"lastError"`
	Signal    struct {
		Tech     string `json:"tech"`
		Operator string `json:"operator"`
		Score    int    `json:"score"`
	} `json:"signal"`
	Operator struct {
		Serving string `json:"serving"`
		Home    string `json:"home"`
	} `json:"operator"`
	Usage struct {
		UsedCounted int64   `json:"usedCounted"`
		Limit       int64   `json:"limit"`
		Percent     float64 `json:"percent"`
		Blocked     bool    `json:"blocked"`
	} `json:"usage"`
	Rate struct {
		Rx float64 `json:"rxBps"`
		Tx float64 `json:"txBps"`
	} `json:"rate"`
	Net struct {
		Internet bool `json:"internet"`
	} `json:"net"`
}

type eventLite struct {
	Type    string          `json:"type"`
	Level   string          `json:"level"`
	Title   string          `json:"title"`
	Message string          `json:"message"`
	Notify  bool            `json:"notify"`
	Data    json.RawMessage `json:"data"`
}

type notifyCfg struct {
	Connection bool `json:"connection"`
	SMS        bool `json:"sms"`
	Quota      bool `json:"quota"`
	Signal     bool `json:"signal"`
	Recovery   bool `json:"recovery"`
	Temp       bool `json:"temperature"`
}

type balloon struct {
	title, text string
	level       string
	page        string
}

// Tray is the notification-area process.
type Tray struct {
	hwnd   windows.HWND
	client *Client

	mu       sync.Mutex
	online   bool
	snap     snapLite
	notify   notifyCfg
	pending  []balloon
	lastPage string // page to open when a balloon is clicked

	icon       windows.Handle
	iconKey    string
	added      bool
	taskbarMsg uint32
	lastOpen   time.Time
	lastTip    string
	ctx        context.Context
	cancel     context.CancelFunc
}

var trayInstance *Tray

// RunTray runs the tray until the user exits it or the session ends.
func RunTray(autostart bool) int {
	if autostart && !TrayAutostart() {
		return 0
	}
	release, ok := singleInstance(trayMutex)
	if !ok {
		return 0
	}
	defer release()
	runtime.LockOSThread()
	setDPIAware()
	_ = os.MkdirAll(appinfo.UserDataDir(), 0o755)
	_ = logx.Init(appinfo.UserDataDir()+`\tray.log`, false)
	t := &Tray{client: NewClient(), notify: notifyCfg{Connection: true, SMS: true, Quota: true, Recovery: true, Temp: true}}
	t.ctx, t.cancel = context.WithCancel(context.Background())
	trayInstance = t
	if err := t.create(); err != nil {
		logx.Errorf("tray", "creating the tray icon: %v", err)
		return 1
	}
	go t.streamLoop()
	t.messageLoop()
	t.cancel()
	t.removeIcon()
	logx.Close()
	return 0
}

func trayWndProc(hwnd windows.HWND, m uint32, wp, lp uintptr) uintptr {
	t := trayInstance
	if t == nil {
		r, _, _ := pDefWindowProcW.Call(uintptr(hwnd), uintptr(m), wp, lp)
		return r
	}
	switch m {
	case wmTrayCallback:
		switch uint32(lp & 0xFFFF) {
		case ninSelect, ninKeySelect, wmLButtonUp, wmLButtonDblClk:
			t.openDashboard("")
		case wmContextMenu, wmRButtonUp:
			t.showMenu()
		case ninBalloonUserClick:
			t.mu.Lock()
			page := t.lastPage
			t.mu.Unlock()
			t.openDashboard(page)
		}
		return 0
	case wmTrayRefresh:
		t.refresh()
		return 0
	case wmTrayNotify:
		t.flushBalloons()
		return 0
	case wmCommand:
		t.command(int(wp & 0xFFFF))
		return 0
	case wmClose:
		pDestroyWindow.Call(uintptr(hwnd))
		return 0
	case wmEndSession:
		if wp != 0 {
			t.removeIcon()
		}
		return 0
	case wmDestroy:
		t.removeIcon()
		pPostQuitMessage.Call(0)
		return 0
	}
	if t.taskbarMsg != 0 && m == t.taskbarMsg {
		// Explorer restarted: the icon must be added again
		t.added = false
		t.iconKey = ""
		t.refresh()
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(uintptr(hwnd), uintptr(m), wp, lp)
	return r
}

func (t *Tray) create() error {
	inst := moduleHandle()
	wc := wndClassEx{
		Size:      uint32(unsafe.Sizeof(wndClassEx{})),
		WndProc:   windows.NewCallback(trayWndProc),
		Instance:  inst,
		ClassName: utf16(appinfo.TrayWindowClass),
	}
	if r, _, e := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return e
	}
	h, _, e := pCreateWindowExW.Call(0, uintptr(unsafe.Pointer(utf16(appinfo.TrayWindowClass))), uintptr(unsafe.Pointer(utf16(appinfo.ProductName))),
		0, 0, 0, 0, 0, 0, 0, uintptr(inst), 0)
	if h == 0 {
		return e
	}
	t.hwnd = windows.HWND(h)
	r, _, _ := pRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(utf16("TaskbarCreated"))))
	t.taskbarMsg = uint32(r)
	t.refresh()
	return nil
}

func (t *Tray) messageLoop() {
	var m msg
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// ----------------------------------------------------------------------------
// Icon & tooltip

func signalLevel(score int) int {
	switch {
	case score <= 0:
		return 0
	case score < 25:
		return 1
	case score < 50:
		return 2
	case score < 75:
		return 3
	}
	return 4
}

func (t *Tray) visual() (state string, level int, badge bool, tip string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := t.snap
	level = signalLevel(s.Signal.Score)
	badge = s.UnreadSMS > 0
	lines := []string{appinfo.ProductName}
	if !t.online {
		return iconart.StateOffline, 0, false, appinfo.ProductName + "\n" + i18n.S("The service is not running — click to open", "Layanan tidak berjalan — klik untuk membuka")
	}
	switch s.State {
	case "connected":
		state = iconart.StateOK
		if !s.Net.Internet {
			state = iconart.StateBusy
		}
	case "connecting", "recovering", "initializing", "starting", "maintenance", "disconnecting":
		state = iconart.StateBusy
	case "disconnected":
		state = iconart.StateIdle
	default:
		state = iconart.StateError
	}
	status := s.StateText
	if s.Signal.Tech != "" && s.State == "connected" {
		op := s.Operator.Serving
		if op == "" {
			op = s.Signal.Operator
		}
		status += " • " + strings.TrimSpace(s.Signal.Tech+" "+op)
	}
	if s.Signal.Score > 0 {
		status += i18n.F(" • signal %d%%", " • sinyal %d%%", s.Signal.Score)
	}
	lines = append(lines, status)
	if s.State == "connected" {
		lines = append(lines, fmt.Sprintf("↓ %s  ↑ %s", rate(s.Rate.Rx), rate(s.Rate.Tx)))
	}
	if s.Usage.Limit > 0 {
		lines = append(lines, i18n.F("Data %s / %s (%.0f%%)", "Kuota %s / %s (%.0f%%)", usage.FormatBytes(s.Usage.UsedCounted), usage.FormatBytes(s.Usage.Limit), s.Usage.Percent))
	}
	if s.UnreadSMS > 0 {
		lines = append(lines, i18n.F("%d unread SMS", "%d SMS belum dibaca", s.UnreadSMS))
	}
	tip = strings.Join(lines, "\n")
	return
}

func rate(bps float64) string {
	switch {
	case bps >= 1e6:
		return i18n.Num(bps/1e6, 1).String() + " Mbps"
	case bps >= 1e3:
		return fmt.Sprintf("%.0f kbps", bps/1e3)
	}
	return fmt.Sprintf("%.0f bps", bps)
}

// refresh updates icon and tooltip (UI thread).
func (t *Tray) refresh() {
	state, level, badge, tip := t.visual()
	key := fmt.Sprintf("%s/%d/%v", state, level, badge)
	nid := notifyIconData{Wnd: t.hwnd, ID: 1, CallbackMessage: wmTrayCallback}
	nid.Size = uint32(unsafe.Sizeof(nid))
	if key != t.iconKey || !t.added {
		ic, err := hicon(iconart.TrayIcon(smallIconSize(), state, level, badge))
		if err == nil {
			old := t.icon
			t.icon, t.iconKey = ic, key
			defer destroyIcon(old)
		}
	}
	nid.Icon = t.icon
	copyUTF16(nid.Tip[:], tip)
	nid.Flags = nifMessage | nifIcon | nifTip | nifShowTip
	if !t.added {
		if r, _, _ := pShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid))); r != 0 {
			t.added = true
			nid.Version = niVersion4
			pShellNotifyIconW.Call(nimSetVersion, uintptr(unsafe.Pointer(&nid)))
		}
		t.lastTip = tip
		return
	}
	if tip == t.lastTip && key == t.iconKey && nid.Icon == t.icon {
		// nothing visible changed except possibly the icon handle
	}
	t.lastTip = tip
	pShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

func (t *Tray) removeIcon() {
	if !t.added {
		return
	}
	nid := notifyIconData{Wnd: t.hwnd, ID: 1}
	nid.Size = uint32(unsafe.Sizeof(nid))
	pShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
	t.added = false
}

// queueBalloon is safe from any goroutine.
func (t *Tray) queueBalloon(b balloon) {
	t.mu.Lock()
	t.pending = append(t.pending, b)
	if len(t.pending) > 5 {
		t.pending = t.pending[len(t.pending)-5:]
	}
	t.mu.Unlock()
	postMessage(t.hwnd, wmTrayNotify, 0, 0)
}

func (t *Tray) flushBalloons() {
	t.mu.Lock()
	list := t.pending
	t.pending = nil
	t.mu.Unlock()
	if len(list) == 0 || !t.added {
		return
	}
	// Windows shows one balloon at a time: show the most important / latest
	b := list[len(list)-1]
	if len(list) > 1 {
		for _, x := range list {
			if x.level == "error" {
				b = x
			}
		}
	}
	t.mu.Lock()
	t.lastPage = b.page
	t.mu.Unlock()
	nid := notifyIconData{Wnd: t.hwnd, ID: 1, Flags: nifInfo}
	nid.Size = uint32(unsafe.Sizeof(nid))
	copyUTF16(nid.InfoTitle[:], b.title)
	text := b.text
	if text == "" {
		text = " "
	}
	copyUTF16(nid.Info[:], text)
	flags := uint32(niifInfo)
	switch b.level {
	case "warn":
		flags = niifWarning
	case "error":
		flags = niifError
	}
	nid.InfoFlags = flags | niifQuiet
	pShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

// ----------------------------------------------------------------------------
// Service stream

func (t *Tray) streamLoop() {
	backoff := time.Second
	for t.ctx.Err() == nil {
		t.loadConfig()
		connected := false
		err := t.client.Stream(t.ctx, func(ev SSEEvent) {
			if !connected {
				connected = true
				backoff = time.Second
				t.setOnline(true)
			}
			switch ev.Name {
			case "snapshot":
				var s snapLite
				if json.Unmarshal(ev.Data, &s) == nil {
					// follow the dashboard's language and remember it for
					// the next start of the tray, window and setup
					if s.Lang != "" && s.Lang != i18n.Lang() {
						i18n.Set(s.Lang)
						_ = setup.SetUILang(s.Lang)
					}
					t.mu.Lock()
					t.snap = s
					t.mu.Unlock()
					postMessage(t.hwnd, wmTrayRefresh, 0, 0)
				}
			case "event":
				var e eventLite
				if json.Unmarshal(ev.Data, &e) == nil {
					t.onEvent(e)
				}
			}
		})
		if t.ctx.Err() != nil {
			return
		}
		if connected {
			logx.Infof("tray", "service stream interrupted: %v", err)
		}
		t.setOnline(false)
		select {
		case <-t.ctx.Done():
			return
		case <-time.After(backoff):
		}
		if backoff < 10*time.Second {
			backoff *= 2
		}
	}
}

func (t *Tray) setOnline(on bool) {
	t.mu.Lock()
	changed := t.online != on
	t.online = on
	t.mu.Unlock()
	if changed {
		postMessage(t.hwnd, wmTrayRefresh, 0, 0)
	}
}

func (t *Tray) loadConfig() {
	var cfg struct {
		Notify notifyCfg `json:"notify"`
	}
	ctx, cancel := context.WithTimeout(t.ctx, 5*time.Second)
	defer cancel()
	if err := t.client.Do(ctx, "GET", "api/config", nil, &cfg); err == nil {
		t.mu.Lock()
		t.notify = cfg.Notify
		t.mu.Unlock()
	}
}

var pageForType = map[string]string{
	"sms": "sms", "ussd": "sms", "quota": "usage", "signal": "signal", "temperature": "signal",
	"sim": "sim", "esim": "sim", "driver": "diagnostics", "recovery": "stats", "speedtest": "stats",
}

func (t *Tray) onEvent(e eventLite) {
	if e.Type == "config" {
		go t.loadConfig()
		return
	}
	if !e.Notify {
		return
	}
	t.mu.Lock()
	n := t.notify
	t.mu.Unlock()
	allowed := true
	switch e.Type {
	case "connect", "disconnect":
		allowed = n.Connection
	case "recovery":
		allowed = n.Recovery
	case "quota":
		allowed = n.Quota || e.Level == "error"
	case "signal":
		allowed = n.Signal
	case "temperature":
		allowed = n.Temp
	case "sms":
		allowed = n.SMS
	}
	if !allowed {
		return
	}
	t.queueBalloon(balloon{title: e.Title, text: e.Message, level: e.Level, page: pageForType[e.Type]})
}

// ----------------------------------------------------------------------------
// Menu

const (
	cmdOpen = 100 + iota
	cmdAI
	cmdConnect
	cmdDisconnect
	cmdReconnect
	cmdAirplane
	cmdSMS
	cmdSpeed
	cmdDiag
	cmdUsage
	cmdStartService
	cmdExit
)

func (t *Tray) showMenu() {
	t.mu.Lock()
	s, online := t.snap, t.online
	t.mu.Unlock()
	menu, _, _ := pCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer pDestroyMenu.Call(menu)
	add := func(flags uint32, id int, text string) {
		pAppendMenuW.Call(menu, uintptr(flags), uintptr(id), uintptr(unsafe.Pointer(utf16(text))))
	}
	sep := func() { pAppendMenuW.Call(menu, mfSeparator, 0, 0) }

	if online {
		status := s.StateText
		if s.State == "connected" && s.Signal.Tech != "" {
			status += " • " + s.Signal.Tech
		}
		if s.Signal.Score > 0 {
			status += i18n.F(" • signal %d%%", " • sinyal %d%%", s.Signal.Score)
		}
		add(mfGrayed, 0, status)
		if s.Usage.Limit > 0 {
			add(mfGrayed, 0, i18n.F("Data %s / %s", "Kuota %s / %s", usage.FormatBytes(s.Usage.UsedCounted), usage.FormatBytes(s.Usage.Limit)))
		}
	} else {
		add(mfGrayed, 0, i18n.S("The service is not running", "Layanan tidak berjalan"))
	}
	sep()
	add(mfString, cmdOpen, i18n.S("Open dashboard", "Buka Dasbor"))
	add(mfString, cmdAI, i18n.S("Ask Smart AI…", "Tanya Smart AI…"))
	sep()
	if online {
		switch s.State {
		case "connected", "connecting", "recovering":
			add(mfString, cmdDisconnect, i18n.S("Disconnect", "Putuskan koneksi"))
		default:
			flags := uint32(mfString)
			if s.State == "no_device" || s.State == "driver" || s.State == "sim_error" {
				flags |= mfGrayed
			}
			add(flags, cmdConnect, i18n.S("Connect", "Sambungkan"))
		}
		add(mfString, cmdReconnect, i18n.S("Reconnect", "Sambung ulang"))
		air := uint32(mfString)
		if !s.RadioOn && s.State != "no_device" {
			air |= mfChecked
		}
		add(air, cmdAirplane, i18n.S("Airplane mode", "Mode pesawat"))
		sep()
		smsText := "SMS"
		if s.UnreadSMS > 0 {
			smsText = i18n.F("SMS (%d unread)", "SMS (%d belum dibaca)", s.UnreadSMS)
		}
		add(mfString, cmdSMS, smsText)
		add(mfString, cmdUsage, i18n.S("Data usage", "Pemakaian kuota"))
		add(mfString, cmdSpeed, i18n.S("Speed test", "Uji kecepatan"))
		add(mfString, cmdDiag, i18n.S("Diagnose problems", "Diagnosa masalah"))
	} else {
		add(mfString, cmdStartService, i18n.S("Start the service", "Mulai layanan"))
	}
	sep()
	add(mfString, cmdExit, i18n.S("Close the tray icon", "Tutup ikon tray"))
	pSetMenuDefaultItem.Call(menu, cmdOpen, 0)

	var pt point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	pSetForegroundWindow.Call(uintptr(t.hwnd))
	cmd, _, _ := pTrackPopupMenu.Call(menu, tpmRightButton|tpmReturnCmd|tpmNoNotify|tpmBottomAlign, uintptr(pt.X), uintptr(pt.Y), 0, uintptr(t.hwnd), 0)
	postMessage(t.hwnd, wmNull, 0, 0)
	if cmd != 0 {
		t.command(int(cmd))
	}
}

func (t *Tray) command(id int) {
	switch id {
	case cmdOpen:
		t.openDashboard("")
	case cmdAI:
		t.openDashboard("ai")
	case cmdSMS:
		t.openDashboard("sms")
	case cmdUsage:
		t.openDashboard("usage")
	case cmdSpeed:
		t.openDashboard("stats")
	case cmdDiag:
		t.openDashboard("diagnostics")
	case cmdConnect:
		t.action("api/connect", nil, i18n.S("Could not connect", "Gagal menyambungkan"))
	case cmdDisconnect:
		t.action("api/disconnect", nil, i18n.S("Could not disconnect", "Gagal memutuskan"))
	case cmdReconnect:
		t.action("api/reconnect", nil, i18n.S("Could not reconnect", "Gagal menyambung ulang"))
	case cmdAirplane:
		t.mu.Lock()
		on := t.snap.RadioOn
		t.mu.Unlock()
		t.action("api/radio/airplane", map[string]bool{"on": on}, i18n.S("Airplane mode failed", "Mode pesawat gagal"))
	case cmdStartService:
		go func() {
			if err := setup.StartServiceAsUser(); err != nil {
				t.queueBalloon(balloon{title: i18n.S("The service could not start", "Layanan tidak dapat dimulai"),
					text: err.Error() + i18n.S(" — open the dashboard to reinstall.", " — buka dasbor untuk memasang ulang."), level: "error"})
			}
		}()
	case cmdExit:
		pDestroyWindow.Call(uintptr(t.hwnd))
	}
}

func (t *Tray) action(path string, body any, failTitle string) {
	go func() {
		ctx, cancel := context.WithTimeout(t.ctx, 4*time.Minute)
		defer cancel()
		if err := t.client.Do(ctx, "POST", path, body, nil); err != nil {
			t.queueBalloon(balloon{title: failTitle, text: err.Error(), level: "error"})
		}
	}()
}

// openDashboard focuses the dashboard window or starts it.
func (t *Tray) openDashboard(page string) {
	if time.Since(t.lastOpen) < 700*time.Millisecond {
		return
	}
	t.lastOpen = time.Now()
	OpenDashboard(page)
}

// OpenDashboard activates the existing dashboard window (navigating to page)
// or launches a new window process.
func OpenDashboard(page string) {
	if h := findWindow(windowClass, appinfo.ProductName); h != 0 {
		if page != "" {
			sendCopyData(h, copyNavigate, page)
		}
		activateWindow(h)
		return
	}
	args := []string{"--window"}
	if page != "" {
		args = append(args, "--page", page)
	}
	pAllowSetForegroundWindow.Call(uintptr(^uint32(0))) // ASFW_ANY
	cmd := exec.Command(appinfo.ExePath(), args...)
	if err := cmd.Start(); err != nil {
		logx.Errorf("tray", "opening the dashboard: %v", err)
		return
	}
	go func() { _ = cmd.Wait() }()
}

// EnsureTray starts the tray process for this session if it is not running.
func EnsureTray() {
	if !TrayAutostart() {
		return
	}
	if h, err := windows.OpenMutex(windows.SYNCHRONIZE, false, utf16(trayMutex)); err == nil {
		windows.CloseHandle(h)
		return // already running
	}
	exe := appinfo.InstalledExe()
	if _, err := os.Stat(exe); err != nil {
		exe = appinfo.ExePath()
	}
	cmd := exec.Command(exe, "--tray")
	if err := cmd.Start(); err == nil {
		go func() { _ = cmd.Wait() }()
	}
}
