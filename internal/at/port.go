// Package at implements a serialized AT command channel for the Fibocom FM350
// "USB MD AT" control port, including unsolicited result code (URC) dispatch,
// echo filtering and two-phase commands (SMS "> " prompt).
package at

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"sync"
	"syscall"
	"time"

	"go.bug.st/serial"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

// Errors returned by the AT channel (messages follow the active language).
var (
	ErrTimeout  = i18n.NewError("the modem is not responding (timeout)", "modem tidak merespons (timeout)")
	ErrClosed   = i18n.NewError("the AT port is closed", "port AT tertutup")
	ErrPortBusy = i18n.NewError("the AT port is in use by another application", "port AT sedang dipakai aplikasi lain")
	ErrNotFound = i18n.NewError("the AT port was not found", "port AT tidak ditemukan")
)

// Response is the result of one AT command.
type Response struct {
	Command  string        `json:"command"`
	Lines    []string      `json:"lines"`
	Final    string        `json:"final"`
	OK       bool          `json:"ok"`
	Duration time.Duration `json:"durationNs"`
}

// Text joins the intermediate lines.
func (r *Response) Text() string {
	if r == nil {
		return ""
	}
	return strings.Join(r.Lines, "\n")
}

// Raw returns lines plus final result, as a terminal would show it.
func (r *Response) Raw() string {
	if r == nil {
		return ""
	}
	parts := append(append([]string{}, r.Lines...), r.Final)
	return strings.Join(parts, "\n")
}

// Error describes a modem-side error result (ERROR / +CME ERROR / +CMS ERROR).
type Error struct {
	Command string
	Final   string
}

func (e *Error) Error() string { return fmt.Sprintf("%s → %s", e.Command, e.Final) }

// Code returns the numeric CME/CMS code when present, else -1.
func (e *Error) Code() int {
	_, rest, ok := strings.Cut(e.Final, ":")
	if !ok {
		return -1
	}
	var n int
	if _, err := fmt.Sscanf(strings.TrimSpace(rest), "%d", &n); err == nil {
		return n
	}
	return -1
}

// Detail returns the text after "ERROR:" (verbose CMEE=2 message or number).
func (e *Error) Detail() string {
	_, rest, ok := strings.Cut(e.Final, ":")
	if !ok {
		return e.Final
	}
	return strings.TrimSpace(rest)
}

// Err converts a non-OK response into an *Error.
func (r *Response) Err() error {
	if r == nil {
		return ErrTimeout
	}
	if r.OK {
		return nil
	}
	return &Error{Command: r.Command, Final: r.Final}
}

// Transport abstracts the byte stream (real serial port or simulator).
type Transport interface {
	Read(p []byte) (int, error) // returns (0, nil) on read timeout
	Write(p []byte) (int, error)
	Close() error
}

// LogFunc receives traffic: dir is "-->" or "<--".
type LogFunc func(dir, text string)

// Port is a thread-safe AT command channel.
type Port struct {
	Name string

	tr        Transport
	cmdMu     sync.Mutex // serializes commands
	curMu     sync.Mutex
	cur       chan string // receives lines while a command is active
	curPrefix string      // "+XXX:" when the active command is a query/test of XXX
	needSync  bool        // a command timed out; resynchronize before the next one
	urcMu     sync.RWMutex
	urcFns    []func(string)
	urcQ      chan string // ordered URC delivery
	logFn     LogFunc

	// multi-line URC assembly (read loop only)
	pendURC   string
	pendLines int
	expectPDU bool

	closeOnce sync.Once
	closed    chan struct{}
	errMu     sync.Mutex
	readErr   error

	lastActivity time.Time
	actMu        sync.Mutex
}

// OpenSerial opens a COM port (e.g. "COM9") at 115200 8N1 with DTR/RTS asserted.
func OpenSerial(name string, logFn LogFunc) (*Port, error) {
	sp, err := serial.Open(name, &serial.Mode{
		BaudRate:          115200,
		DataBits:          8,
		Parity:            serial.NoParity,
		StopBits:          serial.OneStopBit,
		InitialStatusBits: &serial.ModemOutputBits{DTR: true, RTS: true},
	})
	if err != nil {
		return nil, classifyOpenError(err)
	}
	if err := sp.SetReadTimeout(150 * time.Millisecond); err != nil {
		sp.Close()
		return nil, err
	}
	_ = sp.ResetInputBuffer()
	_ = sp.ResetOutputBuffer()
	return New(name, sp, logFn), nil
}

// Windows error codes returned by CreateFile on a COM port that another
// process holds: the serial library maps only ERROR_ACCESS_DENIED, while the
// MediaTek usb2ser driver answers ERROR_BUSY ("The requested resource is in
// use") and some drivers ERROR_SHARING_VIOLATION.
const (
	errAccessDenied     = syscall.Errno(5)
	errSharingViolation = syscall.Errno(32)
	errBusy             = syscall.Errno(170)
	errFileNotFound     = syscall.Errno(2)
	errPathNotFound     = syscall.Errno(3)
)

// classifyOpenError turns a port open failure into ErrPortBusy / ErrNotFound
// when it means that, so a port held by another program is never reported
// as a missing modem.
func classifyOpenError(err error) error {
	var pe *serial.PortError
	if errors.As(err, &pe) {
		switch pe.Code() {
		case serial.PortBusy:
			return ErrPortBusy
		case serial.PortNotFound:
			return ErrNotFound
		}
	}
	var en syscall.Errno
	if errors.As(err, &en) {
		switch en {
		case errAccessDenied, errSharingViolation, errBusy:
			return ErrPortBusy
		case errFileNotFound, errPathNotFound:
			return ErrNotFound
		}
	}
	s := strings.ToLower(err.Error())
	if strings.Contains(s, "in use") || strings.Contains(s, "access is denied") || strings.Contains(s, "being used by another process") {
		return ErrPortBusy
	}
	return err
}

// New wraps an arbitrary transport.
func New(name string, tr Transport, logFn LogFunc) *Port {
	p := &Port{Name: name, tr: tr, logFn: logFn, closed: make(chan struct{}), urcQ: make(chan string, 512)}
	go p.readLoop()
	go p.urcLoop()
	return p
}

// SetLogger replaces the traffic logger (nil disables).
func (p *Port) SetLogger(fn LogFunc) { p.logFn = fn }

// urcLoop delivers URCs in arrival order. Handlers must not block for long.
func (p *Port) urcLoop() {
	for {
		select {
		case <-p.closed:
			return
		case line := <-p.urcQ:
			p.urcMu.RLock()
			fns := append([]func(string){}, p.urcFns...)
			p.urcMu.RUnlock()
			for _, fn := range fns {
				func() {
					defer func() { _ = recover() }()
					fn(line)
				}()
			}
		}
	}
}

func (p *Port) emitURC(line string) {
	select {
	case p.urcQ <- line:
	default:
		p.log("!!", "URC queue full, dropped: "+line)
	}
}

// OnURC registers a handler for unsolicited lines. Handlers are called
// sequentially in arrival order on the URC goroutine; multi-line URCs (a
// +CUSD string spanning lines, +CMT/+CDS followed by their PDU) are joined
// with "\n" into one call.
func (p *Port) OnURC(fn func(line string)) {
	p.urcMu.Lock()
	p.urcFns = append(p.urcFns, fn)
	p.urcMu.Unlock()
}

// Closed reports a channel closed when the port stops (closed or I/O failure).
func (p *Port) Closed() <-chan struct{} { return p.closed }

// Err returns the read error that terminated the port, if any.
func (p *Port) Err() error {
	p.errMu.Lock()
	defer p.errMu.Unlock()
	return p.readErr
}

// LastActivity returns when data was last received.
func (p *Port) LastActivity() time.Time {
	p.actMu.Lock()
	defer p.actMu.Unlock()
	return p.lastActivity
}

// Close shuts down the port.
func (p *Port) Close() error {
	var err error
	p.closeOnce.Do(func() {
		close(p.closed)
		err = p.tr.Close()
	})
	return err
}

func (p *Port) fail(err error) {
	p.errMu.Lock()
	if p.readErr == nil {
		p.readErr = err
	}
	p.errMu.Unlock()
	p.Close()
}

func (p *Port) isClosed() bool {
	select {
	case <-p.closed:
		return true
	default:
		return false
	}
}

func (p *Port) log(dir, text string) {
	if fn := p.logFn; fn != nil {
		fn(dir, text)
	}
}

func (p *Port) readLoop() {
	buf := make([]byte, 4096)
	var acc []byte
	for {
		n, err := p.tr.Read(buf)
		if err != nil {
			if !p.isClosed() {
				p.fail(err)
			}
			return
		}
		if p.isClosed() {
			return
		}
		if n == 0 {
			if t := bytes.TrimSpace(acc); len(t) == 1 && t[0] == '>' {
				acc = acc[:0]
				p.onLine(">")
			}
			continue
		}
		p.actMu.Lock()
		p.lastActivity = time.Now()
		p.actMu.Unlock()
		acc = append(acc, buf[:n]...)
		for {
			idx := bytes.IndexAny(acc, "\r\n")
			if idx < 0 {
				break
			}
			line := strings.TrimSpace(string(acc[:idx]))
			acc = acc[idx+1:]
			if line != "" {
				p.onLine(line)
			}
		}
		if t := bytes.TrimSpace(acc); len(t) == 1 && t[0] == '>' {
			acc = acc[:0]
			p.onLine(">")
		}
		if len(acc) > 64*1024 { // garbage protection
			acc = acc[:0]
		}
	}
}

// alwaysURC lists prefixes that are never part of a command response.
var alwaysURC = []string{"+CMTI:", "+CDSI:", "+CMT:", "+CDS:", "RING", "+CRING:", "+CUSD:", "+CGEV:", "+CIEV:", "+PBREADY", "+GTSIMEVENT", "+ESIMS", "+CPIN READY"}

func isAlwaysURC(line string) bool {
	u := strings.ToUpper(line)
	for _, pfx := range alwaysURC {
		if strings.HasPrefix(u, pfx) {
			return true
		}
	}
	return false
}

// queryPrefix returns "+XXX:" for query/test commands ("AT+XXX?", "AT+XXX=?"),
// whose responses must reach the command even when +XXX is normally a URC
// (e.g. "AT+ESIMS?" → "+ESIMS: 1", "AT+CUSD=?" → "+CUSD: (0-2)").
func queryPrefix(cmd string) string {
	u := strings.ToUpper(strings.TrimSpace(cmd))
	if !strings.HasPrefix(u, "AT+") || !strings.HasSuffix(u, "?") {
		return ""
	}
	name := strings.TrimSuffix(strings.TrimSuffix(u[2:], "?"), "=")
	if name == "" || strings.ContainsAny(name, "=,\" ") {
		return ""
	}
	return name + ":"
}

func (p *Port) onLine(line string) {
	p.log("<--", line)

	// continuation of a multi-line URC
	if p.expectPDU {
		p.expectPDU = false
		p.emitURC(p.pendURC + "\n" + line)
		p.pendURC = ""
		return
	}
	if p.pendURC != "" {
		p.pendURC += "\n" + line
		p.pendLines++
		if strings.Count(p.pendURC, `"`)%2 == 0 || p.pendLines > 40 || len(p.pendURC) > 8192 {
			p.emitURC(p.pendURC)
			p.pendURC, p.pendLines = "", 0
		}
		return
	}

	p.curMu.Lock()
	cur, qp := p.cur, p.curPrefix
	p.curMu.Unlock()
	if cur != nil && (!isAlwaysURC(line) || (qp != "" && strings.HasPrefix(strings.ToUpper(normPrefix(line)), qp))) {
		select {
		case cur <- line:
		default: // response flood; drop
		}
		return
	}

	up := strings.ToUpper(line)
	switch {
	case strings.HasPrefix(up, "+CUSD:") && strings.Count(line, `"`)%2 == 1:
		p.pendURC, p.pendLines = line, 0
		return
	case (strings.HasPrefix(up, "+CMT:") || strings.HasPrefix(up, "+CDS:")) && isPDUHeader(line):
		p.pendURC, p.expectPDU = line, true
		return
	}
	p.emitURC(line)
}

// isPDUHeader reports a PDU-mode +CMT/+CDS header ("+CMT: ,24" / "+CDS: 25"),
// whose PDU follows on the next line.
func isPDUHeader(line string) bool {
	_, rest, ok := strings.Cut(line, ":")
	if !ok {
		return false
	}
	f := strings.Split(rest, ",")
	_, isNum := Int(f[len(f)-1])
	return isNum
}

// IsFinal reports whether a line terminates a command response.
func IsFinal(line string) (final bool, ok bool) {
	u := strings.ToUpper(strings.TrimSpace(line))
	switch {
	case u == "OK":
		return true, true
	case u == "ERROR", strings.HasPrefix(u, "+CME ERROR"), strings.HasPrefix(u, "+CMS ERROR"),
		u == "NO CARRIER", u == "NO DIALTONE", u == "BUSY", u == "NO ANSWER", u == "ABORTED", u == "COMMAND NOT SUPPORT":
		return true, false
	}
	return false, false
}

// Send executes one AT command and waits for its final result.
func (p *Port) Send(cmd string, timeout time.Duration) (*Response, error) {
	return p.exec(cmd, "", timeout)
}

// SendPrompt executes a two-phase command: it waits for the "> " prompt, then
// sends payload terminated by Ctrl-Z (used by AT+CMGS).
func (p *Port) SendPrompt(cmd, payload string, timeout time.Duration) (*Response, error) {
	return p.exec(cmd, payload, timeout)
}

func (p *Port) exec(cmd, payload string, timeout time.Duration) (*Response, error) {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	p.cmdMu.Lock()
	defer p.cmdMu.Unlock()
	if p.isClosed() {
		return nil, ErrClosed
	}
	if p.needSync {
		p.resyncLocked()
	}
	resp, err := p.execLocked(cmd, payload, timeout)
	if errors.Is(err, ErrTimeout) {
		p.needSync = true
	}
	return resp, err
}

// resyncLocked realigns command/response pairing after a timeout: a late
// final result of the timed-out command must not be taken as the result of
// the next command. It sends "AT" until a clean OK arrives and then swallows
// one more stray final result if it follows shortly.
func (p *Port) resyncLocked() {
	time.Sleep(200 * time.Millisecond)
	for i := 0; i < 4; i++ {
		r, err := p.execLocked("AT", "", 1500*time.Millisecond)
		if err != nil || r == nil || !r.OK {
			if errors.Is(err, ErrClosed) {
				return
			}
			continue
		}
		lines := make(chan string, 64)
		p.curMu.Lock()
		p.cur, p.curPrefix = lines, ""
		p.curMu.Unlock()
		t := time.NewTimer(250 * time.Millisecond)
		stray := false
	drain:
		for {
			select {
			case l := <-lines:
				if f, _ := IsFinal(l); f {
					stray = true
				}
			case <-t.C:
				break drain
			}
		}
		t.Stop()
		p.curMu.Lock()
		p.cur = nil
		p.curMu.Unlock()
		if !stray {
			p.needSync = false
			return
		}
	}
	p.needSync = false
}

func (p *Port) execLocked(cmd, payload string, timeout time.Duration) (*Response, error) {
	lines := make(chan string, 1024)
	p.curMu.Lock()
	p.cur = lines
	p.curPrefix = queryPrefix(cmd)
	p.curMu.Unlock()
	defer func() {
		p.curMu.Lock()
		p.cur = nil
		p.curPrefix = ""
		p.curMu.Unlock()
	}()

	start := time.Now()
	p.log("-->", cmd)
	if _, err := p.tr.Write([]byte(cmd + "\r")); err != nil {
		p.fail(err)
		return nil, err
	}

	resp := &Response{Command: cmd}
	echo := strings.ToUpper(strings.TrimSpace(cmd))
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	promptSent := payload == ""

	for {
		select {
		case <-p.closed:
			return nil, ErrClosed
		case <-deadline.C:
			resp.Duration = time.Since(start)
			if !promptSent {
				// abort the pending prompt so the modem leaves text-entry mode
				_, _ = p.tr.Write([]byte{0x1B})
			}
			return resp, ErrTimeout
		case line := <-lines:
			if strings.ToUpper(line) == echo {
				continue // command echo (ATE1)
			}
			if line == ">" && !promptSent {
				promptSent = true
				p.log("-->", payload+"<Ctrl-Z>")
				if _, err := p.tr.Write(append([]byte(payload), 0x1A)); err != nil {
					p.fail(err)
					return nil, err
				}
				continue
			}
			if final, ok := IsFinal(line); final {
				resp.Final = line
				resp.OK = ok
				resp.Duration = time.Since(start)
				return resp, nil
			}
			resp.Lines = append(resp.Lines, line)
		}
	}
}
