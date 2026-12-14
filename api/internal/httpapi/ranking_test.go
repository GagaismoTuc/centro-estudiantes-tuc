package httpapi_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal"
)

const rankingIP = "198.51.100.189"

type courseJSON struct {
	ID           string     `json:"id"`
	SchoolYearID string     `json:"schoolYearId"`
	Name         string     `json:"name"`
	Color        *string    `json:"color"`
	Badge        *string    `json:"badge"`
	ArchivedAt   *time.Time `json:"archivedAt"`
	CreatedAt    time.Time  `json:"createdAt"`
}

type coursesListJSON struct {
	SchoolYearID *string      `json:"schoolYearId"`
	Courses      []courseJSON `json:"courses"`
	CanManage    bool         `json:"canManage"`
}

type rankingDisciplineJSON struct {
	ID          string    `json:"id"`
	StageID     string    `json:"stageId"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	CreatedAt   time.Time `json:"createdAt"`
}

type rankingStageJSON struct {
	ID           string                  `json:"id"`
	SchoolYearID string                  `json:"schoolYearId"`
	Name         string                  `json:"name"`
	SortOrder    int                     `json:"sortOrder"`
	EventID      *string                 `json:"eventId"`
	Disciplines  []rankingDisciplineJSON `json:"disciplines"`
	CreatedAt    time.Time               `json:"createdAt"`
}

type rankingStagesListJSON struct {
	SchoolYearID *string            `json:"schoolYearId"`
	Stages       []rankingStageJSON `json:"stages"`
	CanManage    bool               `json:"canManage"`
}

type courseStandingJSON struct {
	Rank        int        `json:"rank"`
	Course      courseJSON `json:"course"`
	TotalPoints int        `json:"totalPoints"`
	IsChampion  bool       `json:"isChampion"`
}

type rankingLeaderboardJSON struct {
	SchoolYearID     *string              `json:"schoolYearId"`
	Standings        []courseStandingJSON `json:"standings"`
	Stages           []rankingStageJSON   `json:"stages"`
	CanManage        bool                 `json:"canManage"`
	CanManageCourses bool                 `json:"canManageCourses"`
}

type pointEntryJSON struct {
	ID                string    `json:"id"`
	SchoolYearID      string    `json:"schoolYearId"`
	StageID           string    `json:"stageId"`
	StageName         string    `json:"stageName"`
	DisciplineID      *string   `json:"disciplineId"`
	DisciplineName    *string   `json:"disciplineName"`
	CourseID          string    `json:"courseId"`
	CourseName        string    `json:"courseName"`
	Points            int       `json:"points"`
	OccurredOn        string    `json:"occurredOn"`
	Reason            string    `json:"reason"`
	Detail            *string   `json:"detail"`
	RecordedBy        string    `json:"recordedBy"`
	RecordedByName    string    `json:"recordedByName"`
	ReversesEntryID   *string   `json:"reversesEntryId"`
	ReversedByEntryID *string   `json:"reversedByEntryId"`
	CreatedAt         time.Time `json:"createdAt"`
}

type pointEntriesListJSON struct {
	SchoolYearID *string          `json:"schoolYearId"`
	Entries      []pointEntryJSON `json:"entries"`
	CanManage    bool             `json:"canManage"`
}

type publicCourseSummaryJSON struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Color    *string `json:"color"`
	Badge    *string `json:"badge"`
	Archived bool    `json:"archived"`
}

type publicRankingDisciplineJSON struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
}

type publicRankingStageJSON struct {
	ID          string                        `json:"id"`
	Name        string                        `json:"name"`
	SortOrder   int                           `json:"sortOrder"`
	EventID     *string                       `json:"eventId"`
	Disciplines []publicRankingDisciplineJSON `json:"disciplines"`
}

type publicCourseStandingJSON struct {
	Rank        int                     `json:"rank"`
	Course      publicCourseSummaryJSON `json:"course"`
	TotalPoints int                     `json:"totalPoints"`
	IsChampion  bool                    `json:"isChampion"`
}

type publicRankingJSON struct {
	SchoolYearID *string                    `json:"schoolYearId"`
	Standings    []publicCourseStandingJSON `json:"standings"`
	Stages       []publicRankingStageJSON   `json:"stages"`
}

type publicPointEntryJSON struct {
	ID                string    `json:"id"`
	OccurredOn        string    `json:"occurredOn"`
	Points            int       `json:"points"`
	Reason            string    `json:"reason"`
	Detail            *string   `json:"detail"`
	ReversesEntryID   *string   `json:"reversesEntryId"`
	ReversedByEntryID *string   `json:"reversedByEntryId"`
	CreatedAt         time.Time `json:"createdAt"`
}

type publicDisciplineBreakdownJSON struct {
	Discipline     publicRankingDisciplineJSON `json:"discipline"`
	SubtotalPoints int                         `json:"subtotalPoints"`
	Entries        []publicPointEntryJSON      `json:"entries"`
}

type publicStageBreakdownJSON struct {
	Stage          publicRankingStageJSON          `json:"stage"`
	SubtotalPoints int                             `json:"subtotalPoints"`
	StageEntries   []publicPointEntryJSON          `json:"stageEntries"`
	Disciplines    []publicDisciplineBreakdownJSON `json:"disciplines"`
}

type publicCourseBreakdownJSON struct {
	SchoolYearID *string                    `json:"schoolYearId"`
	Course       publicCourseSummaryJSON    `json:"course"`
	Rank         *int                       `json:"rank"`
	TotalPoints  int                        `json:"totalPoints"`
	IsChampion   bool                       `json:"isChampion"`
	Stages       []publicStageBreakdownJSON `json:"stages"`
}

func decodeRankingStrict[T any](t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) T {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d (body %s)", rec.Code, wantStatus, rec.Body.String())
	}
	var out T
	dec := json.NewDecoder(bytes.NewReader(rec.Body.Bytes()))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		t.Fatalf("decode %T: %v (body %s)", out, err, rec.Body.String())
	}
	return out
}

func assertNoPublicRankingPII(t *testing.T, raw string, forbiddenSubstrings ...string) {
	t.Helper()
	var parsed any
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		t.Fatalf("unmarshal public ranking JSON: %v", err)
	}
	forbiddenKeys := []string{
		"recordedby", "recordedbyname", "recorded_by", "recorded_by_name",
		"email", "dni", "documentnumber", "fullname", "rostermemberid",
	}
	var walk func(v any, path string)
	walk = func(v any, path string) {
		switch node := v.(type) {
		case map[string]any:
			for k, val := range node {
				if slices.Contains(forbiddenKeys, strings.ToLower(k)) {
					t.Fatalf("public ranking JSON exposed PII key %q at %s: %s", k, path, raw)
				}
				walk(val, path+"."+k)
			}
		case []any:
			for i, item := range node {
				walk(item, fmt.Sprintf("%s[%d]", path, i))
			}
		}
	}
	walk(parsed, "$")
	for _, needle := range forbiddenSubstrings {
		if needle != "" && strings.Contains(raw, needle) {
			t.Fatalf("public ranking JSON leaked %q: %s", needle, raw)
		}
	}
}

func TestRankingOpenAPIContract(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "openapi", "openapi.yaml"))
	if err != nil {
		t.Fatalf("read openapi.yaml: %v", err)
	}
	var spec map[string]any
	if err := yaml.Unmarshal(raw, &spec); err != nil {
		t.Fatalf("unmarshal openapi.yaml: %v", err)
	}
	obj := func(v any, label string) map[string]any {
		t.Helper()
		m, ok := v.(map[string]any)
		if !ok {
			t.Fatalf("%s missing or not an object: %T (%v)", label, v, v)
		}
		return m
	}

	paths := obj(spec["paths"], "paths")
	requiredPaths := []string{
		"/courses",
		"/courses/{id}",
		"/courses/{id}/archive",
		"/courses/{id}/unarchive",
		"/ranking/stages",
		"/ranking/stages/{id}",
		"/ranking/stages/reorder",
		"/ranking/stages/{id}/disciplines",
		"/ranking/disciplines/{id}",
		"/ranking/leaderboard",
		"/ranking/point-entries",
		"/ranking/point-entries/{id}/reversal",
		"/public/schools/{slug}/ranking",
		"/public/schools/{slug}/ranking/courses/{courseId}",
	}
	for _, p := range requiredPaths {
		if _, ok := paths[p]; !ok {
			t.Fatalf("missing path %q in openapi.yaml", p)
		}
	}

	for _, pubPath := range []string{"/public/schools/{slug}/ranking", "/public/schools/{slug}/ranking/courses/{courseId}"} {
		getOp := obj(obj(paths[pubPath], pubPath)["get"], pubPath+".get")
		responses := obj(getOp["responses"], pubPath+".responses")
		ref := fmt.Sprint(obj(obj(obj(obj(responses["404"], pubPath+".404")["content"], "content")["application/json"], "json")["schema"], "schema")["$ref"])
		if ref != "#/components/schemas/NotFoundError" {
			t.Fatalf("%s 404 schema $ref = %q, want #/components/schemas/NotFoundError", pubPath, ref)
		}
	}

	schemas := obj(obj(spec["components"], "components")["schemas"], "schemas")
	for _, name := range []string{
		"PublicRankingResponse",
		"PublicCourseBreakdownResponse",
		"PublicCourseStanding",
		"PublicCourseSummary",
		"PublicRankingStage",
		"PublicRankingDiscipline",
		"PublicPointEntry",
	} {
		s := obj(schemas[name], name)
		if ap, ok := s["additionalProperties"].(bool); !ok || ap {
			t.Fatalf("%s.additionalProperties = %v, want false", name, s["additionalProperties"])
		}
	}

	pubEntryProps := obj(obj(schemas["PublicPointEntry"], "PublicPointEntry")["properties"], "PublicPointEntry.properties")
	for _, forbidden := range []string{"recordedBy", "recordedByName", "recorded_by", "recorded_by_name"} {
		if _, ok := pubEntryProps[forbidden]; ok {
			t.Fatalf("PublicPointEntry.properties must not expose %q", forbidden)
		}
	}
}

func TestRankingCoursesAuthAndArchive(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)

	wantResponse(t, f.do(http.MethodGet, "/api/courses", "", rankingIP, "", nil), http.StatusUnauthorized, unauthBody)
	wantResponse(t, f.do(http.MethodPost, "/api/courses", `{"name":"1° A"}`, rankingIP, "", nil), http.StatusUnauthorized, unauthBody)

	_, studentTok := f.signIn(t, ctx, "student")
	_, adminNoMFATok := f.signIn(t, ctx, "school_admin")
	_, veedorNoMFATok := f.signIn(t, ctx, "veedor")
	_, veedorTok, _, _ := f.signInMFA(t, ctx, "veedor")
	_, officerTok, _, _ := f.signInMFA(t, ctx, "officer")
	_, adminTok, _, _ := f.signInMFA(t, ctx, "school_admin")

	// Unauthorized callers fail 403 before strict JSON decoding; no roster_members needed.
	wantResponse(t, f.do(http.MethodGet, "/api/courses", "", rankingIP, studentTok, nil), http.StatusForbidden, forbiddenBody)
	wantResponse(t, f.do(http.MethodPost, "/api/courses", `{"extra":1}`, rankingIP, studentTok, nil), http.StatusForbidden, forbiddenBody)
	wantResponse(t, f.do(http.MethodPost, "/api/courses", `{"extra":1}`, rankingIP, adminNoMFATok, nil), http.StatusForbidden, mfaBody)
	wantResponse(t, f.do(http.MethodGet, "/api/courses", "", rankingIP, veedorNoMFATok, nil), http.StatusForbidden, mfaBody)
	wantResponse(t, f.do(http.MethodPost, "/api/courses", `{"extra":1}`, rankingIP, veedorTok, nil), http.StatusForbidden, forbiddenBody)

	// No School year yet -> empty list and POST returns 409 no_active_school_year; verify zero roster_members (R1).
	var rosterCount int
	if err := tdb.Super.QueryRow(ctx, `SELECT count(*) FROM roster_members WHERE tenant_id = $1`, f.tenant).Scan(&rosterCount); err != nil || rosterCount != 0 {
		t.Fatalf("roster_members count = %d err=%v, want 0", rosterCount, err)
	}
	emptyCourses := decodeRankingStrict[coursesListJSON](t, f.do(http.MethodGet, "/api/courses", "", rankingIP, adminTok, nil), http.StatusOK)
	if emptyCourses.SchoolYearID != nil || len(emptyCourses.Courses) != 0 || !emptyCourses.CanManage {
		t.Fatalf("initial courses = %+v", emptyCourses)
	}
	wantResponse(t, f.do(http.MethodPost, "/api/courses", `{"name":"1° A"}`, rankingIP, adminTok, nil), http.StatusConflict, `{"error":"no_active_school_year"}`)

	// Active School year + existing Officer: school_admin STILL manages Courses (R1), while Veedor is read-only.
	sy := decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years", `{"name":"2026"}`, rankingIP, officerTok, nil), http.StatusCreated)
	veedorList := decodeRankingStrict[coursesListJSON](t, f.do(http.MethodGet, "/api/courses", "", rankingIP, veedorTok, nil), http.StatusOK)
	if veedorList.CanManage || veedorList.SchoolYearID == nil || *veedorList.SchoolYearID != sy.ID {
		t.Fatalf("veedor list = %+v", veedorList)
	}
	adminLB := decodeRankingStrict[rankingLeaderboardJSON](t, f.do(http.MethodGet, "/api/ranking/leaderboard", "", rankingIP, adminTok, nil), http.StatusOK)
	if !adminLB.CanManageCourses || adminLB.CanManage {
		t.Fatalf("admin leaderboard flags = (canManage=%v, canManageCourses=%v), want (false, true)", adminLB.CanManage, adminLB.CanManageCourses)
	}

	// Validation & school_admin create/update while Officer exists.
	wantResponse(t, f.do(http.MethodPost, "/api/courses", `{"name":"   "}`, rankingIP, adminTok, nil), http.StatusUnprocessableEntity, `{"error":"invalid_name"}`)
	wantResponse(t, f.do(http.MethodPost, "/api/courses", fmt.Sprintf(`{"name":"1A","color":%q}`, strings.Repeat("x", 33)), rankingIP, adminTok, nil), http.StatusUnprocessableEntity, `{"error":"invalid_color"}`)
	wantResponse(t, f.do(http.MethodPost, "/api/courses", fmt.Sprintf(`{"name":"1A","badge":%q}`, strings.Repeat("x", 33)), rankingIP, adminTok, nil), http.StatusUnprocessableEntity, `{"error":"invalid_badge"}`)

	c1 := decodeRankingStrict[courseJSON](t, f.do(http.MethodPost, "/api/courses", `{"name":" 1° A ","color":" #1d4ed8 ","badge":" Leones "}`, rankingIP, adminTok, nil), http.StatusCreated)
	if c1.Name != "1° A" || c1.Color == nil || *c1.Color != "#1d4ed8" || c1.Badge == nil || *c1.Badge != "Leones" || c1.ArchivedAt != nil {
		t.Fatalf("created course = %+v", c1)
	}
	wantResponse(t, f.do(http.MethodPost, "/api/courses", `{"name":"1° a"}`, rankingIP, officerTok, nil), http.StatusConflict, `{"error":"course_exists"}`)

	// Null on required name -> 400; null/empty clears optional color/badge cleanly.
	wantResponse(t, f.do(http.MethodPatch, "/api/courses/"+c1.ID, `{"name":null}`, rankingIP, adminTok, nil), http.StatusBadRequest, `{"error":"bad_request"}`)
	c1 = decodeRankingStrict[courseJSON](t, f.do(http.MethodPatch, "/api/courses/"+c1.ID, `{"name":"1° A Turno Mañana","color":null,"badge":""}`, rankingIP, adminTok, nil), http.StatusOK)
	if c1.Name != "1° A Turno Mañana" || c1.Color != nil || c1.Badge != nil {
		t.Fatalf("patched course = %+v", c1)
	}

	// Archive, double-archive, hide from default list & standings, includeArchived, unarchive.
	f.clk.Advance(time.Minute)
	c1Arch := decodeRankingStrict[courseJSON](t, f.do(http.MethodPost, "/api/courses/"+c1.ID+"/archive", "", rankingIP, adminTok, nil), http.StatusOK)
	if c1Arch.ArchivedAt == nil {
		t.Fatalf("archived course missing archivedAt: %+v", c1Arch)
	}
	wantResponse(t, f.do(http.MethodPost, "/api/courses/"+c1.ID+"/archive", "", rankingIP, adminTok, nil), http.StatusConflict, `{"error":"course_already_archived"}`)

	defaultList := decodeRankingStrict[coursesListJSON](t, f.do(http.MethodGet, "/api/courses", "", rankingIP, adminTok, nil), http.StatusOK)
	if len(defaultList.Courses) != 0 {
		t.Fatalf("archived course should be hidden by default: %+v", defaultList.Courses)
	}
	lb := decodeRankingStrict[rankingLeaderboardJSON](t, f.do(http.MethodGet, "/api/ranking/leaderboard", "", rankingIP, adminTok, nil), http.StatusOK)
	if len(lb.Standings) != 0 {
		t.Fatalf("archived course should be hidden from standings: %+v", lb.Standings)
	}
	withArch := decodeRankingStrict[coursesListJSON](t, f.do(http.MethodGet, "/api/courses?includeArchived=true", "", rankingIP, veedorTok, nil), http.StatusOK)
	if len(withArch.Courses) != 1 || withArch.Courses[0].ID != c1.ID {
		t.Fatalf("includeArchived list = %+v", withArch.Courses)
	}

	c1Unarch := decodeRankingStrict[courseJSON](t, f.do(http.MethodPost, "/api/courses/"+c1.ID+"/unarchive", "", rankingIP, officerTok, nil), http.StatusOK)
	if c1Unarch.ArchivedAt != nil {
		t.Fatalf("unarchived course kept archivedAt: %+v", c1Unarch)
	}
	wantResponse(t, f.do(http.MethodPost, "/api/courses/"+c1.ID+"/unarchive", "", rankingIP, officerTok, nil), http.StatusConflict, `{"error":"course_not_archived"}`)

	// Cross-tenant isolation -> 404.
	other := newFixture(t, ctx)
	_, otherTok, _, _ := other.signInMFA(t, ctx, "officer")
	wantResponse(t, other.do(http.MethodPatch, "/api/courses/"+c1.ID, `{"name":"Hijack"}`, rankingIP, otherTok, nil), http.StatusNotFound, `{"error":"not_found"}`)
	wantResponse(t, other.do(http.MethodPost, "/api/courses/"+c1.ID+"/archive", "", rankingIP, otherTok, nil), http.StatusNotFound, `{"error":"not_found"}`)
}

func TestRankingStagesDisciplinesAndEventLink(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)
	_, adminTok, _, _ := f.signInMFA(t, ctx, "school_admin")
	if err := portal.SetSchoolSlug(ctx, tdb.Super, f.tenant, "comercio-rnk-st"); err != nil {
		t.Fatal(err)
	}

	// Headless school_admin fallback succeeds when zero Officers exist.
	y2025 := decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years", `{"name":"2025"}`, rankingIP, adminTok, nil), http.StatusCreated)
	ev2025 := decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events", `{"title":"Pasado","startsOn":"2025-10-01","endsOn":"2025-10-01","category":"deportiva"}`, rankingIP, adminTok, nil), http.StatusCreated)
	decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years/"+y2025.ID+"/close", "", rankingIP, adminTok, nil), http.StatusOK)

	y2026 := decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years", `{"name":"2026"}`, rankingIP, adminTok, nil), http.StatusCreated)
	ev2026 := decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events", `{"title":"Semana Estudiantil","startsOn":"2026-09-21","endsOn":"2026-09-25","category":"recreativa","awardsPoints":true}`, rankingIP, adminTok, nil), http.StatusCreated)
	decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events/"+ev2026.ID+"/publish", "", rankingIP, adminTok, nil), http.StatusOK)

	stA := decodeRankingStrict[rankingStageJSON](t, f.do(http.MethodPost, "/api/ranking/stages", fmt.Sprintf(`{"name":" Cultura ","eventId":%q}`, ev2026.ID), rankingIP, adminTok, nil), http.StatusCreated)
	if stA.Name != "Cultura" || stA.EventID == nil || *stA.EventID != ev2026.ID || stA.SortOrder != 0 {
		t.Fatalf("created headless stage = %+v", stA)
	}

	// Verify linked Stage appears as stageId on both authenticated & public Events endpoints.
	evList := decodeCalendarEventsList(t, f.do(http.MethodGet, "/api/events", "", rankingIP, adminTok, nil), http.StatusOK)
	if len(evList.Events) != 1 || evList.Events[0].StageID == nil || *evList.Events[0].StageID != stA.ID {
		t.Fatalf("auth events stageId = %+v, want %s", evList.Events, stA.ID)
	}
	pubEvList := decodePublicEventsList(t, f.do(http.MethodGet, "/api/public/schools/comercio-rnk-st/events", "", rankingIP, "", nil), http.StatusOK)
	if len(pubEvList.Events) != 1 || pubEvList.Events[0].StageID == nil || *pubEvList.Events[0].StageID != stA.ID {
		t.Fatalf("public events stageId = %+v, want %s", pubEvList.Events, stA.ID)
	}

	// Once an Officer holds office, school_admin loses ranking stage/discipline write permission.
	_, officerTok, _, _ := f.signInMFA(t, ctx, "officer")
	wantResponse(t, f.do(http.MethodPost, "/api/ranking/stages", `{"name":"Admin Blocked"}`, rankingIP, adminTok, nil), http.StatusForbidden, forbiddenBody)

	// Cross-year Event -> 422 invalid_ranking_link; cross-tenant Event -> 404; negative sortOrder -> 422; duplicate name -> 409.
	other := newFixture(t, ctx)
	_, otherTok, _, _ := other.signInMFA(t, ctx, "officer")
	decodeSchoolYear(t, other.do(http.MethodPost, "/api/school-years", `{"name":"2026 Otra"}`, rankingIP, otherTok, nil), http.StatusCreated)
	otherEv := decodeCalendarEvent(t, other.do(http.MethodPost, "/api/events", `{"title":"Ajeno","startsOn":"2026-09-21","endsOn":"2026-09-21","category":"deportiva"}`, rankingIP, otherTok, nil), http.StatusCreated)

	wantResponse(t, f.do(http.MethodPost, "/api/ranking/stages", fmt.Sprintf(`{"name":"Mala","eventId":%q}`, ev2025.ID), rankingIP, officerTok, nil), http.StatusUnprocessableEntity, `{"error":"invalid_ranking_link"}`)
	wantResponse(t, f.do(http.MethodPost, "/api/ranking/stages", fmt.Sprintf(`{"name":"Ajena","eventId":%q}`, otherEv.ID), rankingIP, officerTok, nil), http.StatusNotFound, `{"error":"not_found"}`)
	wantResponse(t, f.do(http.MethodPost, "/api/ranking/stages", `{"name":"Negativa","sortOrder":-1}`, rankingIP, officerTok, nil), http.StatusUnprocessableEntity, `{"error":"invalid_sort_order"}`)
	wantResponse(t, f.do(http.MethodPost, "/api/ranking/stages", `{"name":" cultura "}`, rankingIP, officerTok, nil), http.StatusConflict, `{"error":"stage_exists"}`)

	stB := decodeRankingStrict[rankingStageJSON](t, f.do(http.MethodPost, "/api/ranking/stages", `{"name":"Deportes"}`, rankingIP, officerTok, nil), http.StatusCreated)
	if stB.SortOrder != 1 {
		t.Fatalf("second stage sortOrder = %d, want 1", stB.SortOrder)
	}

	// Reorder validation & success; unlinking eventId clears Events.stageId.
	wantResponse(t, f.do(http.MethodPost, "/api/ranking/stages/reorder", fmt.Sprintf(`{"schoolYearId":%q,"stageIds":[%q]}`, y2026.ID, stA.ID), rankingIP, officerTok, nil), http.StatusUnprocessableEntity, `{"error":"invalid_stage_order"}`)
	wantResponse(t, f.do(http.MethodPost, "/api/ranking/stages/reorder", fmt.Sprintf(`{"stageIds":[%q,%q]}`, stA.ID, stA.ID), rankingIP, officerTok, nil), http.StatusUnprocessableEntity, `{"error":"invalid_stage_order"}`)
	reordered := decodeRankingStrict[rankingStagesListJSON](t, f.do(http.MethodPost, "/api/ranking/stages/reorder", fmt.Sprintf(`{"stageIds":[%q,%q]}`, stB.ID, stA.ID), rankingIP, officerTok, nil), http.StatusOK)
	if len(reordered.Stages) != 2 || reordered.Stages[0].ID != stB.ID || reordered.Stages[0].SortOrder != 0 || reordered.Stages[1].ID != stA.ID || reordered.Stages[1].SortOrder != 1 {
		t.Fatalf("reordered = %+v", reordered.Stages)
	}
	unlinked := decodeRankingStrict[rankingStageJSON](t, f.do(http.MethodPatch, "/api/ranking/stages/"+stA.ID, `{"eventId":null}`, rankingIP, officerTok, nil), http.StatusOK)
	if unlinked.EventID != nil {
		t.Fatalf("expected nil eventId after unlink, got %v", *unlinked.EventID)
	}
	evAfterUnlink := decodeCalendarEventsList(t, f.do(http.MethodGet, "/api/events", "", rankingIP, officerTok, nil), http.StatusOK)
	if evAfterUnlink.Events[0].StageID != nil {
		t.Fatalf("expected nil stageId after unlink, got %v", *evAfterUnlink.Events[0].StageID)
	}

	// Disciplines CRUD, validation, duplicate check, cross-tenant 404.
	disc := decodeRankingStrict[rankingDisciplineJSON](t, f.do(http.MethodPost, "/api/ranking/stages/"+stB.ID+"/disciplines", `{"name":" Vóley ","description":" Mixto Sub-18 "}`, rankingIP, officerTok, nil), http.StatusCreated)
	if disc.Name != "Vóley" || disc.Description == nil || *disc.Description != "Mixto Sub-18" {
		t.Fatalf("created discipline = %+v", disc)
	}
	wantResponse(t, f.do(http.MethodPost, "/api/ranking/stages/"+stB.ID+"/disciplines", `{"name":"vóley"}`, rankingIP, officerTok, nil), http.StatusConflict, `{"error":"discipline_exists"}`)
	wantResponse(t, f.do(http.MethodPatch, "/api/ranking/disciplines/"+disc.ID, `{"name":null}`, rankingIP, officerTok, nil), http.StatusBadRequest, `{"error":"bad_request"}`)
	disc = decodeRankingStrict[rankingDisciplineJSON](t, f.do(http.MethodPatch, "/api/ranking/disciplines/"+disc.ID, `{"name":"Vóley Femenino","description":null}`, rankingIP, officerTok, nil), http.StatusOK)
	if disc.Name != "Vóley Femenino" || disc.Description != nil {
		t.Fatalf("patched discipline = %+v", disc)
	}
	wantResponse(t, other.do(http.MethodPost, "/api/ranking/stages/"+stB.ID+"/disciplines", `{"name":"Ajena"}`, rankingIP, otherTok, nil), http.StatusNotFound, `{"error":"not_found"}`)
	wantResponse(t, other.do(http.MethodPatch, "/api/ranking/disciplines/"+disc.ID, `{"name":"Hijack"}`, rankingIP, otherTok, nil), http.StatusNotFound, `{"error":"not_found"}`)

	// ADR 0007 handover at vEnd: outgoing Officers & school_admin fail 403 without publishing; incoming requires MFA then publishes.
	v := handoverSchool(t, ctx, []string{"Presidente"})
	incoming := v.voter(t, ctx, "Candidate Ranking", "30999010")
	seedCandidates(t, ctx, v.tenant, v.electionID, v.blue, incoming.member)
	seedBallots(t, ctx, v.tenant, v.electionID, v.blue, 1)
	decodeSchoolYear(t, v.do(http.MethodPost, "/api/school-years", `{"name":"2025"}`, rankingIP, v.presidente, nil), http.StatusCreated)

	v.clk.t = vEnd
	for _, tc := range []struct{ name, token string }{
		{"outgoing position officer", v.presidente},
		{"outgoing legacy officer", v.officer},
		{"school admin with winning board", v.admin},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantResponse(t, v.do(http.MethodPost, "/api/ranking/stages", `{"name":"Post"}`, rankingIP, tc.token, nil), http.StatusForbidden, forbiddenBody)
		})
	}
	if published, _, _ := publication(t, ctx, v.electionID); published {
		t.Fatal("refused ranking writes must not publish the closed election")
	}
	incomingTok := v.rosterLogin(t, ctx, incoming.member)
	wantResponse(t, v.do(http.MethodPost, "/api/ranking/stages", `{"name":"Post"}`, rankingIP, incomingTok, nil), http.StatusForbidden, mfaBody)
	incomingTok, _ = v.confirm(t, incomingTok, v.enroll(t, incomingTok))
	decodeRankingStrict[rankingStageJSON](t, v.do(http.MethodPost, "/api/ranking/stages", `{"name":"Inauguración"}`, rankingIP, incomingTok, nil), http.StatusCreated)
	if published, winner, ended := publication(t, ctx, v.electionID); !published || winner != v.blue || !ended {
		t.Fatalf("publication = (%v, %q, %v), want (true, %q, true)", published, winner, ended, v.blue)
	}
}

func TestRankingPointsReversalsAndLeaderboard(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)

	const (
		officerEmail = "presidente-rnk@example.com"
		officerName  = "Juana Delegada"
		minorName    = "Mateo Estudiante"
		minorDNI     = "46000111"
	)
	officerID := f.seedUser(t, ctx, officerEmail, "officer")
	officerMemberID := seedMember(t, ctx, f.tenant, officerName, "33111222")
	if _, err := tdb.Super.Exec(ctx,
		`UPDATE memberships SET roster_member_id = $3 WHERE tenant_id = $1 AND user_id = $2 AND role = 'officer'`,
		f.tenant, officerID, officerMemberID); err != nil {
		t.Fatal(err)
	}
	// Seed an unrelated minor student in roster_members to assert public ranking never exposes student roster PII.
	seedMember(t, ctx, f.tenant, minorName, minorDNI)
	if err := portal.SetSchoolSlug(ctx, tdb.Super, f.tenant, "comercio-rnk"); err != nil {
		t.Fatal(err)
	}
	officerLogin := f.loginOK(t, officerEmail)
	officerTok, _ := f.confirm(t, officerLogin, f.enroll(t, officerLogin))

	y2025 := decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years", `{"name":"2025"}`, rankingIP, officerTok, nil), http.StatusCreated)
	otherYearStage := decodeRankingStrict[rankingStageJSON](t, f.do(http.MethodPost, "/api/ranking/stages", `{"name":"Vieja"}`, rankingIP, officerTok, nil), http.StatusCreated)
	decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years/"+y2025.ID+"/close", "", rankingIP, officerTok, nil), http.StatusOK)

	decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years", `{"name":"2026"}`, rankingIP, officerTok, nil), http.StatusCreated)
	c1A := decodeRankingStrict[courseJSON](t, f.do(http.MethodPost, "/api/courses", `{"name":"1° A","color":"#16a34a","badge":"Cóndores"}`, rankingIP, officerTok, nil), http.StatusCreated)
	c1B := decodeRankingStrict[courseJSON](t, f.do(http.MethodPost, "/api/courses", `{"name":"1° B","color":"#2563eb"}`, rankingIP, officerTok, nil), http.StatusCreated)
	c2A := decodeRankingStrict[courseJSON](t, f.do(http.MethodPost, "/api/courses", `{"name":"2° A"}`, rankingIP, officerTok, nil), http.StatusCreated)
	c2B := decodeRankingStrict[courseJSON](t, f.do(http.MethodPost, "/api/courses", `{"name":"2° B"}`, rankingIP, officerTok, nil), http.StatusCreated)
	cArch := decodeRankingStrict[courseJSON](t, f.do(http.MethodPost, "/api/courses", `{"name":"3° Z"}`, rankingIP, officerTok, nil), http.StatusCreated)

	st1 := decodeRankingStrict[rankingStageJSON](t, f.do(http.MethodPost, "/api/ranking/stages", `{"name":"Olimpiadas"}`, rankingIP, officerTok, nil), http.StatusCreated)
	st2 := decodeRankingStrict[rankingStageJSON](t, f.do(http.MethodPost, "/api/ranking/stages", `{"name":"Convivencia"}`, rankingIP, officerTok, nil), http.StatusCreated)
	discFutbol := decodeRankingStrict[rankingDisciplineJSON](t, f.do(http.MethodPost, "/api/ranking/stages/"+st1.ID+"/disciplines", `{"name":"Fútbol","description":"7 vs 7"}`, rankingIP, officerTok, nil), http.StatusCreated)
	discSt2 := decodeRankingStrict[rankingDisciplineJSON](t, f.do(http.MethodPost, "/api/ranking/stages/"+st2.ID+"/disciplines", `{"name":"Decoración"}`, rankingIP, officerTok, nil), http.StatusCreated)

	// Input rejections for point entries (f.clk starts at 2026-11-13 12:00 UTC = 2026-11-13 ART).
	wantResponse(t, f.do(http.MethodPost, "/api/ranking/point-entries", fmt.Sprintf(`{"stageId":%q,"courseId":%q,"points":0,"occurredOn":"2026-11-13","reason":"Cero"}`, st1.ID, c1A.ID), rankingIP, officerTok, nil),
		http.StatusUnprocessableEntity, `{"error":"invalid_points"}`)
	wantResponse(t, f.do(http.MethodPost, "/api/ranking/point-entries", fmt.Sprintf(`{"stageId":%q,"courseId":%q,"points":10,"occurredOn":"2026-11-14","reason":"Futuro"}`, st1.ID, c1A.ID), rankingIP, officerTok, nil),
		http.StatusUnprocessableEntity, `{"error":"future_date"}`)
	wantResponse(t, f.do(http.MethodPost, "/api/ranking/point-entries", fmt.Sprintf(`{"stageId":%q,"courseId":%q,"points":10,"occurredOn":"13-11-2026","reason":"Formato"}`, st1.ID, c1A.ID), rankingIP, officerTok, nil),
		http.StatusUnprocessableEntity, `{"error":"invalid_date"}`)
	wantResponse(t, f.do(http.MethodPost, "/api/ranking/point-entries", fmt.Sprintf(`{"stageId":%q,"courseId":%q,"points":10,"occurredOn":"2026-11-13","reason":"   "}`, st1.ID, c1A.ID), rankingIP, officerTok, nil),
		http.StatusUnprocessableEntity, `{"error":"reason_required"}`)
	wantResponse(t, f.do(http.MethodPost, "/api/ranking/point-entries", fmt.Sprintf(`{"stageId":%q,"disciplineId":%q,"courseId":%q,"points":10,"occurredOn":"2026-11-13","reason":"Disciplina ajena"}`, st1.ID, discSt2.ID, c1A.ID), rankingIP, officerTok, nil),
		http.StatusUnprocessableEntity, `{"error":"invalid_ranking_link"}`)
	wantResponse(t, f.do(http.MethodPost, "/api/ranking/point-entries", fmt.Sprintf(`{"stageId":%q,"courseId":%q,"points":10,"occurredOn":"2026-11-13","reason":"Año cruzado"}`, otherYearStage.ID, c1A.ID), rankingIP, officerTok, nil),
		http.StatusUnprocessableEntity, `{"error":"invalid_ranking_link"}`)

	// Record discipline-level, stage-level, negative penalty, and archived course entries.
	record := func(stageID string, discID *string, courseID string, points int, date, reason, detail string) pointEntryJSON {
		f.clk.Advance(time.Second)
		payload := map[string]any{
			"stageId": stageID, "courseId": courseID, "points": points, "occurredOn": date, "reason": reason,
		}
		if discID != nil {
			payload["disciplineId"] = *discID
		}
		if detail != "" {
			payload["detail"] = detail
		}
		b, _ := json.Marshal(payload)
		return decodeRankingStrict[pointEntryJSON](t, f.do(http.MethodPost, "/api/ranking/point-entries", string(b), rankingIP, officerTok, nil), http.StatusCreated)
	}

	e1 := record(st1.ID, &discFutbol.ID, c1A.ID, 60, "2026-11-10", "Campeón fútbol", "Final 3-1")
	e2 := record(st2.ID, nil, c1A.ID, -10, "2026-11-11", "Tarde al armado", "Sanción reglamentaria")
	eBad := record(st1.ID, &discFutbol.ID, c1A.ID, 15, "2026-11-11", "Error de planilla", "")
	_ = e1
	_ = e2

	// Reverse eBad -> +15 negated to -15, leaving 1° A with net 50 points. Double-reversal -> 409; reversing a reversal -> 422.
	f.clk.Advance(time.Second)
	rev := decodeRankingStrict[pointEntryJSON](t, f.do(http.MethodPost, "/api/ranking/point-entries/"+eBad.ID+"/reversal", `{"reason":"Planilla mal cargada","detail":"Se duplicó partido"}`, rankingIP, officerTok, nil), http.StatusCreated)
	if rev.Points != -15 || rev.ReversesEntryID == nil || *rev.ReversesEntryID != eBad.ID || rev.RecordedBy != officerID || rev.RecordedByName != officerName {
		t.Fatalf("reversal entry = %+v", rev)
	}
	wantResponse(t, f.do(http.MethodPost, "/api/ranking/point-entries/"+eBad.ID+"/reversal", `{"reason":"Segunda"}`, rankingIP, officerTok, nil), http.StatusConflict, `{"error":"already_reversed"}`)
	wantResponse(t, f.do(http.MethodPost, "/api/ranking/point-entries/"+rev.ID+"/reversal", `{"reason":"Revertir reversa"}`, rankingIP, officerTok, nil), http.StatusUnprocessableEntity, `{"error":"cannot_reverse_reversal"}`)

	record(st1.ID, &discFutbol.ID, c1B.ID, 50, "2026-11-10", "Segundo puesto y fair play", "")
	record(st2.ID, nil, c2A.ID, -10, "2026-11-12", "Penalización limpieza", "")
	record(st2.ID, nil, c2B.ID, -25, "2026-11-12", "Incumplimiento reglamento", "")
	record(st1.ID, nil, cArch.ID, 999, "2026-11-12", "Puntos antes de archivar", "Debe quedar en historial")

	decodeRankingStrict[courseJSON](t, f.do(http.MethodPost, "/api/courses/"+cArch.ID+"/archive", "", rankingIP, officerTok, nil), http.StatusOK)
	wantResponse(t, f.do(http.MethodPost, "/api/ranking/point-entries", fmt.Sprintf(`{"stageId":%q,"courseId":%q,"points":5,"occurredOn":"2026-11-13","reason":"Archivado"}`, st1.ID, cArch.ID), rankingIP, officerTok, nil),
		http.StatusConflict, `{"error":"course_archived"}`)

	// Authenticated audit ledger exposes recordedBy + recordedByName + reversal linkage & filters.
	allEntries := decodeRankingStrict[pointEntriesListJSON](t, f.do(http.MethodGet, "/api/ranking/point-entries?courseId="+c1A.ID+"&stageId="+st1.ID, "", rankingIP, officerTok, nil), http.StatusOK)
	if len(allEntries.Entries) != 3 || allEntries.Entries[0].ID != rev.ID || allEntries.Entries[1].ReversedByEntryID == nil || *allEntries.Entries[1].ReversedByEntryID != rev.ID {
		t.Fatalf("filtered entries = %+v", allEntries.Entries)
	}
	if allEntries.Entries[0].RecordedBy != officerID || allEntries.Entries[0].RecordedByName != officerName {
		t.Fatalf("audit entry missing recorder identity: %+v", allEntries.Entries[0])
	}

	// Competition ranking 1, 1, 3, 4 with ties and negative scores, excluding archived 3° Z (999 pts).
	lb := decodeRankingStrict[rankingLeaderboardJSON](t, f.do(http.MethodGet, "/api/ranking/leaderboard", "", rankingIP, officerTok, nil), http.StatusOK)
	if len(lb.Standings) != 4 {
		t.Fatalf("standings len = %d, want 4", len(lb.Standings))
	}
	wantRanks := []struct {
		id    string
		rank  int
		total int
	}{
		{c1A.ID, 1, 50},
		{c1B.ID, 1, 50},
		{c2A.ID, 3, -10},
		{c2B.ID, 4, -25},
	}
	for i, w := range wantRanks {
		got := lb.Standings[i]
		if got.Course.ID != w.id || got.Rank != w.rank || got.TotalPoints != w.total {
			t.Fatalf("standing[%d] = (course=%s, rank=%d, total=%d), want (%s, %d, %d)", i, got.Course.ID, got.Rank, got.TotalPoints, w.id, w.rank, w.total)
		}
	}

	// Cross-tenant isolation in public endpoint & 404 on unknown slug.
	other := newFixture(t, ctx)
	_, otherTok, _, _ := other.signInMFA(t, ctx, "officer")
	otherY := decodeSchoolYear(t, other.do(http.MethodPost, "/api/school-years", `{"name":"2026 Otra"}`, rankingIP, otherTok, nil), http.StatusCreated)
	otherC := decodeRankingStrict[courseJSON](t, other.do(http.MethodPost, "/api/courses", `{"name":"Ajeno"}`, rankingIP, otherTok, nil), http.StatusCreated)

	pubRec := f.do(http.MethodGet, "/api/public/schools/comercio-rnk/ranking", "", rankingIP, "", nil)
	pubLB := decodeRankingStrict[publicRankingJSON](t, pubRec, http.StatusOK)
	assertNoPublicRankingPII(t, pubRec.Body.String(), officerEmail, officerName, officerID, minorName, minorDNI, otherC.Name)
	if len(pubLB.Standings) != 4 || pubLB.Standings[0].Rank != 1 || pubLB.Standings[1].Rank != 1 || pubLB.Standings[2].Rank != 3 || pubLB.Standings[3].TotalPoints != -25 {
		t.Fatalf("public standings = %+v", pubLB.Standings)
	}

	// Public breakdown for 1° A checks stage-level + discipline-level entries and zero PII.
	bdRec := f.do(http.MethodGet, "/api/public/schools/comercio-rnk/ranking/courses/"+c1A.ID, "", rankingIP, "", nil)
	bd := decodeRankingStrict[publicCourseBreakdownJSON](t, bdRec, http.StatusOK)
	assertNoPublicRankingPII(t, bdRec.Body.String(), officerEmail, officerName, officerID, minorName, minorDNI)
	if bd.Rank == nil || *bd.Rank != 1 || bd.TotalPoints != 50 || bd.Course.Archived || len(bd.Stages) != 2 {
		t.Fatalf("1A breakdown = %+v", bd)
	}
	if bd.Stages[0].SubtotalPoints != 60 || len(bd.Stages[0].Disciplines) != 1 || len(bd.Stages[0].Disciplines[0].Entries) != 3 {
		t.Fatalf("1A stage[0] breakdown = %+v", bd.Stages[0])
	}
	if bd.Stages[1].SubtotalPoints != -10 || len(bd.Stages[1].StageEntries) != 1 || bd.Stages[1].StageEntries[0].Points != -10 {
		t.Fatalf("1A stage[1] breakdown = %+v", bd.Stages[1])
	}

	// Archived course historical breakdown preserves archived:true, rank:null, and all 999 points without appearing in standings.
	archRec := f.do(http.MethodGet, "/api/public/schools/comercio-rnk/ranking/courses/"+cArch.ID, "", rankingIP, "", nil)
	archBD := decodeRankingStrict[publicCourseBreakdownJSON](t, archRec, http.StatusOK)
	assertNoPublicRankingPII(t, archRec.Body.String(), officerEmail, officerName, officerID, minorName, minorDNI)
	if !archBD.Course.Archived || archBD.Rank != nil || archBD.TotalPoints != 999 {
		t.Fatalf("archived breakdown = %+v, want archived=true rank=nil total=999", archBD)
	}

	wantResponse(t, f.do(http.MethodGet, "/api/public/schools/no-existe/ranking", "", rankingIP, "", nil), http.StatusNotFound, `{"error":"not_found"}`)
	wantResponse(t, f.do(http.MethodGet, "/api/public/schools/comercio-rnk/ranking?schoolYearId="+otherY.ID, "", rankingIP, "", nil), http.StatusNotFound, `{"error":"not_found"}`)
	wantResponse(t, f.do(http.MethodGet, "/api/public/schools/comercio-rnk/ranking/courses/"+otherC.ID, "", rankingIP, "", nil), http.StatusNotFound, `{"error":"not_found"}`)
}

func TestRankingSchoolYearCloseChampionSnapshotAndImmutability(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)
	_, officerTok, _, _ := f.signInMFA(t, ctx, "officer")
	if err := portal.SetSchoolSlug(ctx, tdb.Super, f.tenant, "comercio-close"); err != nil {
		t.Fatal(err)
	}

	// Year 1: tied active champions (40 pts each) + archived course (100 pts) excluded from champion snapshot.
	y2025 := decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years", `{"name":"2025"}`, rankingIP, officerTok, nil), http.StatusCreated)
	c1 := decodeRankingStrict[courseJSON](t, f.do(http.MethodPost, "/api/courses", `{"name":"1° A"}`, rankingIP, officerTok, nil), http.StatusCreated)
	c2 := decodeRankingStrict[courseJSON](t, f.do(http.MethodPost, "/api/courses", `{"name":"1° B"}`, rankingIP, officerTok, nil), http.StatusCreated)
	c3 := decodeRankingStrict[courseJSON](t, f.do(http.MethodPost, "/api/courses", `{"name":"2° A"}`, rankingIP, officerTok, nil), http.StatusCreated)
	cArch := decodeRankingStrict[courseJSON](t, f.do(http.MethodPost, "/api/courses", `{"name":"3° Z"}`, rankingIP, officerTok, nil), http.StatusCreated)

	st := decodeRankingStrict[rankingStageJSON](t, f.do(http.MethodPost, "/api/ranking/stages", `{"name":"General"}`, rankingIP, officerTok, nil), http.StatusCreated)
	disc := decodeRankingStrict[rankingDisciplineJSON](t, f.do(http.MethodPost, "/api/ranking/stages/"+st.ID+"/disciplines", `{"name":"Debate"}`, rankingIP, officerTok, nil), http.StatusCreated)

	e1 := decodeRankingStrict[pointEntryJSON](t, f.do(http.MethodPost, "/api/ranking/point-entries", fmt.Sprintf(`{"stageId":%q,"disciplineId":%q,"courseId":%q,"points":40,"occurredOn":"2026-11-12","reason":"Ganador"}`, st.ID, disc.ID, c1.ID), rankingIP, officerTok, nil), http.StatusCreated)
	decodeRankingStrict[pointEntryJSON](t, f.do(http.MethodPost, "/api/ranking/point-entries", fmt.Sprintf(`{"stageId":%q,"courseId":%q,"points":40,"occurredOn":"2026-11-12","reason":"Empate"}`, st.ID, c2.ID), rankingIP, officerTok, nil), http.StatusCreated)
	decodeRankingStrict[pointEntryJSON](t, f.do(http.MethodPost, "/api/ranking/point-entries", fmt.Sprintf(`{"stageId":%q,"courseId":%q,"points":10,"occurredOn":"2026-11-12","reason":"Tercero"}`, st.ID, c3.ID), rankingIP, officerTok, nil), http.StatusCreated)
	decodeRankingStrict[pointEntryJSON](t, f.do(http.MethodPost, "/api/ranking/point-entries", fmt.Sprintf(`{"stageId":%q,"courseId":%q,"points":100,"occurredOn":"2026-11-12","reason":"Antes de archivar"}`, st.ID, cArch.ID), rankingIP, officerTok, nil), http.StatusCreated)
	decodeRankingStrict[courseJSON](t, f.do(http.MethodPost, "/api/courses/"+cArch.ID+"/archive", "", rankingIP, officerTok, nil), http.StatusOK)

	closed2025 := decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years/"+y2025.ID+"/close", "", rankingIP, officerTok, nil), http.StatusOK)
	wantChamps := []string{c1.ID, c2.ID}
	slices.Sort(wantChamps)
	gotChamps := slices.Clone(closed2025.ChampionCourseIDs)
	slices.Sort(gotChamps)
	if !slices.Equal(gotChamps, wantChamps) {
		t.Fatalf("championCourseIds = %v, want tied active champions %v", gotChamps, wantChamps)
	}

	// All 11 write endpoints return 409 school_year_closed for closed 2025 and mutate nothing.
	closedWrites := []struct {
		name, method, path, body string
	}{
		{"create course", http.MethodPost, "/api/courses", fmt.Sprintf(`{"schoolYearId":%q,"name":"Extra"}`, y2025.ID)},
		{"update course", http.MethodPatch, "/api/courses/" + c1.ID, `{"name":"Renombrado"}`},
		{"archive course", http.MethodPost, "/api/courses/" + c1.ID + "/archive", ""},
		{"unarchive course", http.MethodPost, "/api/courses/" + cArch.ID + "/unarchive", ""},
		{"create stage", http.MethodPost, "/api/ranking/stages", fmt.Sprintf(`{"schoolYearId":%q,"name":"Extra"}`, y2025.ID)},
		{"update stage", http.MethodPatch, "/api/ranking/stages/" + st.ID, `{"name":"Renombrada"}`},
		{"reorder stages", http.MethodPost, "/api/ranking/stages/reorder", fmt.Sprintf(`{"schoolYearId":%q,"stageIds":[%q]}`, y2025.ID, st.ID)},
		{"create discipline", http.MethodPost, "/api/ranking/stages/" + st.ID + "/disciplines", `{"name":"Extra"}`},
		{"update discipline", http.MethodPatch, "/api/ranking/disciplines/" + disc.ID, `{"name":"Renombrada"}`},
		{"record points", http.MethodPost, "/api/ranking/point-entries", fmt.Sprintf(`{"schoolYearId":%q,"stageId":%q,"courseId":%q,"points":5,"occurredOn":"2026-11-12","reason":"Tardío"}`, y2025.ID, st.ID, c3.ID)},
		{"reverse points", http.MethodPost, "/api/ranking/point-entries/" + e1.ID + "/reversal", `{"reason":"Tardío"}`},
	}
	for _, tc := range closedWrites {
		t.Run(tc.name, func(t *testing.T) {
			wantResponse(t, f.do(tc.method, tc.path, tc.body, rankingIP, officerTok, nil), http.StatusConflict, `{"error":"school_year_closed"}`)
		})
	}

	// Closed 2025 stays readable publicly with isChampion=true on tied winners.
	pub2025 := decodeRankingStrict[publicRankingJSON](t, f.do(http.MethodGet, "/api/public/schools/comercio-close/ranking?schoolYearId="+y2025.ID, "", rankingIP, "", nil), http.StatusOK)
	if len(pub2025.Standings) != 3 || !pub2025.Standings[0].IsChampion || !pub2025.Standings[1].IsChampion || pub2025.Standings[2].IsChampion {
		t.Fatalf("closed 2025 standings champions = %+v", pub2025.Standings)
	}

	// Year 2: top score is negative (-5 vs -20) -> -5 course is frozen as champion (R4).
	y2026 := decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years", `{"name":"2026"}`, rankingIP, officerTok, nil), http.StatusCreated)
	n1 := decodeRankingStrict[courseJSON](t, f.do(http.MethodPost, "/api/courses", `{"name":"1° N"}`, rankingIP, officerTok, nil), http.StatusCreated)
	n2 := decodeRankingStrict[courseJSON](t, f.do(http.MethodPost, "/api/courses", `{"name":"2° N"}`, rankingIP, officerTok, nil), http.StatusCreated)
	st26 := decodeRankingStrict[rankingStageJSON](t, f.do(http.MethodPost, "/api/ranking/stages", `{"name":"Única"}`, rankingIP, officerTok, nil), http.StatusCreated)
	decodeRankingStrict[pointEntryJSON](t, f.do(http.MethodPost, "/api/ranking/point-entries", fmt.Sprintf(`{"stageId":%q,"courseId":%q,"points":-5,"occurredOn":"2026-11-12","reason":"Sanción menor"}`, st26.ID, n1.ID), rankingIP, officerTok, nil), http.StatusCreated)
	decodeRankingStrict[pointEntryJSON](t, f.do(http.MethodPost, "/api/ranking/point-entries", fmt.Sprintf(`{"stageId":%q,"courseId":%q,"points":-20,"occurredOn":"2026-11-12","reason":"Sanción mayor"}`, st26.ID, n2.ID), rankingIP, officerTok, nil), http.StatusCreated)

	closed2026 := decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years/"+y2026.ID+"/close", "", rankingIP, officerTok, nil), http.StatusOK)
	if !slices.Equal(closed2026.ChampionCourseIDs, []string{n1.ID}) {
		t.Fatalf("negative top-score championCourseIds = %v, want [%s]", closed2026.ChampionCourseIDs, n1.ID)
	}
	pub2025Check := decodeRankingStrict[publicCourseBreakdownJSON](t, f.do(http.MethodGet, "/api/public/schools/comercio-close/ranking/courses/"+c1.ID, "", rankingIP, "", nil), http.StatusOK)
	if !pub2025Check.IsChampion || pub2025Check.TotalPoints != 40 {
		t.Fatalf("2025 champion breakdown after opening 2026 = %+v", pub2025Check)
	}
}
