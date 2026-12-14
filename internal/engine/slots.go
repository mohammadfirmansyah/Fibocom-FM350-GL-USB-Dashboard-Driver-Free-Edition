package engine

import (
	"slices"
	"strconv"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/config"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/logx"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/modem"
)

// storeSlots labels the SIM slots (SIM card, eSIM card, built-in eSIM chip),
// remembers what the active slot holds so it keeps its label while another
// slot is in use, and publishes the result.
func (e *Engine) storeSlots(sl modem.SlotState) modem.SlotState {
	cfg := e.cfg.Get()
	if learned := sl.ResolveKinds(cfg.SlotKinds, cfg.SlotMarks); learned != "" {
		key := strconv.Itoa(sl.Current)
		if _, err := e.cfg.Update(func(c *config.Config) error {
			if c.SlotKinds == nil {
				c.SlotKinds = map[string]string{}
			}
			c.SlotKinds[key] = learned
			return nil
		}); err != nil {
			logx.Warnf("sim", "remembering slot %d: %v", sl.Current+1, err)
		} else {
			logx.Infof("sim", "slot %d holds: %s", sl.Current+1, learned)
		}
	}
	e.updateSnap(func(s *Snapshot) { s.Slots = &sl })
	return sl
}

// SetSlotMark marks a slot as a built-in eSIM chip (chip=true) or returns it
// to automatic detection. A soldered eUICC answers exactly like a removable
// eSIM card, so the modem cannot report it; only the user knows.
func (e *Engine) SetSlotMark(slot int, chip bool) (modem.SlotState, error) {
	if slot < 0 || slot > 3 {
		return modem.SlotState{}, i18n.Errorf("slot %d does not exist", "slot %d tidak ada", slot+1)
	}
	snap := e.Snapshot()
	if snap.Slots != nil && !slices.Contains(snap.Slots.Slots, slot) {
		return *snap.Slots, i18n.Errorf("this modem has no slot %d", "modem ini tidak memiliki slot %d", slot+1)
	}
	key := strconv.Itoa(slot)
	if _, err := e.cfg.Update(func(c *config.Config) error {
		if chip {
			if c.SlotMarks == nil {
				c.SlotMarks = map[string]string{}
			}
			c.SlotMarks[key] = modem.SlotESIMChip
		} else {
			delete(c.SlotMarks, key)
		}
		return nil
	}); err != nil {
		return modem.SlotState{}, err
	}
	if snap.Slots == nil {
		return modem.SlotState{}, nil
	}
	return e.storeSlots(*snap.Slots), nil
}
