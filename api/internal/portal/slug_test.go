package portal_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal"
)

func TestValidateSlug(t *testing.T) {
	for _, valid := range []string{"a", "1", "escuela-normal-1", "colegio-2026", strings.Repeat("a", 64)} {
		if err := portal.ValidateSlug(valid); err != nil {
			t.Errorf("ValidateSlug(%q) = %v, want nil", valid, err)
		}
	}
	for _, invalid := range []string{
		"", "-a", "a-", "a--b", "Escuela", "escuela_1", "escuela 1", "escuela/1", "escuela.1", "ñandú",
		strings.Repeat("a", 65),
	} {
		if err := portal.ValidateSlug(invalid); !errors.Is(err, portal.ErrInvalidSlug) {
			t.Errorf("ValidateSlug(%q) = %v, want ErrInvalidSlug", invalid, err)
		}
	}
}
