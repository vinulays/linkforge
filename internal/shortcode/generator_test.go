package shortcode

import (
	"errors"
	"strings"
	"sync"
	"testing"
)

func TestGenerate(t *testing.T) {
	tests := []struct {
		name   string
		length int
	}{
		{"minimum length", 1},
		{"default length", DefaultLength},
		{"custom length", 12},
		{"maximum length", MaxLength},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, err := Generate(tt.length)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if len(code) != tt.length {
				t.Errorf(
					"expected length %d, got %d",
					tt.length,
					len(code),
				)
			}

			for _, char := range code {
				if !strings.ContainsRune(alphabet, char) {
					t.Errorf("invalid character: %q", char)
				}
			}
		})
	}
}

func TestGenerateInvalidLength(t *testing.T) {
	tests := []int{-1, 0, MaxLength + 1}

	for _, length := range tests {
		_, err := Generate(length)

		if !errors.Is(err, ErrInvalidLength) {
			t.Errorf(
				"expected ErrInvalidLength for %d, got %v",
				length,
				err,
			)
		}
	}
}

func TestGenerateDefault(t *testing.T) {
	code, err := GenerateDefault()

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(code) != DefaultLength {
		t.Errorf(
			"expected length %d, got %d",
			DefaultLength,
			len(code),
		)
	}
}

func TestGenerateUniqueness(t *testing.T) {
	const count = 10000

	generated := make(map[string]struct{}, count)

	for range count {
		code, err := GenerateDefault()

		if err != nil {
			t.Fatalf("failed to generate code: %v", err)
		}

		if _, exists := generated[code]; exists {
			t.Fatalf("duplicate code generated: %s", code)
		}

		generated[code] = struct{}{}
	}
}

func TestGenerateConcurrent(t *testing.T) {
	const workers = 100

	var wg sync.WaitGroup
	errorsCh := make(chan error, workers)

	for range workers {
		wg.Go(func() {

			code, err := GenerateDefault()

			if err != nil {
				errorsCh <- err

				return
			}

			if len(code) != DefaultLength {
				errorsCh <- errors.New("invalid generated length")
			}
		})
	}

	wg.Wait()

	close(errorsCh)

	for err := range errorsCh {
		t.Errorf("concurrent generation failed: %v", err)
	}
}
