package engine

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/logx"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/modem"
)

// smsLoop keeps the message list in sync with the modem: on +CMTI/+CDSI
// indications and every few minutes.
func (e *Engine) smsLoop() {
	periodic := time.NewTicker(5 * time.Minute)
	defer periodic.Stop()
	for {
		select {
		case <-e.ctx.Done():
			return
		case <-e.smsPoke:
			e.drainSMSPokes(1500 * time.Millisecond) // let all parts of a long SMS arrive
		case <-periodic.C:
		}
		if err := e.syncSMS(); err != nil && !errors.Is(err, ErrNoModem) && !errors.Is(err, ErrMaintenance) {
			logx.Warnf("sms", "SMS sync: %v", err)
		}
	}
}

func (e *Engine) drainSMSPokes(d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	for {
		select {
		case <-e.smsPoke:
		case <-t.C:
			return
		case <-e.ctx.Done():
			return
		}
	}
}

// syncSMS reads modem storage, merges it into the archive, applies delivery
// reports, frees storage and announces new messages.
func (e *Engine) syncSMS() error {
	e.smsMu.Lock()
	defer e.smsMu.Unlock()
	if e.maintenance.Load() {
		return ErrMaintenance
	}
	m := e.modem()
	if m == nil {
		return ErrNoModem
	}
	if !e.Snapshot().SIM.Ready {
		return nil
	}
	list, err := m.ListSMS()
	if err != nil {
		return err
	}
	cfg := e.cfg.Get()
	fresh, reports := e.sms.sync(modem.AssembleSMS(list), cfg.SMSArchive)

	for _, r := range reports {
		if it, ok := e.sms.applyReport(r); ok {
			lvl, title := "success", i18n.Tf("SMS delivered to %s", "SMS terkirim ke %s", it.Address)
			switch it.Status {
			case SentFailed:
				lvl, title = "error", i18n.Tf("SMS to %s failed", "SMS ke %s gagal terkirim", it.Address)
			case SentPending:
				lvl, title = "info", i18n.Tf("SMS to %s is still queued", "SMS ke %s masih dalam antrean", it.Address)
			}
			e.emit(Event{Type: "sms_status", Level: lvl, title: title, msg: i18n.Same(it.Error),
				Notify: it.Status == SentFailed && cfg.Notify.SMS, Data: it})
		}
		for _, idx := range r.Indexes { // reports are bookkeeping: free their storage
			_ = m.DeleteSMS(idx)
		}
	}
	e.housekeepSMS(m, cfg.SMSArchive, cfg.SMSDeleteAfterArc)
	_ = e.sms.save()
	e.announceSMS(fresh, cfg.Notify.SMS)
	if len(fresh) > 0 || len(reports) > 0 {
		e.emit(Event{Type: "sms_sync", Level: "info", title: i18n.T("SMS list updated", "Daftar SMS diperbarui")})
	}
	if len(fresh) > 0 {
		e.achieveCount("sms_in", len(fresh))
	}
	return nil
}

// housekeepSMS frees modem storage: archived messages are removed from the
// modem when the user asked for it or when memory is almost full.
func (e *Engine) housekeepSMS(m *modem.Modem, archive, deleteAfter bool) {
	st, err := m.SMSStorageStatus()
	if err != nil {
		return
	}
	e.updateSnap(func(s *Snapshot) { s.SMSStorage = &st })
	full := st.Total > 0 && st.Used >= st.Total-2
	if !archive {
		if full {
			e.notify("sms-full", "sms", "warn", i18n.T("SMS memory almost full", "Memori SMS hampir penuh"),
				i18n.Tf("%d of at most %d messages stored. Delete some or turn on the SMS archive so new ones keep arriving.",
					"%d dari paling banyak %d pesan tersimpan. Hapus beberapa atau aktifkan arsip SMS agar pesan baru tetap diterima.", st.Used, st.Total), 6*time.Hour)
		}
		return
	}
	if !deleteAfter && !full {
		return
	}
	cands := e.sms.archivedOnModem()
	need := len(cands)
	if !deleteAfter {
		need = st.Used - (st.Total - 5) // keep a few free slots
	}
	var moved []string
	for _, it := range cands {
		if need <= 0 {
			break
		}
		ok := true
		for _, idx := range it.Indexes {
			if err := m.DeleteSMS(idx); err != nil {
				ok = false
			}
		}
		if ok {
			moved = append(moved, it.ID)
			need--
		}
	}
	if len(moved) > 0 {
		e.sms.detach(moved)
		logx.Infof("sms", "%d SMS moved from modem memory to the archive", len(moved))
		if st2, err := m.SMSStorageStatus(); err == nil {
			e.updateSnap(func(s *Snapshot) { s.SMSStorage = &st2 })
		}
	}
}

func (e *Engine) announceSMS(fresh []SMSItem, notifyOn bool) {
	var unread []SMSItem
	for _, it := range fresh {
		if it.Unread {
			unread = append(unread, it)
		}
	}
	if len(unread) == 0 {
		return
	}
	if len(unread) > 3 {
		e.emit(Event{Type: "sms", Level: "info", title: i18n.Tf("%d new messages", "%d SMS baru", len(unread)),
			msg: i18n.T("Open SMS to read them.", "Buka menu SMS untuk membaca."), Notify: notifyOn})
		return
	}
	for _, it := range unread {
		if e.opQueryWaiting(it.Address) {
			continue // the operator query flow reports this reply itself
		}
		title := i18n.Tf("New SMS from %s", "SMS baru dari %s", it.Address)
		if it.Class == 0 {
			title = i18n.Tf("Flash message from %s", "Pesan flash dari %s", it.Address)
		}
		e.emit(Event{Type: "sms", Level: "info", title: title, msg: i18n.Same(preview(it.Text, 180)), Notify: notifyOn, Data: it})
	}
}

func preview(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// storeDirectPDU handles an SMS routed straight to the terminal (+CMT/+CDS).
func (e *Engine) storeDirectPDU(hexPDU string) {
	p, err := modem.DecodePDU(hexPDU)
	if err != nil {
		logx.Warnf("sms", "unreadable direct PDU: %v", err)
		return
	}
	cfg := e.cfg.Get()
	if p.Kind == modem.PDUStatusReport {
		r := modem.SMSMessage{Kind: p.Kind, Address: p.Address, MsgRef: p.MsgRef, ReportStatus: p.Status, Discharged: p.Discharged}
		if it, ok := e.sms.applyReport(r); ok {
			e.emit(Event{Type: "sms_status", Level: "info", title: i18n.Tf("SMS to %s: %s", "Status SMS ke %s: %s", it.Address, it.Status), Data: it})
		}
		_ = e.sms.save()
		return
	}
	it, isNew := e.sms.addDirect(p)
	if isNew {
		_ = e.sms.save()
		e.announceSMS([]SMSItem{it}, cfg.Notify.SMS)
		e.emit(Event{Type: "sms_sync", Level: "info", title: i18n.T("SMS list updated", "Daftar SMS diperbarui")})
	}
}

// ----------------------------------------------------------------------------
// SMS operations

// SMSList returns messages of a box ("" = all), newest first.
func (e *Engine) SMSList(box string, limit int) []SMSItem { return e.sms.list(box, limit) }

// SMSConversations returns messages grouped by contact.
func (e *Engine) SMSConversations() []Conversation { return e.sms.conversations() }

// SMSGet returns one message.
func (e *Engine) SMSGet(id string) (SMSItem, bool) { return e.sms.get(id) }

// SMSRefresh re-reads the modem storage now.
func (e *Engine) SMSRefresh() error { return e.syncSMS() }

// SMSMarkRead marks messages read (all when ids is empty).
func (e *Engine) SMSMarkRead(ids []string) int {
	n := e.sms.markRead(ids)
	if n > 0 {
		_ = e.sms.save()
		e.emit(Event{Type: "sms_sync", Level: "info", title: i18n.T("SMS list updated", "Daftar SMS diperbarui")})
	}
	return n
}

// SMSDelete deletes messages from the archive and modem storage.
func (e *Engine) SMSDelete(ids []string) (int, error) {
	e.smsMu.Lock()
	defer e.smsMu.Unlock()
	idx, n := e.sms.remove(ids)
	err := e.deleteIndexes(idx)
	_ = e.sms.save()
	e.emit(Event{Type: "sms_sync", Level: "info", title: i18n.T("SMS list updated", "Daftar SMS diperbarui")})
	return n, err
}

// SMSDeleteAll deletes every message of a box ("" = all, including modem storage).
func (e *Engine) SMSDeleteAll(box string) (int, error) {
	e.smsMu.Lock()
	defer e.smsMu.Unlock()
	idx, n := e.sms.removeAll(box)
	var err error
	if box == "" {
		if m := e.modem(); m != nil {
			err = m.DeleteAllSMS()
		}
	} else {
		err = e.deleteIndexes(idx)
	}
	_ = e.sms.save()
	e.emit(Event{Type: "sms_sync", Level: "info", title: i18n.T("SMS list updated", "Daftar SMS diperbarui")})
	return n, err
}

func (e *Engine) deleteIndexes(idx []int) error {
	if len(idx) == 0 {
		return nil
	}
	m := e.modem()
	if m == nil {
		return i18n.Err("deleted from the archive; the copy in modem memory will be removed when the modem is back",
			"pesan dihapus dari arsip; salinan di memori modem akan dihapus saat modem terhubung kembali")
	}
	var firstErr error
	for _, i := range idx {
		if err := m.DeleteSMS(i); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// SMSSendResult is the outcome of SendSMS.
type SMSSendResult struct {
	Item SMSItem       `json:"item"`
	Info modem.SMSInfo `json:"info"`
}

// SMSSend sends a text message.
func (e *Engine) SMSSend(number, text string, report bool) (SMSSendResult, error) {
	number = strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(number), " ", ""), "-", "")
	if number == "" || len(number) > 20 {
		return SMSSendResult{}, i18n.Err("invalid recipient number", "nomor tujuan tidak valid")
	}
	for i, r := range number {
		if !(r >= '0' && r <= '9') && !(r == '+' && i == 0) {
			return SMSSendResult{}, i18n.Err("the number may only contain digits (optionally starting with +)", "nomor tujuan hanya boleh berisi angka (boleh diawali +)")
		}
	}
	if strings.TrimSpace(text) == "" {
		return SMSSendResult{}, i18n.Err("the message is empty", "isi pesan kosong")
	}
	info := modem.AnalyzeSMS(text)
	if info.Parts > 10 {
		return SMSSendResult{}, i18n.Errorf("message too long (%d parts, maximum 10)", "pesan terlalu panjang (%d bagian, maksimal 10)", info.Parts)
	}
	if e.maintenance.Load() {
		return SMSSendResult{}, ErrMaintenance
	}
	m := e.modem()
	if m == nil {
		return SMSSendResult{}, ErrNoModem
	}
	if !e.Snapshot().SIM.Ready {
		return SMSSendResult{}, i18n.Err("the SIM is not ready", "SIM belum siap")
	}
	refs, err := m.SendSMS(number, text, modem.SubmitOptions{StatusReport: report})
	it := e.sms.addSent(number, text, refs, info.Parts, report, err)
	_ = e.sms.save()
	e.emit(Event{Type: "sms_sync", Level: "info", title: i18n.T("SMS list updated", "Daftar SMS diperbarui")})
	if err != nil {
		logx.Warnf("sms", "sending SMS failed: %v", err)
		return SMSSendResult{Item: it, Info: info}, err
	}
	logx.Infof("sms", "SMS sent (%d parts, ref %v)", info.Parts, refs)
	e.achieveCount("sms_out", 1)
	return SMSSendResult{Item: it, Info: info}, nil
}

// SMSAnalyze reports the encoding and part count of a draft.
func (e *Engine) SMSAnalyze(text string) modem.SMSInfo { return modem.AnalyzeSMS(text) }

// SMSSetCenter changes the SMS service centre number.
func (e *Engine) SMSSetCenter(number string) error {
	m := e.modem()
	if m == nil {
		return ErrNoModem
	}
	if err := m.SetSMSC(number); err != nil {
		return err
	}
	if sim, err := m.QuerySIM(); err == nil {
		e.setSIM(sim)
	}
	return nil
}

// ----------------------------------------------------------------------------
// USSD

// USSDEntry is one exchange of the USSD history.
type USSDEntry struct {
	Time    time.Time `json:"time"`
	Request string    `json:"request"`
	Reply   string    `json:"reply"`
	Status  string    `json:"status"`
	Session bool      `json:"session"`
	Error   string    `json:"error,omitempty"`
	Via     string    `json:"via"` // ussd | sms (operator SMS service fallback)
	// statusT and errT keep Status and Error in both languages; the history
	// is read in the active language
	statusT, errT i18n.Text
}

func (e *Engine) logUSSD(entry USSDEntry) {
	entry = entry.localized()
	e.ussdMu.Lock()
	e.ussdLog = append(e.ussdLog, entry)
	if len(e.ussdLog) > 50 {
		e.ussdLog = e.ussdLog[len(e.ussdLog)-50:]
	}
	e.ussdMu.Unlock()
}

// localized renders Status and Error in the active language.
func (u USSDEntry) localized() USSDEntry {
	if !u.statusT.IsZero() {
		u.Status = u.statusT.String()
	}
	if !u.errT.IsZero() {
		u.Error = u.errT.String()
	}
	return u
}

// USSD sends a USSD code (or a menu answer while a session is open).
func (e *Engine) USSD(code string) (modem.USSDResult, error) {
	if e.maintenance.Load() {
		return modem.USSDResult{}, ErrMaintenance
	}
	m := e.modem()
	if m == nil {
		return modem.USSDResult{}, ErrNoModem
	}
	if !e.Snapshot().SIM.Ready {
		return modem.USSDResult{}, i18n.Err("the SIM is not ready", "SIM belum siap")
	}
	if ok, why := e.ussdAvailability(); !ok {
		e.logUSSD(USSDEntry{Time: time.Now(), Request: strings.TrimSpace(code), errT: why, Via: "ussd"})
		return modem.USSDResult{}, i18n.Err(why.EN, why.ID)
	}
	e.ussdActive.Store(true)
	res, err := m.USSD(code, 45*time.Second)
	// a late reply must not be shown as a network-initiated message
	go func() {
		time.Sleep(3 * time.Second)
		e.ussdActive.Store(false)
	}()
	entry := USSDEntry{Time: time.Now(), Request: strings.TrimSpace(code), Reply: res.Text, Session: res.Session, Via: "ussd"}
	if res.StatusText != "" {
		entry.statusT = modem.USSDStatusText(res.Status)
	}
	if err != nil {
		entry.errT = i18n.ErrText(err)
	} else {
		e.achieveCount("operator_query", 1)
	}
	e.logUSSD(entry)
	return res, err
}

// USSDAvailability tells whether the current network registration can carry
// USSD (CS domain or IMS) and, when it cannot, why — in words for the user.
// Unknown states count as available: the request itself will tell.
func (e *Engine) USSDAvailability() (bool, string) {
	ok, why := e.ussdAvailability()
	return ok, why.String()
}

// ussdAvailability is USSDAvailability with the reason in both languages.
func (e *Engine) ussdAvailability() (bool, i18n.Text) {
	m := e.modem()
	if m == nil {
		return false, i18n.T("The modem is not connected to the app yet.", "Modem belum terhubung ke aplikasi.")
	}
	if e.maintenance.Load() {
		return true, i18n.Text{}
	}
	cs, ims, err := m.USSDRoute()
	if err != nil || cs || ims {
		return true, i18n.Text{}
	}
	s := e.Snapshot()
	op := i18n.Same(s.Operator.Serving)
	if strings.TrimSpace(s.Operator.Serving) == "" {
		op = i18n.T("this operator", "operator ini")
	}
	why := i18n.Tf("USSD is not available on this connection: the modem is registered on %s for data and SMS only (no voice domain) and is not registered on IMS/VoLTE, and USSD needs one of the two. Operators without 2G/3G (such as Smartfren) serve USSD only over VoLTE, which the FM350-GL firmware does not offer.",
		"USSD tidak tersedia pada koneksi ini: modem terdaftar di jaringan %s hanya untuk data & SMS (tanpa domain suara) dan tidak terdaftar IMS/VoLTE, padahal USSD memerlukan salah satunya. Operator tanpa jaringan 2G/3G (mis. Smartfren) melayani USSD hanya lewat VoLTE, yang tidak tersedia di firmware FM350-GL.", op)
	if len(s.Operator.SMSServices) > 0 {
		return false, i18n.Tf("%s Use the operator's SMS service below instead — it gives the same balance and quota information.",
			"%s Gunakan layanan SMS operator di bawah — informasinya sama (pulsa & kuota).", why)
	}
	return false, i18n.Tf("%s Check your balance in the operator's official app or by SMS from the operator.",
		"%s Cek pulsa & kuota lewat aplikasi resmi operator atau SMS dari operator.", why)
}

// USSDCancel closes an open USSD session.
func (e *Engine) USSDCancel() error {
	m := e.modem()
	if m == nil {
		return ErrNoModem
	}
	return m.CancelUSSD()
}

// USSDHistory returns recent USSD exchanges (newest last).
func (e *Engine) USSDHistory() []USSDEntry {
	e.ussdMu.Lock()
	defer e.ussdMu.Unlock()
	out := make([]USSDEntry, 0, len(e.ussdLog))
	for _, u := range e.ussdLog {
		out = append(out, u.localized())
	}
	return out
}

// ----------------------------------------------------------------------------
// Operator SMS services (USSD fallback)

// OperatorSMSResult is the outcome of an operator SMS query.
type OperatorSMSResult struct {
	Service modem.SMSService `json:"service"`
	Reply   string           `json:"reply"` // phone numbers masked
	From    string           `json:"from"`
	ReplyID string           `json:"replyId"`
	Seconds float64          `json:"seconds"`
	// NumberSaved: the reply quoted this SIM's phone number and the app now
	// knows it (shown on the SIM & eSIM page).
	NumberSaved bool `json:"numberSaved,omitempty"`
}

var opQuery struct {
	sync.Mutex
	active  bool
	to      string
	running sync.Mutex
}

func (e *Engine) opQueryWaiting(addr string) bool {
	opQuery.Lock()
	defer opQuery.Unlock()
	return opQuery.active && sameShortCode(addr, opQuery.to)
}

// sameShortCode compares an SMS sender with a short code, tolerating
// country prefixes and alphanumeric senders that end in the code.
func sameShortCode(addr, code string) bool {
	a := strings.TrimLeft(strings.TrimSpace(addr), "+")
	return a != "" && code != "" && (a == code || strings.HasSuffix(a, code) && len(a)-len(code) <= 3)
}

// reDigitRun matches whole runs of digits (with an optional leading +), so a
// number is always judged — and masked — as a whole.
var reDigitRun = regexp.MustCompile(`\+?\d{6,}`)

// phoneLike reports whether a digit run looks like an Indonesian mobile
// number: +62 8…, 08… or the bare national number 8… that operator replies
// use ("Your Smartfren Number 88…").
func phoneLike(n string) bool {
	d := strings.TrimPrefix(n, "+")
	switch {
	case strings.HasPrefix(d, "628"):
		return len(d) >= 11 && len(d) <= 14
	case strings.HasPrefix(d, "08"):
		return len(d) >= 10 && len(d) <= 13
	case strings.HasPrefix(d, "8"):
		return !strings.HasPrefix(n, "+") && len(d) >= 9 && len(d) <= 12
	}
	return false
}

// phoneNumbersIn lists the mobile numbers quoted in a text, in order.
func phoneNumbersIn(s string) []string {
	var out []string
	for _, n := range reDigitRun.FindAllString(s, -1) {
		if phoneLike(n) {
			out = append(out, n)
		}
	}
	return out
}

// MaskPhoneNumbers hides the middle digits of Indonesian mobile numbers
// (operator replies often quote the subscriber's own number).
func MaskPhoneNumbers(s string) string {
	return reDigitRun.ReplaceAllStringFunc(s, func(n string) string {
		if !phoneLike(n) {
			return n
		}
		return n[:4] + strings.Repeat("•", len(n)-7) + n[len(n)-3:]
	})
}

// OperatorSMSQuery sends an operator self-service SMS (for example "CEK" to
// 995 on Smartfren) and waits up to 90 s for the operator's reply.
func (e *Engine) OperatorSMSQuery(ctx context.Context, id string) (OperatorSMSResult, error) {
	if e.modem() == nil {
		return OperatorSMSResult{}, ErrNoModem
	}
	s := e.Snapshot()
	var svc modem.SMSService
	for _, x := range s.Operator.SMSServices {
		if x.ID == id || id == "" {
			svc = x
			break
		}
	}
	if svc.ID == "" {
		return OperatorSMSResult{}, i18n.Err("the operator of this SIM has no SMS self-service in the app's database",
			"operator SIM ini tidak memiliki layanan SMS mandiri di database aplikasi")
	}
	if !opQuery.running.TryLock() {
		return OperatorSMSResult{}, i18n.Err("an operator query is already running", "permintaan ke operator sedang berjalan")
	}
	defer opQuery.running.Unlock()

	before := map[string]bool{}
	for _, it := range e.sms.list(BoxInbox, 0) {
		before[it.ID] = true
	}
	opQuery.Lock()
	opQuery.active, opQuery.to = true, svc.To
	opQuery.Unlock()
	defer func() {
		opQuery.Lock()
		opQuery.active = false
		opQuery.Unlock()
	}()

	start := time.Now()
	req := svc.Text + " → " + svc.To
	e.emit(Event{Type: "ussd_progress", Level: "info", title: i18n.Tf("Sending \"%s\" to %s…", "Mengirim \"%s\" ke %s…", svc.Text, svc.To)})
	if _, err := e.SMSSend(svc.To, svc.Text, false); err != nil {
		e.logUSSD(USSDEntry{Time: time.Now(), Request: req, errT: i18n.ErrText(err), Via: "sms"})
		return OperatorSMSResult{Service: svc}, err
	}
	lastSync := time.Now()
	deadline := start.Add(90 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return OperatorSMSResult{Service: svc}, ctx.Err()
		case <-e.ctx.Done():
			return OperatorSMSResult{Service: svc}, e.ctx.Err()
		case <-time.After(time.Second):
		}
		if time.Since(lastSync) > 6*time.Second { // in case the +CMTI indication was missed
			_ = e.syncSMS()
			lastSync = time.Now()
		}
		for _, it := range e.sms.list(BoxInbox, 30) {
			if before[it.ID] || !sameShortCode(it.Address, svc.To) || it.Time.Before(start.Add(-3*time.Minute)) {
				continue
			}
			if !it.Complete && time.Since(start) < 60*time.Second {
				continue // wait for the remaining parts of a long reply
			}
			e.SMSMarkRead([]string{it.ID})
			saved := e.learnNumberFromReply(svc, it.Text) // the reply quotes this SIM's own number
			text := MaskPhoneNumbers(it.Text)
			res := OperatorSMSResult{Service: svc, Reply: text, From: it.Address, ReplyID: it.ID, Seconds: time.Since(start).Seconds(), NumberSaved: saved}
			e.logUSSD(USSDEntry{Time: time.Now(), Request: req, Reply: text, statusT: i18n.T("SMS reply", "Balasan SMS"), Via: "sms"})
			e.emit(Event{Type: "ussd", Level: "success", title: svc.Label, msg: i18n.Same(preview(text, 200)), Data: res})
			e.achieveCount("operator_query", 1)
			return res, nil
		}
	}
	err := i18n.Errorf("no reply from %s yet — replies can take a few minutes and will appear in the SMS inbox",
		"belum ada balasan dari %s — balasan bisa memakan beberapa menit dan akan muncul di kotak masuk SMS", svc.To)
	e.logUSSD(USSDEntry{Time: time.Now(), Request: req, errT: i18n.ErrText(err), Via: "sms"})
	return OperatorSMSResult{Service: svc}, err
}
