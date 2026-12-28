// Package agecrypt implements standard Age v1 (age-encryption.org/v1)
// configuration encryption, decryption, and X25519 key generation for FishLine.
//
// It supports both binary and ASCII-armored Age payloads, X25519 keys
// (age1... / AGE-SECRET-KEY-1...), and passphrase encryption, so Mihomo/Bettbox
// Age-encrypted configs can be imported and edited seamlessly.
package agecrypt

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	"filippo.io/age"
	"filippo.io/age/armor"
)

const (
	// BinaryHeader is the standard Age v1 file magic header.
	BinaryHeader = "age-encryption.org/v1"
	// ArmorHeader is the standard ASCII-armored Age PEM header.
	ArmorHeader = armor.Header
)

var (
	ErrNotEncrypted = errors.New("content is not age-encrypted")
	ErrNoKeys       = errors.New("no age key or passphrase provided")
)

// IsEncrypted reports whether data begins with either the binary Age v1
// header or the ASCII-armored Age header.
func IsEncrypted(data []byte) bool {
	trimmed := bytes.TrimSpace(data)
	return bytes.HasPrefix(trimmed, []byte(BinaryHeader)) ||
		bytes.HasPrefix(trimmed, []byte(ArmorHeader))
}

// GenerateKey generates a fresh Age X25519 key pair (public recipient and
// private secret key).
func GenerateKey() (publicKey, secretKey string, err error) {
	id, err := age.GenerateX25519Identity()
	if err != nil {
		return "", "", err
	}
	return id.Recipient().String(), id.String(), nil
}

// IsSecretKey reports whether s is a valid Age X25519 private key.
func IsSecretKey(s string) bool {
	_, err := age.ParseX25519Identity(strings.TrimSpace(s))
	return err == nil
}

// Encrypt encrypts plaintext for one or more recipients. Each entry in keys
// may be an X25519 public key ("age1...") or a passphrase (when not starting
// with "age1"). When armored is true, output is wrapped in standard Age ASCII
// armor suitable for text/YAML/clipboard transfer.
func Encrypt(plaintext []byte, keys []string, armored bool) ([]byte, error) {
	recs, err := parseRecipients(keys)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	var dst io.Writer = &out
	var aw io.WriteCloser
	if armored {
		aw = armor.NewWriter(&out)
		dst = aw
	}
	w, err := age.Encrypt(dst, recs...)
	if err != nil {
		return nil, fmt.Errorf("age encrypt init: %w", err)
	}
	if _, err := w.Write(plaintext); err != nil {
		return nil, fmt.Errorf("age encrypt write: %w", err)
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("age encrypt close: %w", err)
	}
	if aw != nil {
		if err := aw.Close(); err != nil {
			return nil, fmt.Errorf("age armor close: %w", err)
		}
	}
	return out.Bytes(), nil
}

// Decrypt decrypts an Age binary or ASCII-armored payload using one or more
// identities ("AGE-SECRET-KEY-1...") or passphrases.
func Decrypt(ciphertext []byte, keys []string) ([]byte, error) {
	trimmed := bytes.TrimSpace(ciphertext)
	if !IsEncrypted(trimmed) {
		return nil, ErrNotEncrypted
	}
	ids, err := parseIdentities(keys)
	if err != nil {
		return nil, err
	}
	var src io.Reader = bytes.NewReader(trimmed)
	if bytes.HasPrefix(trimmed, []byte(ArmorHeader)) {
		src = armor.NewReader(src)
	}
	r, err := age.Decrypt(src, ids...)
	if err != nil {
		return nil, fmt.Errorf("age decrypt: %w", err)
	}
	plain, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("age decrypt read: %w", err)
	}
	return plain, nil
}

// DecryptIfEncrypted transparently decrypts data when it carries an Age
// header, returning (plaintext, true, nil). Non-encrypted input is returned
// untouched with (data, false, nil).
func DecryptIfEncrypted(data []byte, keys []string) ([]byte, bool, error) {
	if !IsEncrypted(data) {
		return data, false, nil
	}
	plain, err := Decrypt(data, keys)
	if err != nil {
		return nil, true, err
	}
	return plain, true, nil
}

func parseRecipients(keys []string) ([]age.Recipient, error) {
	var recs []age.Recipient
	for _, raw := range keys {
		k := strings.TrimSpace(raw)
		if k == "" {
			continue
		}
		if strings.HasPrefix(k, "age1") {
			r, err := age.ParseX25519Recipient(k)
			if err != nil {
				return nil, fmt.Errorf("invalid age public key: %w", err)
			}
			recs = append(recs, r)
		} else {
			r, err := age.NewScryptRecipient(k)
			if err != nil {
				return nil, fmt.Errorf("invalid age passphrase: %w", err)
			}
			recs = append(recs, r)
		}
	}
	if len(recs) == 0 {
		return nil, ErrNoKeys
	}
	return recs, nil
}

func parseIdentities(keys []string) ([]age.Identity, error) {
	var ids []age.Identity
	for _, raw := range keys {
		k := strings.TrimSpace(raw)
		if k == "" {
			continue
		}
		if strings.HasPrefix(k, "AGE-SECRET-KEY-1") {
			id, err := age.ParseX25519Identity(k)
			if err != nil {
				return nil, fmt.Errorf("invalid age secret key: %w", err)
			}
			ids = append(ids, id)
		} else {
			id, err := age.NewScryptIdentity(k)
			if err != nil {
				return nil, fmt.Errorf("invalid age passphrase: %w", err)
			}
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil, ErrNoKeys
	}
	return ids, nil
}
