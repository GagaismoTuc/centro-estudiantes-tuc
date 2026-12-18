package httpapi_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const centerNamePath = "/api/notes/student-center-name"

func centerBody(name string) string { return encode(map[string]any{"name": name}) }

func (s *school) putCenter(token, body string) *httptest.ResponseRecorder {
	return s.do(http.MethodPut, centerNamePath, body, electionIP, token, nil)
}

type centerRecord struct {
	name, author string
	updated      time.Time
}

func (s *school) savedCenter(t *testing.T, ctx context.Context) centerRecord {
	t.Helper()
	var r centerRecord
	if err := tdb.Super.QueryRow(ctx, `SELECT name, updated_by::text, updated_at FROM student_center_names WHERE tenant_id=$1`,
		s.tenant).Scan(&r.name, &r.author, &r.updated); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestStudentCenterNameSetAndChange(t *testing.T) {
	ctx := integration(t)
	s := newSchool(t, ctx)
	for _, tc := range []struct{ token, name string }{{s.officer, "Centro  Azul"}, {s.presidente, "Centro Norte"}} {
		me := decodeJSON[struct{ UserID string }](t, s.get(tc.token, "/api/auth/me"), 200)
		wantResponse(t, s.putCenter(tc.token, centerBody("\u2003"+tc.name+"\u00a0")), 200, centerBody(tc.name))
		wantResponse(t, s.get(tc.token, centerNamePath), 200, centerBody(tc.name))
		if r := s.savedCenter(t, ctx); r.name != tc.name || r.author != me.UserID || r.updated.IsZero() {
			t.Fatal("wrong saved name or provenance")
		}
	}
}

func TestStudentCenterNameValidation(t *testing.T) {
	ctx := integration(t)
	s := newSchool(t, ctx)
	limit := strings.Repeat("ñ😀", 60)
	wantResponse(t, s.putCenter(s.officer, centerBody("\u3000"+limit+"\t")), 200, centerBody(limit))
	before := s.savedCenter(t, ctx)
	for _, tc := range []struct {
		name, body, code string
		status           int
	}{
		{"empty", centerBody(""), "name_required", 422},
		{"blank", centerBody("\u2003\t\n\u00a0"), "name_required", 422},
		{"121 runes", centerBody(" " + limit + "ñ "), "name_too_long", 422},
		{"malformed", `{`, "bad_request", 400},
		{"forged identity", `{"name":"Otro","updatedBy":"other"}`, "bad_request", 400},
		{"oversized", centerBody(strings.Repeat("x", 4096)), "body_too_large", 413},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantResponse(t, s.putCenter(s.presidente, tc.body), tc.status, `{"error":"`+tc.code+`"}`)
			wantResponse(t, s.get(s.admin, centerNamePath), 200, centerBody(limit))
			if s.savedCenter(t, ctx) != before {
				t.Fatal("rejected request changed the saved record")
			}
		})
	}
}

func TestStudentCenterNameReaders(t *testing.T) {
	ctx := integration(t)
	s := newSchool(t, ctx)
	_, veedor, _, _ := s.signInMFA(t, ctx, "veedor")
	for _, body := range []string{`{"name":null}`, centerBody("Centro Norte")} {
		if body != `{"name":null}` {
			wantResponse(t, s.putCenter(s.presidente, body), 200, body)
		}
		for _, token := range []string{s.officer, s.presidente, s.admin, veedor} {
			wantResponse(t, s.get(token, centerNamePath), 200, body)
		}
		for _, token := range []string{s.reader, s.member} {
			wantResponse(t, s.get(token, centerNamePath), 403, forbiddenBody)
		}
	}
	wantResponse(t, s.get("", centerNamePath), 401, unauthBody)
	for _, role := range []string{"officer", "school_admin", "veedor"} {
		t.Run(role+" without MFA", func(t *testing.T) {
			_, token := s.signIn(t, ctx, role)
			wantResponse(t, s.get(token, centerNamePath), 403, `{"error":"mfa_required"}`)
		})
	}
}

func TestStudentCenterNameDeniedWrites(t *testing.T) {
	ctx := integration(t)
	s := newSchool(t, ctx)
	_, veedor, _, _ := s.signInMFA(t, ctx, "veedor")
	_, noMFA := s.signIn(t, ctx, "officer")
	body := centerBody("Centro Norte")
	wantResponse(t, s.putCenter(s.officer, body), 200, body)
	before := s.savedCenter(t, ctx)
	for _, tc := range []struct {
		name, token, response string
		status                int
	}{
		{"anonymous", "", unauthBody, 401},
		{"school admin", s.admin, forbiddenBody, 403},
		{"veedor", veedor, forbiddenBody, 403},
		{"student", s.reader, forbiddenBody, 403},
		{"commission", s.member, forbiddenBody, 403},
		{"officer without MFA", noMFA, `{"error":"mfa_required"}`, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantResponse(t, s.putCenter(tc.token, centerBody("Otro")), tc.status, tc.response)
			wantResponse(t, s.get(s.officer, centerNamePath), 200, body)
			if s.savedCenter(t, ctx) != before {
				t.Fatal("denied write changed the saved record")
			}
		})
	}
}

func TestStudentCenterNameAtElectionClose(t *testing.T) {
	ctx := integration(t)
	v := handoverSchool(t, ctx, []string{"Presidente"})
	incoming := v.voter(t, ctx, "Candidate Example", "30333101")
	seedCandidates(t, ctx, v.tenant, v.electionID, v.blue, incoming.member)
	seedBallots(t, ctx, v.tenant, v.electionID, v.blue, 1)
	v.clk.t = vEnd.Add(-time.Minute)
	login := v.loginOK(t, incoming.email)
	next, _ := v.confirm(t, login, v.enroll(t, login))
	old, change := centerBody("Centro Norte"), centerBody("Centro Sur")
	wantResponse(t, v.putCenter(v.presidente, old), 200, old)
	before := v.savedCenter(t, ctx)
	v.clk.t = vEnd
	for _, token := range []string{v.presidente, v.officer} {
		wantResponse(t, v.putCenter(token, change), 403, forbiddenBody)
		if published, winner, ended := publication(t, ctx, v.electionID); published || winner != "" || ended || v.savedCenter(t, ctx) != before {
			t.Fatal("denied write committed a handover or changed the name")
		}
	}
	wantResponse(t, v.get(next, centerNamePath), 200, old)
	wantResponse(t, v.putCenter(next, change), 200, change)
	wantResponse(t, v.get(v.admin, centerNamePath), 200, change)
	if r := v.savedCenter(t, ctx); r.author != incoming.userID {
		t.Fatal("wrong incoming Officer")
	}
}

func TestStudentCenterNameNoteSnapshots(t *testing.T) {
	ctx := integration(t)
	s := newSchool(t, ctx)
	originals := make(map[string][]byte)
	for i, name := range []string{"Centro de Estudiantes de " + s.tenantName, "Centro Norte", "Centro Sur"} {
		if i > 0 {
			wantResponse(t, s.putCenter(s.presidente, centerBody(name)), 200, centerBody(name))
		}
		row := decodeJSON[noteRow](t, s.issueNote(s.presidente, noteBody), 201)
		var doc []byte
		if err := tdb.Super.QueryRow(ctx, `SELECT docx FROM issued_notes WHERE tenant_id=$1 AND id=$2`, s.tenant, row.ID).Scan(&doc); err != nil {
			t.Fatal(err)
		}
		wantNoteText(t, doc, name)
		originals[row.ID] = doc
	}
	for id, original := range originals {
		if doc := s.downloadNote(s.admin, id); doc.Code != 200 || !bytes.Equal(doc.Body.Bytes(), original) {
			t.Fatal("download differs from the original stored Note")
		}
	}
}
