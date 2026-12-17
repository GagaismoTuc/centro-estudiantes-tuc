package notes_test

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/docx/notes"
)

func TestGenericTemplatesAreEmbeddedAndFillable(t *testing.T) {
	fields := notes.SystemFields("Escuela de prueba", map[string]string{"Presidente": "Firma de prueba", "Secretario": ""})
	fields.SetIssue(time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC), 12, "Dirección", "Arte & ciencia")
	templates, err := notes.Templates(fields)
	if err != nil {
		t.Fatal(err)
	}
	system := []string{"asunto", "centro", "destinatario", "escuela", "fecha", "numero", "presidente", "secretario"}
	want := []notes.Template{
		{ID: "solicitud", Name: "Solicitud", SystemFields: system, FreeFields: []string{}},
		{ID: "invitacion", Name: "Invitación", SystemFields: system, FreeFields: []string{}},
		{ID: "informe", Name: "Informe", SystemFields: system, FreeFields: []string{}},
	}
	if !reflect.DeepEqual(templates, want) {
		t.Fatal("unexpected generic template catalog")
	}
	for _, item := range templates {
		t.Run(item.ID, func(t *testing.T) {
			data, err := notes.Render(item.ID, fields)
			if err != nil {
				t.Fatal(err)
			}
			archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
			if err != nil {
				t.Fatal(err)
			}
			for _, part := range archive.File {
				if strings.HasPrefix(part.Name, "word/header") || strings.HasPrefix(part.Name, "word/media/") {
					t.Fatal("generic template must not contain letterhead")
				}
			}
			body, err := archive.Open("word/document.xml")
			if err != nil {
				t.Fatal(err)
			}
			defer body.Close()
			var text strings.Builder
			decoder := xml.NewDecoder(body)
			for {
				token, err := decoder.Token()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				if data, ok := token.(xml.CharData); ok {
					text.Write(data)
				}
			}
			for _, value := range []string{item.Name, "Nota N° 12/2026", "28 de noviembre de 2026", "Dirección",
				"Arte & ciencia", "Centro de Estudiantes de Escuela de prueba", "Firma de prueba"} {
				if !strings.Contains(text.String(), value) {
					t.Fatal("issued document is missing a system value")
				}
			}
			if strings.Contains(text.String(), "{{") {
				t.Fatal("unfilled field in issued document")
			}
		})
	}
	if data, err := notes.Render("unknown", fields); data != nil || !errors.Is(err, notes.ErrTemplateNotFound) {
		t.Fatal("unknown template must not produce a document")
	}
}
