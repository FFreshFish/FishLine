package agecrypt

import (
	"bytes"
	"strings"
	"testing"
)

func TestX25519RoundTripArmoredAndBinary(t *testing.T) {
	pub, sec, err := GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	if !strings.HasPrefix(pub, "age1") || !strings.HasPrefix(sec, "AGE-SECRET-KEY-1") {
		t.Fatalf("unexpected key format: pub=%q sec=%q", pub, sec)
	}
	plain := []byte("mixed-port: 7899\nproxies:\n  - name: hk\n    type: trojan\n")
	for _, armored := range []bool{false, true} {
		ct, err := Encrypt(plain, []string{pub}, armored)
		if err != nil {
			t.Fatalf("Encrypt(armored=%v): %v", armored, err)
		}
		if !IsEncrypted(ct) {
			t.Fatalf("IsEncrypted returned false for armored=%v", armored)
		}
		got, wasEnc, err := DecryptIfEncrypted(ct, []string{sec})
		if err != nil || !wasEnc {
			t.Fatalf("DecryptIfEncrypted(armored=%v): wasEnc=%v err=%v", armored, wasEnc, err)
		}
		if !bytes.Equal(got, plain) {
			t.Fatalf("plaintext mismatch: got %q want %q", got, plain)
		}
	}
}

func TestPassphraseAndPlaintextPassthrough(t *testing.T) {
	plain := []byte("proxies:\n  - name: jp\n")
	got, wasEnc, err := DecryptIfEncrypted(plain, nil)
	if err != nil || wasEnc || !bytes.Equal(got, plain) {
		t.Fatalf("passthrough failed: wasEnc=%v err=%v", wasEnc, err)
	}
	ct, err := Encrypt(plain, []string{"fishline-secret-pass"}, true)
	if err != nil {
		t.Fatalf("Encrypt passphrase: %v", err)
	}
	dec, err := Decrypt(ct, []string{"fishline-secret-pass"})
	if err != nil || !bytes.Equal(dec, plain) {
		t.Fatalf("Decrypt passphrase: %v %q", err, dec)
	}
}
