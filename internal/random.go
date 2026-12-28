package internal

import (
	"crypto/rand"
	"log"
	"math/big"
)

const (
	letterBytes   = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	letterIdxBits = 6
	letterIdxMask = 1<<letterIdxBits - 1
)

func generateRandomBytes(length int) []byte {
	var randomBytes = make([]byte, length)
	_, err := rand.Read(randomBytes)
	if err != nil {
		log.Fatal("Unable to generate random bytes")
	}
	return randomBytes
}

func GenerateRandomCryptoString(length int) string {
	result := make([]byte, length)
	bufferSize := int(float64(length) * 1.3)
	for i, j, randomBytes := 0, 0, []byte{}; i < length; j++ {
		if j%bufferSize == 0 {
			randomBytes = generateRandomBytes(bufferSize)
		}
		if idx := int(randomBytes[j%bufferSize] & letterIdxMask); idx < len(letterBytes) {
			result[i] = letterBytes[idx]
			i++
		}
	}

	return string(result)
}

// GenerateRandomSerialNumber returns a positive serial number in [1, 2^63-1].
// RFC 5280 requires serial numbers to be positive and non-zero; rand.Int
// returns [0, limit), so 0 must be rejected explicitly.
func GenerateRandomSerialNumber() (big.Int, error) {
	random := rand.Reader
	limit := new(big.Int).Lsh(big.NewInt(1), 63)
	for {
		serial, err := rand.Int(random, limit)
		if err != nil {
			return big.Int{}, err
		}
		if serial.Sign() > 0 {
			return *serial, nil
		}
	}
}
