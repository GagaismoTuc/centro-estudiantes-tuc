package httpapi_test

import (
	"archive/zip"
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

const templatesPath = "/api/notes/templates"
const wordMainType = "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"

type templateInfo struct {
	ID, Name                 string
	Own                      bool
	SystemFields, FreeFields []string
}

func templateFile(t *testing.T, parts map[string]string, stored int) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, data := range parts {
		part, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if stored >= 0 {
		part, err := w.CreateHeader(&zip.FileHeader{Name: "word/media/logo.png", Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(make([]byte, stored)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func wordParts(content string) map[string]string {
	return map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="png" ContentType="image/png"/><Override PartName="/word/document.xml" ContentType="` + wordMainType + `"/></Types>`,
		"_rels/.rels":         `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`,
		"word/document.xml":   `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>` + content + `</w:t></w:r></w:p></w:body></w:document>`,
	}
}

func (f *fixture) sendTemplate(t *testing.T, token, id, name, filename string, file []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	method, path := http.MethodPost, templatesPath
	if id != "" {
		method, path = http.MethodPut, templatesPath+"/"+id
	} else if err := form.WriteField("name", name); err != nil {
		t.Fatal(err)
	}
	part, err := form.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(file); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	return f.do(method, path, body.String(), electionIP, token, map[string]string{"Content-Type": form.FormDataContentType()})
}

func (f *fixture) templateList(t *testing.T, token string) []templateInfo {
	t.Helper()
	rec := f.do(http.MethodGet, templatesPath, "", electionIP, token, nil)
	return decodeJSON[struct{ Templates []templateInfo }](t, rec, 200).Templates
}

func TestUploadNoteTemplateFieldsAndSize(t *testing.T) {
	ctx := integration(t)
	s := newSchool(t, ctx)
	parts := wordParts("{{fecha}} {{fehca}} {{asunto}} {{fehca}}")
	file := templateFile(t, parts, 10<<20-len(templateFile(t, parts, 0)))
	if len(file) != 10<<20 {
		t.Fatal("expected exactly 10 MiB")
	}
	rec := s.sendTemplate(t, s.officer, "", "  Membrete  ", "base.bin", file)
	info := decodeJSON[templateInfo](t, rec, 201)
	if !info.Own || info.ID == "" || info.Name != "Membrete" || !slices.Equal(info.SystemFields, []string{"asunto", "fecha"}) || !slices.Equal(info.FreeFields, []string{"fehca"}) {
		t.Fatal("expected edited name and distinct fields by category")
	}
	list := s.templateList(t, s.officer)
	if len(list) != 4 || list[0].Own || list[3].ID != info.ID || !list[3].Own || !slices.Equal(list[3].FreeFields, info.FreeFields) || !slices.Equal(list[3].SystemFields, info.SystemFields) {
		t.Fatal("uploaded template missing after generic templates")
	}
}

func TestRejectNoteTemplateBeforeStorage(t *testing.T) {
	ctx := integration(t)
	s := newSchool(t, ctx)
	plain := templateFile(t, wordParts("{{fecha}}"), -1)
	original := decodeJSON[templateInfo](t, s.sendTemplate(t, s.officer, "", "Original", "base.docx", plain), 201)
	check := func(name string, data []byte, status int, code string) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			for _, id := range []string{"", original.ID} {
				rec := s.sendTemplate(t, s.officer, id, "Another", "base.docx", data)
				wantResponse(t, rec, status, `{"error":"`+code+`"}`)
			}
			var unchanged bool
			err := tdb.Super.QueryRow(ctx, `SELECT count(*)=1 AND bool_and(id=$2 AND docx=$3 AND withdrawn_at IS NULL) FROM note_templates WHERE tenant_id=$1`, s.tenant, original.ID, plain).Scan(&unchanged)
			if err != nil || !unchanged {
				t.Fatalf("rejection changed templates: %v", err)
			}
		})
	}
	corrupt := templateFile(t, wordParts("{{fecha}}"), 4096)
	offset := bytes.Index(corrupt, make([]byte, 4096))
	if offset < 0 {
		t.Fatal("missing image bytes")
	}
	corrupt[offset+2048] ^= 1
	check("corrupt image", corrupt, 422, "invalid_template")
	nested := wordParts("")
	nested["word/document.xml"] = `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:v="urn:schemas-microsoft-com:vml" xmlns:x="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:pict><v:shape id="box"><v:textbox><w:txbxContent><w:p><w:r><w:t>{{fecha}} {{fehca}}</w:t></w:r></w:p></w:txbxContent></v:textbox></v:shape></w:pict></w:r></w:p></w:body></w:document>`
	check("nested text box", templateFile(t, nested, -1), 422, "invalid_template")
	alias := wordParts("")
	alias["word/document.xml"] = `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:v="urn:schemas-microsoft-com:vml" xmlns:x="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><x:p><x:r><x:t>{{fecha}} {{fehca}}</x:t></x:r></x:p></w:body></w:document>`
	check("aliased paragraph", templateFile(t, alias, -1), 422, "invalid_template")
	check("empty", nil, 422, "empty_file")
	check("large", make([]byte, 10<<20+1), 413, "file_too_large")
	check("doc", []byte{0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1}, 415, "unsupported_media_type")
	check("renamed ODT", templateFile(t, map[string]string{"mimetype": "application/vnd.oasis.opendocument.text", "content.xml": "<document/>"}, -1), 415, "unsupported_media_type")
	macro := wordParts("Example")
	macro["[Content_Types].xml"] = strings.Replace(macro["[Content_Types].xml"], wordMainType, "application/vnd.ms-word.document.macroEnabled.main+xml", 1)
	check("docm", templateFile(t, macro, -1), 415, "unsupported_media_type")
	large := wordParts("Example")
	large["word/media/logo.png"] = strings.Repeat("x", 16<<20)
	check("expanded", templateFile(t, large, -1), 422, "docx_archive_limit")
	check("unclosed", templateFile(t, wordParts("{{#entries}}"), -1), 422, "note_template_repeats")
	check("closed", templateFile(t, wordParts("{{#entries}}{{campo}}{{/entries}}"), -1), 422, "note_template_repeats")
	external := wordParts("Example")
	external["_rels/.rels"] = strings.Replace(external["_rels/.rels"], "Target=", `TargetMode="External" Target=`, 1)
	check("external", templateFile(t, external, -1), 422, "docx_unsafe_template")
	for _, field := range []string{"INCLUDEPICTURE", "INCLUDETEXT", "INCLUDE"} {
		parts := wordParts(`</w:t><w:instrText>` + field + ` "example"</w:instrText><w:t>`)
		check(field, templateFile(t, parts, -1), 422, "docx_unsafe_template")
	}
	wantResponse(t, s.sendTemplate(t, s.officer, "", "  ", "base.docx", plain), 422, `{"error":"name_required"}`)
	wantNoteCount(t, ctx, s.tenant, 0)
}

func TestNoteTemplateAuthorityBeforeRead(t *testing.T) {
	ctx := integration(t)
	s := newSchool(t, ctx)
	_, veedor, _, _ := s.signInMFA(t, ctx, "veedor")
	_, pending := s.signIn(t, ctx, "officer")
	for _, tc := range []struct {
		token  string
		status int
		body   string
	}{
		{"", 401, unauthBody}, {pending, 403, mfaRequiredBody}, {s.admin, 403, forbiddenBody},
		{veedor, 403, forbiddenBody}, {s.reader, 403, forbiddenBody}, {s.member, 403, forbiddenBody},
	} {
		for _, route := range []struct{ method, suffix string }{
			{"GET", ""}, {"GET", "/solicitud/docx"}, {"POST", ""}, {"PUT", "/solicitud"}, {"DELETE", "/solicitud"},
		} {
			body := &countingReader{r: strings.NewReader("invalid")}
			req := httptest.NewRequest(route.method, templatesPath+route.suffix, body)
			req.RemoteAddr = electionIP + ":40000"
			req.Header.Set("Content-Type", "multipart/form-data; boundary=x")
			if tc.token != "" {
				req.AddCookie(&http.Cookie{Name: cookieName, Value: tc.token})
			}
			rec := httptest.NewRecorder()
			s.h.ServeHTTP(rec, req)
			wantResponse(t, rec, tc.status, tc.body)
			if body.n.Load() != 0 {
				t.Fatal("server consumed an unauthorized request body")
			}
		}
	}
}
