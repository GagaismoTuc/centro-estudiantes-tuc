package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
)

func setupHandoverFinance(t *testing.T, ctx context.Context) (v *voteSchool, incoming voterAccount, incomeCat string) {
	t.Helper()
	v = handoverSchool(t, ctx, []string{"Presidente"})
	incoming = v.voter(t, ctx, "Candidate Example", "30333101")
	seedCandidates(t, ctx, v.tenant, v.electionID, v.blue, incoming.member)
	seedBallots(t, ctx, v.tenant, v.electionID, v.blue, 1)
	if _, err := tdb.Super.Exec(ctx, `SELECT seed_finance_categories($1)`, v.tenant); err != nil {
		t.Fatal(err)
	}
	if err := tdb.Super.QueryRow(ctx, `SELECT id::text FROM finance_categories WHERE tenant_id=$1 AND direction='income' AND NOT reserved LIMIT 1`, v.tenant).Scan(&incomeCat); err != nil {
		t.Fatal(err)
	}
	return v, incoming, incomeCat
}

func entryBody(categoryID, date, desc string) string {
	return fmt.Sprintf(`{"categoryId":%q,"direction":"income","date":%q,"amountCents":100,"description":%q}`, categoryID, date, desc)
}

func entryCount(t *testing.T, ctx context.Context, tenant string) int {
	t.Helper()
	var count int
	if err := tdb.Super.QueryRow(ctx, `SELECT count(*) FROM finance_entries WHERE tenant_id=$1`, tenant).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func decodeCommissionStatus(t *testing.T, rec *httptest.ResponseRecorder) commissionStatusJSON {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("commission status = %d %s", rec.Code, rec.Body)
	}
	var out commissionStatusJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestOutgoingOfficerCannotRecordEntryAfterElectionCloses(t *testing.T) {
	ctx := integration(t)
	v := newVoteSchool(t, ctx)
	incoming := v.voter(t, ctx, "Candidate Example", "30333101")
	if _, err := tdb.Super.Exec(ctx, `INSERT INTO election_list_candidates (tenant_id, election_id, list_id, position_order, candidate_id) VALUES ($1, $2, $3, 1, $4)`, v.tenant, v.electionID, v.blue, incoming.member); err != nil {
		t.Fatal(err)
	}
	seedBallots(t, ctx, v.tenant, v.electionID, v.blue, 1)
	if _, err := tdb.Super.Exec(ctx, `SELECT seed_finance_categories($1)`, v.tenant); err != nil {
		t.Fatal(err)
	}
	var category string
	if err := tdb.Super.QueryRow(ctx, `SELECT id::text FROM finance_categories WHERE tenant_id=$1 AND direction='income' AND NOT reserved LIMIT 1`, v.tenant).Scan(&category); err != nil {
		t.Fatal(err)
	}
	v.clk.t = vEnd
	for _, tc := range []struct{ name, token, date string }{
		{"position officer backdated entry", v.presidente, "2025-03-09"},
		{"legacy officer current-day entry", v.officer, "2025-03-10"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := v.do(http.MethodPost, "/api/finance/entries", entryBody(category, tc.date, "Example"), reportIP, tc.token, nil)
			wantResponse(t, rec, http.StatusForbidden, forbiddenBody)
		})
	}
	wantResponse(t, v.do(http.MethodGet, "/api/finance/entries", "", reportIP, v.reader, nil), http.StatusOK, "[]")
	if n := entryCount(t, ctx, v.tenant); n != 0 {
		t.Fatalf("stored entries = %d; want 0", n)
	}
	if published, _, _ := publication(t, ctx, v.electionID); published {
		t.Fatal("refused writes left election published")
	}
}

func TestIncomingOfficerCanRecordEntryBeforeAnyTick(t *testing.T) {
	ctx := integration(t)
	v, incoming, incomeCat := setupHandoverFinance(t, ctx)
	v.clk.t = vEnd

	incomingTok := v.rosterLogin(t, ctx, incoming.member)
	body := entryBody(incomeCat, "2025-03-10", "First entry")
	wantResponse(t, v.do(http.MethodPost, "/api/finance/entries", body, reportIP, incomingTok, nil), http.StatusForbidden, mfaBody)
	if n := entryCount(t, ctx, v.tenant); n != 0 {
		t.Fatalf("mfa failure stored %d entries", n)
	}
	if published, _, _ := publication(t, ctx, v.electionID); published {
		t.Fatal("mfa failure left election published")
	}

	incomingTok, _ = v.confirm(t, incomingTok, v.enroll(t, incomingTok))
	rec := v.do(http.MethodPost, "/api/finance/entries", body, reportIP, incomingTok, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("incoming create status=%d body=%s", rec.Code, rec.Body)
	}
	if n := entryCount(t, ctx, v.tenant); n != 1 {
		t.Fatalf("stored entries=%d want 1", n)
	}
	if published, winner, ended := publication(t, ctx, v.electionID); !published || winner != v.blue || !ended {
		t.Fatalf("publication=(%v,%q,%v) want (true,%q,true)", published, winner, ended, v.blue)
	}
	if got := v.board(t); !slices.Equal(got, []string{"Candidate Example|Presidente"}) {
		t.Fatalf("board=%v", got)
	}
}

func TestOutgoingOfficerRefusedOnEveryFinanceWriteAfterElectionCloses(t *testing.T) {
	ctx := integration(t)
	v, incoming, incomeCat := setupHandoverFinance(t, ctx)
	payer := v.voter(t, ctx, "Payer Student", "30333102")

	var entryID, customCatID, dueID string
	r := v.do(http.MethodPost, "/api/finance/entries", entryBody(incomeCat, "2025-03-09", "Seed entry"), reportIP, v.presidente, nil)
	if r.Code != http.StatusCreated {
		t.Fatalf("seed entry=%d %s", r.Code, r.Body)
	}
	var idResp struct{ ID string }
	if err := json.Unmarshal(r.Body.Bytes(), &idResp); err != nil {
		t.Fatal(err)
	}
	entryID = idResp.ID

	r = v.do(http.MethodPost, "/api/finance/categories", `{"name":"Kermesse prueba","direction":"income"}`, reportIP, v.presidente, nil)
	if r.Code != http.StatusCreated {
		t.Fatalf("seed category=%d %s", r.Code, r.Body)
	}
	if err := json.Unmarshal(r.Body.Bytes(), &idResp); err != nil {
		t.Fatal(err)
	}
	customCatID = idResp.ID

	r = v.do(http.MethodPost, "/api/finance/dues", `{"name":"Cuota marzo","amountCents":1000,"dueDate":"2025-04-01"}`, reportIP, v.presidente, nil)
	if r.Code != http.StatusCreated {
		t.Fatalf("seed due=%d %s", r.Code, r.Body)
	}
	if err := json.Unmarshal(r.Body.Bytes(), &idResp); err != nil {
		t.Fatal(err)
	}
	dueID = idResp.ID

	v.clk.t = vEnd
	financeSnapshot := func() string {
		t.Helper()
		var out string
		if err := tdb.Super.QueryRow(ctx, `
			SELECT (SELECT count(*) FROM finance_entries WHERE tenant_id=$1)::text || ':' ||
			       (SELECT count(*) FROM finance_categories WHERE tenant_id=$1 AND active)::text || ':' ||
			       (SELECT string_agg(name, ',' ORDER BY id) FROM finance_categories WHERE tenant_id=$1) || ':' ||
			       (SELECT count(*) FROM finance_dues WHERE tenant_id=$1)::text || ':' ||
			       (SELECT string_agg(name, ',' ORDER BY id) FROM finance_dues WHERE tenant_id=$1) || ':' ||
			       (SELECT count(*) FROM finance_due_payments WHERE tenant_id=$1)::text || ':' ||
			       (SELECT count(*) FROM finance_due_exemptions WHERE tenant_id=$1)::text || ':' ||
			       (SELECT count(*) FROM finance_receipts WHERE tenant_id=$1)::text`, v.tenant).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	before := financeSnapshot()

	calls := []struct {
		name, method, path, body string
		hdr                      map[string]string
	}{
		{"reversal", http.MethodPost, "/api/finance/entries/" + entryID + "/reversal", "", nil},
		{"create category", http.MethodPost, "/api/finance/categories", `{"name":"Nueva","direction":"income"}`, nil},
		{"rename category", http.MethodPatch, "/api/finance/categories/" + customCatID, `{"name":"Renombrada"}`, nil},
		{"archive category", http.MethodPost, "/api/finance/categories/" + customCatID + "/archive", "", nil},
		{"delete category", http.MethodDelete, "/api/finance/categories/" + customCatID, "", nil},
		{"create due", http.MethodPost, "/api/finance/dues", `{"name":"Cuota 2","amountCents":500,"dueDate":"2025-05-01"}`, nil},
		{"update due", http.MethodPatch, "/api/finance/dues/" + dueID, `{"name":"Editada"}`, nil},
		{"delete due", http.MethodDelete, "/api/finance/dues/" + dueID, "", nil},
		{"due payment", http.MethodPost, "/api/finance/dues/" + dueID + "/payments", fmt.Sprintf(`{"rosterMemberId":%q,"amountCents":500,"date":"2025-03-09"}`, payer.member), nil},
		{"due exemption", http.MethodPost, "/api/finance/dues/" + dueID + "/exemptions", fmt.Sprintf(`{"rosterMemberId":%q,"reason":"Beca"}`, incoming.member), nil},
		{"receipt upload", http.MethodPost, "/api/finance/entries/" + entryID + "/receipts", string(tinyPNG), map[string]string{"Content-Type": "application/octet-stream"}},
	}
	for _, tc := range calls {
		t.Run(tc.name, func(t *testing.T) {
			rec := v.do(tc.method, tc.path, tc.body, reportIP, v.presidente, tc.hdr)
			wantResponse(t, rec, http.StatusForbidden, forbiddenBody)
		})
	}
	if after := financeSnapshot(); after != before {
		t.Fatalf("finance state mutated: %s -> %s", before, after)
	}
	if published, _, _ := publication(t, ctx, v.electionID); published {
		t.Fatal("refused finance writes left election published")
	}
}

func TestAccountabilityReportAuthorityAtElectionClose(t *testing.T) {
	ctx := integration(t)
	v, incoming, _ := setupHandoverFinance(t, ctx)

	incomingTok := v.rosterLogin(t, ctx, incoming.member)
	incomingTok, _ = v.confirm(t, incomingTok, v.enroll(t, incomingTok))

	beforeBody := `{"from":"2025-03-01","to":"2025-03-09","term":"Gestión 2025"}`
	if rec := v.do(http.MethodPost, acctPath, beforeBody, reportIP, v.presidente, nil); rec.Code != http.StatusCreated {
		t.Fatalf("outgoing before close=%d %s", rec.Code, rec.Body)
	}

	v.clk.t = vEnd
	afterBody := `{"from":"2025-03-01","to":"2025-03-10","term":"Gestión 2025"}`
	wantResponse(t, v.do(http.MethodPost, acctPath, afterBody, reportIP, v.presidente, nil), http.StatusForbidden, forbiddenBody)
	list := v.do(http.MethodGet, acctPath, "", reportIP, v.reader, nil)
	var summaries []acctSummary
	if list.Code != http.StatusOK || json.Unmarshal(list.Body.Bytes(), &summaries) != nil || len(summaries) != 1 {
		t.Fatalf("report list after rejected publish = %d %s", list.Code, list.Body)
	}

	prevTermBody := `{"from":"2024-03-01","to":"2024-12-31","term":"Gestión 2024"}`
	rep := decodeAcct(t, v.do(http.MethodPost, acctPath, prevTermBody, reportIP, incomingTok, nil), http.StatusCreated)
	if rep.Term != "Gestión 2024" || rep.PublishedBy != "Candidate Example" {
		t.Fatalf("incoming report = %+v", rep)
	}
	list = v.do(http.MethodGet, acctPath, "", reportIP, v.reader, nil)
	if list.Code != http.StatusOK || json.Unmarshal(list.Body.Bytes(), &summaries) != nil || len(summaries) != 2 {
		t.Fatalf("report list after incoming publish = %d %s", list.Code, list.Body)
	}
}

func TestAccountabilityReportConcurrentWithElectionPublication(t *testing.T) {
	ctx := integration(t)
	for _, tc := range []struct {
		name       string
		incoming   bool
		wantStatus int
	}{
		{"incoming publishes or retries serialization cleanly", true, http.StatusCreated},
		{"outgoing gets forbidden even under concurrent publication", false, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v, incoming, _ := setupHandoverFinance(t, ctx)
			token := v.presidente
			if tc.incoming {
				tok := v.rosterLogin(t, ctx, incoming.member)
				token, _ = v.confirm(t, tok, v.enroll(t, tok))
			}
			v.clk.t = vEnd
			start := make(chan struct{})
			var resRec, acctRec *httptest.ResponseRecorder
			var wg sync.WaitGroup
			wg.Add(2)
			go func() {
				defer wg.Done()
				<-start
				resRec = v.results(v.reader, v.electionID)
			}()
			go func() {
				defer wg.Done()
				<-start
				acctRec = v.do(http.MethodPost, acctPath, `{"from":"2025-03-01","to":"2025-03-10","term":"Gestión 2025"}`, reportIP, token, nil)
			}()
			close(start)
			wg.Wait()
			if resRec.Code != http.StatusOK {
				t.Fatalf("results=%d %s", resRec.Code, resRec.Body)
			}
			if acctRec.Code != tc.wantStatus {
				t.Fatalf("concurrent accountability status=%d want %d body=%s", acctRec.Code, tc.wantStatus, acctRec.Body)
			}
		})
	}
}

func TestNoWinnerAndAnnulledElectionsKeepOutgoingBoardAuthority(t *testing.T) {
	ctx := integration(t)
	for _, tc := range []struct {
		name  string
		setup func(v *voteSchool)
	}{
		{"tie", func(v *voteSchool) {
			seedBallots(t, ctx, v.tenant, v.electionID, v.blue, 2)
			seedBallots(t, ctx, v.tenant, v.electionID, v.green, 2)
		}},
		{"no votes for any list", func(v *voteSchool) {
			seedBallots(t, ctx, v.tenant, v.electionID, "", 2)
		}},
		{"annulled", func(v *voteSchool) {
			seedBallots(t, ctx, v.tenant, v.electionID, v.blue, 2)
			if r := v.annul(v.member, v.electionID, reasonBody(exampleReason)); r.Code != http.StatusOK {
				t.Fatalf("annul=%d %s", r.Code, r.Body)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := handoverSchool(t, ctx, []string{"Presidente"})
			incoming := v.voter(t, ctx, "Candidate Example", "30333101")
			seedCandidates(t, ctx, v.tenant, v.electionID, v.blue, incoming.member)
			if _, err := tdb.Super.Exec(ctx, `SELECT seed_finance_categories($1)`, v.tenant); err != nil {
				t.Fatal(err)
			}
			var incomeCat string
			if err := tdb.Super.QueryRow(ctx, `SELECT id::text FROM finance_categories WHERE tenant_id=$1 AND direction='income' AND NOT reserved LIMIT 1`, v.tenant).Scan(&incomeCat); err != nil {
				t.Fatal(err)
			}
			tc.setup(v)
			v.clk.t = vEnd
			boardBefore := v.board(t)
			rec := v.do(http.MethodPost, "/api/finance/entries", entryBody(incomeCat, "2025-03-10", "Continues"), reportIP, v.presidente, nil)
			if rec.Code != http.StatusCreated {
				t.Fatalf("entry status=%d %s", rec.Code, rec.Body)
			}
			if got := v.board(t); !slices.Equal(got, boardBefore) {
				t.Fatalf("board=%v want unchanged %v", got, boardBefore)
			}
		})
	}
}

func TestOtherRolesSurviveHandoverWithoutPriorRead(t *testing.T) {
	ctx := integration(t)
	v, _, _ := setupHandoverFinance(t, ctx)

	dualAdminUser, dualAdminTok, _, _ := v.signInMFA(t, ctx, "school_admin")
	dualAdminMember := seedMember(t, ctx, v.tenant, "Admin Officer", "30333110")
	if _, err := tdb.Super.Exec(ctx, `INSERT INTO memberships (tenant_id, user_id, role, roster_member_id) VALUES ($1, $2, 'student', $3)`, v.tenant, dualAdminUser, dualAdminMember); err != nil {
		t.Fatal(err)
	}
	if _, err := tdb.Super.Exec(ctx, `INSERT INTO officer_positions (tenant_id, roster_member_id, position) VALUES ($1, $2, 'Tesorero')`, v.tenant, dualAdminMember); err != nil {
		t.Fatal(err)
	}

	dualVeedorUser, dualVeedorTok, _, _ := v.signInMFA(t, ctx, "veedor")
	dualVeedorMember := seedMember(t, ctx, v.tenant, "Veedor Officer", "30333111")
	if _, err := tdb.Super.Exec(ctx, `INSERT INTO memberships (tenant_id, user_id, role, roster_member_id) VALUES ($1, $2, 'student', $3)`, v.tenant, dualVeedorUser, dualVeedorMember); err != nil {
		t.Fatal(err)
	}
	if _, err := tdb.Super.Exec(ctx, `INSERT INTO officer_positions (tenant_id, roster_member_id, position) VALUES ($1, $2, 'Secretario')`, v.tenant, dualVeedorMember); err != nil {
		t.Fatal(err)
	}

	v.clk.t = vEnd

	// First call after ends_at is /auth/me for dualAdmin, proving handover without prior result read.
	if m := v.me(t, dualAdminTok); !slices.Equal(m.Roles, []string{"student", "school_admin"}) {
		t.Fatalf("dual admin roles=%v", m.Roles)
	}
	if r := v.do(http.MethodGet, "/api/members", "", reportIP, dualAdminTok, nil); r.Code != http.StatusOK {
		t.Fatalf("admin members=%d %s", r.Code, r.Body)
	}

	if m := v.me(t, dualVeedorTok); !slices.Equal(m.Roles, []string{"student", "veedor"}) {
		t.Fatalf("dual veedor roles=%v", m.Roles)
	}
	if r := v.do(http.MethodGet, "/api/finance/entries", "", reportIP, dualVeedorTok, nil); r.Code != http.StatusOK {
		t.Fatalf("veedor entries=%d %s", r.Code, r.Body)
	}

	if m := v.me(t, v.presidente); !slices.Equal(m.Roles, []string{"student"}) {
		t.Fatalf("outgoing officer roles=%v", m.Roles)
	}
	if r := v.do(http.MethodGet, "/api/finance/entries", "", reportIP, v.presidente, nil); r.Code != http.StatusOK {
		t.Fatalf("student entries=%d %s", r.Code, r.Body)
	}
}

func TestAuthMePublishesDueElectionAndUpdatesOfficerRole(t *testing.T) {
	ctx := integration(t)

	t.Run("outgoing loses officer role", func(t *testing.T) {
		v, _, _ := setupHandoverFinance(t, ctx)
		v.clk.t = vEnd
		m := v.me(t, v.presidente)
		if !slices.Equal(m.Roles, []string{"student"}) || m.MFA != "not_required" {
			t.Fatalf("outgoing /auth/me=%+v", m)
		}
		if published, winner, _ := publication(t, ctx, v.electionID); !published || winner != v.blue {
			t.Fatalf("publication=(%v,%q)", published, winner)
		}
	})

	t.Run("incoming without TOTP needs enrollment", func(t *testing.T) {
		v, incoming, _ := setupHandoverFinance(t, ctx)
		tok := v.rosterLogin(t, ctx, incoming.member)
		v.clk.t = vEnd
		m := v.me(t, tok)
		if !slices.Equal(m.Roles, []string{"student", "officer"}) || m.MFA != "enrollment_required" {
			t.Fatalf("incoming enrollment_required /auth/me=%+v", m)
		}
	})

	t.Run("incoming with TOTP gets pending", func(t *testing.T) {
		v, incoming, _ := setupHandoverFinance(t, ctx)
		enrolled := v.rosterLogin(t, ctx, incoming.member)
		v.confirm(t, enrolled, v.enroll(t, enrolled))
		pending := v.rosterLogin(t, ctx, incoming.member)
		v.clk.t = vEnd
		m := v.me(t, pending)
		if !slices.Equal(m.Roles, []string{"student", "officer"}) || m.MFA != "pending" {
			t.Fatalf("incoming pending /auth/me=%+v", m)
		}
	})
}

func TestElectoralCommissionCanDesignateAgreesWithPutAfterElectionCloses(t *testing.T) {
	ctx := integration(t)

	t.Run("outgoing officer", func(t *testing.T) {
		v, _, _ := setupHandoverFinance(t, ctx)
		v.clk.t = vEnd
		st := decodeCommissionStatus(t, v.do(http.MethodGet, commissionPath, "", commissionIP, v.presidente, nil))
		if st.CanDesignate || st.Commission != nil {
			t.Fatalf("outgoing commission status=%+v, want canDesignate=false and nil commission", st)
		}
		wantResponse(t, v.designate(v.presidente, v.ana), http.StatusForbidden, forbiddenBody)
	})

	t.Run("incoming officer", func(t *testing.T) {
		v, incoming, _ := setupHandoverFinance(t, ctx)
		incomingTok := v.rosterLogin(t, ctx, incoming.member)
		incomingTok, _ = v.confirm(t, incomingTok, v.enroll(t, incomingTok))
		v.clk.t = vEnd
		st := decodeCommissionStatus(t, v.do(http.MethodGet, commissionPath, "", commissionIP, incomingTok, nil))
		if !st.CanDesignate || st.Commission != nil {
			t.Fatalf("incoming commission status=%+v, want canDesignate=true and nil commission", st)
		}
		c := decodeCommission(t, v.designate(incomingTok, v.ana))
		if !slices.Equal(memberIDsOf(c), []string{v.ana}) {
			t.Fatalf("designated members=%v", memberIDsOf(c))
		}
	})

	t.Run("veedor loses designation authority when mandate ends", func(t *testing.T) {
		v, _, _ := setupHandoverFinance(t, ctx)
		_, veedorTok, _, _ := v.signInMFA(t, ctx, "veedor")
		before := decodeCommissionStatus(t, v.do(http.MethodGet, commissionPath, "", commissionIP, veedorTok, nil))
		if !before.CanDesignate || before.Commission == nil {
			t.Fatalf("veedor before close=%+v", before)
		}
		v.clk.t = vEnd
		after := decodeCommissionStatus(t, v.do(http.MethodGet, commissionPath, "", commissionIP, veedorTok, nil))
		if after.CanDesignate || after.Commission != nil {
			t.Fatalf("veedor after close=%+v, want canDesignate=false and nil commission", after)
		}
		wantResponse(t, v.designate(veedorTok, v.ana), http.StatusForbidden, forbiddenBody)
	})
}
