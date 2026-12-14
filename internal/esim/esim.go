// Package esim is a Local Profile Assistant (GSMA SGP.22) for the FM350
// eUICC. APDUs are carried over the shared AT port with AT+CCHO / AT+CGLA /
// AT+CCHC (3GPP TS 27.007 §8.43-8.45, verified on FM350-GL firmware), with an
// AT+CSIM fallback. Profile logic is provided by github.com/damonto/euicc-go.
package esim

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/damonto/euicc-go/bertlv"
	"github.com/damonto/euicc-go/driver"
	"github.com/damonto/euicc-go/driver/iso7816"
	"github.com/damonto/euicc-go/lpa"
	sgp22 "github.com/damonto/euicc-go/v2"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/at"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/logx"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/modem"
)

const apduTimeout = 45 * time.Second

// ----------------------------------------------------------------------------
// Smart card channels over AT

// cglaChannel implements driver.SmartCardChannel with CCHO/CGLA/CCHC.
type cglaChannel struct {
	p       *at.Port
	session int
}

var _ driver.SmartCardChannel = (*cglaChannel)(nil)

func (c *cglaChannel) Connect() error {
	select {
	case <-c.p.Closed():
		return at.ErrClosed
	default:
		return nil
	}
}

func (c *cglaChannel) Disconnect() error {
	if c.session > 0 {
		return c.CloseLogicalChannel(byte(c.session))
	}
	return nil
}

func send(p *at.Port, cmd string, t time.Duration) (*at.Response, error) {
	r, err := p.Send(cmd, t)
	if err == nil {
		err = r.Err()
	}
	return r, err
}

func (c *cglaChannel) OpenLogicalChannel(aid []byte) (byte, error) {
	r, err := send(c.p, fmt.Sprintf(`AT+CCHO="%X"`, aid), 10*time.Second)
	if err != nil {
		return 0, err
	}
	id := modem.ParseCCHO(r.Lines)
	if id <= 0 {
		return 0, i18n.Err("the modem did not return a logical channel number", "modem tidak mengembalikan nomor kanal logis")
	}
	if id > 19 {
		_, _ = send(c.p, fmt.Sprintf("AT+CCHC=%d", id), 5*time.Second)
		return 0, errSessionRange
	}
	c.session = id
	return byte(id), nil
}

var errSessionRange = i18n.NewError("the channel session number is outside the ISO 7816 range", "nomor sesi kanal di luar rentang ISO 7816")

func (c *cglaChannel) Transmit(command []byte) ([]byte, error) {
	if c.session <= 0 {
		return nil, i18n.Err("the eUICC channel is not open yet", "kanal eUICC belum dibuka")
	}
	h := strings.ToUpper(hex.EncodeToString(command))
	r, err := send(c.p, fmt.Sprintf(`AT+CGLA=%d,%d,"%s"`, c.session, len(h), h), apduTimeout)
	if err != nil {
		return nil, err
	}
	return parseAPDUResponse(r.Lines, "+CGLA:")
}

func (c *cglaChannel) CloseLogicalChannel(byte) error {
	if c.session <= 0 {
		return nil
	}
	id := c.session
	c.session = 0
	_, err := send(c.p, fmt.Sprintf("AT+CCHC=%d", id), 5*time.Second)
	return err
}

func parseAPDUResponse(lines []string, prefix string) ([]byte, error) {
	f := at.Fields(at.Value(lines, prefix))
	if len(f) < 2 {
		return nil, i18n.Errorf("invalid %s response", "respons %s tidak valid", strings.TrimSuffix(prefix, ":"))
	}
	b, err := hex.DecodeString(strings.TrimSpace(f[1]))
	if err != nil || len(b) < 2 {
		return nil, i18n.Errorf("invalid APDU response: %q", "respons APDU tidak valid: %q", f[1])
	}
	return b, nil
}

// csimTransport implements iso7816.Transmitter with AT+CSIM (basic channel
// access; logical channels are managed with MANAGE CHANNEL APDUs).
type csimTransport struct{ p *at.Port }

func (t *csimTransport) Transmit(_ context.Context, command []byte) ([]byte, error) {
	h := strings.ToUpper(hex.EncodeToString(command))
	r, err := send(t.p, fmt.Sprintf(`AT+CSIM=%d,"%s"`, len(h), h), apduTimeout)
	if err != nil {
		return nil, err
	}
	return parseAPDUResponse(r.Lines, "+CSIM:")
}

func (t *csimTransport) Close() error { return nil }

// ----------------------------------------------------------------------------
// Data model

// Profile is an eSIM profile on the eUICC.
type Profile struct {
	ICCID             string `json:"iccid"`
	ISDPAID           string `json:"isdpAid"`
	Enabled           bool   `json:"enabled"`
	State             string `json:"state"`
	Nickname          string `json:"nickname"`
	Provider          string `json:"provider"`
	Name              string `json:"name"`
	Class             string `json:"class"`
	Icon              string `json:"icon,omitempty"` // data URL
	MCC               string `json:"mcc,omitempty"`
	MNC               string `json:"mnc,omitempty"`
	DisableNotAllowed bool   `json:"disableNotAllowed,omitempty"`
	DeleteNotAllowed  bool   `json:"deleteNotAllowed,omitempty"`
	// Number is the profile's phone number when the app knows it (filled
	// by the engine from the numbers it remembers per ICCID).
	Number       string `json:"number,omitempty"`
	NumberSource string `json:"numberSource,omitempty"`
}

// DisplayName is the nickname, else the profile/provider name.
func (p Profile) DisplayName() string {
	for _, s := range []string{p.Nickname, p.Name, p.Provider} {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return p.ICCID
}

// Notification is a pending eUICC notification for an SM-DP+.
type Notification struct {
	Sequence  int64  `json:"sequence"`
	Operation string `json:"operation"` // install / enable / disable / delete
	Address   string `json:"address"`
	ICCID     string `json:"iccid"`
}

// Info summarizes the eUICC.
type Info struct {
	EID           string         `json:"eid"`
	DefaultSMDP   string         `json:"defaultSmdp"`
	RootSMDS      string         `json:"rootSmds"`
	SGP22Version  string         `json:"sgp22Version,omitempty"`
	FirmwareVer   string         `json:"firmwareVersion,omitempty"`
	FreeNVM       int64          `json:"freeNvmBytes"` // -1 unknown
	Accreditation string         `json:"accreditation,omitempty"`
	Profiles      []Profile      `json:"profiles"`
	Notifications []Notification `json:"notifications"`
	Transport     string         `json:"transport"` // CCHO/CGLA or CSIM
	Updated       time.Time      `json:"updated"`
}

// EnabledProfile returns the enabled profile, if any.
func (i Info) EnabledProfile() (Profile, bool) {
	for _, p := range i.Profiles {
		if p.Enabled {
			return p, true
		}
	}
	return Profile{}, false
}

// ----------------------------------------------------------------------------
// Manager

// Manager serializes LPA operations on the current AT port.
type Manager struct {
	mu        sync.Mutex
	port      func() *at.Port
	transport string // "", "cgla", "csim"
	logger    *slog.Logger
}

// NewManager creates a manager; port returns the live AT port (nil when the
// modem is absent).
func NewManager(port func() *at.Port) *Manager {
	return &Manager{port: port, logger: slog.New(logHandler{})}
}

// ErrNoModem is returned when no AT port is available.
var ErrNoModem = i18n.NewError("the modem is not ready / not detected", "modem belum siap / tidak terdeteksi")

// ErrNotEUICC is returned when the card in the active slot is a classic SIM
// card: digital eSIM profiles live only on an eUICC (an eSIM card or a
// built-in eSIM chip).
var ErrNotEUICC = i18n.NewError(
	"the active slot holds a classic SIM card, not an eUICC — eSIM profiles need an eSIM card or a built-in eSIM chip",
	"slot aktif berisi kartu SIM biasa, bukan eUICC — profil eSIM memerlukan kartu eSIM atau chip eSIM tertanam")

func (m *Manager) client() (*lpa.Client, string, error) {
	p := m.port()
	if p == nil {
		return nil, "", ErrNoModem
	}
	try := func(kind string) (*lpa.Client, error) {
		var ch driver.SmartCardChannel
		if kind == "cgla" {
			ch = &cglaChannel{p: p}
		} else {
			ch = iso7816.NewChannel(&csimTransport{p: p}, iso7816.WithTimeout(apduTimeout))
		}
		return lpa.New(&lpa.Options{Channel: ch, Logger: m.logger, Timeout: 60 * time.Second})
	}
	order := []string{"cgla", "csim"}
	if m.transport == "csim" {
		order = []string{"csim", "cgla"}
	}
	var firstErr error
	for _, kind := range order {
		c, err := try(kind)
		if err == nil {
			m.transport = kind
			return c, kind, nil
		}
		if errors.Is(err, at.ErrClosed) {
			return nil, "", ErrNoModem
		}
		if firstErr == nil {
			firstErr = err
		}
		if m.transport == kind {
			break // known-good transport failed: the card is the problem
		}
	}
	if isNotFound(firstErr) {
		return nil, "", ErrNotEUICC
	}
	return nil, "", i18n.Errorf("cannot open the eUICC: %w", "tidak dapat membuka eUICC: %w", firstErr)
}

func isNotFound(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "6a82") || strings.Contains(s, "not found") || strings.Contains(s, "unknown")
}

func (m *Manager) with(fn func(c *lpa.Client) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, _, err := m.client()
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	return fn(c)
}

// Transport returns the APDU transport in use.
func (m *Manager) Transport() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch m.transport {
	case "cgla":
		return "AT+CCHO/CGLA"
	case "csim":
		return "AT+CSIM"
	}
	return ""
}

func convertProfile(p *sgp22.ProfileInfo) Profile {
	out := Profile{
		ICCID:             p.ICCID.String(),
		ISDPAID:           p.ISDPAID.String(),
		Enabled:           p.ProfileState == sgp22.ProfileEnabled,
		State:             p.ProfileState.String(),
		Nickname:          p.ProfileNickname,
		Provider:          p.ServiceProviderName,
		Name:              p.ProfileName,
		Class:             p.ProfileClass.String(),
		MCC:               p.ProfileOwner.MCC(),
		MNC:               p.ProfileOwner.MNC(),
		DisableNotAllowed: p.ProfilePolicyRules.DisablingNotAllowed,
		DeleteNotAllowed:  p.ProfilePolicyRules.DeletionNotAllowed,
	}
	if p.Icon.Valid() {
		out.Icon = "data:" + p.Icon.FileType() + ";base64," + base64.StdEncoding.EncodeToString(p.Icon)
	}
	return out
}

var opNames = map[sgp22.NotificationEvent]string{
	sgp22.NotificationEventInstall: "install",
	sgp22.NotificationEventEnable:  "enable",
	sgp22.NotificationEventDisable: "disable",
	sgp22.NotificationEventDelete:  "delete",
}

// Info reads the EID, addresses, memory, profiles and pending notifications.
func (m *Manager) Info() (Info, error) {
	info := Info{FreeNVM: -1, Updated: time.Now()}
	err := m.with(func(c *lpa.Client) error {
		eid, err := c.EID()
		if err != nil {
			return i18n.Errorf("reading the EID: %w", "membaca EID: %w", err)
		}
		info.EID = strings.ToUpper(hex.EncodeToString(eid))
		if addr, err := c.EUICCConfiguredAddresses(); err == nil {
			info.DefaultSMDP, info.RootSMDS = addr.DefaultSMDPAddress, addr.RootSMDSAddress
		}
		if t, err := c.EUICCInfo2(); err == nil && t != nil {
			parseInfo2(t, &info)
		}
		list, err := c.ListProfile(nil, nil)
		if err != nil {
			return i18n.Errorf("reading the profile list: %w", "membaca daftar profil: %w", err)
		}
		for _, p := range list {
			info.Profiles = append(info.Profiles, convertProfile(p))
		}
		if ns, err := c.ListNotification(); err == nil {
			for _, n := range ns {
				info.Notifications = append(info.Notifications, Notification{
					Sequence: int64(n.SequenceNumber), Operation: opNames[n.ProfileManagementOperation],
					Address: n.Address, ICCID: n.ICCID.String(),
				})
			}
		}
		return nil
	})
	info.Transport = m.Transport()
	if info.Profiles == nil {
		info.Profiles = []Profile{}
	}
	if info.Notifications == nil {
		info.Notifications = []Notification{}
	}
	return info, err
}

func version(b []byte) string {
	if len(b) != 3 {
		return ""
	}
	return fmt.Sprintf("%d.%d.%d", b[0], b[1], b[2])
}

func parseInfo2(t *bertlv.TLV, info *Info) {
	if v := t.First(bertlv.ContextSpecific.Primitive(2)); v != nil {
		info.SGP22Version = version(v.Value)
	}
	if v := t.First(bertlv.ContextSpecific.Primitive(3)); v != nil {
		info.FirmwareVer = version(v.Value)
	}
	if v := t.First(bertlv.Universal.Primitive(12)); v != nil {
		info.Accreditation = string(v.Value)
	}
	if v := t.First(bertlv.ContextSpecific.Primitive(4)); v != nil {
		// extCardResource: 81 installedApps, 82 freeNVM, 83 freeVolatile
		b := v.Value
		for i := 0; i+2 <= len(b); {
			tag, l := b[i], int(b[i+1])
			if i+2+l > len(b) {
				break
			}
			if tag == 0x82 {
				var n int64
				for _, x := range b[i+2 : i+2+l] {
					n = n<<8 | int64(x)
				}
				info.FreeNVM = n
			}
			i += 2 + l
		}
	}
}

func iccidOf(s string) (sgp22.ICCID, error) {
	s = strings.TrimSpace(strings.TrimRight(strings.ToUpper(s), "F"))
	if len(s) < 18 || len(s) > 20 {
		return nil, i18n.Err("invalid ICCID", "ICCID tidak valid")
	}
	return sgp22.NewICCID(s)
}

// Enable switches to the given profile (the eUICC disables the current one).
func (m *Manager) Enable(iccid string) error {
	id, err := iccidOf(iccid)
	if err != nil {
		return err
	}
	return m.with(func(c *lpa.Client) error { return explain(c.EnableProfile(id, true)) })
}

// Disable disables the given profile.
func (m *Manager) Disable(iccid string) error {
	id, err := iccidOf(iccid)
	if err != nil {
		return err
	}
	return m.with(func(c *lpa.Client) error { return explain(c.DisableProfile(id, true)) })
}

// Delete deletes a (disabled) profile.
func (m *Manager) Delete(iccid string) error {
	id, err := iccidOf(iccid)
	if err != nil {
		return err
	}
	return m.with(func(c *lpa.Client) error { return explain(c.DeleteProfile(id)) })
}

// SetNickname sets a profile nickname (max 64 bytes UTF-8).
func (m *Manager) SetNickname(iccid, nickname string) error {
	id, err := iccidOf(iccid)
	if err != nil {
		return err
	}
	nickname = strings.TrimSpace(nickname)
	if len(nickname) > 64 {
		return i18n.Err("the nickname can be at most 64 bytes", "nama panggilan maksimal 64 byte")
	}
	return m.with(func(c *lpa.Client) error { return explain(c.SetNickname(id, nickname)) })
}

// SetDefaultSMDP sets (or clears with "") the default SM-DP+ address.
func (m *Manager) SetDefaultSMDP(addr string) error {
	addr = strings.TrimSpace(addr)
	return m.with(func(c *lpa.Client) error { return explain(c.SetDefaultDPAddress(addr)) })
}

// DownloadRequest describes a profile download.
type DownloadRequest struct {
	ActivationCode   string `json:"activationCode"` // "LPA:1$smdp$matchingId" (QR content)
	SMDP             string `json:"smdp"`           // alternative to ActivationCode
	MatchingID       string `json:"matchingId"`
	ConfirmationCode string `json:"confirmationCode"`
	IMEI             string `json:"-"`
}

// DownloadResult reports the installed profile.
type DownloadResult struct {
	ICCID    string `json:"iccid"`
	Provider string `json:"provider"`
	Name     string `json:"name"`
}

// ParseActivationCode normalizes user input into an activation code.
func ParseActivationCode(req DownloadRequest) (*lpa.ActivationCode, error) {
	code := strings.TrimSpace(req.ActivationCode)
	code = strings.TrimPrefix(strings.TrimPrefix(code, "LPA:"), "lpa:")
	var ac lpa.ActivationCode
	if code != "" {
		if !strings.HasPrefix(code, "1$") {
			return nil, i18n.Err("unrecognised activation code format (it must be LPA:1$address$code)", "format kode aktivasi tidak dikenal (harus LPA:1$alamat$kode)")
		}
		if err := ac.UnmarshalText([]byte("LPA:" + code)); err != nil {
			return nil, i18n.Errorf("invalid activation code: %w", "kode aktivasi tidak valid: %w", err)
		}
	} else {
		host := strings.TrimSpace(req.SMDP)
		host = strings.TrimPrefix(strings.TrimPrefix(host, "https://"), "http://")
		host = strings.TrimSuffix(host, "/")
		if host == "" {
			return nil, i18n.Err("enter the activation code (QR) or the SM-DP+ address", "isi kode aktivasi (QR) atau alamat SM-DP+")
		}
		u, err := url.Parse("https://" + host)
		if err != nil || u.Host == "" {
			return nil, i18n.Err("invalid SM-DP+ address", "alamat SM-DP+ tidak valid")
		}
		ac.SMDP = u
		ac.MatchingID = strings.TrimSpace(req.MatchingID)
	}
	if ac.SMDP == nil || ac.SMDP.Host == "" {
		return nil, i18n.Err("the SM-DP+ address is empty", "alamat SM-DP+ kosong")
	}
	ac.ConfirmationCode = strings.TrimSpace(req.ConfirmationCode)
	ac.IMEI = strings.TrimSpace(req.IMEI)
	return &ac, nil
}

var stageText = map[lpa.DownloadStage]i18n.Text{
	lpa.DownloadStageAuthenticateClient: i18n.T("Authenticating the eUICC with the operator's server (SM-DP+)", "Mengautentikasi eUICC ke server operator (SM-DP+)"),
	lpa.DownloadStageAuthenticateServer: i18n.T("Verifying the server and preparing the profile", "Memverifikasi server dan menyiapkan profil"),
	lpa.DownloadStageInstall:            i18n.T("Installing the profile on the eSIM", "Memasang profil ke eSIM"),
}

// Download installs a profile. progress receives human readable steps.
func (m *Manager) Download(ctx context.Context, req DownloadRequest, progress func(string)) (DownloadResult, error) {
	if progress == nil {
		progress = func(string) {}
	}
	ac, err := ParseActivationCode(req)
	if err != nil {
		return DownloadResult{}, err
	}
	if ac.IMEI == "" {
		return DownloadResult{}, i18n.Err("the modem's IMEI has not been read yet", "IMEI modem belum terbaca")
	}
	var res DownloadResult
	err = m.with(func(c *lpa.Client) error {
		var meta *sgp22.ProfileInfo
		var ccNeeded bool
		_, err := c.DownloadProfile(ctx, ac, &lpa.DownloadOptions{
			OnProgress: func(s lpa.DownloadStage) {
				if t, ok := stageText[s]; ok {
					progress(t.String())
				}
			},
			OnConfirm: func(md *sgp22.ProfileInfo) bool {
				meta = md
				if md != nil {
					progress(i18n.F("Profile found: %s %s", "Profil ditemukan: %s %s", md.ServiceProviderName, md.ProfileName))
				}
				return true
			},
			OnEnterConfirmationCode: func() string {
				ccNeeded = true
				return ""
			},
		})
		if meta != nil {
			res = DownloadResult{ICCID: meta.ICCID.String(), Provider: meta.ServiceProviderName, Name: meta.ProfileName}
		}
		if err != nil && ccNeeded {
			return i18n.Err("this profile needs a confirmation code from the operator — fill in the Confirmation code field and try again",
				"profil ini memerlukan kode konfirmasi dari operator — isi kolom Kode Konfirmasi lalu coba lagi")
		}
		return explain(err)
	})
	if err != nil {
		return res, err
	}
	progress(i18n.S("Sending the installation notification to the operator", "Mengirim notifikasi pemasangan ke operator"))
	m.processNotificationsSilently()
	return res, nil
}

// Discover queries an SM-DS (root SM-DS when address is empty) for profiles
// waiting for this eUICC. Returns activation codes.
func (m *Manager) Discover(address, imei string) ([]string, error) {
	var out []string
	err := m.with(func(c *lpa.Client) error {
		addr := strings.TrimSpace(address)
		if addr == "" {
			a, err := c.EUICCConfiguredAddresses()
			if err != nil {
				return err
			}
			addr = a.RootSMDSAddress
		}
		if addr == "" {
			addr = "lpa.ds.gsma.com"
		}
		imeiBytes, err := sgp22.NewIMEI(imei)
		if err != nil {
			return i18n.Err("the modem's IMEI is not valid", "IMEI modem tidak valid")
		}
		entries, err := c.Discovery(&url.URL{Scheme: "https", Host: addr}, imeiBytes)
		if err != nil {
			return explain(err)
		}
		for _, e := range entries {
			out = append(out, fmt.Sprintf("LPA:1$%s$%s", e.Address, e.EventID))
		}
		return nil
	})
	return out, err
}

// ProcessNotifications sends pending notifications to their SM-DP+ servers
// and removes the delivered ones.
func (m *Manager) ProcessNotifications() (sent, failed int, err error) {
	err = m.with(func(c *lpa.Client) error {
		list, err := c.RetrieveNotificationList(nil)
		if err != nil {
			return err
		}
		for _, n := range list {
			if n == nil || n.Notification == nil {
				continue
			}
			if herr := c.HandleNotification(n); herr != nil {
				failed++
				logx.Warnf("esim", "notification #%d to %s failed: %v", n.Notification.SequenceNumber, n.Notification.Address, herr)
				continue
			}
			if rerr := c.RemoveNotificationFromList(n.Notification.SequenceNumber); rerr != nil {
				logx.Warnf("esim", "removing notification #%d: %v", n.Notification.SequenceNumber, rerr)
			}
			sent++
		}
		return nil
	})
	return
}

func (m *Manager) processNotificationsSilently() {
	if s, f, err := m.ProcessNotifications(); err != nil {
		logx.Warnf("esim", "processing notifications: %v", err)
	} else if s+f > 0 {
		logx.Infof("esim", "eSIM notifications: %d sent, %d pending", s, f)
	}
}

// RemoveNotification deletes a pending notification without sending it.
func (m *Manager) RemoveNotification(seq int64) error {
	return m.with(func(c *lpa.Client) error {
		return c.RemoveNotificationFromList(sgp22.SequenceNumber(seq))
	})
}

// AfterChange sends notifications generated by an enable/disable/delete in
// the background (they need internet; failures are retried later).
func (m *Manager) AfterChange() {
	go func() {
		time.Sleep(15 * time.Second)
		m.processNotificationsSilently()
	}()
}

func explain(err error) error {
	if err == nil {
		return nil
	}
	var pe sgp22.ProfileOperationError
	if errors.As(err, &pe) {
		switch pe.Result {
		case sgp22.ProfileOperationResultICCIDOrAIDNotFound:
			return i18n.Err("the profile was not found on the eSIM", "profil tidak ditemukan di eSIM")
		case sgp22.ProfileOperationResultProfileNotInDisabledState:
			if pe.Operation == sgp22.DisableProfile {
				return i18n.Err("the profile is already disabled", "profil sudah dalam keadaan nonaktif")
			}
			if pe.Operation == sgp22.DeleteProfile {
				return i18n.Err("the profile is still enabled — disable it before deleting", "profil masih aktif — nonaktifkan dulu sebelum menghapus")
			}
			return i18n.Err("the profile is already enabled", "profil sudah aktif")
		case sgp22.ProfileOperationResultDisallowedByPolicy:
			return i18n.Err("the operation is refused by the profile policy (operator rules)", "operasi ditolak oleh kebijakan profil (aturan operator)")
		case sgp22.ProfileOperationResultCATBusy:
			return i18n.Err("the eSIM is busy, try again in a few seconds", "eSIM sedang sibuk, coba lagi beberapa detik lagi")
		}
	}
	var ae sgp22.AuthenticateResponseError
	if errors.As(err, &ae) {
		return i18n.Errorf("authentication with the operator's server failed (%s)", "autentikasi server operator gagal (%s)", ae.ErrorCode)
	}
	var le sgp22.LoadBoundProfilePackageError
	if errors.As(err, &le) {
		switch le.ErrorReason {
		case sgp22.BPPErrorReasonInstallFailedDueToICCIDAlreadyExistsOnEUICC:
			return i18n.Err("this profile is already installed on the eSIM", "profil ini sudah terpasang di eSIM")
		case sgp22.BPPErrorReasonInstallFailedDueToInsufficientMemoryForProfile:
			return i18n.Err("not enough eSIM memory — delete profiles you do not use", "memori eSIM tidak cukup — hapus profil yang tidak dipakai")
		}
		return i18n.Errorf("installing the profile failed (%s)", "pemasangan profil gagal (%s)", le.Error())
	}
	var sc sgp22.StatusCodeData
	if errors.As(err, &sc) {
		return i18n.Errorf("the operator's server refused: %s", "server operator menolak: %s", sc.Error())
	}
	return err
}

// ----------------------------------------------------------------------------
// slog → logx bridge

type logHandler struct{}

func (logHandler) Enabled(_ context.Context, l slog.Level) bool { return l >= slog.LevelInfo }
func (logHandler) Handle(_ context.Context, r slog.Record) error {
	var b strings.Builder
	b.WriteString(r.Message)
	r.Attrs(func(a slog.Attr) bool {
		b.WriteString(" " + a.Key + "=" + a.Value.String())
		return true
	})
	switch {
	case r.Level >= slog.LevelError:
		logx.Errorf("esim", "%s", b.String())
	case r.Level >= slog.LevelWarn:
		logx.Warnf("esim", "%s", b.String())
	default:
		logx.Infof("esim", "%s", b.String())
	}
	return nil
}
func (h logHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h logHandler) WithGroup(string) slog.Handler      { return h }
