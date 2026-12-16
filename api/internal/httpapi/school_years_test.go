package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal"
)

const schoolYearsIP = "198.51.100.185"

type schoolYearJSON struct {
	ID                string     `json:"id"`
	Name              string     `json:"name"`
	Status            string     `json:"status"`
	ClosedAt          *time.Time `json:"closedAt"`
	ChampionCourseIDs []string   `json:"championCourseIds"`
	CreatedAt         time.Time  `json:"createdAt"`
}

type schoolYearsListJSON struct {
	SchoolYears []schoolYearJSON `json:"schoolYears"`
	CanManage   bool             `json:"canManage"`
}

func decodeSchoolYear(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) schoolYearJSON {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d (body %s)", rec.Code, wantStatus, rec.Body)
	}
	var out schoolYearJSON
	dec := json.NewDecoder(rec.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		t.Fatalf("decode school year: %v (body %s)", err, rec.Body)
	}
	return out
}

func decodeSchoolYearsList(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) schoolYearsListJSON {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d (body %s)", rec.Code, wantStatus, rec.Body)
	}
	var out schoolYearsListJSON
	dec := json.NewDecoder(rec.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		t.Fatalf("decode school years list: %v (body %s)", err, rec.Body)
	}
	return out
}

func schoolYearCount(t *testing.T, ctx context.Context, tenant string) int {
	t.Helper()
	var n int
	if err := tdb.Super.QueryRow(ctx, `SELECT count(*) FROM school_years WHERE tenant_id = $1`, tenant).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestSchoolYearsLifecycleAndValidation(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)
	_, officerTok, _, _ := f.signInMFA(t, ctx, "officer")

	initial := decodeSchoolYearsList(t, f.do(http.MethodGet, "/api/school-years", "", schoolYearsIP, officerTok, nil), http.StatusOK)
	if len(initial.SchoolYears) != 0 || !initial.CanManage {
		t.Fatalf("initial = %+v, want empty list with canManage=true", initial)
	}

	wantResponse(t, f.do(http.MethodPost, "/api/school-years", `{"name":"   "}`, schoolYearsIP, officerTok, nil),
		http.StatusUnprocessableEntity, `{"error":"invalid_name"}`)
	wantResponse(t, f.do(http.MethodPost, "/api/school-years", fmt.Sprintf(`{"name":%q}`, strings.Repeat("a", 81)), schoolYearsIP, officerTok, nil),
		http.StatusUnprocessableEntity, `{"error":"invalid_name"}`)
	if n := schoolYearCount(t, ctx, f.tenant); n != 0 {
		t.Fatalf("stored count = %d after invalid names, want 0", n)
	}

	y2026 := decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years", `{"name":" 2026 "}`, schoolYearsIP, officerTok, nil), http.StatusCreated)
	if y2026.Name != "2026" || y2026.Status != "active" || y2026.ClosedAt != nil || len(y2026.ChampionCourseIDs) != 0 {
		t.Fatalf("created = %+v", y2026)
	}

	wantResponse(t, f.do(http.MethodPost, "/api/school-years", `{"name":"2027"}`, schoolYearsIP, officerTok, nil),
		http.StatusConflict, `{"error":"school_year_active_exists"}`)

	f.clk.Advance(time.Hour)
	closed2026 := decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years/"+y2026.ID+"/close", "", schoolYearsIP, officerTok, nil), http.StatusOK)
	if closed2026.Status != "closed" || closed2026.ClosedAt == nil || !closed2026.ClosedAt.Equal(f.clk.Now().UTC().Truncate(time.Microsecond)) {
		t.Fatalf("closed = %+v, want status=closed at %v", closed2026, f.clk.Now())
	}

	wantResponse(t, f.do(http.MethodPost, "/api/school-years/"+y2026.ID+"/close", "", schoolYearsIP, officerTok, nil),
		http.StatusConflict, `{"error":"school_year_closed"}`)
	wantResponse(t, f.do(http.MethodPost, "/api/school-years", `{"name":" 2026 "}`, schoolYearsIP, officerTok, nil),
		http.StatusConflict, `{"error":"school_year_exists"}`)

	f.clk.Advance(time.Hour)
	y2027 := decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years", `{"name":"2027"}`, schoolYearsIP, officerTok, nil), http.StatusCreated)
	listed := decodeSchoolYearsList(t, f.do(http.MethodGet, "/api/school-years", "", schoolYearsIP, officerTok, nil), http.StatusOK)
	if len(listed.SchoolYears) != 2 || listed.SchoolYears[0].ID != y2027.ID || listed.SchoolYears[1].ID != y2026.ID {
		t.Fatalf("listed order = %+v, want active [2027, 2026]", listed.SchoolYears)
	}

	// Cross-tenant isolation and missing ID return 404 without mutating y2027.
	other := newFixture(t, ctx)
	_, otherOfficerTok, _, _ := other.signInMFA(t, ctx, "officer")
	wantResponse(t, other.do(http.MethodPost, "/api/school-years/"+y2027.ID+"/close", "", schoolYearsIP, otherOfficerTok, nil),
		http.StatusNotFound, `{"error":"not_found"}`)
	wantResponse(t, f.do(http.MethodPost, "/api/school-years/not-a-uuid/close", "", schoolYearsIP, officerTok, nil),
		http.StatusNotFound, `{"error":"not_found"}`)
	after := decodeSchoolYearsList(t, f.do(http.MethodGet, "/api/school-years", "", schoolYearsIP, officerTok, nil), http.StatusOK)
	if after.SchoolYears[0].Status != "active" {
		t.Fatalf("cross-tenant close mutated active year: %+v", after.SchoolYears[0])
	}
}

func TestSchoolYearsAuthorizationAndHeadlessFallback(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)

	wantResponse(t, f.do(http.MethodGet, "/api/school-years", "", schoolYearsIP, "", nil), http.StatusUnauthorized, unauthBody)
	wantResponse(t, f.do(http.MethodPost, "/api/school-years", `{"name":"2026"}`, schoolYearsIP, "", nil), http.StatusUnauthorized, unauthBody)

	_, adminNoMFATok := f.signIn(t, ctx, "school_admin")
	wantResponse(t, f.do(http.MethodGet, "/api/school-years", "", schoolYearsIP, adminNoMFATok, nil), http.StatusForbidden, mfaBody)
	wantResponse(t, f.do(http.MethodPost, "/api/school-years", `{"name":""}`, schoolYearsIP, adminNoMFATok, nil), http.StatusForbidden, mfaBody)

	_, studentTok := f.signIn(t, ctx, "student")
	_, veedorTok, _, _ := f.signInMFA(t, ctx, "veedor")
	_, adminTok, _, _ := f.signInMFA(t, ctx, "school_admin")

	// Headless fallback: zero Officers allows school_admin with 2FA to manage School years.
	adminList := decodeSchoolYearsList(t, f.do(http.MethodGet, "/api/school-years", "", schoolYearsIP, adminTok, nil), http.StatusOK)
	if !adminList.CanManage {
		t.Fatal("headless school_admin got canManage=false, want true")
	}
	y2025 := decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years", `{"name":"2025"}`, schoolYearsIP, adminTok, nil), http.StatusCreated)
	closed2025 := decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years/"+y2025.ID+"/close", "", schoolYearsIP, adminTok, nil), http.StatusOK)
	if closed2025.Status != "closed" || closed2025.ClosedAt == nil {
		t.Fatalf("closed2025 = %+v, want status=closed and closedAt", closed2025)
	}

	studentList := decodeSchoolYearsList(t, f.do(http.MethodGet, "/api/school-years", "", schoolYearsIP, studentTok, nil), http.StatusOK)
	if studentList.CanManage || len(studentList.SchoolYears) != 1 {
		t.Fatalf("student list = %+v", studentList)
	}
	wantResponse(t, f.do(http.MethodPost, "/api/school-years", `{"name":""}`, schoolYearsIP, studentTok, nil), http.StatusForbidden, forbiddenBody)
	veedorList := decodeSchoolYearsList(t, f.do(http.MethodGet, "/api/school-years", "", schoolYearsIP, veedorTok, nil), http.StatusOK)
	if veedorList.CanManage {
		t.Fatal("veedor got canManage=true, want false")
	}
	wantResponse(t, f.do(http.MethodPost, "/api/school-years", `{"name":"2026"}`, schoolYearsIP, veedorTok, nil), http.StatusForbidden, forbiddenBody)

	// Once an Officer holds office, school_admin loses fallback authority.
	_, officerNoMFATok := f.signIn(t, ctx, "officer")
	adminListWithBoard := decodeSchoolYearsList(t, f.do(http.MethodGet, "/api/school-years", "", schoolYearsIP, adminTok, nil), http.StatusOK)
	if adminListWithBoard.CanManage {
		t.Fatal("school_admin kept canManage=true while Officer exists")
	}
	wantResponse(t, f.do(http.MethodPost, "/api/school-years", `{"name":"2026"}`, schoolYearsIP, adminTok, nil), http.StatusForbidden, forbiddenBody)
	wantResponse(t, f.do(http.MethodPost, "/api/school-years", `{"name":"2026"}`, schoolYearsIP, officerNoMFATok, nil), http.StatusForbidden, mfaBody)

	secret := f.enroll(t, officerNoMFATok)
	officerTok, _ := f.confirm(t, officerNoMFATok, secret)
	decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years", `{"name":"2026"}`, schoolYearsIP, officerTok, nil), http.StatusCreated)
}

func TestSchoolYearsHandoverAfterElectionCloses(t *testing.T) {
	ctx := integration(t)
	v := handoverSchool(t, ctx, []string{"Presidente"})
	incoming := v.voter(t, ctx, "Candidate Incoming", "30999001")
	seedCandidates(t, ctx, v.tenant, v.electionID, v.blue, incoming.member)
	seedBallots(t, ctx, v.tenant, v.electionID, v.blue, 1)

	activeYear := decodeSchoolYear(t, v.do(http.MethodPost, "/api/school-years", `{"name":"2025"}`, schoolYearsIP, v.presidente, nil), http.StatusCreated)

	v.clk.t = vEnd
	for _, tc := range []struct{ name, token string }{
		{"outgoing position officer", v.presidente},
		{"outgoing legacy officer", v.officer},
		{"school admin when winning board exists", v.admin},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantResponse(t, v.do(http.MethodPost, "/api/school-years", `{"name":"2026"}`, schoolYearsIP, tc.token, nil), http.StatusForbidden, forbiddenBody)
			wantResponse(t, v.do(http.MethodPost, "/api/school-years/"+activeYear.ID+"/close", "", schoolYearsIP, tc.token, nil), http.StatusForbidden, forbiddenBody)
		})
	}
	if n := schoolYearCount(t, ctx, v.tenant); n != 1 {
		t.Fatalf("stored school years = %d, want 1", n)
	}
	if published, _, _ := publication(t, ctx, v.electionID); published {
		t.Fatal("refused writes must not publish the election")
	}

	incomingTok := v.rosterLogin(t, ctx, incoming.member)
	wantResponse(t, v.do(http.MethodPost, "/api/school-years/"+activeYear.ID+"/close", "", schoolYearsIP, incomingTok, nil), http.StatusForbidden, mfaBody)
	if published, _, _ := publication(t, ctx, v.electionID); published {
		t.Fatal("mfa refusal must not publish the election")
	}

	incomingTok, _ = v.confirm(t, incomingTok, v.enroll(t, incomingTok))
	decodeSchoolYear(t, v.do(http.MethodPost, "/api/school-years/"+activeYear.ID+"/close", "", schoolYearsIP, incomingTok, nil), http.StatusOK)
	decodeSchoolYear(t, v.do(http.MethodPost, "/api/school-years", `{"name":"2026"}`, schoolYearsIP, incomingTok, nil), http.StatusCreated)
	if published, winner, ended := publication(t, ctx, v.electionID); !published || winner != v.blue || !ended {
		t.Fatalf("publication = (%v, %q, %v), want (true, %q, true)", published, winner, ended, v.blue)
	}
}

func TestPublicSchoolIncludesSchoolYearsWithoutPII(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)
	const (
		adminEmail   = "directora-years@example.com"
		officerEmail = "presidente-years@example.com"
		minorName    = "Mateo Estudiante"
		minorDNI     = "46000111"
	)
	adminID := f.seedUser(t, ctx, adminEmail, "school_admin")
	officerID := f.seedUser(t, ctx, officerEmail, "officer")
	officerLogin := f.loginOK(t, officerEmail)
	secret := f.enroll(t, officerLogin)
	officerTok, _ := f.confirm(t, officerLogin, secret)
	if _, err := tdb.Super.Exec(ctx,
		`INSERT INTO roster_members (tenant_id, full_name, document_number) VALUES ($1, $2, $3)`,
		f.tenant, minorName, minorDNI); err != nil {
		t.Fatal(err)
	}
	if err := portal.SetSchoolSlug(ctx, tdb.Super, f.tenant, "comercio-1"); err != nil {
		t.Fatal(err)
	}

	y2025 := decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years", `{"name":"2025"}`, schoolYearsIP, officerTok, nil), http.StatusCreated)
	f.clk.Advance(time.Hour)
	decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years/"+y2025.ID+"/close", "", schoolYearsIP, officerTok, nil), http.StatusOK)
	f.clk.Advance(time.Hour)
	y2026 := decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years", `{"name":"2026"}`, schoolYearsIP, officerTok, nil), http.StatusCreated)

	other := newFixture(t, ctx)
	_, otherTok, _, _ := other.signInMFA(t, ctx, "officer")
	decodeSchoolYear(t, other.do(http.MethodPost, "/api/school-years", `{"name":"2026 Otra"}`, schoolYearsIP, otherTok, nil), http.StatusCreated)

	rec := f.do(http.MethodGet, "/api/public/schools/comercio-1", "", schoolYearsIP, "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", rec.Code, rec.Body)
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	rawYears, ok := payload["schoolYears"].([]any)
	if !ok || len(rawYears) != 2 {
		t.Fatalf("schoolYears = %#v, want 2 entries", payload["schoolYears"])
	}
	first := rawYears[0].(map[string]any)
	second := rawYears[1].(map[string]any)
	if first["id"] != y2026.ID || first["status"] != "active" || first["closedAt"] != nil {
		t.Fatalf("first public year = %#v, want active 2026", first)
	}
	if second["id"] != y2025.ID || second["status"] != "closed" || second["closedAt"] == nil {
		t.Fatalf("second public year = %#v, want closed 2025 with closedAt", second)
	}
	for _, y := range []map[string]any{first, second} {
		keys := make([]string, 0, len(y))
		for k := range y {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		if !slices.Equal(keys, []string{"championCourseIds", "closedAt", "id", "name", "status"}) {
			t.Fatalf("public year keys = %v, want sanitized keys only", keys)
		}
	}
	raw := rec.Body.String()
	for _, forbidden := range []string{adminEmail, officerEmail, minorName, minorDNI, f.tenant, adminID, officerID, "2026 Otra"} {
		if strings.Contains(raw, forbidden) {
			t.Fatalf("public response leaked %q: %s", forbidden, raw)
		}
	}
}
