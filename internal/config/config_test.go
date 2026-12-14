package config

import "testing"

func TestSwapAPNForSIM(t *testing.T) {
	c := Default()
	// first detection with automatic APN: only remembers the SIM
	if !c.SwapAPNForSIM("8962A") || c.APNICCID != "8962A" || c.APN != "" {
		t.Fatalf("first detection: %+v", c)
	}
	// the user sets a manual APN for SIM A
	c.APN, c.APNUser, c.APNPassword, c.APNAuth = "internet.a", "u", "p", "pap"
	// switch to SIM B (no saved APN): automatic, A remembered
	if !c.SwapAPNForSIM("8962B") {
		t.Fatal("swap to B reported no change")
	}
	if c.APN != "" || c.APNICCID != "8962B" || c.APNAuth != "none" {
		t.Fatalf("on B: %+v", c)
	}
	if got := c.APNBySIM["8962A"]; got.APN != "internet.a" || got.User != "u" || got.Password != "p" || got.Auth != "pap" {
		t.Fatalf("A not remembered: %+v", c.APNBySIM)
	}
	// back to A: manual APN restored, map emptied
	c.SwapAPNForSIM("8962A")
	if c.APN != "internet.a" || c.APNUser != "u" || c.APNPassword != "p" || c.APNAuth != "pap" || len(c.APNBySIM) != 0 {
		t.Fatalf("back on A: %+v", c)
	}
	// same SIM again: no change
	if c.SwapAPNForSIM("8962A") {
		t.Fatal("same SIM reported a change")
	}
	// legacy config: manual APN without owner belongs to the current SIM
	l := Default()
	l.APN = "legacy"
	if !l.SwapAPNForSIM("8962C") || l.APN != "legacy" || l.APNICCID != "8962C" {
		t.Fatalf("legacy: %+v", l)
	}
}

func TestCloneIsolation(t *testing.T) {
	s := &Store{cfg: Default()}
	s.cfg.APNBySIM = map[string]APNSet{"x": {APN: "a"}}
	slot := 1
	s.cfg.SimSlot = &slot
	c := s.Get()
	c.APNBySIM["x"] = APNSet{APN: "changed"}
	*c.SimSlot = 0
	c.PingTargets[0] = "0.0.0.0"
	if s.cfg.APNBySIM["x"].APN != "a" || *s.cfg.SimSlot != 1 || s.cfg.PingTargets[0] == "0.0.0.0" {
		t.Fatal("Get() aliases the stored configuration")
	}
}

func TestNormalizeSlotAndAPNs(t *testing.T) {
	c := Default()
	bad := 7
	c.SimSlot = &bad
	c.APNBySIM = map[string]APNSet{"a": {APN: " x ", Auth: "CHAP"}, "b": {APN: ""}}
	c.Normalize()
	if c.SimSlot != nil {
		t.Fatal("invalid slot kept")
	}
	if len(c.APNBySIM) != 1 || c.APNBySIM["a"].APN != "x" || c.APNBySIM["a"].Auth != "chap" {
		t.Fatalf("APNBySIM not normalized: %+v", c.APNBySIM)
	}
}
