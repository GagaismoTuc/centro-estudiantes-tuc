package httpapi_test

import (
	"fmt"
	"net/http"
	"testing"
)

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
	body := fmt.Sprintf(`{"categoryId":%q,"direction":"income","date":"2025-03-09","amountCents":100,"description":"Example"}`, category)
	rec := v.do(http.MethodPost, "/api/finance/entries", body, reportIP, v.presidente, nil)
	wantResponse(t, rec, http.StatusForbidden, forbiddenBody)
	var count int
	if err := tdb.Super.QueryRow(ctx, `SELECT count(*) FROM finance_entries WHERE tenant_id=$1`, v.tenant).Scan(&count); err != nil || count != 0 {
		t.Fatalf("stored entries = %d, err = %v; want 0", count, err)
	}
}
