package docx_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/docx"
)

func TestNoteTemplateRejectsRepeatedWordRows(t *testing.T) {
	data, err := os.ReadFile("testdata/word-template.docx")
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	parts := make(map[string]string)
	for _, file := range z.File {
		r, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		part, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		parts[file.Name] = string(part)
	}
	const main = "word/document.xml"
	body := parts[main]
	if !strings.Contains(body, "{{#entries}}") || !strings.Contains(body, "{{/entries}}") {
		t.Fatal("expected a complete repeated row in the Word fixture")
	}
	if err := docx.Validate(data); err != nil {
		t.Fatalf("the shared report validator must still accept closed rows: %v", err)
	}
	for _, tc := range []struct{ name, remove string }{{"closed", ""}, {"unclosed", "{{/entries}}"}} {
		t.Run(tc.name, func(t *testing.T) {
			input := data
			if tc.remove != "" {
				parts[main] = strings.ReplaceAll(body, tc.remove, "")
				input = archive(t, parts)
			}
			if err := docx.ValidateNoteTemplate(input); err != docx.ErrNoteRepeats {
				t.Fatalf("expected the stable Note repetition error, got %v", err)
			}
		})
	}
	parts[main] = strings.NewReplacer("{{#entries}}", "", "{{/entries}}", "").Replace(body)
	if err := docx.ValidateNoteTemplate(archive(t, parts)); err != nil {
		t.Fatalf("removing the repeat markers should keep ordinary fields usable: %v", err)
	}
}

func TestNoteTemplateRejectsRepeatedParagraphsAcrossRuns(t *testing.T) {
	for _, name := range []string{"word/document.xml", "word/header1.xml", "word/footer1.xml"} {
		t.Run(name, func(t *testing.T) {
			body := `<w:p xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:r><w:t>{{#en</w:t></w:r><w:r><w:t>tries}}{{campo}}{{/en</w:t></w:r><w:r><w:t>tries}}</w:t></w:r></w:p>`
			if err := docx.ValidateNoteTemplate(archive(t, map[string]string{name: body})); err != docx.ErrNoteRepeats {
				t.Fatalf("expected repetition error, got %v", err)
			}
		})
	}
}

func TestNoteTemplatePreservesExternalReferenceRejection(t *testing.T) {
	data := archive(t, map[string]string{"word/_rels/document.xml.rels": `<Relationships><Relationship TargetMode="External"/></Relationships>`})
	if !errors.Is(docx.ValidateNoteTemplate(data), docx.ErrUnsafeTemplate) {
		t.Fatal("expected unsafe template error")
	}
}
