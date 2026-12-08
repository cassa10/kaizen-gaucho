// Package clock es el puerto Clock. Domain y app nunca llaman a time.Now() directo.
package clock

import "time"

type Clock interface {
	Now() time.Time
}

// System es el reloj real. Devuelve UTC, como timestamptz.
type System struct{}

func (System) Now() time.Time { return time.Now().UTC() }
