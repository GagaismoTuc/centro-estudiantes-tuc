package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

func (f *fixture) noteRegister(token string) *httptest.ResponseRecorder {
	return f.do(http.MethodGet, "/api/notes", "", electionIP, token, nil)
}

func wantRegister(t *testing.T, rec *httptest.ResponseRecorder, want ...noteRow) {
	t.Helper()
	wantNoStore(t, rec)
	var got struct{ Notes []noteRow }
	dec := json.NewDecoder(rec.Body)
	dec.DisallowUnknownFields()
	if rec.Code != 200 || dec.Decode(&got) != nil || got.Notes == nil || !slices.Equal(got.Notes, want) {
		t.Fatalf("register status=%d, rows=%d, want 200 and %d ordered snapshots", rec.Code, len(got.Notes), len(want))
	}
}

func TestNoteRegisterOrderAndIsolation(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)
	f.clk.t = time.Date(2027, 1, 1, 2, 30, 0, 0, time.UTC)
	issuer, token, _, _ := f.signInMFA(t, ctx, "officer")
	wantRegister(t, f.noteRegister(token))
	first := decodeJSON[noteRow](t, f.issueNote(token, noteBody), 201)
	second := decodeJSON[noteRow](t, f.issueNote(token, noteBody), 201)
	f.clk.Advance(time.Hour)
	latest := decodeJSON[noteRow](t, f.issueNote(token, noteBody), 201)
	if first.IssuedBy != issuer || first.Number != 1 || second.Number != 2 || latest.Number != 1 ||
		second.Year != 2026 || latest.Year != 2027 {
		t.Fatal("unexpected Note numbering or issuer")
	}
	other := newFixture(t, ctx)
	_, admin, _, _ := other.signInMFA(t, ctx, "school_admin")
	wantRegister(t, other.noteRegister(admin))
	wantResponse(t, other.downloadNote(admin, first.ID), 404, `{"error":"not_found"}`)
	wantResponse(t, f.downloadNote(token, "invalid"), 404, `{"error":"not_found"}`)
	wantRegister(t, f.noteRegister(token), latest, second, first)
}

func TestNoteRegisterPermissions(t *testing.T) {
	ctx := integration(t)
	s := newSchool(t, ctx)
	row := decodeJSON[noteRow](t, s.issueNote(s.presidente, noteBody), 201)
	wantResponse(t, s.noteRegister(""), 401, unauthBody)
	for _, token := range []string{s.reader, s.member, s.outsider} {
		wantResponse(t, s.noteRegister(token), 403, forbiddenBody)
		wantResponse(t, s.downloadNote(token, row.ID), 403, forbiddenBody)
	}
	for _, role := range []string{"officer", "school_admin", "veedor"} {
		t.Run(role, func(t *testing.T) {
			_, pending := s.signIn(t, ctx, role)
			wantResponse(t, s.noteRegister(pending), 403, `{"error":"mfa_required"}`)
			wantResponse(t, s.downloadNote(pending, row.ID), 403, `{"error":"mfa_required"}`)
			_, token, _, _ := s.signInMFA(t, ctx, role)
			wantRegister(t, s.noteRegister(token), row)
			if role != "officer" {
				wantResponse(t, s.issueNote(token, noteBody), 403, forbiddenBody)
				wantNoteCount(t, ctx, s.tenant, 1)
				wantRegister(t, s.noteRegister(token), row)
			}
		})
	}
	next := decodeJSON[noteRow](t, s.issueNote(s.officer, noteBody), 201)
	if next.Number != 2 {
		t.Fatal("read-only requests consumed a number")
	}
}

func TestNoteRegisterAtHandover(t *testing.T) {
	ctx := integration(t)
	v := handoverSchool(t, ctx, []string{"Presidente"})
	incoming := v.voter(t, ctx, "Candidate Example", "30333101")
	seedCandidates(t, ctx, v.tenant, v.electionID, v.blue, incoming.member)
	seedBallots(t, ctx, v.tenant, v.electionID, v.blue, 1)
	v.clk.t = vEnd.Add(-time.Minute)
	login := v.loginOK(t, incoming.email)
	next, _ := v.confirm(t, login, v.enroll(t, login))
	old := decodeJSON[noteRow](t, v.issueNote(v.officer, noteBody), 201)
	dual := decodeJSON[noteRow](t, v.issueNote(v.presidente, noteBody), 201)
	if _, err := tdb.Super.Exec(ctx, `INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1, $2, 'school_admin')`,
		v.tenant, dual.IssuedBy); err != nil {
		t.Fatal(err)
	}
	original := v.downloadNote(v.officer, old.ID)
	if original.Code != 200 || original.Body.Len() == 0 {
		t.Fatal("missing original document")
	}
	wantRegister(t, v.noteRegister(v.officer), dual, old)
	v.clk.t = vEnd
	wantResponse(t, v.noteRegister(v.officer), 403, forbiddenBody)
	wantResponse(t, v.downloadNote(v.officer, old.ID), 403, forbiddenBody)
	for _, reader := range []string{next, v.presidente} {
		wantRegister(t, v.noteRegister(reader), dual, old)
		doc := v.downloadNote(reader, old.ID)
		if doc.Code != 200 || !bytes.Equal(doc.Body.Bytes(), original.Body.Bytes()) ||
			doc.Header().Get("Content-Disposition") != original.Header().Get("Content-Disposition") ||
			doc.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatal("historical document or headers changed")
		}
	}
	wantResponse(t, v.issueNote(v.presidente, noteBody), 403, forbiddenBody)
	wantNoteCount(t, ctx, v.tenant, 2)
}
