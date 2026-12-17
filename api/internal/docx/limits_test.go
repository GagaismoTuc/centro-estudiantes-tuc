package docx_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/docx"
)

func archive(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for name, data := range entries {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestFillRejectsOversizedArchive(t *testing.T) {
	for name, entries := range map[string]map[string]string{
		"single":    {"large.bin": strings.Repeat("x", 16*1024*1024+1)},
		"aggregate": {"first.bin": strings.Repeat("x", 8*1024*1024), "second.bin": strings.Repeat("x", 8*1024*1024+1)},
	} {
		t.Run(name, func(t *testing.T) {
			input := archive(t, entries)
			zr, err := zip.NewReader(bytes.NewReader(input), int64(len(input)))
			if err != nil {
				t.Fatal(err)
			}
			offset, err := zr.File[0].DataOffset()
			if err != nil {
				t.Fatal(err)
			}
			input[offset] ^= 0xff
			out, err := docx.Fill(input, nil, nil)
			if !errors.Is(err, docx.ErrArchiveLimit) || len(out) != 0 {
				t.Fatalf("expected limit error before expanding and no output, got %v, %d bytes", err, len(out))
			}
			if err := docx.Validate(input); !errors.Is(err, docx.ErrArchiveLimit) {
				t.Fatalf("validate: %v", err)
			}
			if names, err := docx.FieldNames(input); !errors.Is(err, docx.ErrArchiveLimit) || len(names) != 0 {
				t.Fatalf("FieldNames: got %d names, error %v", len(names), err)
			}
		})
	}
	input := archive(t, map[string]string{"exact.bin": strings.Repeat("x", 16*1024*1024)})
	if out, err := docx.Fill(input, nil, nil); err != nil || len(out) == 0 {
		t.Fatalf("exact size limit: %v", err)
	}
	if err := docx.Validate(input); err != nil {
		t.Fatalf("validate exact size limit: %v", err)
	}
	if names, err := docx.FieldNames(input); err != nil || len(names) != 0 {
		t.Fatalf("FieldNames: got %d names, error %v", len(names), err)
	}
}

func TestFillRejectsTooManyEntries(t *testing.T) {
	entries := make(map[string]string)
	for i := 0; i < 1025; i++ {
		entries[fmt.Sprintf("%d", i)] = ""
	}
	delete(entries, "1024")
	input := archive(t, entries)
	if out, err := docx.Fill(input, nil, nil); err != nil || len(out) == 0 {
		t.Fatalf("exact count limit: %v", err)
	}
	if err := docx.Validate(input); err != nil {
		t.Fatalf("validate exact count limit: %v", err)
	}
	if names, err := docx.FieldNames(input); err != nil || len(names) != 0 {
		t.Fatalf("FieldNames: got %d names, error %v", len(names), err)
	}
	entries["1024"] = ""
	input = archive(t, entries)
	zr, err := zip.NewReader(bytes.NewReader(input), int64(len(input)))
	if err != nil {
		t.Fatal(err)
	}
	offset, err := zr.File[0].DataOffset()
	if err != nil {
		t.Fatal(err)
	}
	input[offset] ^= 0xff
	out, err := docx.Fill(input, nil, nil)
	if !errors.Is(err, docx.ErrArchiveLimit) || len(out) != 0 {
		t.Fatalf("expected limit error and no output, got %v, %d bytes", err, len(out))
	}
	if err := docx.Validate(input); !errors.Is(err, docx.ErrArchiveLimit) {
		t.Fatalf("validate: %v", err)
	}
	if names, err := docx.FieldNames(input); !errors.Is(err, docx.ErrArchiveLimit) || len(names) != 0 {
		t.Fatalf("FieldNames: got %d names, error %v", len(names), err)
	}
}

func TestValidateRejectsExternalImage(t *testing.T) {
	testUnsafe(t, `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Type="image" Target="http://example.test/image" TargetMode="External"/></Relationships>`, "word/_rels/document.xml.rels")
}
func TestValidateRejectsExternalTemplate(t *testing.T) {
	testUnsafe(t, `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Type="template" Target="http://example.test/template" TargetMode="External"/></Relationships>`, "word/_rels/settings.xml.rels")
}
func TestValidateRejectsIncludePicture(t *testing.T) {
	for _, field := range []string{"INCLUDEPICTURE", "INCLUDETEXT", "INCLUDE"} {
		t.Run(field, func(t *testing.T) {
			testUnsafe(t, `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:instrText> `+field+` "http://example.test/image" </w:instrText></w:document>`, "word/document.xml")
			testUnsafe(t, `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:instrText> `+field+`"http://example.test/image" </w:instrText></w:document>`, "word/document.xml")
		})
	}
	testUnsafe(t, `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:instrText>INCLUDE</w:instrText><w:instrText>PICTURE "http://example.test/image"</w:instrText></w:document>`, "word/document.xml")
	testUnsafe(t, `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:fldSimple w:instr="INCLUDETEXT &quot;http://example.test&quot;"/></w:document>`, "word/document.xml")
	parts := map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/word/document.dat" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`,
		"word/document.dat":   `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:instrText> INCLUDEPICTURE "http://example.test" </w:instrText></w:document>`,
	}
	if err := docx.Validate(archive(t, parts)); !errors.Is(err, docx.ErrUnsafeTemplate) {
		t.Fatalf("renamed XML part: %v", err)
	}
	parts = map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/word/Document.dat" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`,
		"word/document.dat":   `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:fldSimple w:instr="INCLUDETEXT&quot;https://example.invalid/a&quot;"/></w:document>`,
	}
	if err := docx.Validate(archive(t, parts)); !errors.Is(err, docx.ErrUnsafeTemplate) {
		t.Fatalf("mixed case XML part: expected unsafe template error, got %v", err)
	}
	parts["word/Document.dat"] = parts["word/document.dat"]
	delete(parts, "word/document.dat")
	if err := docx.Validate(archive(t, parts)); !errors.Is(err, docx.ErrUnsafeTemplate) {
		t.Fatalf("uppercase XML part: expected unsafe template error, got %v", err)
	}
}

func TestValidateConflictingPartTypes(t *testing.T) {
	const xmlPart = `<Override PartName="/word/document.dat" ContentType="application/xml"/>`
	const binaryPart = `<Override PartName="/word/Document.dat" ContentType="application/octet-stream"/>`
	const sameType = `<Override PartName="/word/Document.dat" ContentType="APPLICATION/XML"/>`
	validate := func(parts string) error {
		return docx.Validate(archive(t, map[string]string{
			"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` + parts + `</Types>`,
			"word/document.dat":   `<document/>`,
		}))
	}
	for _, parts := range []string{xmlPart + binaryPart, binaryPart + xmlPart} {
		if err := validate(parts); !errors.Is(err, docx.ErrUnsafeTemplate) {
			t.Fatalf("conflicting part types: got %v, want unsafe template", err)
		}
	}
	if err := validate(xmlPart + sameType); err != nil {
		t.Fatalf("equivalent part types: %v", err)
	}
}

func testUnsafe(t *testing.T, xml, name string) {
	t.Helper()
	if err := docx.Validate(archive(t, map[string]string{name: xml})); !errors.Is(err, docx.ErrUnsafeTemplate) {
		t.Fatalf("expected unsafe template error, got %v", err)
	}
}
func TestValidateAcceptsPlainTemplate(t *testing.T) {
	template, err := os.ReadFile("testdata/word-template.docx")
	if err != nil {
		t.Fatal(err)
	}
	if err := docx.Validate(template); err != nil {
		t.Fatal(err)
	}
}

func TestFillBuiltInTemplates(t *testing.T) {
	for _, name := range []string{"accountability", "report"} {
		t.Run(name, func(t *testing.T) {
			template, err := os.ReadFile("../httpapi/templates/" + name + ".docx")
			if err != nil {
				t.Fatal(err)
			}
			out, err := docx.Fill(template, nil, nil)
			if err != nil || len(out) == 0 {
				t.Fatalf("fill: %v, %d bytes", err, len(out))
			}
		})
	}
}
