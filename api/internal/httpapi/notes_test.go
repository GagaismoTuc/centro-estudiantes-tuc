package httpapi_test

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const noteBody = `{"templateId":"solicitud","recipient":"Dirección","subject":"Pedido de materiales"}`

type noteRow struct {
	ID, TemplateID, IssuedOn, IssuedBy, Recipient, Subject string
	Number, Year                                           int
}

func (f *fixture) issueNote(token, body string) *httptest.ResponseRecorder {
	return f.do(http.MethodPost, "/api/notes", body, electionIP, token, nil)
}

func (f *fixture) downloadNote(token, id string) *httptest.ResponseRecorder {
	return f.do(http.MethodGet, "/api/notes/"+id+"/docx", "", electionIP, token, nil)
}

func wantNoteCount(t *testing.T, ctx context.Context, tenant string, want int) {
	t.Helper()
	var count int
	if err := tdb.Super.QueryRow(ctx, `SELECT count(*) FROM issued_notes WHERE tenant_id = $1`, tenant).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != want {
		t.Fatalf("issued notes = %d, want %d", count, want)
	}
}

func wantNoteText(t *testing.T, data []byte, values ...string) {
	t.Helper()
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	body, err := archive.Open("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	doc, err := io.ReadAll(body)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range values {
		if !bytes.Contains(doc, []byte(value)) {
			t.Fatal("missing issued Note value")
		}
	}
	if bytes.Contains(doc, []byte("{{")) {
		t.Fatal("unfilled field in Note")
	}
}

func TestNoteTemplatesAndBoardFields(t *testing.T) {
	ctx := integration(t)
	s := newSchool(t, ctx)
	rec := s.do(http.MethodGet, "/api/notes/templates", "", electionIP, s.presidente, nil)
	type template struct {
		ID, Name                 string
		SystemFields, FreeFields []string
	}
	catalog := decodeJSON[struct{ Templates []template }](t, rec, 200)
	if len(catalog.Templates) != 3 {
		t.Fatal("expected three generic templates")
	}
	for i, item := range catalog.Templates {
		want := []string{"asunto", "centro", "destinatario", "escuela", "fecha", "numero", "presidente", "secretario"}
		if item.Name != []string{"Solicitud", "Invitación", "Informe"}[i] || !slices.Equal(item.SystemFields, want) ||
			item.FreeFields == nil || len(item.FreeFields) != 0 {
			t.Fatal("incorrect generic template fields")
		}
		body := encode(map[string]any{"templateId": item.ID, "recipient": "Dirección", "subject": "Pedido de materiales"})
		row := decodeJSON[noteRow](t, s.issueNote(s.presidente, body), 201)
		if row.ID == "" || row.TemplateID != item.ID || row.Number != i+1 || row.Year != 2026 ||
			row.Recipient != "Dirección" || row.Subject != "Pedido de materiales" {
			t.Fatal("incorrect register row")
		}
		doc := s.downloadNote(s.presidente, row.ID)
		wantNoteText(t, doc.Body.Bytes(), item.Name, "Centro de Estudiantes de "+s.tenantName, "Beto Ficticio",
			"Dirección", "Pedido de materiales", fmt.Sprintf("Nota N° %d/2026", i+1))
	}
	wantNoteCount(t, ctx, s.tenant, 3)
}

func TestNoteRequiredFieldsAndLimitsSpendNoNumber(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)
	_, token, _, _ := f.signInMFA(t, ctx, "officer")
	for _, field := range []string{"recipient", "subject"} {
		for _, tc := range []struct{ name, input, code string }{
			{"missing", "", "required"},
			{"empty", "", "required"},
			{"blank", "   ", "required"},
			{"201", strings.Repeat("ñ", 201), "too_long"},
			{"201 trailing space", strings.Repeat("a", 200) + " ", "too_long"},
		} {
			t.Run(field+"/"+tc.name, func(t *testing.T) {
				body := map[string]any{"templateId": "informe", "recipient": "A", "subject": "B"}
				if tc.name == "missing" {
					delete(body, field)
				} else {
					body[field] = tc.input
				}
				wantResponse(t, f.issueNote(token, encode(body)), 422, `{"error":"`+field+"_"+tc.code+`"}`)
				wantNoteCount(t, ctx, f.tenant, 0)
			})
		}
	}
	wantResponse(t, f.issueNote(token, strings.Replace(noteBody, "solicitud", "unknown", 1)), 404, `{"error":"not_found"}`)
	wantNoteCount(t, ctx, f.tenant, 0)
	for i, n := range []int{200, 1} {
		value := strings.Repeat("ñ", n)
		row := decodeJSON[noteRow](t, f.issueNote(token, encode(map[string]any{"templateId": "informe", "recipient": value, "subject": value})), 201)
		if row.Number != i+1 || row.Recipient != value || row.Subject != value {
			t.Fatal("invalid number or fields after rejected requests")
		}
	}
	wantNoteCount(t, ctx, f.tenant, 2)
}

func TestNoteEscapedUnicodeAtLimit(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)
	_, token, _, _ := f.signInMFA(t, ctx, "officer")
	value := strings.Repeat(`\ud83d\ude00`, 200)
	body := fmt.Sprintf(`{"templateId":"informe","recipient":"%s","subject":"%s"}`, value, value)
	row := decodeJSON[noteRow](t, f.issueNote(token, body), 201)
	want := strings.Repeat("😀", 200)
	if row.Number != 1 || row.Recipient != want || row.Subject != want {
		t.Fatal("valid escaped Unicode at character limit")
	}
	wantNoteCount(t, ctx, f.tenant, 1)
}

func TestConcurrentNoteNumbers(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)
	_, token, _, _ := f.signInMFA(t, ctx, "officer")
	lock, err := tdb.Super.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	defer wg.Wait()
	defer lock.Rollback(ctx)
	if _, err := lock.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('notes:' || $1::text, 2026))`, f.tenant); err != nil {
		t.Fatal(err)
	}
	var responses [2]*httptest.ResponseRecorder
	for i := range responses {
		wg.Go(func() { responses[i] = f.issueNote(token, noteBody) })
	}
	waitForLockedQueries(t, ctx, "%pg_advisory_xact_lock%notes:%", 2)
	if err := lock.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	a := decodeJSON[noteRow](t, responses[0], 201)
	b := decodeJSON[noteRow](t, responses[1], 201)
	if a.ID == b.ID || min(a.Number, b.Number) != 1 || max(a.Number, b.Number) != 2 {
		t.Fatal("concurrent issues must return distinct, consecutive notes")
	}
	wantNoteCount(t, ctx, f.tenant, 2)
}

func TestNoteUsesTucumanDateAndYear(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)
	boundary := time.Date(2027, 1, 1, 2, 30, 0, 0, time.UTC)
	f.clk.t = boundary.Add(-time.Minute)
	_, token, _, _ := f.signInMFA(t, ctx, "officer")
	f.clk.t = boundary
	for _, tc := range []struct {
		year      int
		day, long string
	}{
		{2026, "2026-12-31", "31 de diciembre de 2026"},
		{2027, "2027-01-01", "1 de enero de 2027"},
	} {
		row := decodeJSON[noteRow](t, f.issueNote(token, noteBody), 201)
		if row.Year != tc.year || row.Number != 1 || row.IssuedOn != tc.day {
			t.Fatal("local issue date or numbering year differs")
		}
		wantNoteText(t, f.downloadNote(token, row.ID).Body.Bytes(), tc.long, fmt.Sprintf("Nota N° 1/%d", tc.year))
		f.clk.Advance(time.Hour)
	}
	wantNoteCount(t, ctx, f.tenant, 2)
}

func TestNoteDownloadIsStoredAndIsolated(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)
	issuer, token, _, _ := f.signInMFA(t, ctx, "officer")
	row := decodeJSON[noteRow](t, f.issueNote(token, noteBody), 201)
	var stored []byte
	var author, template string
	if err := tdb.Super.QueryRow(ctx, `
		SELECT docx, issued_by::text, template_id FROM issued_notes WHERE tenant_id = $1 AND id = $2`,
		f.tenant, row.ID).Scan(&stored, &author, &template); err != nil {
		t.Fatal(err)
	}
	if row.IssuedBy != issuer || author != issuer || template != "solicitud" || len(stored) == 0 {
		t.Fatal("missing Note provenance")
	}
	if _, err := tdb.Super.Exec(ctx, `UPDATE organizations SET name='New school name' WHERE id=$1`, f.tenant); err != nil {
		t.Fatal(err)
	}
	_, admin, _, _ := f.signInMFA(t, ctx, "school_admin")
	_, veedor, _, _ := f.signInMFA(t, ctx, "veedor")
	for _, reader := range []string{token, admin, veedor} {
		doc := f.downloadNote(reader, row.ID)
		if doc.Code != 200 || !bytes.Equal(doc.Body.Bytes(), stored) ||
			doc.Header().Get("Content-Disposition") != `attachment; filename="nota-1-2026.docx"` ||
			doc.Header().Get("Content-Type") != "application/vnd.openxmlformats-officedocument.wordprocessingml.document" ||
			doc.Header().Get("X-Content-Type-Options") != "nosniff" || doc.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("expected original DOCX as a private attachment")
		}
	}
	other := newFixture(t, ctx)
	_, second, _, _ := other.signInMFA(t, ctx, "officer")
	wantResponse(t, other.downloadNote(second, row.ID), 404, `{"error":"not_found"}`)
	wantResponse(t, f.downloadNote(token, "invalid"), 404, `{"error":"not_found"}`)
	otherRow := decodeJSON[noteRow](t, other.issueNote(second, noteBody), 201)
	if otherRow.Number != 1 {
		t.Fatal("schools must not share a counter")
	}
}

func TestNotePermissionsAndMFA(t *testing.T) {
	ctx := integration(t)
	s := newSchool(t, ctx)
	_, veedor, _, _ := s.signInMFA(t, ctx, "veedor")
	_, noMFA := s.signIn(t, ctx, "officer")
	for _, tc := range []struct{ name, token, code string }{
		{"school admin", s.admin, "forbidden"},
		{"veedor", veedor, "forbidden"},
		{"student", s.reader, "forbidden"},
		{"commission", s.member, "forbidden"},
		{"officer without MFA", noMFA, "mfa_required"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := `{"error":"` + tc.code + `"}`
			wantResponse(t, s.issueNote(tc.token, noteBody), 403, body)
			wantResponse(t, s.do(http.MethodGet, "/api/notes/templates", "", electionIP, tc.token, nil), 403, body)
			wantNoteCount(t, ctx, s.tenant, 0)
		})
	}
	row := decodeJSON[noteRow](t, s.issueNote(s.officer, noteBody), 201)
	if row.Number != 1 {
		t.Fatal("denied issue spent a number")
	}
	for _, token := range []string{s.reader, s.member} {
		wantResponse(t, s.downloadNote(token, row.ID), 403, forbiddenBody)
	}
	wantResponse(t, s.downloadNote(noMFA, row.ID), 403, `{"error":"mfa_required"}`)
}

func TestNoteOfficerAtElectionClose(t *testing.T) {
	for _, outcome := range []string{"winner", "uppercase winner", "tie", "no votes", "annulled"} {
		t.Run(outcome, func(t *testing.T) {
			ctx := integration(t)
			position := "Presidente"
			if outcome == "uppercase winner" {
				position = "PRESIDENTE"
			}
			winner := outcome == "winner" || outcome == "uppercase winner"
			v := handoverSchool(t, ctx, []string{position})
			incoming := v.voter(t, ctx, "Candidate Example", "30333101")
			seedCandidates(t, ctx, v.tenant, v.electionID, v.blue, incoming.member)
			if outcome != "no votes" {
				seedBallots(t, ctx, v.tenant, v.electionID, v.blue, 1)
			}
			switch outcome {
			case "tie":
				seedBallots(t, ctx, v.tenant, v.electionID, v.green, 1)
			case "no votes":
				seedBallots(t, ctx, v.tenant, v.electionID, "", 1)
			case "annulled":
				if r := v.annul(v.member, v.electionID, reasonBody(exampleReason)); r.Code != 200 {
					t.Fatalf("annul status=%d", r.Code)
				}
			}
			var next string
			if winner {
				v.clk.t = vEnd.Add(-time.Minute)
				login := v.loginOK(t, incoming.email)
				next, _ = v.confirm(t, login, v.enroll(t, login))
			}
			v.clk.t = vEnd
			if winner {
				for _, token := range []string{v.presidente, v.officer} {
					wantResponse(t, v.issueNote(token, noteBody), 403, forbiddenBody)
					wantNoteCount(t, ctx, v.tenant, 0)
					if published, _, _ := publication(t, ctx, v.electionID); published {
						t.Fatal("refusal committed a handover")
					}
				}
				issued := decodeJSON[noteRow](t, v.issueNote(next, noteBody), 201)
				if issued.Number != 1 || issued.IssuedBy != incoming.userID {
					t.Fatal("wrong issuing Board or number")
				}
				wantNoteText(t, v.downloadNote(next, issued.ID).Body.Bytes(), "Candidate Example")
				return
			}
			row := decodeJSON[noteRow](t, v.issueNote(v.presidente, noteBody), 201)
			wantNoteCount(t, ctx, v.tenant, 1)
			wantNoteText(t, v.downloadNote(v.presidente, row.ID).Body.Bytes(), "Beto Ficticio")
		})
	}
}

func TestNoteContentStaysOutOfLogs(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)
	_, token, _, _ := f.signInMFA(t, ctx, "officer")
	var logs bytes.Buffer
	previous := slog.Default()
	defer slog.SetDefault(previous)
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	body := `{"templateId":"informe","recipient":"marker-recipient","subject":"marker-subject"}`
	row := decodeJSON[noteRow](t, f.issueNote(token, body), 201)
	wantRegister(t, f.noteRegister(token), row)
	if f.downloadNote(token, row.ID).Code != 200 {
		t.Fatal("download failed")
	}
	wantResponse(t, f.issueNote(token, strings.Replace(body, "informe", "marker-template", 1)), 404, `{"error":"not_found"}`)
	if strings.Contains(logs.String(), "marker-") {
		t.Fatal("Note content in logs")
	}
}
