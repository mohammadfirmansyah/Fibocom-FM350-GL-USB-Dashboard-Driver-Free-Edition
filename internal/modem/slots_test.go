package modem

import "testing"

func TestResolveKinds(t *testing.T) {
	cases := []struct {
		name       string
		st         SlotState
		remembered map[string]string
		marks      map[string]string
		wantKinds  []string // per slot, in order of st.Slots
		wantForm   string
		wantLearn  string
	}{
		{
			name:      "eSIM card in the active slot is still a card",
			st:        SlotState{Current: 0, Slots: []int{0, 1}, CardStatus: "READY", Present: true, IsEUICC: true},
			wantKinds: []string{SlotESIMCard, ""},
			wantForm:  FormESIM,
			wantLearn: SlotESIMCard,
		},
		{
			name:       "classic card, other slot remembered as an eSIM card",
			st:         SlotState{Current: 1, Slots: []int{0, 1}, CardStatus: "READY", Present: true},
			remembered: map[string]string{"0": SlotESIMCard},
			wantKinds:  []string{SlotESIMCard, SlotCard},
			wantForm:   FormPhysical,
			wantLearn:  SlotCard,
		},
		{
			name:       "nothing new to learn",
			st:         SlotState{Current: 0, Slots: []int{0, 1}, CardStatus: "READY", Present: true, IsEUICC: true},
			remembered: map[string]string{"0": SlotESIMCard},
			wantKinds:  []string{SlotESIMCard, ""},
			wantForm:   FormESIM,
		},
		{
			name:      "eSIM card without an enabled profile answers the ISD-R",
			st:        SlotState{Current: 0, Slots: []int{0, 1}, CardStatus: "NOT INSERTED", Present: true, IsEUICC: true},
			wantKinds: []string{SlotESIMCard, ""},
			wantForm:  FormESIM,
			wantLearn: SlotESIMCard,
		},
		{
			name:       "empty active slot is not learned",
			st:         SlotState{Current: 1, Slots: []int{0, 1}, CardStatus: "NOT INSERTED"},
			remembered: map[string]string{"1": SlotCard},
			wantKinds:  []string{"", SlotEmpty},
			wantForm:   "",
		},
		{
			name:       "unsure probe keeps the remembered kind",
			st:         SlotState{Current: 0, Slots: []int{0, 1}, CardStatus: "READY", Present: true, ProbeFailed: true},
			remembered: map[string]string{"0": SlotESIMCard},
			wantKinds:  []string{SlotESIMCard, ""},
			wantForm:   FormESIM,
		},
		{
			name:      "unsure probe without memory: a card is there",
			st:        SlotState{Current: 0, Slots: []int{0}, CardStatus: "READY", Present: true, ProbeFailed: true},
			wantKinds: []string{SlotCard},
			wantForm:  FormPhysical,
		},
		{
			name:      "user-marked built-in chip is an eSIM",
			st:        SlotState{Current: 1, Slots: []int{0, 1}, CardStatus: "READY", Present: true, IsEUICC: true},
			marks:     map[string]string{"1": SlotESIMChip},
			wantKinds: []string{"", SlotESIMChip},
			wantForm:  FormESIM,
			wantLearn: SlotESIMCard,
		},
		{
			name:       "marked inactive slot",
			st:         SlotState{Current: 0, Slots: []int{0, 1}, CardStatus: "READY", Present: true},
			remembered: map[string]string{"0": SlotCard},
			marks:      map[string]string{"1": SlotESIMChip},
			wantKinds:  []string{SlotCard, SlotESIMChip},
			wantForm:   FormPhysical,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st := c.st
			learned := st.ResolveKinds(c.remembered, c.marks)
			if learned != c.wantLearn {
				t.Errorf("learned %q, want %q", learned, c.wantLearn)
			}
			if len(st.List) != len(c.wantKinds) {
				t.Fatalf("got %d slots, want %d", len(st.List), len(c.wantKinds))
			}
			for i, k := range c.wantKinds {
				if st.List[i].Kind != k {
					t.Errorf("slot %d kind %q, want %q", i+1, st.List[i].Kind, k)
				}
				if st.List[i].Active != (st.List[i].Index == st.Current) {
					t.Errorf("slot %d active flag wrong", i+1)
				}
			}
			if st.Form != c.wantForm {
				t.Errorf("form %q, want %q", st.Form, c.wantForm)
			}
			if st.Kind != st.KindOf(st.Current) {
				t.Errorf("Kind %q differs from the active entry %q", st.Kind, st.KindOf(st.Current))
			}
		})
	}
}

func TestSlotLabelsNeverEmpty(t *testing.T) {
	for _, k := range []string{SlotCard, SlotESIMCard, SlotESIMChip, SlotEmpty, ""} {
		if SlotKindLabel(k) == "" {
			t.Errorf("no label for kind %q", k)
		}
	}
	for _, f := range []string{FormPhysical, FormESIM, ""} {
		if FormLabel(f) == "" {
			t.Errorf("no label for form %q", f)
		}
	}
}
