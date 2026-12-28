package toolbox

import (
	"fmt"
	"strings"

	"github.com/FFreshFish/FishLine/internal/agecrypt"
)

// AgeResult is the output of an Age toolbox operation.
type AgeResult struct {
	PublicKey string `json:"publicKey,omitempty"`
	SecretKey string `json:"secretKey,omitempty"`
	Output    string `json:"output,omitempty"`
}

// RunAgeKeygen generates a fresh X25519 Age key pair.
func RunAgeKeygen() (AgeResult, error) {
	pub, sec, err := agecrypt.GenerateKey()
	if err != nil {
		return AgeResult{}, err
	}
	return AgeResult{
		PublicKey: pub,
		SecretKey: sec,
		Output:    fmt.Sprintf("Public Key (age recipient):\n%s\n\nSecret Key (keep private):\n%s", pub, sec),
	}, nil
}

// RunAgeCrypt encrypts ("encrypt") or decrypts ("decrypt") text using one or
// more comma/newline-separated Age keys or passphrases.
func RunAgeCrypt(mode, data string, rawKeys string) (AgeResult, error) {
	var keys []string
	for _, part := range strings.FieldsFunc(rawKeys, func(r rune) bool { return r == '\n' || r == '\r' || r == ',' }) {
		if k := strings.TrimSpace(part); k != "" {
			keys = append(keys, k)
		}
	}
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "encrypt":
		out, err := agecrypt.Encrypt([]byte(data), keys, true)
		if err != nil {
			return AgeResult{}, err
		}
		return AgeResult{Output: string(out)}, nil
	case "decrypt":
		out, err := agecrypt.Decrypt([]byte(data), keys)
		if err != nil {
			return AgeResult{}, err
		}
		return AgeResult{Output: string(out)}, nil
	default:
		return AgeResult{}, fmt.Errorf("unknown age mode %q (expected encrypt or decrypt)", mode)
	}
}
