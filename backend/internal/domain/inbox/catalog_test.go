package inbox

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/cassa10/kaizen-gaucho/backend/migrations"
)

// Cada color predefinido es una clave de la paleta: la migración 00022 y EnsureDefaults la escriben tal cual (RN-51).
func TestDefaultContextsUseThePalette(t *testing.T) {
	t.Parallel()
	for _, c := range DefaultContexts {
		if !slices.Contains(ContextColors, c.Color) {
			t.Fatalf("%s: color %q fuera de la paleta", c.Code, c.Color)
		}
	}
}

// La paleta es cerrada: exactamente las siete claves de RN-51, en el orden de la interfaz.
func TestContextColorsAreTheSevenKeys(t *testing.T) {
	t.Parallel()
	want := []ContextColor{"red", "green", "yellow", "celeste", "violet", "leather", "stone"}
	if !slices.Equal(ContextColors, want) {
		t.Fatalf("ContextColors = %v, want %v", ContextColors, want)
	}
}

// Fija el color esperado de cada predefinido (RN-51). Si cambia uno, cambia este mapa y se agrega una migración: la 00022 no se edita.
func TestDefaultContextColors(t *testing.T) {
	t.Parallel()
	want := map[string]ContextColor{
		"rock": ColorRed, "under_10_min": ColorGreen, "out_of_home": ColorYellow, "delegate": ColorViolet,
		"computer": ColorCeleste, "read_review": ColorLeather, "someday_maybe": ColorStone,
	}
	if len(DefaultContexts) != len(want) {
		t.Fatalf("predefinidos = %d, want %d", len(DefaultContexts), len(want))
	}
	for _, c := range DefaultContexts {
		if got, ok := want[c.Code]; !ok || c.Color != got {
			t.Fatalf("%s: color = %q, want %q", c.Code, c.Color, got)
		}
	}
}

// La migración 00022 pinta cada predefinido con el mismo color en su CASE. Si un color cambia, la fix es una migración nueva (forward-only) y apuntar esta prueba a ella, no editar la 00022.
func TestMigrationPaintsDefaultContexts(t *testing.T) {
	t.Parallel()
	sql, err := migrations.FS.ReadFile("00022_context_colors.sql")
	if err != nil {
		t.Fatalf("leer la migración 00022: %v", err)
	}
	for _, c := range DefaultContexts {
		if want := fmt.Sprintf("WHEN '%s' THEN '%s'", c.Code, c.Color); !strings.Contains(string(sql), want) {
			t.Fatalf("la migración 00022 no tiene %q", want)
		}
	}
}
