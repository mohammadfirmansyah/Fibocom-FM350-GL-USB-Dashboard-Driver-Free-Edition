package engine

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/logx"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/modem"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/store"
)

// SMS boxes.
const (
	BoxInbox = "inbox"
	BoxSent  = "sent"
)

// Sent message states.
const (
	SentOK        = "sent"
	SentDelivered = "delivered"
	SentPending   = "pending" // delivery report says "still trying"
	SentFailed    = "failed"
)

// SMSItem is one message of the dashboard's message list (stored on the
// modem, archived by the app, or both).
type SMSItem struct {
	ID       string    `json:"id"`
	Box      string    `json:"box"`
	Address  string    `json:"address"`
	Time     time.Time `json:"time"`
	Text     string    `json:"text"`
	Unread   bool      `json:"unread"`
	Complete bool      `json:"complete"`
	Parts    int       `json:"parts"`
	Class    int       `json:"class"` // 0 = flash message
	Indexes  []int     `json:"indexes,omitempty"`
	OnModem  bool      `json:"onModem"`
	Refs     []int     `json:"refs,omitempty"`          // TP-MR of sent parts
	Done     []int     `json:"deliveredRefs,omitempty"` // parts confirmed delivered
	Status   string    `json:"status,omitempty"`        // sent messages
	Error    string    `json:"error,omitempty"`
	Report   bool      `json:"report,omitempty"` // delivery report requested
	Updated  time.Time `json:"updated"`
}

type smsData struct {
	Items []SMSItem `json:"items"`
}

type smsStore struct {
	mu    sync.Mutex
	path  string
	items []SMSItem
	dirty bool
}

const maxArchivedSMS = 5000

func openSMSStore(path string) *smsStore {
	s := &smsStore{path: path}
	var d smsData
	if err := store.Load(path, &d); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			logx.Warnf("sms", "SMS archive unreadable, starting a new one: %v", err)
		}
		return s
	}
	s.items = d.Items
	return s
}

func (s *smsStore) save() error {
	s.mu.Lock()
	if !s.dirty {
		s.mu.Unlock()
		return nil
	}
	d := smsData{Items: append([]SMSItem(nil), s.items...)}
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

func (s *smsStore) unread() int {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, it := range s.items {
		if it.Unread && it.Box == BoxInbox {
			n++
		}
	}
	return n
}

func concatKey(m modem.SMSMessage) string {
	if m.Parts <= 1 {
		return ""
	}
	if i := strings.Index(m.ID, "|"); i >= 0 {
		rest := m.ID[i+1:]
		if j := strings.Index(rest, "|"); j >= 0 {
			return fmt.Sprintf("%s|%s|%d", m.Address, rest[:j], m.Parts)
		}
	}
	return ""
}

func itemConcatKey(it SMSItem) string {
	if it.Parts <= 1 {
		return ""
	}
	if i := strings.Index(it.ID, "|"); i >= 0 {
		rest := it.ID[i+1:]
		if j := strings.Index(rest, "|"); j >= 0 {
			return fmt.Sprintf("%s|%s|%d", it.Address, rest[:j], it.Parts)
		}
	}
	return ""
}

// sync merges the messages read from the modem. It returns the newly seen
// inbox messages and the delivery reports found.
func (s *smsStore) sync(msgs []modem.SMSMessage, archive bool) (fresh []SMSItem, reports []modem.SMSMessage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	byID := map[string]int{}
	byConcat := map[string]int{}
	for i, it := range s.items {
		byID[it.ID] = i
		if k := itemConcatKey(it); k != "" && !it.Complete {
			byConcat[k] = i
		}
	}
	seen := map[int]bool{}
	now := time.Now()
	for _, m := range msgs {
		if m.Kind == modem.PDUStatusReport {
			reports = append(reports, m)
			continue
		}
		box := BoxInbox
		if m.Kind == modem.PDUSubmit {
			box = BoxSent
		}
		idx, ok := byID[m.ID]
		if !ok {
			if k := concatKey(m); k != "" {
				idx, ok = byConcat[k]
			}
		}
		if ok {
			it := &s.items[idx]
			grew := m.Parts > 1 && !it.Complete && (m.Complete || len(m.Indexes) > len(it.Indexes))
			it.ID, it.Indexes, it.OnModem = m.ID, append([]int(nil), m.Indexes...), true
			if it.Text != m.Text || it.Complete != m.Complete {
				it.Text, it.Complete, it.Time = m.Text, m.Complete, m.Time
				it.Updated = now
				s.dirty = true
			}
			if grew && m.Unread {
				it.Unread = true
			}
			seen[idx] = true
			continue
		}
		it := SMSItem{
			ID: m.ID, Box: box, Address: m.Address, Time: m.Time, Text: m.Text,
			Unread: m.Unread && box == BoxInbox, Complete: m.Complete, Parts: m.Parts, Class: m.Class,
			Indexes: append([]int(nil), m.Indexes...), OnModem: true, Updated: now,
		}
		if box == BoxSent {
			it.Status = SentOK
		}
		if it.Time.IsZero() {
			it.Time = now
		}
		s.items = append(s.items, it)
		seen[len(s.items)-1] = true
		byID[it.ID] = len(s.items) - 1
		if box == BoxInbox {
			fresh = append(fresh, it)
		}
		s.dirty = true
	}
	// messages that disappeared from modem storage
	out := s.items[:0]
	for i, it := range s.items {
		if it.OnModem && !seen[i] {
			if !archive && it.Box == BoxInbox {
				s.dirty = true
				continue
			}
			it.OnModem, it.Indexes = false, nil
			s.dirty = true
		}
		out = append(out, it)
	}
	s.items = out
	s.trimLocked()
	return fresh, reports
}

func (s *smsStore) trimLocked() {
	if len(s.items) <= maxArchivedSMS {
		return
	}
	sort.SliceStable(s.items, func(i, j int) bool { return s.items[i].Time.After(s.items[j].Time) })
	keep := s.items[:0]
	n := 0
	for _, it := range s.items {
		if it.OnModem || n < maxArchivedSMS {
			keep = append(keep, it)
			n++
		}
	}
	s.items = keep
	s.dirty = true
}

// addDirect stores a message delivered directly (+CMT) without modem storage.
func (s *smsStore) addDirect(p *modem.PDU) (SMSItem, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := fmt.Sprintf("direct|%s|%d|%d", p.Address, p.Time.Unix(), len(p.Text))
	for _, it := range s.items {
		if it.ID == id {
			return it, false
		}
	}
	it := SMSItem{ID: id, Box: BoxInbox, Address: p.Address, Time: p.Time, Text: p.Text, Unread: true,
		Complete: p.ConcatMax <= 1, Parts: max(1, p.ConcatMax), Class: p.Class, Updated: time.Now()}
	if it.Time.IsZero() {
		it.Time = time.Now()
	}
	s.items = append(s.items, it)
	s.dirty = true
	return it, true
}

// addSent records a message sent from the dashboard.
func (s *smsStore) addSent(number, text string, refs []int, parts int, report bool, sendErr error) SMSItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	it := SMSItem{
		ID: fmt.Sprintf("sent|%s|%d", number, now.UnixNano()), Box: BoxSent, Address: number, Time: now,
		Text: text, Complete: true, Parts: parts, Class: -1, Refs: refs, Status: SentOK, Report: report, Updated: now,
	}
	if sendErr != nil {
		it.Status, it.Error = SentFailed, sendErr.Error()
	}
	s.items = append(s.items, it)
	s.dirty = true
	s.trimLocked()
	return it
}

// applyReport updates the sent message matching a delivery report.
// It returns the updated item and true on a match.
func (s *smsStore) applyReport(r modem.SMSMessage) (SMSItem, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	want := normNumber(r.Address)
	for i := len(s.items) - 1; i >= 0; i-- {
		it := &s.items[i]
		if it.Box != BoxSent || len(it.Refs) == 0 || !numberMatch(normNumber(it.Address), want) {
			continue
		}
		if time.Since(it.Time) > 7*24*time.Hour {
			break
		}
		for _, ref := range it.Refs {
			if ref != r.MsgRef {
				continue
			}
			switch {
			case r.ReportStatus < 32:
				// a multi-part message counts as delivered when every part was
				known := false
				for _, d := range it.Done {
					known = known || d == ref
				}
				if !known {
					it.Done = append(it.Done, ref)
				}
				if len(it.Done) >= len(it.Refs) {
					it.Status = SentDelivered
				} else if it.Status != SentFailed {
					it.Status = SentPending
				}
			case r.ReportStatus < 64:
				if it.Status != SentDelivered {
					it.Status = SentPending
				}
			default:
				it.Status = SentFailed
				it.Error = reportText(r.ReportStatus)
			}
			it.Updated = time.Now()
			s.dirty = true
			return *it, true
		}
	}
	return SMSItem{}, false
}

func reportText(st int) string {
	switch {
	case st == 64 || st == 0x41:
		return i18n.S("the recipient number cannot be reached / is unknown", "nomor tujuan tidak dapat dihubungi / tidak dikenal")
	case st == 0x46:
		return i18n.S("the message expired before it was delivered", "masa berlaku pesan habis sebelum terkirim")
	case st == 0x43, st == 0x63:
		return i18n.S("rejected by the network/recipient", "ditolak jaringan/penerima")
	}
	return i18n.F("not delivered (code %d)", "gagal terkirim (kode %d)", st)
}

func normNumber(n string) string {
	var b strings.Builder
	for _, r := range n {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// numberMatch compares numbers ignoring national/international prefixes.
func numberMatch(a, b string) bool {
	if a == "" || b == "" {
		return a == b
	}
	if a == b {
		return true
	}
	n := 8
	if len(a) < n || len(b) < n {
		n = min(len(a), len(b))
	}
	return a[len(a)-n:] == b[len(b)-n:]
}

// list returns messages of a box (all when box is ""), newest first.
func (s *smsStore) list(box string, limit int) []SMSItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []SMSItem
	for _, it := range s.items {
		if box == "" || it.Box == box {
			out = append(out, it)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time.After(out[j].Time) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	if out == nil {
		out = []SMSItem{}
	}
	return out
}

func (s *smsStore) get(id string) (SMSItem, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, it := range s.items {
		if it.ID == id {
			return it, true
		}
	}
	return SMSItem{}, false
}

// markRead marks messages as read (all inbox messages when ids is empty).
func (s *smsStore) markRead(ids []string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	n := 0
	for i := range s.items {
		it := &s.items[i]
		if it.Unread && (len(ids) == 0 || want[it.ID]) {
			it.Unread = false
			n++
		}
	}
	if n > 0 {
		s.dirty = true
	}
	return n
}

// remove deletes messages from the archive and returns their modem indexes.
func (s *smsStore) remove(ids []string) (indexes []int, n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	out := s.items[:0]
	for _, it := range s.items {
		if want[it.ID] {
			indexes = append(indexes, it.Indexes...)
			n++
			continue
		}
		out = append(out, it)
	}
	s.items = out
	if n > 0 {
		s.dirty = true
	}
	return indexes, n
}

// removeAll clears the archive (box "" = everything) and returns the modem indexes.
func (s *smsStore) removeAll(box string) (indexes []int, n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.items[:0]
	for _, it := range s.items {
		if box == "" || it.Box == box {
			indexes = append(indexes, it.Indexes...)
			n++
			continue
		}
		out = append(out, it)
	}
	s.items = out
	if n > 0 {
		s.dirty = true
	}
	return indexes, n
}

// archivedOnModem returns complete messages that are archived and may be
// removed from modem storage, oldest first.
func (s *smsStore) archivedOnModem() []SMSItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []SMSItem
	for _, it := range s.items {
		if it.OnModem && it.Complete && !it.Unread && len(it.Indexes) > 0 {
			out = append(out, it)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time.Before(out[j].Time) })
	return out
}

// detach marks messages as no longer stored on the modem (still archived).
func (s *smsStore) detach(ids []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	for i := range s.items {
		if want[s.items[i].ID] {
			s.items[i].OnModem, s.items[i].Indexes = false, nil
			s.dirty = true
		}
	}
}

// conversations groups messages by contact number (newest conversation first).
type Conversation struct {
	Address string    `json:"address"`
	Last    SMSItem   `json:"last"`
	Count   int       `json:"count"`
	Unread  int       `json:"unread"`
	Time    time.Time `json:"time"`
}

func (s *smsStore) conversations() []Conversation {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := map[string]*Conversation{}
	var order []string
	for _, it := range s.items {
		k := normNumber(it.Address)
		if len(k) > 8 {
			k = k[len(k)-8:]
		}
		if k == "" {
			k = strings.ToLower(it.Address)
		}
		c, ok := m[k]
		if !ok {
			c = &Conversation{Address: it.Address}
			m[k] = c
			order = append(order, k)
		}
		c.Count++
		if it.Unread {
			c.Unread++
		}
		if it.Time.After(c.Time) {
			c.Time, c.Last = it.Time, it
			if it.Box == BoxInbox {
				c.Address = it.Address
			}
		}
	}
	out := make([]Conversation, 0, len(order))
	for _, k := range order {
		out = append(out, *m[k])
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time.After(out[j].Time) })
	return out
}
