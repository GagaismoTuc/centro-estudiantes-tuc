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

func TestNoteTemplateRejectsCorruptImageBeforeIssue(t *testing.T) {
	source, err := os.ReadFile("notes/templates/solicitud.docx")
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(source), int64(len(source)))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, part := range z.File {
		if err := w.Copy(part); err != nil {
			t.Fatal(err)
		}
	}
	image, err := w.CreateHeader(&zip.FileHeader{Name: "word/media/image.png", Method: zip.Store})
	if err != nil {
		t.Fatal(err)
	}
	block := bytes.Repeat([]byte{0xab}, 4096)
	if _, err := image.Write(block); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	if err := docx.ValidateNoteTemplate(data); err != nil {
		t.Fatal(err)
	}
	offset := bytes.Index(data, block)
	if offset < 0 {
		t.Fatal("missing image bytes")
	}
	data[offset] ^= 1
	if err := docx.ValidateNoteTemplate(data); !errors.Is(err, zip.ErrChecksum) {
		t.Fatalf("damaged image accepted or wrong error: %v", err)
	}
}

func TestNoteTemplateRejectsUnrenderableParagraphs(t *testing.T) {
	const manifest = `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`
	const textbox = `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:v="urn:schemas-microsoft-com:vml" xmlns:x="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:pict><v:shape id="box"><v:textbox><w:txbxContent><w:p><w:r><w:t>{{fecha}} {{fehca}}</w:t></w:r></w:p></w:txbxContent></v:textbox></v:shape></w:pict></w:r></w:p></w:body></w:document>`
	const alias = `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:v="urn:schemas-microsoft-com:vml" xmlns:x="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><x:p><x:r><x:t>{{fecha}} {{fehca}}</x:t></x:r></x:p></w:body></w:document>`
	standard := strings.ReplaceAll(alias, "x:", "w:")
	foreign := strings.Replace(standard, "<w:r>", `<a:p xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:r><a:t>Logo</a:t></a:r></a:p><w:r>`, 1)
	if err := docx.ValidateNoteTemplate(archive(t, map[string]string{"[Content_Types].xml": manifest, "word/document.xml": foreign})); err != nil {
		t.Fatalf("unused alias or unrelated drawing rejected: %v", err)
	}
	for name, body := range map[string]string{
		"nested text box":   textbox,
		"aliased paragraph": alias,
		"aliased text":      strings.ReplaceAll(standard, "w:t>", "x:t>"),
		"default namespace": strings.Replace(strings.ReplaceAll(alias, "x:", ""), "xmlns:x=", "xmlns=", 1),
	} {
		t.Run(name, func(t *testing.T) {
			data := archive(t, map[string]string{"[Content_Types].xml": manifest, "word/document.xml": body})
			if err := docx.Validate(data); err != nil {
				t.Fatal(err)
			}
			if err := docx.ValidateNoteTemplate(data); err == nil {
				names, namesErr := docx.FieldNames(data)
				_, fillErr := docx.FillNote(data, map[string]string{"fecha": "A", "fehca": "B"})
				t.Fatalf("accepted unsupported paragraph: fields=%v, discovery=%v, fill=%v", names, namesErr, fillErr)
			}
		})
	}
}

func TestNoteTemplateDetectsWordByContent(t *testing.T) {
	const contentType = "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"
	const manifest = `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/word/document.xml" ContentType="` + contentType + `"/></Types>`
	const main = `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body/></w:document>`
	vba := strings.Replace(manifest, "<Override", `<Default Extension="bin" ContentType="application/vnd.ms-office.vbaProject"/><Override`, 1)
	for name, data := range map[string][]byte{
		"noncanonical main":     archive(t, map[string]string{"[Content_Types].xml": manifest, "./word/document.xml": main}),
		"noncanonical manifest": archive(t, map[string]string{"./[Content_Types].xml": manifest, "word/document.xml": main}),
		"macro default":         archive(t, map[string]string{"[Content_Types].xml": vba, "word/document.xml": main, "word/embedded.bin": "example"}),
		"no body":               archive(t, map[string]string{"[Content_Types].xml": manifest, "word/document.xml": strings.Replace(main, "<w:body/>", "", 1)}),
		"foreign document":      archive(t, map[string]string{"[Content_Types].xml": manifest, "word/document.xml": strings.NewReplacer("<w:document", "<document", "</w:document>", "</document>").Replace(main)}),
		"legacy":                {0xd0, 0xcf, 0x11, 0xe0},
		"odt":                   archive(t, map[string]string{"mimetype": "application/vnd.oasis.opendocument.text"}),
		"missing manifest":      archive(t, map[string]string{"word/document.xml": main}),
		"missing main part":     archive(t, map[string]string{"[Content_Types].xml": manifest}),
		"foreign root":          archive(t, map[string]string{"[Content_Types].xml": manifest, "word/document.xml": "<document/>"}),
		"macro-enabled":         archive(t, map[string]string{"[Content_Types].xml": strings.Replace(manifest, contentType, "application/vnd.ms-word.document.macroEnabled.main+xml", 1), "word/document.xml": main}),
		"macro part":            archive(t, map[string]string{"[Content_Types].xml": manifest, "word/document.xml": main, "word/vbaProject.bin": "example"}),
	} {
		t.Run(name, func(t *testing.T) {
			if err := docx.ValidateNoteTemplate(data); err == nil || err.Error() != "unsupported_media_type" {
				t.Fatalf("expected unsupported_media_type, got %v", err)
			}
		})
	}
	data, err := os.ReadFile("notes/templates/solicitud.docx")
	if err != nil {
		t.Fatal(err)
	}
	if err := docx.ValidateNoteTemplate(data); err != nil {
		t.Fatalf("generic DOCX must be usable as an upload: %v", err)
	}
}
