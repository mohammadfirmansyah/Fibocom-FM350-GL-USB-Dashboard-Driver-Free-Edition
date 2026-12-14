package modem

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

// ----------------------------------------------------------------------------
// Radio access technology names

// RATName maps the +GTCCINFO <rat> field.
func RATName(code int) string {
	switch code {
	case 2:
		return "UMTS"
	case 4:
		return "LTE"
	case 9:
		return "NR"
	}
	return ""
}

// AcT describes the +COPS access technology (3GPP TS 27.007).
type AcT struct {
	Code  int    `json:"code"`
	Name  string `json:"name"`  // descriptive
	Short string `json:"short"` // 2G/3G/4G/5G NSA/5G SA
	Gen   int    `json:"gen"`   // 2..5
}

// ParseAcT maps a +COPS <AcT> value.
func ParseAcT(code int) AcT {
	switch code {
	case 0, 1:
		return AcT{code, "GSM", "2G", 2}
	case 3:
		return AcT{code, "EDGE", "2G", 2}
	case 8:
		return AcT{code, "EC-GSM-IoT", "2G", 2}
	case 2:
		return AcT{code, "UMTS", "3G", 3}
	case 4:
		return AcT{code, "HSDPA", "3G", 3}
	case 5:
		return AcT{code, "HSUPA", "3G", 3}
	case 6:
		return AcT{code, "HSPA+", "3G", 3}
	case 7:
		return AcT{code, "LTE", "4G", 4}
	case 9:
		return AcT{code, "NB-IoT", "4G", 4}
	case 10:
		return AcT{code, "LTE (5GC)", "4G", 4}
	case 11:
		return AcT{code, "NR 5G Standalone", "5G SA", 5}
	case 12:
		return AcT{code, "NG-RAN", "5G", 5}
	case 13:
		return AcT{code, "LTE + NR (EN-DC)", "5G NSA", 5}
	}
	return AcT{code, "", "", 0}
}

// ----------------------------------------------------------------------------
// Signal conversions (raw → physical units). nil means "not available".

func f(v float64) *float64 { return &v }

// measured reports whether a raw reading lies in the range the radio can
// report (3GPP TS 36.133 and 38.133). Anything else is a placeholder: 255
// means "unknown", and right after the radio restarts the FM350-GL answers
// 8192 until it has measured the SINR.
func measured(raw int, ok bool, lo, hi int) bool { return ok && raw >= lo && raw <= hi }

// LteRsrp converts +GTCCINFO LTE RSRP (0..97) to dBm.
func LteRsrp(raw int, ok bool) *float64 {
	if !measured(raw, ok, 0, 97) {
		return nil
	}
	return f(float64(raw - 141))
}

// LteRsrq converts +GTCCINFO LTE RSRQ (0..34) to dB.
func LteRsrq(raw int, ok bool) *float64 {
	if !measured(raw, ok, 0, 34) {
		return nil
	}
	return f(float64(raw)/2 - 20)
}

// LteSinr converts +GTCCINFO LTE SINR (half dB, -23..40 dB) to dB.
func LteSinr(raw int, ok bool) *float64 {
	if !measured(raw, ok, -46, 80) {
		return nil
	}
	return f(float64(raw) / 2)
}

// NrRsrp converts +GTCCINFO NR RSRP (0..126) to dBm.
func NrRsrp(raw int, ok bool) *float64 {
	if !measured(raw, ok, 0, 126) {
		return nil
	}
	return f(float64(raw - 157))
}

// NrRsrq converts +GTCCINFO NR RSRQ (0..126) to dB.
func NrRsrq(raw int, ok bool) *float64 {
	if !measured(raw, ok, 0, 126) {
		return nil
	}
	return f(float64(raw-87) / 2)
}

// NrSinr converts +GTCCINFO NR SINR (0..127) to dB.
func NrSinr(raw int, ok bool) *float64 {
	if !measured(raw, ok, 0, 127) {
		return nil
	}
	return f(float64(raw-45)/2 - 1)
}

// UmtsRscp converts RSCP (0..96) to dBm.
func UmtsRscp(raw int, ok bool) *float64 {
	if !measured(raw, ok, 0, 96) {
		return nil
	}
	return f(float64(raw - 121))
}

// UmtsEcno converts Ec/No (0..49) to dB.
func UmtsEcno(raw int, ok bool) *float64 {
	if !measured(raw, ok, 0, 49) {
		return nil
	}
	return f(float64(raw)/2 - 24)
}

// CESQ holds +CESQ values (3GPP TS 27.007 incl. Rel-15 NR fields).
type CESQ struct {
	LteRsrp  *float64 `json:"lteRsrp,omitempty"`
	LteRsrq  *float64 `json:"lteRsrq,omitempty"`
	NrSsRsrp *float64 `json:"nrSsRsrp,omitempty"`
	NrSsRsrq *float64 `json:"nrSsRsrq,omitempty"`
	NrSsSinr *float64 `json:"nrSsSinr,omitempty"`
}

// ParseCESQ parses "+CESQ: rxlev,ber,rscp,ecno,rsrq,rsrp[,ss_rsrq,ss_rsrp,ss_sinr]".
func ParseCESQ(fields []string) CESQ {
	get := func(i, hi int) (int, bool) {
		if i >= len(fields) {
			return 0, false
		}
		n, err := strconv.Atoi(strings.TrimSpace(fields[i]))
		return n, measured(n, err == nil, 0, hi)
	}
	var c CESQ
	if n, ok := get(4, 34); ok {
		c.LteRsrq = f(-20 + float64(n)*0.5)
	}
	if n, ok := get(5, 97); ok {
		c.LteRsrp = f(float64(n - 141))
	}
	if n, ok := get(6, 126); ok {
		c.NrSsRsrq = f(-43.5 + float64(n)*0.5)
	}
	if n, ok := get(7, 126); ok {
		c.NrSsRsrp = f(float64(n - 157))
	}
	if n, ok := get(8, 127); ok {
		c.NrSsSinr = f(-23.5 + float64(n)*0.5)
	}
	return c
}

// CSQPercent converts +CSQ rssi (0..31, 99 unknown) to percent.
func CSQPercent(csq int) int {
	if csq < 0 || csq > 31 {
		return 0
	}
	return int(math.Round(float64(csq) * 100 / 31))
}

// CSQdBm converts +CSQ rssi to dBm.
func CSQdBm(csq int) *float64 {
	if csq < 0 || csq > 31 {
		return nil
	}
	return f(float64(-113 + 2*csq))
}

// BandwidthMHz maps the bandwidth code used by +GTCCINFO / +GTCAINFO
// (LTE resource blocks, NR MHz×5) to MHz.
func BandwidthMHz(code int) float64 {
	switch code {
	case 6:
		return 1.4
	case 15:
		return 3
	case 25:
		return 5
	case 50:
		return 10
	case 75:
		return 15
	case 100:
		return 20
	case 125:
		return 25
	case 150:
		return 30
	case 200:
		return 40
	case 250:
		return 50
	case 300:
		return 60
	case 400:
		return 80
	case 450:
		return 90
	case 500:
		return 100
	case 1000:
		return 200
	case 2000:
		return 400
	}
	return 0
}

// Modulation names the modulation code of +GTCAINFO.
func Modulation(code int) string {
	switch code {
	case 0:
		return "BPSK"
	case 1:
		return "QPSK"
	case 2:
		return "16QAM"
	case 3:
		return "64QAM"
	case 4:
		return "256QAM"
	case 5:
		return "1024QAM"
	}
	return ""
}

// ----------------------------------------------------------------------------
// Band codes (+GTACT / +GTCCINFO / +GTCAINFO)

// BandKind identifies the RAT family of a band code.
type BandKind string

const (
	KindUMTS BandKind = "umts"
	KindLTE  BandKind = "lte"
	KindNR   BandKind = "nr"
)

// DecodeBand converts a Fibocom band code to (kind, band number).
// Encoding: UMTS = n, LTE = 100+n, NR = "50"+n (n1→501, n20→5020, n78→5078).
func DecodeBand(code int) (BandKind, int, bool) {
	switch {
	case code >= 1 && code <= 99:
		return KindUMTS, code, true
	case code >= 101 && code <= 199:
		return KindLTE, code - 100, true
	case code >= 501 && code <= 509:
		return KindNR, code - 500, true
	case code >= 5010 && code <= 5099:
		return KindNR, code - 5000, true
	case code >= 50100 && code <= 50999:
		return KindNR, code - 50000, true
	}
	return "", 0, false
}

// EncodeBand converts a band to its Fibocom code.
func EncodeBand(kind BandKind, n int) int {
	switch kind {
	case KindUMTS:
		return n
	case KindLTE:
		return 100 + n
	case KindNR:
		v, _ := strconv.Atoi("50" + strconv.Itoa(n))
		return v
	}
	return 0
}

// BandLabel renders a band for display ("B3", "n78", "B1 (3G)").
func BandLabel(kind BandKind, n int) string {
	switch kind {
	case KindUMTS:
		return fmt.Sprintf("B%d", n)
	case KindLTE:
		return fmt.Sprintf("B%d", n)
	case KindNR:
		return fmt.Sprintf("n%d", n)
	}
	return "--"
}

type arfcnRange struct {
	band   int
	lo, hi int
}

var lteEarfcn = []arfcnRange{
	{1, 0, 599}, {2, 600, 1199}, {3, 1200, 1949}, {4, 1950, 2399}, {5, 2400, 2649}, {6, 2650, 2749},
	{7, 2750, 3449}, {8, 3450, 3799}, {9, 3800, 4149}, {10, 4150, 4749}, {11, 4750, 4949}, {12, 5010, 5179},
	{13, 5180, 5279}, {14, 5280, 5379}, {17, 5730, 5849}, {18, 5850, 5999}, {19, 6000, 6149}, {20, 6150, 6449},
	{21, 6450, 6599}, {22, 6600, 7399}, {23, 7500, 7699}, {24, 7700, 8039}, {25, 8040, 8689}, {26, 8690, 9039},
	{27, 9040, 9209}, {28, 9210, 9659}, {29, 9660, 9769}, {30, 9770, 9869}, {31, 9870, 9919}, {32, 9920, 10359},
	{33, 36000, 36199}, {34, 36200, 36349}, {35, 36350, 36949}, {36, 36950, 37549}, {37, 37550, 37749},
	{38, 37750, 38249}, {39, 38250, 38649}, {40, 38650, 39649}, {41, 39650, 41589}, {42, 41590, 43589},
	{43, 43590, 45589}, {44, 45590, 46589}, {45, 46590, 46789}, {46, 46790, 54539}, {47, 54540, 55239},
	{48, 55240, 56739}, {49, 56740, 58239}, {50, 58240, 59089}, {51, 59090, 59139}, {52, 59140, 60139},
	{53, 60140, 60254}, {65, 65536, 66435}, {66, 66436, 67335}, {67, 67336, 67535}, {68, 67536, 67835},
	{69, 67836, 68335}, {70, 68336, 68585}, {71, 68586, 68935}, {72, 68936, 68985}, {73, 68986, 69035},
	{74, 69036, 69465}, {75, 69466, 70315}, {76, 70316, 70365}, {85, 70366, 70545}, {87, 70546, 70595},
	{88, 70596, 70645},
}

// nrArfcn lists FR1 NR bands (DL NR-ARFCN); order = display preference on overlap.
var nrArfcn = []arfcnRange{
	{78, 620000, 653333}, {41, 499200, 537999}, {40, 460000, 480000}, {1, 422000, 434000}, {3, 361000, 376000},
	{28, 151600, 160600}, {8, 185000, 192000}, {5, 173800, 178800}, {7, 524000, 538000}, {77, 620000, 680000},
	{79, 693334, 733333}, {38, 514000, 524000}, {39, 376000, 384000}, {20, 158200, 164200}, {71, 123400, 130400},
	{66, 422000, 440000}, {2, 386000, 398000}, {25, 386000, 399000}, {12, 145800, 149200}, {13, 149200, 151200},
	{14, 151600, 153600}, {18, 172000, 175000}, {26, 171800, 178800}, {29, 143400, 145600}, {30, 470000, 472000},
	{34, 402000, 405000}, {46, 743334, 795000}, {48, 636667, 646666}, {50, 286400, 303400}, {51, 285400, 286400},
	{53, 496700, 499000}, {65, 422000, 440000}, {70, 399000, 404000}, {74, 295000, 303600}, {75, 286400, 303400},
	{76, 285400, 286400}, {90, 499200, 538000}, {96, 795000, 875000},
}

// LteBandFromEarfcn returns the LTE band for a DL EARFCN (0 when unknown).
// MediaTek sometimes reports neighbour EARFCNs with bit 17 set; that offset is
// removed when the raw value is outside every LTE range.
func LteBandFromEarfcn(e int) int {
	for _, r := range lteEarfcn {
		if e >= r.lo && e <= r.hi {
			return r.band
		}
	}
	if e >= 131072 {
		return LteBandFromEarfcn(e - 131072)
	}
	return 0
}

// NrBandFromArfcn returns the most likely NR band for a DL NR-ARFCN.
func NrBandFromArfcn(a int) int {
	for _, r := range nrArfcn {
		if a >= r.lo && a <= r.hi {
			return r.band
		}
	}
	return 0
}

// SortBands sorts band numbers ascending and removes duplicates.
func SortBands(b []int) []int {
	m := map[int]bool{}
	var out []int
	for _, v := range b {
		if v > 0 && !m[v] {
			m[v] = true
			out = append(out, v)
		}
	}
	sort.Ints(out)
	return out
}

// ----------------------------------------------------------------------------
// Signal quality assessment

// Quality levels.
const (
	QExcellent = "excellent"
	QGood      = "good"
	QFair      = "fair"
	QPoor      = "poor"
	QNone      = "none"
)

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

// SignalScore combines RSRP, SINR and RSRQ into 0..100. Any argument may be nil.
// csq is used as a fallback when no LTE/NR measurements are available.
func SignalScore(rsrp, sinr, rsrq *float64, csq int) int {
	var sum, w float64
	if rsrp != nil {
		sum += 0.45 * clamp((*rsrp+120)/40*100, 0, 100)
		w += 0.45
	}
	if sinr != nil {
		sum += 0.35 * clamp((*sinr+5)/30*100, 0, 100)
		w += 0.35
	}
	if rsrq != nil {
		sum += 0.20 * clamp((*rsrq+20)/12*100, 0, 100)
		w += 0.20
	}
	if w == 0 {
		return CSQPercent(csq)
	}
	return int(math.Round(sum / w))
}

// QualityFromScore maps a score to a quality label.
func QualityFromScore(score int) string {
	switch {
	case score <= 0:
		return QNone
	case score >= 75:
		return QExcellent
	case score >= 55:
		return QGood
	case score >= 35:
		return QFair
	}
	return QPoor
}

// QualityText is the Indonesian label of a quality level, for text shown to
// the user (the JSON keeps the English keys, which the web UI translates).
func QualityText(q string) string {
	switch q {
	case QExcellent:
		return i18n.S("excellent", "sangat baik")
	case QGood:
		return i18n.S("good", "baik")
	case QFair:
		return i18n.S("fair", "cukup")
	case QPoor:
		return i18n.S("weak", "lemah")
	case QNone, "":
		return i18n.S("no signal", "tidak ada sinyal")
	}
	return q
}

// BarsFromScore maps 0..100 to 0..5 bars.
func BarsFromScore(score int) int {
	switch {
	case score <= 0:
		return 0
	case score < 20:
		return 1
	case score < 40:
		return 2
	case score < 60:
		return 3
	case score < 80:
		return 4
	}
	return 5
}

// RsrpQuality rates RSRP (dBm).
func RsrpQuality(v float64) string {
	switch {
	case v >= -80:
		return QExcellent
	case v >= -90:
		return QGood
	case v >= -100:
		return QFair
	}
	return QPoor
}

// SinrQuality rates SINR (dB).
func SinrQuality(v float64) string {
	switch {
	case v >= 20:
		return QExcellent
	case v >= 13:
		return QGood
	case v >= 0:
		return QFair
	}
	return QPoor
}

// RsrqQuality rates RSRQ (dB).
func RsrqQuality(v float64) string {
	switch {
	case v >= -10:
		return QExcellent
	case v >= -15:
		return QGood
	case v >= -20:
		return QFair
	}
	return QPoor
}

// SimTypeSetting names the module's +SIMTYPE option (which SIM interface the
// firmware is set to). It does not tell what card sits in the slot — see
// SlotState.Kind for that.
func SimTypeSetting(v int) string {
	switch v {
	case 0:
		return i18n.S("USIM interface", "antarmuka USIM")
	case 1:
		return i18n.S("eSIM interface", "antarmuka eSIM")
	}
	return i18n.S("unknown", "tidak diketahui")
}

// SysMode maps +GTDUALSIM system mode ("N"/"NR", "L"/"LTE", "W"/"WCDMA").
func SysMode(v string) string {
	switch strings.ToUpper(strings.TrimSpace(v)) {
	case "N", "NR":
		return "5G NR"
	case "L", "LTE":
		return "4G LTE"
	case "W", "WCDMA", "U", "UMTS":
		return "3G WCDMA"
	case "G", "GSM":
		return "2G GSM"
	}
	return v
}
