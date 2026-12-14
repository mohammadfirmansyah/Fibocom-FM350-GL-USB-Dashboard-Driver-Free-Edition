package modem

import (
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

// ----------------------------------------------------------------------------
// GSM 03.38 7-bit default alphabet

const gsm7Basic = "@£$¥èéùìòÇ\nØø\rÅåΔ_ΦΓΛΩΠΨΣΘΞ\x1bÆæßÉ !\"#¤%&'()*+,-./0123456789:;<=>?" +
	"¡ABCDEFGHIJKLMNOPQRSTUVWXYZÄÖÑÜ§¿abcdefghijklmnopqrstuvwxyzäöñüà"

var (
	gsm7Table  = []rune(gsm7Basic)
	gsm7Ext    = map[byte]rune{0x0A: '\f', 0x14: '^', 0x28: '{', 0x29: '}', 0x2F: '\\', 0x3C: '[', 0x3D: '~', 0x3E: ']', 0x40: '|', 0x65: '€'}
	gsm7Rev    = map[rune]byte{}
	gsm7ExtRev = map[rune]byte{}
)

func init() {
	if len(gsm7Table) != 128 {
		panic(fmt.Sprintf("gsm7 table has %d entries", len(gsm7Table)))
	}
	for i, r := range gsm7Table {
		if i != 0x1B {
			gsm7Rev[r] = byte(i)
		}
	}
	for k, r := range gsm7Ext {
		gsm7ExtRev[r] = k
	}
}

// gsm7Septets converts text to GSM 7-bit septets; ok=false if a rune is not
// representable (the message must then use UCS2).
func gsm7Septets(s string) ([]byte, bool) {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		if b, ok := gsm7Rev[r]; ok {
			out = append(out, b)
			continue
		}
		if b, ok := gsm7ExtRev[r]; ok {
			out = append(out, 0x1B, b)
			continue
		}
		return nil, false
	}
	return out, true
}

// gsm7Text converts septets to text.
func gsm7Text(sept []byte) string {
	var b strings.Builder
	for i := 0; i < len(sept); i++ {
		c := sept[i] & 0x7F
		if c == 0x1B && i+1 < len(sept) {
			i++
			if r, ok := gsm7Ext[sept[i]&0x7F]; ok {
				b.WriteRune(r)
			} else {
				b.WriteRune(' ')
			}
			continue
		}
		b.WriteRune(gsm7Table[c])
	}
	return b.String()
}

func packSeptets(sept []byte, fillBits int) []byte {
	total := fillBits + len(sept)*7
	out := make([]byte, (total+7)/8)
	for i, s := range sept {
		pos := fillBits + i*7
		idx, sh := pos/8, uint(pos%8)
		out[idx] |= byte(s&0x7F) << sh
		if sh > 1 {
			out[idx+1] |= byte(s&0x7F) >> (8 - sh)
		}
	}
	return out
}

func unpackSeptets(data []byte, fillBits, count int) []byte {
	out := make([]byte, 0, count)
	for i := 0; i < count; i++ {
		pos := fillBits + i*7
		idx, sh := pos/8, uint(pos%8)
		if idx >= len(data) {
			break
		}
		v := uint16(data[idx]) >> sh
		if sh > 1 && idx+1 < len(data) {
			v |= uint16(data[idx+1]) << (8 - sh)
		}
		out = append(out, byte(v&0x7F))
	}
	return out
}

// DecodeGSM7PackedHex decodes a hex string of packed GSM 7-bit text (USSD).
func DecodeGSM7PackedHex(s string) (string, bool) {
	b, err := hex.DecodeString(s)
	if err != nil || len(b) == 0 {
		return "", false
	}
	n := len(b) * 8 / 7
	sept := unpackSeptets(b, 0, n)
	// a trailing CR padding septet (or @ from zero bits) is not text
	if len(sept) > 0 && (sept[len(sept)-1] == 0x0D || (len(b)%7 == 0 && sept[len(sept)-1] == 0)) {
		sept = sept[:len(sept)-1]
	}
	txt := gsm7Text(sept)
	return txt, printable(txt)
}

// ----------------------------------------------------------------------------
// UCS2 helpers

// DecodeUCS2Hex decodes UTF-16BE hex ("004800690021") into text.
func DecodeUCS2Hex(s string) (string, bool) {
	b, err := hex.DecodeString(strings.TrimSpace(s))
	if err != nil || len(b)%2 != 0 {
		return "", false
	}
	txt := decodeUTF16BE(b)
	return txt, printable(txt)
}

// EncodeUCS2Hex encodes text as UTF-16BE hex (upper case).
func EncodeUCS2Hex(s string) string {
	u := utf16.Encode([]rune(s))
	var b strings.Builder
	for _, c := range u {
		fmt.Fprintf(&b, "%04X", c)
	}
	return b.String()
}

func decodeUTF16BE(b []byte) string {
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = uint16(b[2*i])<<8 | uint16(b[2*i+1])
	}
	return string(utf16.Decode(u))
}

func printable(s string) bool {
	for _, r := range s {
		if r == utf8RuneError || (!unicode.IsPrint(r) && !unicode.IsSpace(r)) {
			return false
		}
	}
	return true
}

const utf8RuneError = '�'

// ----------------------------------------------------------------------------
// Addresses, timestamps, data coding

func decodeSemiOctets(b []byte, digits int) string {
	var s strings.Builder
	for _, v := range b {
		for _, n := range []byte{v & 0x0F, v >> 4} {
			if s.Len() >= digits {
				break
			}
			switch {
			case n <= 9:
				s.WriteByte('0' + n)
			case n == 0xA:
				s.WriteByte('*')
			case n == 0xB:
				s.WriteByte('#')
			case n == 0xC, n == 0xD, n == 0xE:
				s.WriteByte('a' + n - 0xC)
			}
		}
	}
	return s.String()
}

func encodeSemiOctets(digits string) ([]byte, error) {
	var nib []byte
	for _, r := range digits {
		switch {
		case r >= '0' && r <= '9':
			nib = append(nib, byte(r-'0'))
		case r == '*':
			nib = append(nib, 0xA)
		case r == '#':
			nib = append(nib, 0xB)
		default:
			return nil, i18n.Errorf("invalid character in the number: %q", "karakter nomor tidak valid: %q", r)
		}
	}
	if len(nib)%2 == 1 {
		nib = append(nib, 0xF)
	}
	out := make([]byte, len(nib)/2)
	for i := range out {
		out[i] = nib[2*i] | nib[2*i+1]<<4
	}
	return out, nil
}

// decodeAddress parses an address field starting at b[0] (length in digits).
// Returns the address and the number of bytes consumed.
func decodeAddress(b []byte) (string, int, error) {
	if len(b) < 2 {
		return "", 0, i18n.Err("truncated PDU address", "alamat PDU terpotong")
	}
	digits := int(b[0])
	toa := b[1]
	nbytes := (digits + 1) / 2
	if len(b) < 2+nbytes {
		return "", 0, i18n.Err("truncated PDU address", "alamat PDU terpotong")
	}
	raw := b[2 : 2+nbytes]
	var addr string
	if (toa>>4)&0x07 == 0x05 { // alphanumeric
		sept := unpackSeptets(raw, 0, digits*4/7)
		addr = strings.TrimRight(gsm7Text(sept), "@\x00 ")
	} else {
		addr = decodeSemiOctets(raw, digits)
		if (toa>>4)&0x07 == 0x01 && addr != "" {
			addr = "+" + addr
		}
	}
	return addr, 2 + nbytes, nil
}

func encodeAddress(number string) ([]byte, error) {
	n := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "", ".", "").Replace(strings.TrimSpace(number))
	if n == "" {
		return nil, i18n.Err("the recipient number is empty", "nomor tujuan kosong")
	}
	toa := byte(0x81)
	if strings.HasPrefix(n, "+") {
		toa = 0x91
		n = n[1:]
	} else if strings.HasPrefix(n, "00") && len(n) > 6 {
		toa = 0x91
		n = n[2:]
	}
	if n == "" || len(n) > 20 {
		return nil, i18n.Err("invalid recipient number length", "panjang nomor tujuan tidak valid")
	}
	enc, err := encodeSemiOctets(n)
	if err != nil {
		return nil, err
	}
	return append([]byte{byte(len(n)), toa}, enc...), nil
}

func bcd(v byte) int { return int(v&0x0F)*10 + int(v>>4) }

func decodeSCTS(b []byte) time.Time {
	if len(b) < 7 {
		return time.Time{}
	}
	tzq := int(b[6]&0x07)*10 + int(b[6]>>4)
	if b[6]&0x08 != 0 {
		tzq = -tzq
	}
	loc := time.FixedZone("", tzq*15*60)
	y := 2000 + bcd(b[0])
	mo, d := bcd(b[1]), bcd(b[2])
	if mo < 1 || mo > 12 || d < 1 || d > 31 {
		return time.Time{}
	}
	return time.Date(y, time.Month(mo), d, bcd(b[3]), bcd(b[4]), bcd(b[5]), 0, loc)
}

// dataCoding decodes a DCS octet: alphabet 0=GSM7, 1=8-bit, 2=UCS2; class -1 = none.
func dataCoding(dcs byte) (alphabet int, class int) {
	class = -1
	switch {
	case dcs&0xC0 == 0x00 || dcs&0xC0 == 0x40:
		if dcs&0x20 != 0 {
			return 1, class // compressed: treat as binary
		}
		alphabet = int(dcs>>2) & 0x03
		if alphabet == 3 {
			alphabet = 1
		}
		if dcs&0x10 != 0 {
			class = int(dcs & 0x03)
		}
	case dcs&0xF0 == 0xC0 || dcs&0xF0 == 0xD0:
		alphabet = 0
	case dcs&0xF0 == 0xE0:
		alphabet = 2
	case dcs&0xF0 == 0xF0:
		if dcs&0x04 != 0 {
			alphabet = 1
		}
		class = int(dcs & 0x03)
	}
	return
}

// ----------------------------------------------------------------------------
// PDU decoding

// PDU kinds.
const (
	PDUDeliver      = "deliver"
	PDUSubmit       = "submit"
	PDUStatusReport = "status_report"
)

// PDU is a decoded SMS TPDU.
type PDU struct {
	Kind       string    `json:"kind"`
	SMSC       string    `json:"smsc,omitempty"`
	Address    string    `json:"address"` // sender (deliver) / recipient (submit) / RA (status)
	Time       time.Time `json:"time"`
	Text       string    `json:"text"`
	Class      int       `json:"class"`
	Binary     bool      `json:"binary,omitempty"`
	ConcatRef  int       `json:"concatRef,omitempty"`
	ConcatMax  int       `json:"concatTotal,omitempty"`
	ConcatSeq  int       `json:"concatSeq,omitempty"`
	MsgRef     int       `json:"msgRef,omitempty"`
	Status     int       `json:"status,omitempty"`     // status report ST
	Discharged time.Time `json:"discharged,omitempty"` // status report DT
}

// DecodePDU decodes a hex PDU as delivered by +CMGL/+CMGR (with SMSC prefix).
func DecodePDU(hexPDU string) (*PDU, error) {
	b, err := hex.DecodeString(strings.TrimSpace(hexPDU))
	if err != nil {
		return nil, i18n.Errorf("the PDU is not hexadecimal: %w", "PDU bukan heksadesimal: %w", err)
	}
	if len(b) < 2 {
		return nil, i18n.Err("PDU too short", "PDU terlalu pendek")
	}
	p := &PDU{Class: -1}
	smscLen := int(b[0])
	if smscLen > 0 {
		if len(b) < 1+smscLen {
			return nil, i18n.Err("truncated PDU SMSC", "SMSC PDU terpotong")
		}
		toa := b[1]
		p.SMSC = decodeSemiOctets(b[2:1+smscLen], (smscLen-1)*2)
		if (toa>>4)&0x07 == 0x01 && p.SMSC != "" {
			p.SMSC = "+" + p.SMSC
		}
	}
	t := b[1+smscLen:]
	if len(t) < 1 {
		return nil, i18n.Err("empty TPDU", "TPDU kosong")
	}
	first := t[0]
	udhi := first&0x40 != 0
	pos := 1
	need := func(n int) error {
		if pos+n > len(t) {
			return i18n.Err("truncated TPDU", "TPDU terpotong")
		}
		return nil
	}
	switch first & 0x03 {
	case 0x00: // SMS-DELIVER
		p.Kind = PDUDeliver
		addr, n, err := decodeAddress(t[pos:])
		if err != nil {
			return nil, err
		}
		p.Address = addr
		pos += n
		if err := need(2 + 7 + 1); err != nil {
			return nil, err
		}
		dcs := t[pos+1]
		pos += 2
		p.Time = decodeSCTS(t[pos : pos+7])
		pos += 7
		udl := int(t[pos])
		pos++
		if err := p.decodeUD(t[pos:], dcs, udl, udhi); err != nil {
			return nil, err
		}
	case 0x01: // SMS-SUBMIT (stored outgoing)
		p.Kind = PDUSubmit
		if err := need(1); err != nil {
			return nil, err
		}
		p.MsgRef = int(t[pos])
		pos++
		addr, n, err := decodeAddress(t[pos:])
		if err != nil {
			return nil, err
		}
		p.Address = addr
		pos += n
		if err := need(2); err != nil {
			return nil, err
		}
		dcs := t[pos+1]
		pos += 2
		switch (first >> 3) & 0x03 {
		case 0x02:
			pos++
		case 0x01, 0x03:
			pos += 7
		}
		if err := need(1); err != nil {
			return nil, err
		}
		udl := int(t[pos])
		pos++
		if err := p.decodeUD(t[pos:], dcs, udl, udhi); err != nil {
			return nil, err
		}
	case 0x02: // SMS-STATUS-REPORT
		p.Kind = PDUStatusReport
		if err := need(1); err != nil {
			return nil, err
		}
		p.MsgRef = int(t[pos])
		pos++
		addr, n, err := decodeAddress(t[pos:])
		if err != nil {
			return nil, err
		}
		p.Address = addr
		pos += n
		if err := need(15); err != nil {
			return nil, err
		}
		p.Time = decodeSCTS(t[pos : pos+7])
		p.Discharged = decodeSCTS(t[pos+7 : pos+14])
		p.Status = int(t[pos+14])
		if p.Status == 0 {
			p.Text = i18n.S("Message delivered to the recipient", "Pesan terkirim ke penerima")
		} else if p.Status < 0x20 {
			p.Text = i18n.F("Message accepted by the network (status %02X)", "Pesan diterima jaringan (status %02X)", p.Status)
		} else if p.Status < 0x40 {
			p.Text = i18n.F("Delivery pending, the network keeps trying (status %02X)", "Pengiriman tertunda, jaringan mencoba lagi (status %02X)", p.Status)
		} else {
			p.Text = i18n.F("Delivery failed (status %02X)", "Pengiriman gagal (status %02X)", p.Status)
		}
	default:
		return nil, i18n.Errorf("unknown TPDU type (%02X)", "jenis TPDU tidak dikenal (%02X)", first)
	}
	return p, nil
}

func (p *PDU) decodeUD(ud []byte, dcs byte, udl int, udhi bool) error {
	alphabet, class := dataCoding(dcs)
	p.Class = class
	hdrOctets := 0
	if udhi && len(ud) > 0 {
		udhl := int(ud[0])
		if 1+udhl > len(ud) {
			return i18n.Err("truncated UDH", "UDH terpotong")
		}
		p.parseUDH(ud[1 : 1+udhl])
		hdrOctets = 1 + udhl
	}
	switch alphabet {
	case 0:
		sept := unpackSeptets(ud, 0, udl)
		skip := (hdrOctets*8 + 6) / 7
		if skip > len(sept) {
			skip = len(sept)
		}
		p.Text = gsm7Text(sept[skip:])
	case 2:
		end := min(udl, len(ud))
		if hdrOctets > end {
			hdrOctets = end
		}
		body := ud[hdrOctets:end]
		if len(body)%2 == 1 {
			body = body[:len(body)-1]
		}
		p.Text = decodeUTF16BE(body)
	default:
		end := min(udl, len(ud))
		if hdrOctets > end {
			hdrOctets = end
		}
		body := ud[hdrOctets:end]
		if printable(string(body)) {
			p.Text = string(body)
		} else {
			p.Binary = true
			p.Text = i18n.S("[binary data] ", "[data biner] ") + strings.ToUpper(hex.EncodeToString(body))
		}
	}
	return nil
}

func (p *PDU) parseUDH(h []byte) {
	for i := 0; i+1 < len(h); {
		iei, l := h[i], int(h[i+1])
		if i+2+l > len(h) {
			return
		}
		v := h[i+2 : i+2+l]
		switch {
		case iei == 0x00 && l == 3:
			p.ConcatRef, p.ConcatMax, p.ConcatSeq = int(v[0]), int(v[1]), int(v[2])
		case iei == 0x08 && l == 4:
			p.ConcatRef, p.ConcatMax, p.ConcatSeq = int(v[0])<<8|int(v[1]), int(v[2]), int(v[3])
		}
		i += 2 + l
	}
}

// ----------------------------------------------------------------------------
// PDU encoding (SMS-SUBMIT)

// SubmitOptions configures outgoing messages.
type SubmitOptions struct {
	StatusReport bool // request delivery report
	Flash        bool // class 0 (shown immediately, not stored)
}

// SubmitPart is one encoded PDU ready for AT+CMGS.
type SubmitPart struct {
	Hex     string // full PDU including the "00" SMSC prefix
	TPDULen int    // octets after the SMSC field (AT+CMGS=<length>)
}

// SMSInfo describes how a text will be sent.
type SMSInfo struct {
	Encoding string `json:"encoding"` // GSM7 / UCS2
	Units    int    `json:"units"`    // septets or UTF-16 units
	Parts    int    `json:"parts"`
	PerPart  int    `json:"perPart"`
}

// AnalyzeSMS reports encoding and part count for a text.
func AnalyzeSMS(text string) SMSInfo {
	if sept, ok := gsm7Septets(text); ok {
		n := len(sept)
		if n <= 160 {
			return SMSInfo{"GSM7", n, 1, 160}
		}
		return SMSInfo{"GSM7", n, len(splitGSM7(sept, 153)), 153}
	}
	u := utf16.Encode([]rune(text))
	if len(u) <= 70 {
		return SMSInfo{"UCS2", len(u), 1, 70}
	}
	return SMSInfo{"UCS2", len(u), len(splitUTF16(u, 67)), 67}
}

func splitGSM7(sept []byte, max int) [][]byte {
	var parts [][]byte
	for len(sept) > 0 {
		n := min(max, len(sept))
		if n < len(sept) && sept[n-1] == 0x1B { // do not split an escape sequence
			n--
		}
		parts = append(parts, sept[:n])
		sept = sept[n:]
	}
	return parts
}

func splitUTF16(u []uint16, max int) [][]uint16 {
	var parts [][]uint16
	for len(u) > 0 {
		n := min(max, len(u))
		if n < len(u) && utf16.IsSurrogate(rune(u[n-1])) && u[n-1] < 0xDC00 { // high surrogate
			n--
		}
		parts = append(parts, u[:n])
		u = u[n:]
	}
	return parts
}

// EncodeSubmit builds SMS-SUBMIT PDUs (concatenated when needed).
func EncodeSubmit(number, text string, o SubmitOptions) ([]SubmitPart, error) {
	if text == "" {
		return nil, i18n.Err("the message is empty", "isi pesan kosong")
	}
	da, err := encodeAddress(number)
	if err != nil {
		return nil, err
	}
	ref := byte(rand.IntN(255) + 1)
	type body struct {
		ud  []byte
		udl int
	}
	var bodies []body
	var dcs byte

	if sept, ok := gsm7Septets(text); ok {
		dcs = 0x00
		if len(sept) <= 160 {
			bodies = append(bodies, body{packSeptets(sept, 0), len(sept)})
		} else {
			parts := splitGSM7(sept, 153)
			for i, part := range parts {
				udh := []byte{0x05, 0x00, 0x03, ref, byte(len(parts)), byte(i + 1)}
				// 6 header octets = 48 bits → 1 fill bit to reach a septet boundary (49 = 7×7)
				ud := append(append([]byte{}, udh...), packSeptets(part, 1)...)
				bodies = append(bodies, body{ud, 7 + len(part)})
			}
		}
	} else {
		dcs = 0x08
		u := utf16.Encode([]rune(text))
		toBytes := func(units []uint16) []byte {
			b := make([]byte, 0, len(units)*2)
			for _, c := range units {
				b = append(b, byte(c>>8), byte(c))
			}
			return b
		}
		if len(u) <= 70 {
			b := toBytes(u)
			bodies = append(bodies, body{b, len(b)})
		} else {
			parts := splitUTF16(u, 67)
			for i, part := range parts {
				udh := []byte{0x05, 0x00, 0x03, ref, byte(len(parts)), byte(i + 1)}
				b := append(append([]byte{}, udh...), toBytes(part)...)
				bodies = append(bodies, body{b, len(b)})
			}
		}
	}
	if o.Flash {
		dcs |= 0x10 // class 0
	}
	if len(bodies) > 255 {
		return nil, i18n.Err("the message is too long", "pesan terlalu panjang")
	}

	out := make([]SubmitPart, 0, len(bodies))
	for _, bd := range bodies {
		first := byte(0x11) // SMS-SUBMIT, VPF relative
		if len(bodies) > 1 {
			first |= 0x40 // UDHI
		}
		if o.StatusReport {
			first |= 0x20
		}
		tpdu := []byte{first, 0x00}
		tpdu = append(tpdu, da...)
		tpdu = append(tpdu, 0x00, dcs, 0xAA) // PID, DCS, VP = 4 days
		tpdu = append(tpdu, byte(bd.udl))
		tpdu = append(tpdu, bd.ud...)
		out = append(out, SubmitPart{
			Hex:     "00" + strings.ToUpper(hex.EncodeToString(tpdu)),
			TPDULen: len(tpdu),
		})
	}
	return out, nil
}
