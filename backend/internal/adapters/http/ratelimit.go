package http

import (
	"sync"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
)

// Límite del login (ADR-0004 §15): 5 intentos fallidos por 15 minutos, por email normalizado y por IP. En memoria del proceso.
const (
	loginMaxFailures = 5
	loginWindow      = 15 * time.Minute
	// maxLoginKeys acota la memoria: con emails al azar el mapa no crece sin tope.
	maxLoginKeys = 10000
)

type failWindow struct {
	start time.Time
	count int
}

func (w failWindow) end() time.Time { return w.start.Add(loginWindow) }

// loginLimiter cuenta fallos y los intentos en vuelo. Un login exitoso no suma fallos.
type loginLimiter struct {
	clock     outbound.Clock
	mu        sync.Mutex
	windows   map[string]failWindow
	inflight  map[string]int // intentos reservados que todavía no terminaron
	lastSweep time.Time
}

func newLoginLimiter(clock outbound.Clock) *loginLimiter {
	return &loginLimiter{clock: clock, windows: map[string]failWindow{}, inflight: map[string]int{}}
}

// reserve toma un cupo en vuelo en cada clave si ninguna llegó al límite. Va todo bajo un lock: Argon2 tarda, así que chequear y contar por separado dejaba pasar a todos.
func (l *loginLimiter) reserve(keys ...string) (time.Duration, bool) {
	now := l.clock.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	var wait time.Duration
	for _, k := range keys {
		w := l.currentWindow(k, now)
		switch {
		case w.count >= loginMaxFailures:
			wait = max(wait, w.end().Sub(now))
		case w.count+l.inflight[k] >= loginMaxFailures:
			// Bloqueo solo por intentos en vuelo: no hay fallos que esperar, así que se pide reintentar en 1 s.
			wait = max(wait, time.Second)
		}
	}
	if wait > 0 {
		return wait, true
	}
	for _, k := range keys {
		l.inflight[k]++
	}
	return 0, false
}

// release cierra un intento reservado. Solo un fallo suma a la ventana.
func (l *loginLimiter) release(failed bool, keys ...string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, k := range keys {
		if l.inflight[k]--; l.inflight[k] == 0 {
			delete(l.inflight, k)
		}
	}
	if failed {
		l.fail(keys...)
	}
}

// fail suma un fallo a cada clave. Requiere el lock tomado (lo llama release).
func (l *loginLimiter) fail(keys ...string) {
	now := l.clock.Now()
	l.sweep(now)
	for _, k := range keys {
		if _, ok := l.windows[k]; !ok && len(l.windows) >= maxLoginKeys {
			l.evict(now)
		}
		w := l.currentWindow(k, now)
		w.count++
		l.windows[k] = w
	}
}

// currentWindow devuelve la ventana de la clave, o una nueva si la anterior ya venció.
func (l *loginLimiter) currentWindow(k string, now time.Time) failWindow {
	w := l.windows[k]
	if !now.Before(w.end()) {
		return failWindow{start: now}
	}
	return w
}

// sweep borra las ventanas vencidas, como mucho una vez por ventana: la memoria queda acotada a lo visto en la última ventana.
func (l *loginLimiter) sweep(now time.Time) {
	if now.Sub(l.lastSweep) < loginWindow {
		return
	}
	l.purge(now)
}

func (l *loginLimiter) purge(now time.Time) {
	for k, w := range l.windows {
		if !now.Before(w.end()) {
			delete(l.windows, k)
		}
	}
	l.lastSweep = now
}

// evict hace lugar con el mapa lleno. Orden: barre las vencidas; después descarta la ventana más vieja sin bloqueo ni intentos en vuelo; solo si no hay ninguna, la más vieja a secas. Descartar antes que bloquear: no cierra la puerta a todos.
func (l *loginLimiter) evict(now time.Time) {
	l.purge(now)
	if len(l.windows) < maxLoginKeys {
		return
	}
	victim, found := l.oldestWhere(func(k string, w failWindow) bool {
		return w.count < loginMaxFailures && l.inflight[k] == 0
	})
	if !found {
		victim, _ = l.oldestWhere(func(string, failWindow) bool { return true })
	}
	delete(l.windows, victim)
}

// oldestWhere devuelve la clave de la ventana más vieja que cumple ok.
func (l *loginLimiter) oldestWhere(ok func(k string, w failWindow) bool) (string, bool) {
	var oldest string
	var oldestStart time.Time
	found := false
	for k, w := range l.windows {
		if ok(k, w) && (!found || w.start.Before(oldestStart)) {
			oldest, oldestStart, found = k, w.start, true
		}
	}
	return oldest, found
}
