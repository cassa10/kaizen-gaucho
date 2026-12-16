package migrations_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/migrations"
)

// La migración 00022 pinta cada predefinido con el mismo color en su CASE. Si un color cambia, la fix es una migración nueva (forward-only) y apuntar esta prueba a ella, no editar la 00022.
// Vive acá y no en domain: depguard no deja que domain importe migrations.
func TestMigrationPaintsDefaultContexts(t *testing.T) {
	t.Parallel()
	sql, err := migrations.FS.ReadFile("00022_context_colors.sql")
	if err != nil {
		t.Fatalf("leer la migración 00022: %v", err)
	}
	for _, c := range inbox.DefaultContexts {
		if want := fmt.Sprintf("WHEN '%s' THEN '%s'", c.Code, c.Color); !strings.Contains(string(sql), want) {
			t.Fatalf("la migración 00022 no tiene %q", want)
		}
	}
}
