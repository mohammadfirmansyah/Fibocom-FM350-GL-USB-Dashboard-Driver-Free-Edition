package gui

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/api"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

// Client talks to the service API using runtime.json for port and token.
type Client struct {
	mu   sync.Mutex
	rt   api.Runtime
	http *http.Client
}

// NewClient creates a client (runtime.json is read lazily).
func NewClient() *Client {
	return &Client{http: &http.Client{Timeout: 5 * time.Minute}}
}

// Refresh re-reads runtime.json.
func (c *Client) Refresh() (api.Runtime, error) {
	rt, err := api.ReadRuntime("")
	if err != nil {
		return rt, err
	}
	c.mu.Lock()
	c.rt = rt
	c.mu.Unlock()
	return rt, nil
}

// Runtime returns the last known runtime.
func (c *Client) Runtime() api.Runtime {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.rt
}

type apiEnvelope struct {
	OK    bool            `json:"ok"`
	Data  json.RawMessage `json:"data"`
	Error string          `json:"error"`
}

// Do calls an endpoint and decodes data into out (may be nil).
func (c *Client) Do(ctx context.Context, method, path string, body, out any) error {
	rt := c.Runtime()
	if rt.Port == 0 {
		var err error
		if rt, err = c.Refresh(); err != nil {
			return i18n.Err("the service is not running yet", "layanan belum berjalan")
		}
	}
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, rt.URL()+strings.TrimPrefix(path, "/"), rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+rt.Token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return i18n.Err("the service is not responding", "layanan tidak merespons")
	}
	defer resp.Body.Close()
	var env apiEnvelope
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&env); err != nil {
		return i18n.Errorf("invalid answer from the service (HTTP %d)", "jawaban layanan tidak valid (HTTP %d)", resp.StatusCode)
	}
	if !env.OK {
		if env.Error == "" {
			env.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		if resp.StatusCode == http.StatusUnauthorized {
			_, _ = c.Refresh()
		}
		return errors.New(env.Error)
	}
	if out != nil && len(env.Data) > 0 {
		return json.Unmarshal(env.Data, out)
	}
	return nil
}

// SSEEvent is one server-sent event.
type SSEEvent struct {
	Name string
	Data []byte
}

// Stream connects to /api/events and delivers events until ctx ends or the
// connection drops (the caller reconnects).
func (c *Client) Stream(ctx context.Context, fn func(SSEEvent)) error {
	rt, err := c.Refresh()
	if err != nil {
		return err
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", rt.URL()+"api/events", nil)
	req.Header.Set("Authorization", "Bearer "+rt.Token)
	req.Header.Set("Accept", "text/event-stream")
	hc := &http.Client{} // no timeout: long-lived stream
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	var ev SSEEvent
	var data bytes.Buffer
	// a watchdog closes the stream when the server goes silent (ping every 20 s)
	alive := make(chan struct{}, 1)
	go func() {
		t := time.NewTimer(45 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case _, ok := <-alive:
				if !ok {
					return
				}
				t.Reset(45 * time.Second)
			case <-t.C:
				resp.Body.Close()
				return
			}
		}
	}()
	defer close(alive)
	for sc.Scan() {
		select {
		case alive <- struct{}{}:
		default:
		}
		line := sc.Text()
		switch {
		case line == "":
			if ev.Name != "" || data.Len() > 0 {
				ev.Data = append([]byte(nil), data.Bytes()...)
				fn(ev)
			}
			ev, data = SSEEvent{}, bytes.Buffer{}
		case strings.HasPrefix(line, "event:"):
			ev.Name = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			if data.Len() > 0 {
				data.WriteByte('\n')
			}
			data.WriteString(strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	return io.EOF
}
