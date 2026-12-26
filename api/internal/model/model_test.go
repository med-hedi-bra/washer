package model

import "testing"

func TestCredentialsValidate(t *testing.T) {
	tests := []struct {
		name  string
		in    Credentials
		valid bool
	}{
		{"ok", Credentials{" Bob@Example.com ", "password123"}, true},
		{"bad email", Credentials{"bob", "password123"}, false},
		{"short password", Credentials{"bob@example.com", "short"}, false},
	}
	for _, tt := range tests {
		if msg := tt.in.Validate(); (msg == "") != tt.valid {
			t.Errorf("%s: got message %q", tt.name, msg)
		}
	}
}

func TestNewLaundromatValidate(t *testing.T) {
	ok := NewLaundromat{Name: "Wash", Address: "1 rue A", City: "Paris", CycleSeconds: 60}
	blankName, noCycle, negativePrice := ok, ok, ok
	blankName.Name = "  "
	noCycle.CycleSeconds = 0
	negativePrice.PriceCents = -1

	if msg := ok.Validate(); msg != "" {
		t.Errorf("valid laundromat refused: %q", msg)
	}
	for _, in := range []NewLaundromat{blankName, noCycle, negativePrice} {
		if in.Validate() == "" {
			t.Errorf("accepted %+v", in)
		}
	}
}

func TestNewMachineValidate(t *testing.T) {
	zero := 0
	if msg := (&NewMachine{Name: "W1", Type: TypeWasher}).Validate(); msg != "" {
		t.Errorf("valid machine refused: %q", msg)
	}
	for _, in := range []NewMachine{
		{Name: "", Type: TypeWasher},
		{Name: "W1", Type: "toaster"},
		{Name: "W1", Type: TypeDryer, CapacityKg: &zero},
	} {
		if in.Validate() == "" {
			t.Errorf("accepted %+v", in)
		}
	}
}
