package identidad

import "time"

// NormalizeTimezone exige una zona IANA que cargue con time.LoadLocation (RN-34). "" y "Local" no son IANA: LoadLocation las da por UTC o por el reloj del servidor, así que se rechazan antes.
func NormalizeTimezone(raw string) (string, error) {
	if raw == "" || raw == "Local" {
		return "", ErrInvalidTimezone
	}
	if _, err := time.LoadLocation(raw); err != nil {
		return "", ErrInvalidTimezone
	}
	return raw, nil
}
