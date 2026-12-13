package link

import (
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxURLBytes = 8192

// parseHTTPURL validates syntax without applying destination restrictions, so
// local/private hosts can still be used as the application's configured base URL.
func parseHTTPURL(raw string) (*url.URL, string, error) {
	if len(raw) == 0 || len(raw) > maxURLBytes || !utf8.ValidString(raw) {
		return nil, "", ErrInvalidURL
	}

	for _, c := range raw {
		if unicode.IsSpace(c) || unicode.IsControl(c) || c == '\\' {
			return nil, "", ErrInvalidURL
		}
	}

	// Validate escapes in every component, including query strings. Decode once
	// only for inspection; the original URL is what we store and redirect to.
	decoded, err := url.PathUnescape(raw)

	if err != nil {
		return nil, "", ErrInvalidURL
	}

	for i := range len(decoded) {
		if decoded[i] < 0x20 || decoded[i] == 0x7f {
			return nil, "", ErrInvalidURL
		}
	}

	parsed, err := url.Parse(raw)

	if err != nil ||
		(!strings.EqualFold(parsed.Scheme, "http") && !strings.EqualFold(parsed.Scheme, "https")) ||
		parsed.Host == "" || parsed.Opaque != "" || parsed.User != nil {
		return nil, "", ErrInvalidURL
	}

	hostname, err := parseAuthority(parsed.Host)

	if err != nil {
		return nil, "", err
	}

	return parsed, hostname, nil
}

func parseAuthority(authority string) (string, error) {
	var hostname, port string
	var hasPort bool

	if strings.HasPrefix(authority, "[") {
		closing := strings.IndexByte(authority, ']')

		if closing < 0 {
			return "", ErrInvalidURL
		}

		hostname = authority[1:closing]
		suffix := authority[closing+1:]

		if suffix != "" && !strings.HasPrefix(suffix, ":") {
			return "", ErrInvalidURL
		}

		hasPort = suffix != ""
		port = strings.TrimPrefix(suffix, ":")
		address, err := netip.ParseAddr(hostname)

		if err != nil || !address.Is6() || address.Zone() != "" {
			return "", ErrInvalidURL
		}
	} else {
		hostname, port, hasPort = strings.Cut(authority, ":")
	}

	if hasPort {
		if port == "" {
			return "", ErrInvalidURL
		}

		for i := range len(port) {
			if port[i] < '0' || port[i] > '9' {
				return "", ErrInvalidURL
			}
		}

		number, err := strconv.ParseUint(port, 10, 16)

		if err != nil || number == 0 {
			return "", ErrInvalidURL
		}
	}

	return canonicalHostname(hostname)
}

func canonicalHostname(hostname string) (string, error) {
	hostname = strings.TrimSuffix(hostname, ".")

	if address, err := netip.ParseAddr(hostname); err == nil {
		if address.Zone() != "" {
			return "", ErrInvalidURL
		}

		return address.Unmap().String(), nil
	}

	if len(hostname) == 0 || len(hostname) > 253 {
		return "", ErrInvalidURL
	}

	labels := strings.Split(hostname, ".")

	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", ErrInvalidURL
		}

		for i := range len(label) {
			c := label[i]

			switch {
			case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-':
				continue
			default:
				return "", ErrInvalidURL
			}
		}
	}

	// Browsers can interpret numeric final labels as legacy IPv4 syntax. Only
	// accept IPv4 addresses that netip parsed above, never these DNS-shaped forms.
	if isNumericLabel(labels[len(labels)-1]) {
		return "", ErrInvalidURL
	}

	return strings.ToLower(hostname), nil
}

func isNumericLabel(label string) bool {
	label = strings.ToLower(label)
	base := 10

	if strings.HasPrefix(label, "0x") {
		base = 16
		label = label[2:]
	}

	for i := range len(label) {
		c := label[i]

		switch {
		case c >= '0' && c <= '9':
			continue
		case base == 16 && c >= 'a' && c <= 'f':
			continue
		default:
			return false
		}
	}

	return true
}

func validateDestination(raw, ownHostname string) error {
	_, hostname, err := parseHTTPURL(raw)

	if err != nil {
		return err
	}

	if hostname == ownHostname {
		return ErrBlockedURL
	}

	if address, err := netip.ParseAddr(hostname); err == nil {
		if isBlockedAddress(address) {
			return ErrBlockedURL
		}

		return nil
	}

	if !strings.Contains(hostname, ".") {
		return ErrBlockedURL
	}

	for _, local := range []string{"localhost", "local", "internal", "home.arpa"} {
		if hostname == local || strings.HasSuffix(hostname, "."+local) {
			return ErrBlockedURL
		}
	}

	return nil
}
