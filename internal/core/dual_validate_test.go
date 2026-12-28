package core

import (
	"bytes"
	"testing"
)

func TestValidateStaticAndLastGood(t *testing.T) {
	if err := ValidateStatic(nil); err == nil {
		t.Fatal("empty config should fail")
	}
	if err := ValidateStatic([]byte("mode: invalid\n")); err == nil {
		t.Fatal("invalid mode should fail")
	}
	good := []byte("mixed-port: 7899\nmode: rule\nrules:\n  - MATCH,DIRECT\n")
	if err := ValidateStatic(good); err != nil {
		t.Fatalf("valid config failed: %v", err)
	}
	m := &Manager{
		Dir:    t.TempDir(),
		Tester: func(string) error { return nil },
	}
	if err := m.ValidateDual(good); err != nil {
		t.Fatalf("ValidateDual failed: %v", err)
	}
	if err := m.SaveLastGood(good); err != nil {
		t.Fatalf("SaveLastGood failed: %v", err)
	}
	got, err := m.LastGood()
	if err != nil || !bytes.Equal(got, good) {
		t.Fatalf("LastGood mismatch: err=%v got=%q", err, got)
	}
}
