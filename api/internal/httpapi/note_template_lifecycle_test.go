package httpapi_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func (f *fixture) templateDownload(token, id string) *httptest.ResponseRecorder {
	return f.do(http.MethodGet, templatesPath+"/"+id+"/docx", "", electionIP, token, nil)
}

func (f *fixture) withdrawTemplate(token, id string) *httptest.ResponseRecorder {
	return f.do(http.MethodDelete, templatesPath+"/"+id, "", electionIP, token, nil)
}

func wantTemplateAttachment(t *testing.T, rec *httptest.ResponseRecorder, file []byte) {
	t.Helper()
	if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), file) ||
		rec.Header().Get("Content-Type") != "application/vnd.openxmlformats-officedocument.wordprocessingml.document" ||
		!strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment;") ||
		rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected the exact private DOCX attachment, status %d", rec.Code)
	}
}

func TestNoteTemplateLifecycle(t *testing.T) {
	ctx := integration(t)
	s := newSchool(t, ctx)
	const missing = `{"error":"not_found"}`
	first := templateFile(t, wordParts("First {{numero}} {{asunto}} {{detalle}}"), -1)
	second := templateFile(t, wordParts("Second {{destinatario}}"), -1)
	create := func(name string) templateInfo {
		return decodeJSON[templateInfo](t, s.sendTemplate(t, s.officer, "", name, "example.docx", first), 201)
	}
	a, b := create("A"), create("B")
	wantTemplateAttachment(t, s.templateDownload(s.officer, a.ID), first)
	body := encode(map[string]any{"templateId": a.ID, "recipient": "Dirección", "subject": "Solicitud", "freeFields": map[string]string{"detalle": "Prueba"}})
	row := decodeJSON[noteRow](t, s.issueNote(s.officer, body), 201)
	if row.TemplateID != a.ID || row.Number != 1 {
		t.Fatal("wrong template or counter")
	}
	before := s.downloadNote(s.officer, row.ID)
	wantNoteText(t, before.Body.Bytes(), "First", "Solicitud", "Prueba")
	info := decodeJSON[templateInfo](t, s.sendTemplate(t, s.officer, a.ID, "", "new.docx", second), 200)
	if info.ID != a.ID || info.Name != "A" || !info.Own || info.FreeFields == nil || len(info.FreeFields) != 0 || !slices.Equal(info.SystemFields, []string{"destinatario"}) {
		t.Fatal("replacement did not retain identity and refresh fields")
	}
	list := s.templateList(t, s.officer)
	if len(list) != 5 || list[3].ID != a.ID || list[4].ID != b.ID {
		t.Fatal("replacement changed list order")
	}
	wantTemplateAttachment(t, s.templateDownload(s.officer, a.ID), second)
	after := decodeJSON[noteRow](t, s.issueNote(s.officer, body), 201)
	wantNoteText(t, s.downloadNote(s.officer, after.ID).Body.Bytes(), "Second", "Dirección")
	verifySnapshot := func() {
		t.Helper()
		got := s.downloadNote(s.officer, row.ID)
		if got.Code != 200 || !bytes.Equal(got.Body.Bytes(), before.Body.Bytes()) {
			t.Fatal("historical DOCX changed")
		}
	}
	verifySnapshot()
	if rec := s.withdrawTemplate(s.officer, a.ID); rec.Code != 204 || rec.Body.Len() != 0 {
		t.Fatalf("withdrawal status = %d", rec.Code)
	}
	verifySnapshot()
	list = s.templateList(t, s.officer)
	if len(list) != 4 || list[3].ID != b.ID {
		t.Fatal("withdrawn template still offered")
	}
	wantResponse(t, s.issueNote(s.officer, body), 404, missing)
	wantResponse(t, s.templateDownload(s.officer, a.ID), 404, missing)
	wantResponse(t, s.sendTemplate(t, s.officer, a.ID, "", "base.docx", first), 404, missing)
	wantNoteCount(t, ctx, s.tenant, 2)
}

func TestNoteTemplateOwnership(t *testing.T) {
	ctx := integration(t)
	s := newSchool(t, ctx)
	const missing = `{"error":"not_found"}`
	file := templateFile(t, wordParts("{{asunto}}"), -1)
	own := decodeJSON[templateInfo](t, s.sendTemplate(t, s.officer, "", "Local", "base.docx", file), 201)
	other := newFixture(t, ctx)
	_, token, _, _ := other.signInMFA(t, ctx, "officer")
	if len(other.templateList(t, token)) != 3 {
		t.Fatal("cross-school list")
	}
	wantResponse(t, other.templateDownload(token, own.ID), 404, missing)
	wantResponse(t, other.sendTemplate(t, token, own.ID, "", "new.docx", file), 404, missing)
	wantResponse(t, other.withdrawTemplate(token, own.ID), 404, missing)
	wantResponse(t, other.issueNote(token, strings.Replace(noteBody, "solicitud", own.ID, 1)), 404, missing)
	wantNoteCount(t, ctx, other.tenant, 0)
	wantTemplateAttachment(t, s.templateDownload(s.officer, own.ID), file)
	for _, id := range []string{"solicitud", "invitacion", "informe"} {
		data, err := os.ReadFile("../docx/notes/templates/" + id + ".docx")
		if err != nil {
			t.Fatal(err)
		}
		wantResponse(t, s.sendTemplate(t, s.officer, id, "", "new.docx", file), 404, missing)
		wantResponse(t, s.withdrawTemplate(s.officer, id), 404, missing)
		wantTemplateAttachment(t, s.templateDownload(s.officer, id), data)
	}
}

func TestNoteTemplateAtHandover(t *testing.T) {
	ctx := integration(t)
	v := handoverSchool(t, ctx, []string{"Presidente"})
	incoming := v.voter(t, ctx, "Candidate Example", "30333101")
	seedCandidates(t, ctx, v.tenant, v.electionID, v.blue, incoming.member)
	seedBallots(t, ctx, v.tenant, v.electionID, v.blue, 1)
	v.clk.t = vEnd.Add(-time.Minute)
	login := v.loginOK(t, incoming.email)
	next, _ := v.confirm(t, login, v.enroll(t, login))
	file := templateFile(t, wordParts("{{presidente}}"), -1)
	own := decodeJSON[templateInfo](t, v.sendTemplate(t, v.officer, "", "Local", "base.docx", file), 201)
	v.clk.t = vEnd
	wantResponse(t, v.sendTemplate(t, v.officer, "", "Other", "base.docx", file), 403, forbiddenBody)
	wantResponse(t, v.sendTemplate(t, v.officer, own.ID, "", "new.docx", file), 403, forbiddenBody)
	wantResponse(t, v.withdrawTemplate(v.officer, own.ID), 403, forbiddenBody)
	wantResponse(t, v.templateDownload(v.officer, own.ID), 403, forbiddenBody)
	wantResponse(t, v.do(http.MethodGet, templatesPath, "", electionIP, v.officer, nil), 403, forbiddenBody)
	wantTemplateAttachment(t, v.templateDownload(next, own.ID), file)
	row := decodeJSON[noteRow](t, v.issueNote(next, strings.Replace(noteBody, "solicitud", own.ID, 1)), 201)
	wantNoteText(t, v.downloadNote(next, row.ID).Body.Bytes(), "Candidate Example")
}

func TestFilledOwnTemplateLimitDoesNotConsumeNumber(t *testing.T) {
	ctx := integration(t)
	s := newSchool(t, ctx)
	parts := wordParts(strings.Repeat("{{detalle}} ", 32))
	parts["word/media/logo.png"] = strings.Repeat("x", (16<<20)-(16<<10))
	file := templateFile(t, parts, -1)
	own := decodeJSON[templateInfo](t, s.sendTemplate(t, s.officer, "", "Large", "base.docx", file), 201)
	body := encode(map[string]any{"templateId": own.ID, "recipient": "Dirección", "subject": "Pedido", "freeFields": map[string]string{"detalle": strings.Repeat("a", 2000)}})
	wantResponse(t, s.issueNote(s.officer, body), 422, `{"error":"docx_archive_limit"}`)
	wantNoteCount(t, ctx, s.tenant, 0)
	row := decodeJSON[noteRow](t, s.issueNote(s.officer, noteBody), 201)
	if row.Number != 1 {
		t.Fatal("rejected template consumed a number")
	}
}
