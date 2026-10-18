package shortcode

import "testing"

func BenchmarkGenerateDefault(b *testing.B) {
	for b.Loop() {
		_, err := GenerateDefault()

		if err != nil {
			b.Fatal(err)
		}
	}
}
