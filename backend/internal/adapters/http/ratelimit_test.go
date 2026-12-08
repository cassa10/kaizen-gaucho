package http

import (
	"fmt"
	"testing"
	"time"
)

// relojMovible es un Clock de test que avanza a mano: sin depender de la hora real.
type relojMovible struct{ now time.Time }

func (c *relojMovible) Now() time.Time { return c.now }

// probeLimit consulta el límite sin dejar un intento en vuelo.
func probeLimit(l *loginLimiter, keys ...string) (time.Duration, bool) {
	wait, blocked := l.reserve(keys...)
	if !blocked {
		l.release(false, keys...)
	}
	return wait, blocked
}

func TestLoginLimiter(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name     string
		fails    int           // fallos registrados en la clave "a" antes de consultar
		advance  time.Duration // tiempo que pasa antes de consultar
		wantWait time.Duration
		wantLock bool
	}{
		{name: "sin fallos no bloquea", fails: 0},
		{name: "cuatro fallos todavía no bloquean", fails: 4},
		{name: "cinco fallos bloquean con el resto de la ventana", fails: 5, wantWait: 15 * time.Minute, wantLock: true},
		{name: "a mitad de la ventana queda el resto", fails: 5, advance: 10 * time.Minute, wantWait: 5 * time.Minute, wantLock: true},
		{name: "al vencer la ventana se desbloquea", fails: 5, advance: 15 * time.Minute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			clk := &relojMovible{now: t0}
			l := newLoginLimiter(clk)
			for range tt.fails {
				l.fail("a")
			}
			clk.now = t0.Add(tt.advance)
			wait, locked := probeLimit(l, "a")
			if locked != tt.wantLock || wait != tt.wantWait {
				t.Fatalf("blocked = (%s, %v), want (%s, %v)", wait, locked, tt.wantWait, tt.wantLock)
			}
		})
	}
}

func TestLoginLimiterKeysAreIndependent(t *testing.T) {
	t.Parallel()
	clk := &relojMovible{now: time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)}
	l := newLoginLimiter(clk)
	for range loginMaxFailures {
		l.fail("email:a")
	}
	if _, locked := probeLimit(l, "email:b"); locked {
		t.Fatal("bloquear una cuenta no debe bloquear a otra")
	}
	if _, locked := probeLimit(l, "ip:x", "email:a"); !locked {
		t.Fatal("una clave bloqueada debe bloquear la petición aunque la otra esté libre")
	}
}

// Una ventana vencida se reinicia: el conteo vuelve a cero al próximo fallo.
func TestLoginLimiterRestartsWindow(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	clk := &relojMovible{now: t0}
	l := newLoginLimiter(clk)
	for range loginMaxFailures {
		l.fail("a")
	}
	clk.now = t0.Add(loginWindow)
	l.fail("a")
	if _, locked := probeLimit(l, "a"); locked {
		t.Fatal("tras vencer la ventana, un fallo no debe bloquear")
	}
}

// La limpieza borra las ventanas vencidas y deja solo las vigentes.
func TestLoginLimiterSweepsExpiredWindows(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	clk := &relojMovible{now: t0}
	l := newLoginLimiter(clk)
	l.fail("viejo-1", "viejo-2")

	clk.now = t0.Add(loginWindow + time.Minute)
	l.fail("nuevo")
	if _, ok := l.windows["viejo-1"]; ok {
		t.Fatal("la ventana vencida debía borrarse")
	}
	if _, ok := l.windows["nuevo"]; !ok {
		t.Fatal("la clave nueva debía quedar")
	}
}

// Los intentos en vuelo cuentan como fallos posibles: 50 pedidos en paralelo no pasan todos.
func TestLoginLimiterCountsInFlight(t *testing.T) {
	t.Parallel()
	clk := &relojMovible{now: time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)}
	l := newLoginLimiter(clk)
	for range loginMaxFailures {
		if _, blocked := l.reserve("a"); blocked {
			t.Fatal("los primeros intentos no deben bloquear")
		}
	}
	if _, blocked := l.reserve("a"); !blocked {
		t.Fatal("con cinco intentos en vuelo, el sexto debe bloquear")
	}
	// Un éxito libera su cupo sin sumar fallo.
	l.release(false, "a")
	if _, blocked := l.reserve("a"); blocked {
		t.Fatal("un éxito no debe consumir intentos")
	}
}

// Cerrar un intento como fallo lo suma a la ventana.
func TestLoginLimiterReleaseFailureBlocks(t *testing.T) {
	t.Parallel()
	clk := &relojMovible{now: time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)}
	l := newLoginLimiter(clk)
	for range loginMaxFailures {
		if _, blocked := l.reserve("a"); blocked {
			t.Fatal("no debe bloquear antes del quinto fallo")
		}
		l.release(true, "a")
	}
	if wait, blocked := l.reserve("a"); !blocked || wait != loginWindow {
		t.Fatalf("reserve = (%s, %v), want bloqueo con la ventana entera", wait, blocked)
	}
}

// El mapa tiene tope: con más claves que maxLoginKeys descarta la ventana más vieja y nunca pasa del tope.
func TestLoginLimiterCapsKeys(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	clk := &relojMovible{now: t0}
	l := newLoginLimiter(clk)
	for i := range maxLoginKeys + 100 {
		clk.now = t0.Add(time.Duration(i) * time.Millisecond)
		l.fail(fmt.Sprintf("k-%d", i))
	}
	if len(l.windows) != maxLoginKeys {
		t.Fatalf("ventanas = %d, want %d", len(l.windows), maxLoginKeys)
	}
	if _, ok := l.windows["k-0"]; ok {
		t.Fatal("la ventana más vieja debía descartarse")
	}
	if _, ok := l.windows[fmt.Sprintf("k-%d", maxLoginKeys+99)]; !ok {
		t.Fatal("la clave más nueva debía quedar")
	}
}

// Con el mapa lleno, primero se barren las vencidas: no se descarta una ventana viva si hay vencidas.
func TestLoginLimiterSweepsBeforeEvicting(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	clk := &relojMovible{now: t0}
	l := newLoginLimiter(clk)
	for i := range maxLoginKeys {
		l.fail(fmt.Sprintf("viejo-%d", i))
	}
	// lastSweep reciente: el barrido periódico no corre y solo el tope puede limpiar.
	l.lastSweep = t0.Add(14 * time.Minute)

	clk.now = t0.Add(loginWindow)
	l.fail("nuevo")
	if len(l.windows) != 1 {
		t.Fatalf("ventanas = %d, want 1 (las vencidas se barren antes de descartar)", len(l.windows))
	}
}

// Con el mapa lleno se descarta primero la ventana más vieja sin bloqueo y sin intentos en vuelo: una bloqueada, aunque sea la más vieja, sobrevive (ADR-0004 §15).
func TestLoginLimiterEvictsUnblockedFirst(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	clk := &relojMovible{now: t0}
	l := newLoginLimiter(clk)
	for range loginMaxFailures {
		l.fail("bloqueada")
	}
	clk.now = t0.Add(time.Millisecond)
	l.fail("en-vuelo")
	l.reserve("en-vuelo")
	for i := range maxLoginKeys - 2 {
		clk.now = t0.Add(time.Duration(i+2) * time.Millisecond)
		l.fail(fmt.Sprintf("k-%d", i))
	}

	clk.now = t0.Add(time.Second)
	l.fail("nueva")
	if len(l.windows) != maxLoginKeys {
		t.Fatalf("ventanas = %d, want %d", len(l.windows), maxLoginKeys)
	}
	for _, k := range []string{"bloqueada", "en-vuelo", "nueva"} {
		if _, ok := l.windows[k]; !ok {
			t.Fatalf("la clave %q debía sobrevivir", k)
		}
	}
	if _, ok := l.windows["k-0"]; ok {
		t.Fatal("debía descartarse la más vieja sin bloqueo ni intentos en vuelo")
	}
}

// Si todas las ventanas están bloqueadas, igual se descarta la más vieja: el mapa nunca pasa del tope.
func TestLoginLimiterEvictsOldestWhenAllBlocked(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	clk := &relojMovible{now: t0}
	l := newLoginLimiter(clk)
	for i := range maxLoginKeys {
		clk.now = t0.Add(time.Duration(i) * time.Millisecond)
		for range loginMaxFailures {
			l.fail(fmt.Sprintf("k-%d", i))
		}
	}
	clk.now = t0.Add(time.Second)
	l.fail("nueva")
	if len(l.windows) != maxLoginKeys {
		t.Fatalf("ventanas = %d, want %d", len(l.windows), maxLoginKeys)
	}
	if _, ok := l.windows["k-0"]; ok {
		t.Fatal("con todas bloqueadas debía descartarse la más vieja")
	}
	if _, ok := l.windows["nueva"]; !ok {
		t.Fatal("la clave nueva debía quedar")
	}
}
