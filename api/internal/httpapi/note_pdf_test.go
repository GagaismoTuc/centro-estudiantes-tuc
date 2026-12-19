package httpapi_test

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/docx"
)

func (f *fixture) notePDF(token, id string) *httptest.ResponseRecorder {
	return f.do(http.MethodGet, "/api/notes/"+id+"/pdf", "", electionIP, token, nil)
}

func TestNotePDFWithGotenberg(t *testing.T) {
	template, err := os.ReadFile("../docx/notes/templates/solicitud.docx")
	if err != nil {
		t.Fatal(err)
	}
	if err := docx.Validate(template); err != nil {
		t.Fatal(err)
	}
	url := accountabilityGotenberg(t)
	ctx := integration(t)
	f := newFixture(t, ctx)
	_, token, _, _ := f.signInMFA(t, ctx, "officer")
	row := decodeJSON[noteRow](t, f.issueNote(token, noteBody), 201)
	if err := docx.Validate(f.downloadNote(token, row.ID).Body.Bytes()); err != nil {
		t.Fatal(err)
	}
	pdfRouter(f, url)
	res := f.notePDF(token, row.ID)
	if res.Code != 200 {
		t.Fatalf("PDF status = %d, want 200", res.Code)
	}
	text, err := converterText(res.Body.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"1/2026", row.Recipient, row.Subject} {
		if !strings.Contains(strings.Join(strings.Fields(text), ""), strings.ReplaceAll(field, " ", "")) {
			t.Error("issued Note field missing from PDF")
		}
	}
}

func TestNotePDFReadersAndAttachment(t *testing.T) {
	ctx := integration(t)
	s := newSchool(t, ctx)
	row := decodeJSON[noteRow](t, s.issueNote(s.presidente, noteBody), 201)
	stored := s.downloadNote(s.presidente, row.ID).Body.Bytes()
	if _, err := tdb.Super.Exec(ctx, `UPDATE organizations SET name='Changed after issue' WHERE id=$1`, s.tenant); err != nil {
		t.Fatal(err)
	}
	converter, docs := accountabilityConverter(t)
	pdfRouter(s.fixture, converter.URL)
	for _, role := range []string{"officer", "school_admin", "veedor"} {
		t.Run(role, func(t *testing.T) {
			_, token, _, _ := s.signInMFA(t, ctx, role)
			r := s.notePDF(token, row.ID)
			if r.Code != 200 || r.Body.String() != "%PDF-1.4\nfixture" {
				t.Fatalf("PDF status = %d, want 200 and converted bytes", r.Code)
			}
			if r.Header().Get("Content-Disposition") != `attachment; filename="nota-1-2026.pdf"` ||
				r.Header().Get("Content-Type") != "application/pdf" || r.Header().Get("X-Content-Type-Options") != "nosniff" ||
				r.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("expected a private PDF attachment")
			}
			if len(docs) != 1 || !bytes.Equal(<-docs, stored) {
				t.Fatal("expected one conversion of the original bytes per download")
			}
		})
	}
	wantRegister(t, s.noteRegister(s.presidente), row)
}

func TestNotePDFDeniedBeforeConversion(t *testing.T) {
	ctx := integration(t)
	s := newSchool(t, ctx)
	row := decodeJSON[noteRow](t, s.issueNote(s.presidente, noteBody), 201)
	converter, docs := accountabilityConverter(t)
	pdfRouter(s.fixture, converter.URL)
	wantResponse(t, s.notePDF("", row.ID), 401, unauthBody)
	for _, token := range []string{s.reader, s.member, s.outsider} {
		wantResponse(t, s.notePDF(token, row.ID), 403, forbiddenBody)
	}
	for _, role := range []string{"officer", "school_admin", "veedor"} {
		_, pending := s.signIn(t, ctx, role)
		wantResponse(t, s.notePDF(pending, row.ID), 403, `{"error":"mfa_required"}`)
	}
	other := newFixture(t, ctx)
	_, token, _, _ := other.signInMFA(t, ctx, "school_admin")
	pdfRouter(other, converter.URL)
	wantResponse(t, other.notePDF(token, row.ID), 404, `{"error":"not_found"}`)
	wantResponse(t, s.notePDF(s.presidente, "invalid"), 404, `{"error":"not_found"}`)
	if len(docs) != 0 {
		t.Fatal("denied Note sent to converter")
	}
	wantRegister(t, s.noteRegister(s.presidente), row)
}

func oversizedPDF(w http.ResponseWriter, r *http.Request) {
	_, _ = io.Copy(io.Discard, r.Body)
	_, _ = io.WriteString(w, "%PDF-")
	block := make([]byte, 64<<10)
	for range 512 {
		if _, err := w.Write(block); err != nil {
			return
		}
	}
}

func TestNotePDFFailureKeepsDOCX(t *testing.T) {
	for _, failure := range []string{"status", "oversize", "timeout"} {
		t.Run(failure, func(t *testing.T) {
			ctx := integration(t)
			f := newFixture(t, ctx)
			_, token, _, _ := f.signInMFA(t, ctx, "officer")
			row := decodeJSON[noteRow](t, f.issueNote(token, `{"templateId":"informe","recipient":"marker-recipient","subject":"marker-subject"}`), 201)
			stored := f.downloadNote(token, row.ID).Body.Bytes()
			converter := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch failure {
				case "status":
					http.Error(w, "marker-private-response", 502)
				case "oversize":
					oversizedPDF(w, r)
				case "timeout":
					_, _ = io.Copy(io.Discard, r.Body)
					<-r.Context().Done()
				}
			}))
			defer converter.Close()
			pdfRouter(f, converter.URL)
			var logs bytes.Buffer
			previous := slog.Default()
			defer slog.SetDefault(previous)
			slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
			api := httptest.NewUnstartedServer(f.h)
			api.Config.WriteTimeout = 15 * time.Second
			api.Start()
			defer api.Close()
			req, err := http.NewRequest(http.MethodGet, api.URL+"/api/notes/"+row.ID+"/pdf", nil)
			if err != nil {
				t.Fatal(err)
			}
			req.AddCookie(&http.Cookie{Name: cookieName, Value: token})
			res, err := (&http.Client{Timeout: 45 * time.Second}).Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			body, err := io.ReadAll(io.LimitReader(res.Body, 128))
			if err != nil || res.StatusCode != 503 || strings.TrimSpace(string(body)) != `{"error":"pdf_unavailable"}` {
				t.Fatalf("status = %d, want 503 pdf_unavailable", res.StatusCode)
			}
			if strings.Contains(logs.String(), "marker-") || !strings.Contains(logs.String(), row.ID) || !strings.Contains(logs.String(), "pdf_unavailable") {
				t.Fatal("missing technical log or private content logged")
			}
			doc := f.downloadNote(token, row.ID)
			if doc.Code != 200 || len(stored) == 0 || !bytes.Equal(doc.Body.Bytes(), stored) {
				t.Fatal("conversion failure affected original download")
			}
			wantRegister(t, f.noteRegister(token), row)
		})
	}
}

func TestReportPDFsShareConverterLimit(t *testing.T) {
	rf := newAcctFixture(t)
	rf.record(t, "income/Ventas", "2026-03-01", 50000, "Ventas")
	rep, _ := rf.publishOK(t, rf.officer, "2026-03-01", "2026-11-30", "Gestión 2026")
	small, _ := accountabilityConverter(t)
	large := httptest.NewServer(http.HandlerFunc(oversizedPDF))
	defer large.Close()
	for _, path := range []string{acctPath + "/" + rep.ID + ".pdf", "/api/finance/report.pdf?from=2026-03-01&to=2026-11-30"} {
		t.Run(path, func(t *testing.T) {
			pdfRouter(rf.fixture, small.URL)
			r := rf.get(path, rf.officer)
			if r.Code != 200 || r.Body.String() != "%PDF-1.4\nfixture" || r.Header().Get("Content-Type") != "application/pdf" {
				t.Fatal("small PDF did not survive conversion")
			}
			pdfRouter(rf.fixture, large.URL)
			if r := rf.get(path, rf.officer); r.Code != 503 || strings.TrimSpace(r.Body.String()) != `{"error":"pdf_unavailable"}` {
				t.Fatalf("oversized PDF status = %d, want 503 pdf_unavailable", r.Code)
			}
		})
	}
}
