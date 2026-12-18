package notes_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/docx/notes"
)

func freeCatalog(t *testing.T) notes.Catalog {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	w, err := z.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.WriteString(w, `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>{{numero}}|{{vocal}}|{{motivo}}|{{motivo}}|{{extra}}</w:t></w:r></w:p></w:body></w:document>`)
	if err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return notes.Catalog{{ID: "solicitud", Name: "Prueba", Document: buf.String()}}
}

func TestFreeFieldsUseOnlyTemplateNamesAndNeverReplaceSystemValues(t *testing.T) {
	catalog := freeCatalog(t)
	system := notes.Fields{"numero": "1/2026", "vocal": ""}
	list, err := catalog.List(system)
	if err != nil || len(list) != 1 || !slices.Equal(list[0].FreeFields, []string{"extra", "motivo"}) ||
		!slices.Equal(list[0].SystemFields, []string{"numero", "vocal"}) {
		t.Fatal("expected each free field once, without occupied or vacant system keys")
	}
	for _, value := range []string{strings.Repeat("😀", 2000), ""} {
		data, err := catalog.Render("solicitud", system, map[string]string{
			"motivo": value, "numero": "fake", "vocal": "fake", "unused": strings.Repeat("x", 2001),
		})
		if err != nil {
			t.Fatal(err)
		}
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		part, err := z.Open("word/document.xml")
		if err != nil {
			t.Fatal(err)
		}
		doc, err := io.ReadAll(part)
		part.Close()
		if err != nil || !strings.Contains(string(doc), ">1/2026||"+value+"|"+value+"|<") || len(system) != 2 {
			t.Fatal("incorrect repeated, empty or protected value, or mutated system fields")
		}
	}
}

func TestFreeFieldTooLongNamesFieldWithoutRendering(t *testing.T) {
	data, err := freeCatalog(t).Render("solicitud", notes.SystemFields("", nil), map[string]string{"motivo": strings.Repeat("😀", 2001)})
	var tooLong *notes.FieldTooLong
	if data != nil || !errors.As(err, &tooLong) || tooLong.Field != "motivo" || err.Error() != "field_too_long" {
		t.Fatal("expected field_too_long identifying motivo and no document")
	}
}
