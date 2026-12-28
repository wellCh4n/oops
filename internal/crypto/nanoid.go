package crypto

import (
	"crypto/rand"
	"math/bits"
)

const (
	nanoIDAlphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	nanoIDLength   = 24
)

// NewNanoID generates a 24-character lowercase alphanumeric NanoID using crypto/rand,
// matching OOPS's entity ID contract (^[a-z0-9]{24}$).
func NewNanoID() string {
	return GenerateNanoID(nanoIDAlphabet, nanoIDLength)
}

// GenerateNanoID generates a cryptographically random ID of the given size from alphabet.
func GenerateNanoID(alphabet string, size int) string {
	alphabetLen := len(alphabet)
	mask := (2 << (bits.Len(uint(alphabetLen-1)) - 1)) - 1
	step := (16 * mask * size) / (10 * alphabetLen)
	if step < size {
		step = size
	}

	result := make([]byte, 0, size)
	buf := make([]byte, step)
	for len(result) < size {
		if _, err := rand.Read(buf); err != nil {
			panic("crypto/rand failed: " + err.Error())
		}
		for _, b := range buf {
			idx := int(b) & mask
			if idx < alphabetLen {
				result = append(result, alphabet[idx])
				if len(result) == size {
					break
				}
			}
		}
	}
	return string(result)
}
