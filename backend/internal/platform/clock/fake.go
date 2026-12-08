package clock

import "time"

// Fake es un reloj fijo para tests: el tiempo no depende de la hora real.
type Fake struct {
	T time.Time
}

func (f Fake) Now() time.Time { return f.T }
