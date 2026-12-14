package modem

import (
	"encoding/json"
	"time"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

// Info identifies the module.
type Info struct {
	Manufacturer string `json:"manufacturer"`
	Model        string `json:"model"`
	ModelCode    string `json:"modelCode"`
	Firmware     string `json:"firmware"`
	Revision     string `json:"revision"`
	Serial       string `json:"serial"`
	IMEI         string `json:"imei"`
	USBMode      string `json:"usbMode,omitempty"`
	IsGL16       bool   `json:"isGL16"` // FM350-GL-16 variant (firmware 116xx)
}

// SimSlot is one +GTDUALSIM entry.
type SimSlot struct {
	Slot    int    `json:"slot"`
	Sub     string `json:"sub"`
	SysMode string `json:"sysMode"`
}

// SimInfo describes the SIM card.
type SimInfo struct {
	Status     string    `json:"status"` // READY, SIM PIN, SIM PUK, NOT INSERTED, ERROR
	Ready      bool      `json:"ready"`
	IMSI       string    `json:"imsi"`
	ICCID      string    `json:"iccid"`
	MCC        string    `json:"mcc"`
	MNC        string    `json:"mnc"`
	HomeName   string    `json:"homeName"` // operator derived from IMSI
	Type       string    `json:"type"`
	Slots      []SimSlot `json:"slots,omitempty"`
	PINEnabled *bool     `json:"pinEnabled,omitempty"`
	SMSC       string    `json:"smsc,omitempty"`
	// Number is the subscriber's own phone number (MSISDN). The SIM or eSIM
	// profile reports it only when the operator stored it (+CNUM); otherwise
	// the engine fills in the number it learned for this ICCID.
	Number       string    `json:"number,omitempty"`
	NumberSource string    `json:"numberSource,omitempty"` // sim | operator | user
	NumberAt     time.Time `json:"numberAt,omitzero"`
	// PINRetries / PUKRetries are the attempts left before the SIM locks (+EPINC).
	PINRetries  *int      `json:"pinRetries,omitempty"`
	PUKRetries  *int      `json:"pukRetries,omitempty"`
	LastChecked time.Time `json:"lastChecked"`
}

// Cell is a serving or neighbour cell from +GTCCINFO.
type Cell struct {
	Serving   bool     `json:"serving"`
	RAT       string   `json:"rat"` // UMTS / LTE / NR
	MCC       string   `json:"mcc,omitempty"`
	MNC       string   `json:"mnc,omitempty"`
	TAC       int64    `json:"tac,omitempty"`
	CellID    int64    `json:"cellId,omitempty"`
	ENB       int64    `json:"enb,omitempty"`
	Sector    int64    `json:"sector,omitempty"`
	ARFCN     int      `json:"arfcn"`
	PCI       int      `json:"pci"`
	Band      string   `json:"band"`
	BandNum   int      `json:"bandNum"`
	Bandwidth float64  `json:"bandwidthMHz,omitempty"`
	RSRP      *float64 `json:"rsrp,omitempty"`
	RSRQ      *float64 `json:"rsrq,omitempty"`
	SINR      *float64 `json:"sinr,omitempty"`
	RSCP      *float64 `json:"rscp,omitempty"`
	ECNO      *float64 `json:"ecno,omitempty"`
}

// CACell is a component carrier from +GTCAINFO.
type CACell struct {
	Name         string   `json:"name"` // PCC / SCC 1 ...
	Primary      bool     `json:"primary"`
	Upload       bool     `json:"upload"`
	RAT          string   `json:"rat"`
	Band         string   `json:"band"`
	PCI          int      `json:"pci"`
	ARFCN        int      `json:"arfcn"`
	DLBandwidth  float64  `json:"dlBandwidthMHz"`
	ULBandwidth  float64  `json:"ulBandwidthMHz"`
	DLMIMO       int      `json:"dlMimo"`
	ULMIMO       int      `json:"ulMimo"`
	DLModulation string   `json:"dlModulation"`
	ULModulation string   `json:"ulModulation"`
	RSRP         *float64 `json:"rsrp,omitempty"`
}

// Registration summarizes CREG/CGREG/CEREG/C5GREG.
type Registration struct {
	Registered bool   `json:"registered"`
	Roaming    bool   `json:"roaming"`
	State      string `json:"state"` // registered, searching, denied, unknown, not_registered
	Source     string `json:"source"`
}

// Signal is the radio snapshot.
type Signal struct {
	Operator     string       `json:"operator"`
	PLMN         string       `json:"plmn,omitempty"`
	AcT          AcT          `json:"act"`
	Tech         string       `json:"tech"` // display, e.g. "4G+", "5G NSA"
	Registration Registration `json:"registration"`
	CSQ          int          `json:"csq"`
	RSSI         *float64     `json:"rssi,omitempty"`
	Percent      int          `json:"percent"`
	Score        int          `json:"score"`
	Bars         int          `json:"bars"`
	Quality      string       `json:"quality"`
	Serving      *Cell        `json:"serving,omitempty"`
	NR           *NRLeg       `json:"nr,omitempty"`
	Cells        []Cell       `json:"cells"`
	CA           []CACell     `json:"ca"`
	CABands      string       `json:"caBands,omitempty"`
	ULBands      string       `json:"ulBands,omitempty"`
	TotalBWMHz   float64      `json:"totalBandwidthMHz,omitempty"`
	Temperature  *float64     `json:"temperature,omitempty"`
	Attached     bool         `json:"attached"`
	Updated      time.Time    `json:"updated"`
}

// NRLeg holds 5G NR values (from +CESQ SS fields or an NR serving cell).
type NRLeg struct {
	RSRP *float64 `json:"rsrp,omitempty"`
	RSRQ *float64 `json:"rsrq,omitempty"`
	SINR *float64 `json:"sinr,omitempty"`
	Band string   `json:"band,omitempty"`
	PCI  int      `json:"pci,omitempty"`
}

// PDPInfo is the data context state.
type PDPInfo struct {
	Active  bool     `json:"active"`
	IP      string   `json:"ip"`
	IPv6    string   `json:"ipv6,omitempty"`
	DNS     []string `json:"dns"`
	APN     string   `json:"apn"`
	NetAPN  string   `json:"netApn,omitempty"` // APN reported by the network (+CGCONTRDP)
	PDPType string   `json:"pdpType"`

	Defs []PDPDefinition `json:"-"` // every defined context, read along with this one
}

// BandCaps lists what +GTACT=? reports.
type BandCaps struct {
	RATs  []int `json:"rats"`
	Pref  []int `json:"pref"`
	UMTS  []int `json:"umts"`
	LTE   []int `json:"lte"`
	NR    []int `json:"nr"`
	Valid bool  `json:"valid"`
}

// BandConfig is the current +GTACT? setting.
type BandConfig struct {
	RAT   int    `json:"rat"`
	Pref1 int    `json:"pref1"`
	Pref2 int    `json:"pref2"`
	UMTS  []int  `json:"umts"`
	LTE   []int  `json:"lte"`
	NR    []int  `json:"nr"`
	All   bool   `json:"all"` // band list "0" or equal to all supported
	Raw   string `json:"raw"`
}

// Operator is an entry of the AT+COPS=? scan.
type Operator struct {
	Status   int    `json:"status"` // 0 unknown 1 available 2 current 3 forbidden
	Long     string `json:"long"`
	Short    string `json:"short"`
	PLMN     string `json:"plmn"`
	AcT      int    `json:"act"`
	Tech     string `json:"tech"`
	StatText string `json:"statusText"`
}

// NetworkMode is a user-facing preset of +GTACT RAT settings.
type NetworkMode struct {
	ID    string `json:"id"`
	RAT   int    `json:"rat"`
	Pref1 int    `json:"pref1"`
	Pref2 int    `json:"pref2"`
	Label string `json:"label"`
	UMTS  bool   `json:"umts"`
	LTE   bool   `json:"lte"`
	NR    bool   `json:"nr"`
}

// NetworkModes lists known presets. Only those whose RAT appears in
// +GTACT=? are offered to the user.
var NetworkModes = []NetworkMode{
	{ID: "auto", RAT: 20, Pref1: 6, Pref2: 3, Label: "Automatic 5G/4G/3G (recommended)", UMTS: true, LTE: true, NR: true},
	{ID: "nr_lte", RAT: 17, Pref1: 6, Pref2: 3, Label: "5G + 4G", LTE: true, NR: true},
	{ID: "lte", RAT: 2, Pref1: 3, Pref2: 3, Label: "4G LTE only", LTE: true},
	{ID: "nr", RAT: 14, Pref1: 6, Pref2: 6, Label: "5G only (SA)", NR: true},
	{ID: "lte_umts", RAT: 4, Pref1: 3, Pref2: 2, Label: "4G + 3G", UMTS: true, LTE: true},
	{ID: "umts", RAT: 1, Pref1: 2, Pref2: 2, Label: "3G only", UMTS: true},
}

var networkModeNames = map[string]i18n.Text{
	"auto":     i18n.T("Automatic 5G/4G/3G (recommended)", "Otomatis 5G/4G/3G (disarankan)"),
	"nr_lte":   i18n.T("5G + 4G", "5G + 4G"),
	"lte":      i18n.T("4G LTE only", "4G LTE saja"),
	"nr":       i18n.T("5G only (SA)", "5G saja (SA)"),
	"lte_umts": i18n.T("4G + 3G", "4G + 3G"),
	"umts":     i18n.T("3G only", "3G saja"),
}

// Text names the preset in both languages.
func (m NetworkMode) Text() i18n.Text {
	if t, ok := networkModeNames[m.ID]; ok {
		return t
	}
	return i18n.T(m.Label, m.Label)
}

// Name names the preset in the active language.
func (m NetworkMode) Name() string { return m.Text().String() }

// MarshalJSON sends the label in the active language.
func (m NetworkMode) MarshalJSON() ([]byte, error) {
	type plain NetworkMode
	p := plain(m)
	p.Label = m.Name()
	return json.Marshal(p)
}

// ModeByID returns the preset for id.
func ModeByID(id string) (NetworkMode, bool) {
	for _, m := range NetworkModes {
		if m.ID == id {
			return m, true
		}
	}
	return NetworkMode{}, false
}

// ModeByRAT returns the preset matching a RAT code.
func ModeByRAT(rat int) (NetworkMode, bool) {
	for _, m := range NetworkModes {
		if m.RAT == rat {
			return m, true
		}
	}
	return NetworkMode{}, false
}
