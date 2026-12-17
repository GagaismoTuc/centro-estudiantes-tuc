package notes_test

import (
	"maps"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/docx"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/docx/notes"
)

func TestClassifyTemplateFields(t *testing.T) {
	template, err := os.ReadFile("../testdata/word-template.docx")
	if err != nil {
		t.Fatal(err)
	}
	names, err := docx.FieldNames(template)
	if err != nil {
		t.Fatal(err)
	}
	fields := notes.SystemFields("Escuela de prueba", map[string]string{"Saldo final": ""})
	system, free := fields.Classify(names)
	if !slices.Equal(system, []string{"saldo_final"}) || !slices.Equal(free, []string{"amount", "description", "missing.field"}) {
		t.Fatalf("system = %q, free = %q", system, free)
	}
}

func TestIssuedNoteSystemFields(t *testing.T) {
	fields := notes.SystemFields("Escuela de prueba", map[string]string{
		"Presidente":     "Titular de prueba",
		"Vicepresidente": "",
		"Secretario":     "",
		"Tesorero":       "",
		"Vocal 1":        "Vocal de prueba",
		"Comunicación":   "",
	})
	fields.SetIssue(time.Date(2026, time.November, 28, 0, 0, 0, 0, time.UTC), 12, "Dirección", "Pedido")
	want := map[string]string{
		"escuela": "Escuela de prueba", "centro": "Centro de Estudiantes de Escuela de prueba",
		"fecha": "28 de noviembre de 2026", "numero": "12/2026", "destinatario": "Dirección", "asunto": "Pedido",
		"presidente": "Titular de prueba", "vicepresidente": "", "secretario": "", "tesorero": "",
		"vocal_1": "Vocal de prueba", "comunicacion": "",
	}
	if !maps.Equal(fields, want) {
		t.Fatal("system values do not match the issued Note and Board")
	}
	system, free := fields.Classify([]string{"fecha", "secretario", "vocal_1"})
	if !slices.Equal(system, []string{"fecha", "secretario", "vocal_1"}) || free == nil || len(free) != 0 {
		t.Fatal("a vacant position must still be a system field, with an empty free-field list")
	}
}

func TestPositionKeysNeverOverwriteSystemValuesOrChooseAnAmbiguousSigner(t *testing.T) {
	fields := notes.SystemFields("Escuela de prueba", map[string]string{
		"Escuela": "Otro valor", "Vocal": "Uno", "Vócal": "Dos", "Prensa y difusión": "Tres",
	})
	value, exists := fields["vocal"]
	if !exists || value != "" || fields["escuela"] != "Escuela de prueba" || fields["prensa_y_difusion"] != "Tres" {
		t.Fatal("reserved or ambiguous field selected a signer")
	}
}
