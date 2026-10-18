package shortcode

import (
	"crypto/rand"
	"errors"
)

const (
	DefaultLength = 8
	MaxLength     = 32

	alphabet     = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	alphabetSize = 62

	// 248 is the largest multiple of 62 that fits within 256.
	unbiasedLimit = 248
)

var ErrInvalidLength = errors.New("short code length must be between 1 and 32")

// Generate creates a cryptographically secure random Base62 code.
func Generate(length int) (string, error) {
	if length < 1 || length > MaxLength {
		return "", ErrInvalidLength
	}

	code := make([]byte, length)
	randomBytes := make([]byte, length)

	index := 0

	for index < length {
		if _, err := rand.Read(randomBytes); err != nil {
			return "", err
		}

		for _, value := range randomBytes {
			if value >= unbiasedLimit {
				continue
			}

			code[index] = alphabet[int(value)%alphabetSize]
			index++

			if index == length {
				break
			}
		}
	}

	return string(code), nil
}

// Generates an eight-character code.
func GenerateDefault() (string, error) {
	return Generate(DefaultLength)
}
