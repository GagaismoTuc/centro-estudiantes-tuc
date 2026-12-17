package docx_test

import (
	"archive/zip"
	"bytes"
	"os"
	"slices"
	"testing"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/docx"
)

func TestFieldNamesAcrossWordRunsAndStories(t *testing.T) {
	template, err := os.ReadFile("testdata/word-template.docx")
	if err != nil {
		t.Fatal(err)
	}
	src, err := zip.NewReader(bytes.NewReader(template), int64(len(template)))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	dst := zip.NewWriter(&buf)
	for _, part := range src.File {
		if err := dst.Copy(part); err != nil {
			t.Fatal(err)
		}
	}
	const ns = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
	for name, xml := range map[string]string{
		"word/header1.xml": `<w:hdr xmlns:w="` + ns + `"><w:p><w:r><w:t>{{cent</w:t></w:r><w:r><w:t>ro}} {{escuela}}</w:t></w:r></w:p></w:hdr>`,
		"word/footer1.xml": `<w:ftr xmlns:w="` + ns + `"><w:p><w:r><w:t>{{escuela}} {{fecha}} {{sin</w:t></w:r></w:p><w:p><w:r><w:t>fin}}</w:t></w:r></w:p></w:ftr>`,
	} {
		part, err := dst.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte(xml)); err != nil {
			t.Fatal(err)
		}
	}
	if err := dst.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := docx.FieldNames(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"amount", "centro", "description", "escuela", "fecha", "missing.field", "saldo_final"}
	if !slices.Equal(got, want) {
		t.Fatalf("fields = %q, want %q", got, want)
	}
}
