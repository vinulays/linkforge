package link

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestDestinationValidation(t *testing.T) {
	groups := []struct {
		name string
		urls []string
		want error
	}{
		{
			name: "accepted",
			urls: []string{
				"https://example.com", "http://example.com/", "HTTP://EXAMPLE.COM./Path?Q=One#Section",
				"https://example.com/a%20b/%2F?q=a+b&next=%2Fpage#part%202",
				"https://example.com/%250a?value=%2500#%257f",
				"https://example.com/世界?q=café#章", "https://xn--bcher-kva.example/page",
				"https://example.com/%5C%80%ff", "https://example.com:1", "https://example.com:65535",
				"https://example.com:00080", "https://localhost.example.com", "https://local.example.com",
				"https://internal.example.com", "https://home.arpa.example.com", "https://sub.short.example.org",
				"http://8.8.8.8", "https://1.1.1.1:8443/path", "http://8.8.8.8./",
				"https://[2606:4700:4700::1111]/", "http://[2606:4700:4700:0:0:0:0:1111]:80",
				"http://[::ffff:8.8.8.8]/", "https://[::ffff:0808:0808]/",
				"https://" + strings.Repeat("a", 63) + ".com",
				"https://" + strings.Repeat("a", 63) + "." + strings.Repeat("b", 63) + "." + strings.Repeat("c", 63) + "." + strings.Repeat("d", 61) + ".",
			},
		},
		{
			name: "invalid",
			want: ErrInvalidURL,
			urls: []string{
				"", "/relative", "//example.com/path", "example.com", "https:example.com", "https:///path",
				"https://", "javascript:alert(1)", "ftp://example.com", "https://user:password@example.com",
				"https://@example.com", "https://example.com@localhost", "https://user@example.com@evil.com",
				" https://example.com", "https://example.com ", "https://example.com/a b",
				"https://example.com/\t", "https://example.com/\r\n", "https://example.com/\x00",
				"https://example.com/\x7f", "https://example.com/\u0085", "https://example.com/\u00a0",
				"https://example.com/\xff", "https://example.com\\@localhost", "https://example.com/a\\b",
				"https://example.com/%", "https://example.com/%zz", "https://example.com/?q=%0",
				"https://example.com/?q=%gg", "https://example.com/#%xy", "https://example.com/%00",
				"https://example.com/%0d%0A", "https://example.com/?q=%09", "https://example.com/#%7f",
				"https://example.com:0", "https://example.com:65536", "https://example.com:",
				"https://example.com:+80", "https://example.com:-1", "https://example.com:abc",
				"https://example.com:80:90", "https://example.com:８０", "https://:80/path",
				"https://.example.com", "https://example..com", "https://example.com..",
				"https://-example.com", "https://example-.com", "https://under_score.example.com",
				"https://bücher.example", "https://%65xample.com", "https://example.123", "https://example.0xff",
				"https://2130706433", "https://0x7f000001", "https://127.1", "https://0177.0.0.1",
				"https://127.000.0.1", "https://0x7f.0.0.1", "https://0x7f.0x0.0x0.0x1", "https://999.1.2.3",
				"https://[8.8.8.8]", "https://2606:4700:4700::1111", "https://[v1.example]",
				"https://[::1", "https://[::1]extra", "https://[::1]:", "https://[::1]:65536",
				"https://[fe80::1%25eth0]", "https://[2606:4700:4700::1111%25eth0]",
				"https://" + strings.Repeat("a", 64) + ".com",
				"https://" + strings.Repeat("a", 63) + "." + strings.Repeat("b", 63) + "." + strings.Repeat("c", 63) + "." + strings.Repeat("d", 62),
			},
		},
		{
			name: "blocked",
			want: ErrBlockedURL,
			urls: []string{
				"http://localhost", "https://LOCALHOST.:8080", "https://a.LOCALHOST./", "https://printer",
				"https://local", "https://printer.local", "https://internal", "https://service.internal",
				"https://home.arpa", "https://router.HOME.ARPA./", "https://short.example.org",
				"http://SHORT.EXAMPLE.ORG.:9999/anything?q=1#part",
				"http://0.0.0.0", "http://0.1.2.3", "http://10.1.2.3", "http://100.100.100.200",
				"http://127.0.0.1", "http://127.255.255.254./", "http://169.254.169.254/latest/meta-data/",
				"http://172.16.0.1", "http://192.168.1.1", "http://192.0.0.9", "http://192.0.2.1",
				"http://192.31.196.1", "http://192.52.193.1", "http://192.88.99.1", "http://192.175.48.1",
				"http://198.18.0.1", "http://198.51.100.1", "http://203.0.113.1", "http://224.0.0.1",
				"http://240.0.0.1", "http://255.255.255.255", "http://[::]", "http://[::1]",
				"http://[::ffff:127.0.0.1]", "http://[::ffff:7f00:1]", "http://[::ffff:169.254.169.254]",
				"http://[64:ff9b::a00:1]", "http://[64:ff9b:1::1]", "http://[100::1]",
				"http://[100:0:0:1::1]", "http://[2001::1]", "http://[2001:1::1]", "http://[2001:db8::1]",
				"http://[2002:7f00:1::1]", "http://[2620:4f:8000::1]", "http://[3fff::1]",
				"http://[5f00::1]", "http://[fc00::1]", "http://[fd00:ec2::254]", "http://[fe80::1]", "http://[ff02::1]",
			},
		},
	}

	for _, group := range groups {
		for i, destination := range group.urls {
			t.Run(fmt.Sprintf("%s/%d", group.name, i), func(t *testing.T) {
				repo := newFakeRepository()
				service := newTestService(t, repo)
				generated := 0

				service.generateCode = func() (string, error) {
					generated++

					return "testCode", nil
				}

				created, err := service.Create(context.Background(), CreateInput{Destination: destination})

				if !errors.Is(err, group.want) {
					t.Fatalf("URL %q: expected %v, got %v", destination, group.want, err)
				}

				if group.want != nil {
					if generated != 0 || repo.createCalls != 0 {
						t.Fatalf("rejected URL caused work: generated=%d, writes=%d", generated, repo.createCalls)
					}

					return
				}

				if generated != 1 || repo.createCalls != 1 || created.OriginalURL != destination {
					t.Fatalf("accepted URL was not preserved: %+v, generated=%d, writes=%d", created, generated, repo.createCalls)
				}

				resolved, err := service.Resolve(context.Background(), created.ShortCode)

				if err != nil || resolved.OriginalURL != destination {
					t.Fatalf("stored URL changed: %+v, %v", resolved, err)
				}
			})
		}
	}
}

func TestURLLengthLimit(t *testing.T) {
	const base = "https://example.com/"
	maximum := base + strings.Repeat("a", maxURLBytes-len(base))
	unicodeMaximum := base + strings.Repeat("é", (maxURLBytes-len(base))/2)

	for _, tt := range []struct {
		name string
		url  string
		want error
	}{
		{"ASCII maximum", maximum, nil},
		{"ASCII over maximum", maximum + "a", ErrInvalidURL},
		{"Unicode maximum in bytes", unicodeMaximum, nil},
		{"Unicode over maximum in bytes", unicodeMaximum + "é", ErrInvalidURL},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := validateDestination(tt.url, "short.example.org")

			if !errors.Is(err, tt.want) {
				t.Fatalf("%d-byte URL: expected %v, got %v", len(tt.url), tt.want, err)
			}
		})
	}
}

func TestURLControlCharacters(t *testing.T) {
	for value := range 128 {
		if value >= 0x20 && value != 0x7f {
			continue
		}

		t.Run(fmt.Sprintf("%02X", value), func(t *testing.T) {
			for _, destination := range []string{
				"https://example.com/" + string(rune(value)),
				fmt.Sprintf("https://example.com/%%%02x", value),
				fmt.Sprintf("https://example.com/?value=%%%02X", value),
				fmt.Sprintf("https://example.com/#%%%02x", value),
			} {
				err := validateDestination(destination, "short.example.org")

				if !errors.Is(err, ErrInvalidURL) {
					t.Fatalf("expected invalid control character in %q, got %v", destination, err)
				}
			}
		})
	}
}

func TestSpecialPurposeBoundaries(t *testing.T) {
	for _, tt := range []struct {
		address string
		want    error
	}{
		{"100.63.255.255", nil},
		{"100.64.0.0", ErrBlockedURL},
		{"100.127.255.255", ErrBlockedURL},
		{"100.128.0.0", nil},
		{"172.15.255.255", nil},
		{"172.16.0.0", ErrBlockedURL},
		{"172.31.255.255", ErrBlockedURL},
		{"172.32.0.0", nil},
		{"198.17.255.255", nil},
		{"198.18.0.0", ErrBlockedURL},
		{"198.19.255.255", ErrBlockedURL},
		{"198.20.0.0", nil},
	} {
		t.Run(tt.address, func(t *testing.T) {
			err := validateDestination("https://"+tt.address, "short.example.org")

			if !errors.Is(err, tt.want) {
				t.Fatalf("expected %v, got %v", tt.want, err)
			}
		})
	}
}

func TestNewServiceBaseURL(t *testing.T) {
	for _, tt := range []struct {
		base string
		host string
	}{
		{"https://SHORT.EXAMPLE.ORG.:443", "short.example.org"},
		{"http://localhost:8080", "localhost"},
		{"http://printer:8080", "printer"},
		{"http://192.168.1.1:8080", "192.168.1.1"},
		{"http://[::1]:8080", "::1"},
		{"http://[::ffff:8.8.8.8]", "8.8.8.8"},
	} {
		t.Run(tt.base, func(t *testing.T) {
			service, err := NewService(newFakeRepository(), tt.base)

			if err != nil || service == nil || service.ownHostname != tt.host {
				t.Fatalf("unexpected constructor result: %+v, %v", service, err)
			}
		})
	}

	for _, base := range []string{
		"", "short.example.org", "ftp://short.example.org", "https://user@short.example.org",
		"https://short.example.org/", "https://short.example.org/path", "https://short.example.org?q=1",
		"https://short.example.org?", "https://short.example.org#fragment", "https://short.example.org#",
		"https://short.example.org:", "https://short.example.org:65536", "https://bad_host.example",
	} {
		t.Run("invalid/"+base, func(t *testing.T) {
			service, err := NewService(newFakeRepository(), base)

			if service != nil || !errors.Is(err, ErrInvalidURL) {
				t.Fatalf("expected invalid base URL, got %+v, %v", service, err)
			}
		})
	}
}

func TestSelfHostCanonicalization(t *testing.T) {
	for _, tt := range []struct {
		base        string
		destination string
	}{
		{"https://SHORT.EXAMPLE.ORG.:443", "http://short.example.org:80/other"},
		{"https://8.8.8.8", "http://[::ffff:8.8.8.8]:9999/other"},
		{"https://[::ffff:8.8.8.8]", "http://8.8.8.8.:80/other"},
		{"https://[2606:4700:4700::1111]", "http://[2606:4700:4700:0:0:0:0:1111]:80/other"},
	} {
		t.Run(tt.base, func(t *testing.T) {
			repo := newFakeRepository()
			service, err := NewService(repo, tt.base)

			if err != nil {
				t.Fatal(err)
			}

			service.generateCode = func() (string, error) {
				t.Fatal("self destination generated a code")

				return "", nil
			}

			_, err = service.Create(context.Background(), CreateInput{Destination: tt.destination})

			if !errors.Is(err, ErrBlockedURL) || repo.createCalls != 0 {
				t.Fatalf("expected blocked self hostname without writes, got %v (%d writes)", err, repo.createCalls)
			}
		})
	}
}

func TestResolveExistingBlockedDestination(t *testing.T) {
	repo := newFakeRepository()
	repo.records["legacy"] = Link{ShortCode: "legacy", OriginalURL: "http://127.0.0.1/admin", Status: StatusActive}
	service := newTestService(t, repo)

	resolved, err := service.Resolve(context.Background(), "legacy")

	if err != nil || resolved.OriginalURL != "http://127.0.0.1/admin" {
		t.Fatalf("existing record behavior changed: %+v, %v", resolved, err)
	}
}

func FuzzValidateDestination(f *testing.F) {
	for _, seed := range []string{
		"https://example.com", "https://example.com/世界?q=café#章", "https://example.com/%20?q=%zz",
		"http://127.0.0.1", "http://0177.0.0.1", "http://[::ffff:7f00:1]", "http://[::1%25zone]",
		"https://user@example.com", "https://SHORT.EXAMPLE.ORG.:443/path", "https://example.com/%250a", "",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, raw string) {
		err := validateDestination(raw, "short.example.org")

		if err != nil {
			if !errors.Is(err, ErrInvalidURL) && !errors.Is(err, ErrBlockedURL) {
				t.Fatalf("unexpected validation error: %v", err)
			}

			return
		}

		parsed, hostname, err := parseHTTPURL(raw)

		if err != nil || parsed == nil || hostname == "" || hostname == "short.example.org" || len(raw) > maxURLBytes {
			t.Fatalf("accepted URL violated validation invariants: %q", raw)
		}
	})
}
