package internal

import (
	"strings"
	"testing"
)

// The generator read past its buffer when it had to skip many bytes.
func TestGenerateRandomCryptoString(t *testing.T) {
	for length := 0; length < 40; length++ {
		for i := 0; i < 500; i++ {
			value, err := GenerateRandomCryptoString(length)
			if err != nil {
				t.Fatalf("GenerateRandomCryptoString(%d) error: %v", length, err)
			}
			if len(value) != length || strings.Trim(value, letterBytes) != "" {
				t.Fatalf("GenerateRandomCryptoString(%d) = %q", length, value)
			}
		}
	}

	// Reusing bytes of the buffer repeats the value.
	const length = 100
	value, err := GenerateRandomCryptoString(length)
	if err != nil {
		t.Fatalf("GenerateRandomCryptoString(%d) error: %v", length, err)
	}
	if strings.Contains(value[10:], value[:10]) {
		t.Fatalf("%q repeats itself", value)
	}
}
