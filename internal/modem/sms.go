package modem

import (
	"errors"
	"fmt"
	"hash/fnv"
	"sort"
	"strings"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/at"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

// SMS storage status values (+CMGL <stat> in PDU mode).
const (
	SMSUnread = 0
	SMSRead   = 1
	SMSUnsent = 2
	SMSSent   = 3
)

// StoredSMS is one PDU stored in modem/SIM memory.
type StoredSMS struct {
	Index  int    `json:"index"`
	Status int    `json:"status"`
	PDU    *PDU   `json:"pdu"`
	Raw    string `json:"-"`
}

// SMSMessage is a (possibly concatenated) message assembled from stored PDUs.
type SMSMessage struct {
	ID       string    `json:"id"`      // stable id: address|ref|time
	Indexes  []int     `json:"indexes"` // storage indexes of all parts
	Kind     string    `json:"kind"`    // deliver / submit / status_report
	Address  string    `json:"address"`
	Time     time.Time `json:"time"`
	Text     string    `json:"text"`
	Unread   bool      `json:"unread"`
	Complete bool      `json:"complete"` // all parts present
	Parts    int       `json:"parts"`
	Class    int       `json:"class"`
	SMSC     string    `json:"smsc,omitempty"`
	// status reports only
	MsgRef       int       `json:"msgRef,omitempty"`
	ReportStatus int       `json:"reportStatus,omitempty"` // TP-ST: 0-31 delivered, 32-63 pending, 64+ failed
	Discharged   time.Time `json:"discharged,omitempty"`
}

// SMSStorage reports message memory usage (+CPMS?).
type SMSStorage struct {
	Memory string `json:"memory"`
	Used   int    `json:"used"`
	Total  int    `json:"total"`
}

// SMSStorageStatus reads +CPMS?.
func (m *Modem) SMSStorageStatus() (SMSStorage, error) {
	r, err := m.send("AT+CPMS?", tShort)
	if err != nil {
		return SMSStorage{}, err
	}
	f := at.Fields(at.Value(r.Lines, "+CPMS:"))
	s := SMSStorage{}
	if len(f) >= 3 {
		s.Memory, s.Used, s.Total = f[0], at.IntOr(f[1], 0), at.IntOr(f[2], 0)
	}
	return s, nil
}

// ListSMS reads all stored PDUs (AT+CMGL=4). Reading marks unread messages
// as read in modem memory, so the returned Status reflects the state before.
func (m *Modem) ListSMS() ([]StoredSMS, error) {
	r, err := m.send("AT+CMGL=4", 30*time.Second)
	if err != nil {
		var ae *at.Error
		if errors.As(err, &ae) {
			h := ExplainError(err)
			if h.Code == 321 || h.Code == 22 { // empty storage on some firmwares
				return nil, nil
			}
		}
		return nil, err
	}
	var out []StoredSMS
	for i := 0; i < len(r.Lines); i++ {
		l := r.Lines[i]
		if !strings.HasPrefix(strings.ToUpper(l), "+CMGL:") {
			continue
		}
		f := at.Fields(strings.TrimSpace(l[6:]))
		if len(f) < 2 || i+1 >= len(r.Lines) {
			continue
		}
		s := StoredSMS{Index: at.IntOr(f[0], -1), Status: at.IntOr(f[1], 0), Raw: strings.TrimSpace(r.Lines[i+1])}
		i++
		if p, err := DecodePDU(s.Raw); err == nil {
			s.PDU = p
		} else {
			s.PDU = &PDU{Kind: PDUDeliver, Text: i18n.S("[PDU cannot be read: ", "[PDU tidak dapat dibaca: ") + err.Error() + "]", Class: -1}
		}
		out = append(out, s)
	}
	return out, nil
}

// DeleteSMS deletes one stored message.
func (m *Modem) DeleteSMS(index int) error {
	_, err := m.send(fmt.Sprintf("AT+CMGD=%d", index), tMedium)
	return err
}

// DeleteAllSMS deletes every stored message.
func (m *Modem) DeleteAllSMS() error {
	_, err := m.send("AT+CMGD=1,4", 30*time.Second)
	return err
}

// SendSMS sends a text (split into concatenated parts when needed) and
// returns the message references.
func (m *Modem) SendSMS(number, text string, o SubmitOptions) ([]int, error) {
	parts, err := EncodeSubmit(number, text, o)
	if err != nil {
		return nil, err
	}
	_, _ = m.send("AT+CMGF=0", tShort)
	var refs []int
	for i, p := range parts {
		r, err := m.P.SendPrompt(fmt.Sprintf("AT+CMGS=%d", p.TPDULen), p.Hex, 60*time.Second)
		if err == nil {
			err = r.Err()
		}
		if err != nil {
			if len(parts) > 1 {
				return refs, i18n.Errorf("part %d/%d could not be sent: %w", "bagian %d/%d gagal dikirim: %w", i+1, len(parts), err)
			}
			return refs, err
		}
		refs = append(refs, at.IntOr(at.Value(r.Lines, "+CMGS:"), -1))
	}
	return refs, nil
}

// SetSMSC changes the SMS service centre number.
func (m *Modem) SetSMSC(number string) error {
	n := strings.ReplaceAll(strings.TrimSpace(number), " ", "")
	if n == "" || len(n) > 20 {
		return i18n.Err("invalid SMSC number", "nomor SMSC tidak valid")
	}
	for _, r := range strings.TrimPrefix(n, "+") {
		if r < '0' || r > '9' {
			return i18n.Err("the SMSC number may only contain digits and +", "nomor SMSC hanya boleh berisi angka dan +")
		}
	}
	toa := 129
	if strings.HasPrefix(n, "+") {
		toa = 145
	}
	arg := n
	if strings.EqualFold(m.CharacterSet(), "UCS2") {
		arg = EncodeUCS2Hex(n)
	}
	_, err := m.send(fmt.Sprintf(`AT+CSCA="%s",%d`, arg, toa), tMedium)
	return err
}

// AssembleSMS groups stored PDUs into messages (joining concatenated parts),
// newest first.
func AssembleSMS(list []StoredSMS) []SMSMessage {
	type key struct {
		addr  string
		ref   int
		total int
		kind  string
	}
	groups := map[key][]StoredSMS{}
	var singles []SMSMessage
	for _, s := range list {
		p := s.PDU
		if p == nil {
			continue
		}
		if p.ConcatMax > 1 {
			k := key{p.Address, p.ConcatRef, p.ConcatMax, p.Kind}
			groups[k] = append(groups[k], s)
			continue
		}
		id := msgID(p.Address, -1, p.Time, s.Index)
		if !p.Time.IsZero() {
			// two messages from one sender within the same second stay distinct
			h := fnv.New32a()
			h.Write([]byte(p.Text))
			id += fmt.Sprintf("|%08x", h.Sum32())
		}
		singles = append(singles, SMSMessage{
			ID:       id,
			Indexes:  []int{s.Index},
			Kind:     p.Kind,
			Address:  p.Address,
			Time:     p.Time,
			Text:     p.Text,
			Unread:   s.Status == SMSUnread,
			Complete: true,
			Parts:    1,
			Class:    p.Class,
			SMSC:     p.SMSC,

			MsgRef:       p.MsgRef,
			ReportStatus: p.Status,
			Discharged:   p.Discharged,
		})
	}
	for k, parts := range groups {
		sort.Slice(parts, func(i, j int) bool { return parts[i].PDU.ConcatSeq < parts[j].PDU.ConcatSeq })
		var b strings.Builder
		msg := SMSMessage{Kind: k.kind, Address: k.addr, Parts: k.total, Class: parts[0].PDU.Class, SMSC: parts[0].PDU.SMSC}
		seen := map[int]bool{}
		for _, p := range parts {
			if seen[p.PDU.ConcatSeq] {
				msg.Indexes = append(msg.Indexes, p.Index) // duplicate part: still deletable
				continue
			}
			seen[p.PDU.ConcatSeq] = true
			b.WriteString(p.PDU.Text)
			msg.Indexes = append(msg.Indexes, p.Index)
			if p.Status == SMSUnread {
				msg.Unread = true
			}
			if msg.Time.IsZero() || p.PDU.Time.Before(msg.Time) {
				msg.Time = p.PDU.Time
			}
		}
		msg.Complete = len(seen) == k.total
		msg.Text = b.String()
		if !msg.Complete {
			msg.Text += i18n.F(" … [%d of %d parts received]", " … [%d dari %d bagian diterima]", len(seen), k.total)
		}
		msg.ID = msgID(k.addr, k.ref, msg.Time, msg.Indexes[0])
		singles = append(singles, msg)
	}
	sort.Slice(singles, func(i, j int) bool {
		if singles[i].Time.Equal(singles[j].Time) {
			return singles[i].Indexes[0] > singles[j].Indexes[0]
		}
		return singles[i].Time.After(singles[j].Time)
	})
	return singles
}

func msgID(addr string, ref int, t time.Time, idx int) string {
	if t.IsZero() {
		return fmt.Sprintf("%s|%d|idx%d", addr, ref, idx)
	}
	return fmt.Sprintf("%s|%d|%d", addr, ref, t.Unix())
}
