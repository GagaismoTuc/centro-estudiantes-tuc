package httpapi_test

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/docx/notes"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/httpapi"
)

func TestNoteFreeFieldsSpendNoNumberOnRejection(t *testing.T) {
	ctx := integration(t)
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	part, err := z.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.WriteString(part, `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>{{numero}}|{{detalle}}|{{detalle}}|{{secretario}}</w:t></w:r></w:p></w:body></w:document>`)
	if err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	f := newFixtureWith(t, ctx, func(d *httpapi.Deps) {
		d.NoteTemplates = notes.Catalog{{ID: "solicitud", Name: "Prueba", Document: buf.String()}}
	})
	_, token, _, _ := f.signInMFA(t, ctx, "officer")
	catalog := f.do("GET", "/api/notes/templates", "", electionIP, token, nil)
	list := decodeJSON[struct{ Templates []notes.Template }](t, catalog, 200).Templates
	if len(list) != 1 || len(list[0].FreeFields) != 1 || list[0].FreeFields[0] != "detalle" {
		t.Fatal("only the distinct free field should be offered")
	}
	issue := func(n int) string {
		return fmt.Sprintf(`{"templateId":"solicitud","recipient":"A","subject":"B","freeFields":{"detalle":"%s","numero":"fake","secretario":"fake"}}`, strings.Repeat(`\ud83d\ude00`, n))
	}
	wantResponse(t, f.issueNote(token, issue(2001)), 400, `{"error":"field_too_long","field":"detalle"}`)
	wantResponse(t, f.do("GET", "/api/notes", "", electionIP, token, nil), 200, `{"notes":[]}`)
	for i, n := range []int{2000, 0} {
		row := decodeJSON[noteRow](t, f.issueNote(token, issue(n)), 201)
		if row.Number != i+1 {
			t.Fatal("a rejected free field spent a Note number")
		}
		doc := f.downloadNote(token, row.ID)
		if doc.Code != 200 {
			t.Fatal("cannot download Note")
		}
		value := strings.Repeat("😀", n)
		wantNoteText(t, doc.Body.Bytes(), fmt.Sprintf("%d/2026|%s|%s|<", i+1, value, value))
	}
}
