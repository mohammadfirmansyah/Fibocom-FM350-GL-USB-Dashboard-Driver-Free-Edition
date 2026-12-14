package at

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// fakeModem is an in-memory transport answering scripted commands.
type fakeModem struct {
	mu      sync.Mutex
	out     []byte
	answers map[string]string
	closed  bool
}

func (f *fakeModem) Read(p []byte) (int, error) {
	for i := 0; i < 20; i++ {
		f.mu.Lock()
		if f.closed {
			f.mu.Unlock()
			return 0, io.EOF
		}
		if len(f.out) > 0 {
			n := copy(p, f.out)
			f.out = f.out[n:]
			f.mu.Unlock()
			return n, nil
		}
		f.mu.Unlock()
		time.Sleep(5 * time.Millisecond)
	}
	return 0, nil
}

func (f *fakeModem) Write(p []byte) (int, error) {
	cmd := strings.TrimSpace(string(p))
	f.mu.Lock()
	defer f.mu.Unlock()
	if a, ok := f.answers[cmd]; ok {
		f.out = append(f.out, []byte(a)...)
	} else {
		f.out = append(f.out, []byte("\r\nOK\r\n")...)
	}
	return len(p), nil
}

func (f *fakeModem) Close() error {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
	return nil
}

func (f *fakeModem) push(s string) {
	f.mu.Lock()
	f.out = append(f.out, []byte(s)...)
	f.mu.Unlock()
}

func TestQueryPrefixRouting(t *testing.T) {
	fm := &fakeModem{answers: map[string]string{
		"AT+ESIMS?":      "\r\n+ESIMS: 1\r\n\r\nOK\r\n",
		"AT+CUSD=?":      "\r\n+CUSD: (0-2)\r\n\r\nOK\r\n",
		"AT+CCHO=\"A0\"": "\r\n2\r\n\r\nOK\r\n",
	}}
	p := New("fake", fm, nil)
	defer p.Close()
	var urcs []string
	var mu sync.Mutex
	p.OnURC(func(l string) { mu.Lock(); urcs = append(urcs, l); mu.Unlock() })

	r, err := p.Send("AT+ESIMS?", time.Second)
	if err != nil || len(r.Lines) != 1 || r.Lines[0] != "+ESIMS: 1" {
		t.Fatalf("ESIMS query: %v %+v", err, r)
	}
	r, err = p.Send("AT+CUSD=?", time.Second)
	if err != nil || len(r.Lines) != 1 {
		t.Fatalf("CUSD test: %v %+v", err, r)
	}
	r, err = p.Send(`AT+CCHO="A0"`, time.Second)
	if err != nil || len(r.Lines) != 1 || r.Lines[0] != "2" {
		t.Fatalf("CCHO: %v %+v", err, r)
	}

	// unsolicited multi-line USSD must arrive as one URC
	fm.push("\r\n+CUSD: 1,\"Menu\r\n1. Pulsa\r\n2. Paket\",15\r\n")
	fm.push("\r\n+CMTI: \"SM\",3\r\n")
	time.Sleep(300 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(urcs) != 2 || urcs[0] != "+CUSD: 1,\"Menu\n1. Pulsa\n2. Paket\",15" || urcs[1] != "+CMTI: \"SM\",3" {
		t.Fatalf("urcs %q", urcs)
	}
}

// Windows reports a COM port held by another process as ERROR_BUSY (170) on
// the FM350's MediaTek driver, as ERROR_SHARING_VIOLATION (32) or as
// ERROR_ACCESS_DENIED (5). All three must surface as ErrPortBusy, never as a
// missing modem.
func TestClassifyOpenError(t *testing.T) {
	for _, c := range []struct {
		err  error
		want error
	}{
		{syscall.Errno(170), ErrPortBusy},
		{syscall.Errno(32), ErrPortBusy},
		{syscall.Errno(5), ErrPortBusy},
		{fmt.Errorf("open COM9: %w", syscall.Errno(170)), ErrPortBusy},
		{syscall.Errno(2), ErrNotFound},
		{syscall.Errno(3), ErrNotFound},
		{errors.New("Serial port busy"), errors.New("Serial port busy")},
		{errors.New("The process cannot access the file because it is being used by another process."), ErrPortBusy},
	} {
		got := classifyOpenError(c.err)
		if c.want == ErrPortBusy || c.want == ErrNotFound {
			if got != c.want {
				t.Errorf("%v → %v, want %v", c.err, got, c.want)
			}
			continue
		}
		if got == ErrPortBusy || got == ErrNotFound {
			t.Errorf("%v wrongly classified as %v", c.err, got)
		}
	}
}

func TestQueryPrefix(t *testing.T) {
	for in, want := range map[string]string{
		"AT+ESIMS?": "+ESIMS:", "AT+CUSD=?": "+CUSD:", "AT+CUSD=1,\"*123#\",15": "", "AT": "", "ATI": "",
	} {
		if got := queryPrefix(in); got != want {
			t.Errorf("%s → %q want %q", in, got, want)
		}
	}
}
