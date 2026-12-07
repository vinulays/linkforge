package link

import "strings"

func validateAlias(alias string) error {
	if len(alias) < 3 || len(alias) > 32 {
		return ErrInvalidAlias
	}

	for i := range len(alias) {
		c := alias[i]

		switch {
		case c >= 'a' && c <= 'z',
			c >= 'A' && c <= 'Z',
			c >= '0' && c <= '9',
			c == '-', c == '_':
			continue
		default:
			return ErrInvalidAlias
		}
	}

	if isReservedCode(alias) {
		return ErrReservedAlias
	}

	return nil
}

func isReservedCode(code string) bool {
	switch strings.ToLower(code) {
	case "api", "health", "ready", "metrics", "admin":
		return true
	default:
		return false
	}
}
