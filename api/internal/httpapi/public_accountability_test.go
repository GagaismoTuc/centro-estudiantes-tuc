package httpapi_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal"
)

const (
	portalSettingsPath = "/api/school-portal-settings"
	enableReports      = `{"publicAccountabilityEnabled":true}`
	disableReports     = `{"publicAccountabilityEnabled":false}`
	showReport         = `{"publicVisible":true}`
	hideReport         = `{"publicVisible":false}`
)

func (rf *reportFixture) setVisibility(t *testing.T, path, body string) {
	t.Helper()
	wantResponse(t, rf.do("PUT", path, body, reportIP, rf.officer, nil), 200, body)
}

func TestPublicAccountabilityGates(t *testing.T) {
	rf := newAcctFixture(t)
	if err := portal.SetSchoolSlug(rf.ctx, tdb.Super, rf.tenant, "reports-gates"); err != nil {
		t.Fatal(err)
	}
	const school = "/api/public/schools/reports-gates"
	wantResponse(t, rf.get(portalSettingsPath, rf.officer), 200, disableReports)
	rep, _ := rf.publishOK(t, rf.officer, "2025-01-01", "2025-12-31", "Archive")
	if rep.PublicVisible {
		t.Fatal("published visible by default")
	}
	path := acctPath + "/" + rep.ID
	check := func(visible bool) {
		t.Helper()
		meta := rf.get(school, "")
		var flag struct{ PublicAccountabilityEnabled *bool }
		if meta.Code != 200 || json.Unmarshal(meta.Body.Bytes(), &flag) != nil || flag.PublicAccountabilityEnabled == nil || *flag.PublicAccountabilityEnabled != visible {
			t.Fatal("incorrect public school flag")
		}
		res := rf.get(school+"/accountability-reports", "")
		var rows []struct {
			Term        string
			EventTotals []any
			Totals      []any
		}
		if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &rows) != nil || rows == nil {
			t.Fatal("expected public array")
		}
		if visible {
			if len(rows) != 1 || rows[0].Term != "Archive" || rows[0].EventTotals == nil || len(rows[0].EventTotals) != 0 || rows[0].Totals == nil {
				t.Fatal("legacy report missing or malformed")
			}
		} else if len(rows) != 0 {
			t.Fatal("hidden report exposed")
		}
	}
	check(false)
	rf.setVisibility(t, portalSettingsPath, enableReports)
	wantResponse(t, rf.get(portalSettingsPath, rf.officer), 200, enableReports)
	check(false)
	rf.setVisibility(t, path+"/visibility", showReport)
	check(true)
	_, student := rf.signIn(t, rf.ctx, "student")
	var list []acctSummary
	res := rf.get(acctPath, student)
	if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &list) != nil || len(list) != 1 || !list[0].PublicVisible || !decodeAcct(t, rf.get(path, student), 200).PublicVisible {
		t.Fatal("member visibility missing")
	}
	other := newAcctFixture(t)
	wantResponse(t, other.get(portalSettingsPath, other.officer), 200, disableReports)
	wantResponse(t, other.do("PUT", path+"/visibility", hideReport, reportIP, other.officer, nil), 404, `{"error":"not_found"}`)
	check(true)
	rf.setVisibility(t, portalSettingsPath, disableReports)
	check(false)
	rf.setVisibility(t, portalSettingsPath, enableReports)
	check(true)
	rf.setVisibility(t, path+"/visibility", hideReport)
	check(false)
	wantResponse(t, rf.get("/api/public/schools/no-report-school/accountability-reports", ""), 404, `{"error":"not_found"}`)
}

func TestPublicAccountabilityFrozenAllowlist(t *testing.T) {
	rf := newAcctFixture(t)
	if err := portal.SetSchoolSlug(rf.ctx, tdb.Super, rf.tenant, "reports-public"); err != nil {
		t.Fatal(err)
	}
	decodeSchoolYear(t, rf.do("POST", "/api/school-years", `{"name":"2026"}`, reportIP, rf.officer, nil), 201)
	const date = "2026-10-10"
	for _, title := range []string{"Festival", "Draft"} {
		id := seedTestCalendarEvent(t, rf.fixture, rf.officer, title, date, date, "cultural", title == "Festival")
		body := fmt.Sprintf(`{"categoryId":%q,"direction":"income","date":%q,"amountCents":100,"description":"Private","eventId":%q}`, rf.cat["income/Ventas"], date, id)
		if rec := rf.do("POST", "/api/finance/entries", body, reportIP, rf.officer, nil); rec.Code != 201 {
			t.Fatalf("entry status %d", rec.Code)
		}
	}
	rf.createDue(t, "Private due", date, 100)
	var rep struct {
		ID          string
		PublishedAt string
	}
	rec := rf.publish(rf.officer, `{"from":"2026-10-10","to":"2026-10-10","term":"Archive"}`)
	if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &rep) != nil || rep.ID == "" {
		t.Fatal("publication failed")
	}
	rf.record(t, "income/Ventas", date, 500, "Later")
	rf.publishOK(t, rf.officer, "2025-01-01", "2025-01-31", "Hidden")
	before := rf.acctState(t)
	rf.setVisibility(t, portalSettingsPath, enableReports)
	rf.setVisibility(t, acctPath+"/"+rep.ID+"/visibility", showReport)
	res := rf.get("/api/public/schools/reports-public/accountability-reports", "")
	expected := fmt.Sprintf(`[{"from":%q,"to":%q,"term":"Archive","publishedAt":%q,"openingCents":0,"closingCents":200,
		"totals":[{"direction":"income","name":"Ventas","totalCents":200}],
		"eventTotals":[{"eventTitle":"Festival","incomeCents":100,"expenseCents":0,"netCents":100}]}]`, date, date, rep.PublishedAt)
	var got, want any
	if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &got) != nil || json.Unmarshal([]byte(expected), &want) != nil || !reflect.DeepEqual(got, want) {
		t.Fatal("public payload differs from frozen aggregate allowlist")
	}
	if rf.acctState(t) != before {
		t.Fatal("snapshot changed")
	}
}

func TestPublicAccountabilityAuthority(t *testing.T) {
	rf := newAcctFixture(t)
	rep, _ := rf.publishOK(t, rf.officer, "2025-01-01", "2025-01-31", "Archive")
	path := acctPath + "/" + rep.ID
	_, student := rf.signIn(t, rf.ctx, "student")
	_, officer := rf.signIn(t, rf.ctx, "officer")
	_, admin, _, _ := rf.signInMFA(t, rf.ctx, "school_admin")
	wantResponse(t, rf.get(portalSettingsPath, ""), 401, unauthBody)
	wantResponse(t, rf.get(portalSettingsPath, student), 403, forbiddenBody)
	wantResponse(t, rf.get(portalSettingsPath, admin), 403, forbiddenBody)
	wantResponse(t, rf.get(portalSettingsPath, officer), 403, mfaBody)
	for _, tc := range []struct{ url, key, on string }{
		{portalSettingsPath, "publicAccountabilityEnabled", enableReports},
		{path + "/visibility", "publicVisible", showReport},
	} {
		rf.setVisibility(t, tc.url, tc.on)
		put := func(token, body string, code int, want string) {
			t.Helper()
			wantResponse(t, rf.do("PUT", tc.url, body, reportIP, token, nil), code, want)
		}
		put("", "{", 401, unauthBody)
		put(student, "{", 403, forbiddenBody)
		put(admin, "{", 403, forbiddenBody)
		put(officer, "{", 403, mfaBody)
		for _, body := range []string{"{}", fmt.Sprintf(`{%q:null}`, tc.key), fmt.Sprintf(`{%q:"false"}`, tc.key)} {
			put(rf.officer, body, 400, `{"error":"bad_request"}`)
		}
	}
	wantResponse(t, rf.get(portalSettingsPath, rf.officer), 200, enableReports)
	if !decodeAcct(t, rf.get(path, student), 200).PublicVisible {
		t.Fatal("failed request changed visibility")
	}

	f := newFixture(t, rf.ctx)
	_, fallback, _, _ := f.signInMFA(t, rf.ctx, "school_admin")
	t.Run("no Board school switch", func(t *testing.T) {
		wantResponse(t, f.do("PUT", portalSettingsPath, enableReports, reportIP, fallback, nil), 403, forbiddenBody)
	})
	t.Run("no Board report switch", func(t *testing.T) {
		wantResponse(t, f.do("PUT", path+"/visibility", showReport, reportIP, fallback, nil), 403, forbiddenBody)
	})
	wantResponse(t, f.do("GET", portalSettingsPath, "", reportIP, fallback, nil), 200, disableReports)
	wantResponse(t, f.do("POST", acctPath, "{", reportIP, fallback, nil), 403, forbiddenBody)

	v, incoming, _ := setupHandoverFinance(t, rf.ctx)
	v.clk.t = vEnd
	wantResponse(t, v.do("GET", portalSettingsPath, "", reportIP, v.presidente, nil), 403, forbiddenBody)
	for _, url := range []string{portalSettingsPath, path + "/visibility"} {
		wantResponse(t, v.do("PUT", url, "{", reportIP, v.presidente, nil), 403, forbiddenBody)
	}
	if published, _, _ := publication(t, rf.ctx, v.electionID); published {
		t.Fatal("rejected write committed election")
	}
	token := v.rosterLogin(t, rf.ctx, incoming.member)
	wantResponse(t, v.do("PUT", portalSettingsPath, enableReports, reportIP, token, nil), 403, mfaBody)
	token, _ = v.confirm(t, token, v.enroll(t, token))
	wantResponse(t, v.do("PUT", portalSettingsPath, enableReports, reportIP, token, nil), 200, enableReports)
}
