package ids

import "testing"

func TestNewReturnsV7(t *testing.T) {
	t.Parallel()
	id, err := New()
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}
	if v := id.Version(); v != 7 {
		t.Fatalf("New() version = %d, want 7", v)
	}
}

func TestGeneratorReturnsUUIDv7Text(t *testing.T) {
	t.Parallel()
	got, err := Generator{}.New()
	if err != nil {
		t.Fatalf("Generator.New() error: %v", err)
	}
	if len(got) != 36 || got[14] != '7' {
		t.Fatalf("Generator.New() = %q, want UUIDv7 en texto", got)
	}
}
