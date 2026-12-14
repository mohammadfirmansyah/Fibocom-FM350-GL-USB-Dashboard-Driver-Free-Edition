package modem

import (
	"strings"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

// APNProfile is a suggested data profile for an operator.
type APNProfile struct {
	APN      string `json:"apn"`
	User     string `json:"user,omitempty"`
	Password string `json:"password,omitempty"`
	Auth     string `json:"auth,omitempty"` // none|pap|chap
	Note     string `json:"note,omitempty"`
}

// OperatorEntry describes a home network (by IMSI MCC+MNC).
type OperatorEntry struct {
	Name     string       `json:"name"`
	Country  string       `json:"country"`
	Profiles []APNProfile `json:"profiles"`
	USSD     []USSDCode   `json:"ussd,omitempty"`
	SMS      []SMSService `json:"sms,omitempty"`
}

// USSDCode is a commonly used operator shortcode.
type USSDCode struct {
	Code  string    `json:"code"`
	Label i18n.Text `json:"label"`
}

// SMSService is an operator self-service query answered by SMS. It replaces
// USSD where the modem cannot reach the operator's USSD gateway (no CS
// domain and no IMS, e.g. the FM350-GL on Smartfren's LTE/5G-only network).
type SMSService struct {
	ID       string    `json:"id"`
	Label    i18n.Text `json:"label"`
	To       string    `json:"to"`       // short code
	Text     string    `json:"text"`     // keyword sent
	Free     bool      `json:"free"`     // operator documents it as free of charge
	Replaces string    `json:"replaces"` // USSD code it stands in for
	Verified string    `json:"verified"` // where/when it was verified on this hardware
	// QuotesNumber: the reply states the subscriber's own number, so the app
	// can learn the SIM's phone number from it.
	QuotesNumber bool `json:"quotesNumber,omitempty"`
}

// usd builds a USSDCode.
func usd(code, en, id string) USSDCode { return USSDCode{Code: code, Label: i18n.T(en, id)} }

var smartfrenSMS = []SMSService{{
	ID: "smartfren-cek", Label: i18n.T("Check balance, data quota & validity", "Cek pulsa, kuota & masa aktif"),
	To: "995", Text: "CEK", Free: true, Replaces: "*999#", QuotesNumber: true, // "Your Smartfren Number 88…"
	Verified: "FM350-GL, Smartfren 5G NSA, 2026-12 (reply from 995 within ~5 s)",
}}

// operatorDB maps "MCCMNC" → operator data. Indonesian operators first.
var operatorDB = map[string]OperatorEntry{
	// --- Indonesia (510)
	"51001": {Name: "Indosat Ooredoo (IM3)", Country: "ID", Profiles: []APNProfile{
		{APN: "indosatgprs", User: "indosat", Password: "indosatgprs", Auth: "pap"}, {APN: "internet"}},
		USSD: []USSDCode{usd("*123#", "IM3 main menu", "Menu utama IM3"), usd("*388#", "Balance info", "Info pulsa"), usd("*123*7*1#", "Check data quota", "Cek kuota")}},
	"51021": {Name: "Indosat Ooredoo (IM3)", Country: "ID", Profiles: []APNProfile{
		{APN: "indosatgprs", User: "indosat", Password: "indosatgprs", Auth: "pap"}, {APN: "internet"}},
		USSD: []USSDCode{usd("*123#", "IM3 main menu", "Menu utama IM3"), usd("*388#", "Balance info", "Info pulsa")}},
	"51089": {Name: "Tri (3) Indonesia", Country: "ID", Profiles: []APNProfile{
		{APN: "3data", User: "3data", Password: "3data", Auth: "pap"}, {APN: "3gprs", User: "3gprs", Password: "3gprs", Auth: "pap"}},
		USSD: []USSDCode{usd("*123#", "Tri main menu", "Menu utama Tri"), usd("*111#", "Balance info", "Info pulsa")}},
	"51010": {Name: "Telkomsel", Country: "ID", Profiles: []APNProfile{
		{APN: "internet"}, {APN: "telkomsel", User: "wap", Password: "wap123", Auth: "pap"}},
		USSD: []USSDCode{usd("*888#", "Check balance & quota", "Cek pulsa & kuota"), usd("*363#", "Telkomsel menu", "Menu Telkomsel"), usd("*808#", "Package info", "Info paket")}},
	"51011": {Name: "XL Axiata (XLSmart)", Country: "ID", Profiles: []APNProfile{
		{APN: "internet"}, {APN: "www.xlgprs.net", User: "xlgprs", Password: "proxl", Auth: "pap"}},
		USSD: []USSDCode{usd("*123#", "XL menu", "Menu XL"), usd("*808#", "Check data quota", "Cek kuota")}},
	"51008": {Name: "AXIS", Country: "ID", Profiles: []APNProfile{
		{APN: "AXIS", User: "AXIS", Password: "123456", Auth: "pap"}, {APN: "internet"}},
		USSD: []USSDCode{usd("*123#", "AXIS menu", "Menu AXIS"), usd("*888#", "Check balance", "Cek pulsa")}},
	"51009": {Name: "Smartfren", Country: "ID", Profiles: []APNProfile{
		{APN: "internet", Note: "verified on FM350-GL"}, {APN: "Smartfren4G"}},
		USSD: []USSDCode{usd("*999#", "Check balance & quota", "Cek pulsa & kuota"), usd("*123#", "Smartfren menu", "Menu Smartfren")},
		SMS:  smartfrenSMS},
	"51028": {Name: "Smartfren", Country: "ID", Profiles: []APNProfile{
		{APN: "internet"}, {APN: "Smartfren4G"}},
		USSD: []USSDCode{usd("*999#", "Check balance & quota", "Cek pulsa & kuota"), usd("*123#", "Smartfren menu", "Menu Smartfren")},
		SMS:  smartfrenSMS},
	"51027": {Name: "Net1 Indonesia", Country: "ID", Profiles: []APNProfile{{APN: "internet"}}},

	// --- Southeast Asia
	"50212": {Name: "Maxis", Country: "MY", Profiles: []APNProfile{{APN: "unet", User: "maxis", Password: "wap", Auth: "pap"}}},
	"50213": {Name: "CelcomDigi", Country: "MY", Profiles: []APNProfile{{APN: "celcom3g"}}},
	"50216": {Name: "CelcomDigi", Country: "MY", Profiles: []APNProfile{{APN: "diginet"}}},
	"50218": {Name: "U Mobile", Country: "MY", Profiles: []APNProfile{{APN: "my3g"}}},
	"52501": {Name: "Singtel", Country: "SG", Profiles: []APNProfile{{APN: "e-ideas"}}},
	"52503": {Name: "M1", Country: "SG", Profiles: []APNProfile{{APN: "sunsurf", User: "65", Password: "user123", Auth: "pap"}}},
	"52505": {Name: "StarHub", Country: "SG", Profiles: []APNProfile{{APN: "shwap"}}},
	"51502": {Name: "Globe", Country: "PH", Profiles: []APNProfile{{APN: "internet.globe.com.ph"}}},
	"51503": {Name: "Smart", Country: "PH", Profiles: []APNProfile{{APN: "internet"}}},
	"52003": {Name: "AIS", Country: "TH", Profiles: []APNProfile{{APN: "internet"}}},
	"52004": {Name: "TrueMove H", Country: "TH", Profiles: []APNProfile{{APN: "internet"}}},
	"52005": {Name: "dtac", Country: "TH", Profiles: []APNProfile{{APN: "www.dtac.co.th"}}},
	"45201": {Name: "MobiFone", Country: "VN", Profiles: []APNProfile{{APN: "m-wap"}}},
	"45202": {Name: "VinaPhone", Country: "VN", Profiles: []APNProfile{{APN: "m3-world"}}},
	"45204": {Name: "Viettel", Country: "VN", Profiles: []APNProfile{{APN: "v-internet"}}},

	// --- Others
	"50501":  {Name: "Telstra", Country: "AU", Profiles: []APNProfile{{APN: "telstra.internet"}}},
	"50502":  {Name: "Optus", Country: "AU", Profiles: []APNProfile{{APN: "yesinternet"}}},
	"50503":  {Name: "Vodafone AU", Country: "AU", Profiles: []APNProfile{{APN: "live.vodafone.com"}}},
	"310260": {Name: "T-Mobile US", Country: "US", Profiles: []APNProfile{{APN: "fast.t-mobile.com"}}},
	"310410": {Name: "AT&T", Country: "US", Profiles: []APNProfile{{APN: "broadband"}}},
	"311480": {Name: "Verizon", Country: "US", Profiles: []APNProfile{{APN: "vzwinternet"}}},
	"23410":  {Name: "O2 UK", Country: "GB", Profiles: []APNProfile{{APN: "mobile.o2.co.uk", User: "o2web", Password: "password", Auth: "pap"}}},
	"23415":  {Name: "Vodafone UK", Country: "GB", Profiles: []APNProfile{{APN: "pp.vodafone.co.uk", User: "wap", Password: "wap", Auth: "pap"}}},
	"23420":  {Name: "Three UK", Country: "GB", Profiles: []APNProfile{{APN: "three.co.uk"}}},
	"23430":  {Name: "EE", Country: "GB", Profiles: []APNProfile{{APN: "everywhere", User: "eesecure", Password: "secure", Auth: "pap"}}},
	"26201":  {Name: "Telekom.de", Country: "DE", Profiles: []APNProfile{{APN: "internet.telekom"}}},
	"26202":  {Name: "Vodafone.de", Country: "DE", Profiles: []APNProfile{{APN: "web.vodafone.de"}}},
	"26203":  {Name: "O2 Germany", Country: "DE", Profiles: []APNProfile{{APN: "internet"}}},
	"405857": {Name: "Jio", Country: "IN", Profiles: []APNProfile{{APN: "jionet"}}},
	"40410":  {Name: "Airtel", Country: "IN", Profiles: []APNProfile{{APN: "airtelgprs.com"}}},
}

// networkNames maps serving PLMNs to friendly names (for +GTCCINFO MCC/MNC).
var networkNames = map[string]string{
	"51001": "Indosat Ooredoo Hutchison", "51021": "Indosat Ooredoo Hutchison", "51089": "Indosat Ooredoo Hutchison (Tri)",
	"51010": "Telkomsel", "51011": "XLSmart (XL Axiata)", "51008": "XLSmart (AXIS)", "51009": "XLSmart (Smartfren)",
	"51028": "XLSmart (Smartfren)", "51027": "Net1",
}

// LookupOperator finds the operator for an IMSI (tries 3-digit then 2-digit MNC).
func LookupOperator(imsi string) (mcc, mnc string, e OperatorEntry, ok bool) {
	imsi = strings.TrimSpace(imsi)
	if len(imsi) < 5 {
		return "", "", OperatorEntry{}, false
	}
	if len(imsi) >= 6 {
		if v, found := operatorDB[imsi[:6]]; found {
			return imsi[:3], imsi[3:6], v, true
		}
	}
	if v, found := operatorDB[imsi[:5]]; found {
		return imsi[:3], imsi[3:5], v, true
	}
	mcc = imsi[:3]
	// US/Canada/India use 3-digit MNCs.
	if strings.HasPrefix(mcc, "31") || mcc == "302" || mcc == "405" {
		return mcc, imsi[3:6], OperatorEntry{}, false
	}
	return mcc, imsi[3:5], OperatorEntry{}, false
}

// NetworkName returns a friendly name for a serving PLMN, or "".
func NetworkName(mcc, mnc string) string {
	if len(mnc) == 1 {
		mnc = "0" + mnc
	}
	return networkNames[mcc+mnc]
}

// SuggestAPN returns the best APN profile for an IMSI (fallback "internet").
func SuggestAPN(imsi string) (APNProfile, string) {
	if _, _, e, ok := LookupOperator(imsi); ok && len(e.Profiles) > 0 {
		return e.Profiles[0], e.Name
	}
	return APNProfile{APN: "internet"}, ""
}

var countryNames = map[string]i18n.Text{
	"ID": i18n.T("Indonesia", "Indonesia"), "MY": i18n.T("Malaysia", "Malaysia"), "SG": i18n.T("Singapore", "Singapura"),
	"PH": i18n.T("Philippines", "Filipina"), "TH": i18n.T("Thailand", "Thailand"), "VN": i18n.T("Vietnam", "Vietnam"),
	"AU": i18n.T("Australia", "Australia"), "US": i18n.T("United States", "Amerika Serikat"),
	"GB": i18n.T("United Kingdom", "Inggris"), "DE": i18n.T("Germany", "Jerman"), "IN": i18n.T("India", "India"),
}

// CountryName maps ISO codes used in the DB to a name in the active language.
func CountryName(code string) string {
	if t, ok := countryNames[code]; ok {
		return t.String()
	}
	return code
}
