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

const schedulesIP = "198.51.100.191"

type scheduleCourseSummaryJSON struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Color    *string `json:"color"`
	Badge    *string `json:"badge"`
	Archived bool    `json:"archived"`
}

type scheduleBlockJSON struct {
	ID              string                      `json:"id"`
	EventID         string                      `json:"eventId"`
	SchoolYearID    string                      `json:"schoolYearId"`
	Day             string                      `json:"day"`
	StartTime       string                      `json:"startTime"`
	EndTime         *string                     `json:"endTime"`
	Shift           *string                     `json:"shift"`
	Title           string                      `json:"title"`
	StageID         *string                     `json:"stageId"`
	StageName       *string                     `json:"stageName"`
	DisciplineID    *string                     `json:"disciplineId"`
	DisciplineName  *string                     `json:"disciplineName"`
	ParticipantMode string                      `json:"participantMode"`
	Courses         []scheduleCourseSummaryJSON `json:"courses"`
	Space           string                      `json:"space"`
	Status          string                      `json:"status"`
	PointsAtStake   *int                        `json:"pointsAtStake"`
	StatusNote      *string                     `json:"statusNote"`
	CreatedAt       time.Time                   `json:"createdAt"`
	UpdatedAt       time.Time                   `json:"updatedAt"`
}

type eventScheduleJSON struct {
	Event     calendarEventJSON   `json:"event"`
	Blocks    []scheduleBlockJSON `json:"blocks"`
	CanManage bool                `json:"canManage"`
}

type scheduleSpacesJSON struct {
	Spaces []string `json:"spaces"`
}

type publicScheduleBlockJSON struct {
	ID              string                      `json:"id"`
	Day             string                      `json:"day"`
	StartTime       string                      `json:"startTime"`
	EndTime         *string                     `json:"endTime"`
	Shift           *string                     `json:"shift"`
	Title           string                      `json:"title"`
	StageID         *string                     `json:"stageId"`
	StageName       *string                     `json:"stageName"`
	DisciplineID    *string                     `json:"disciplineId"`
	DisciplineName  *string                     `json:"disciplineName"`
	ParticipantMode string                      `json:"participantMode"`
	Courses         []scheduleCourseSummaryJSON `json:"courses"`
	Space           string                      `json:"space"`
	Status          string                      `json:"status"`
	PointsAtStake   *int                        `json:"pointsAtStake"`
	StatusNote      *string                     `json:"statusNote"`
}

type publicEventScheduleJSON struct {
	Event  publicEventJSON           `json:"event"`
	Blocks []publicScheduleBlockJSON `json:"blocks"`
}

func decodeScheduleStrict[T any](t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) T {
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

func assertNoPublicSchedulePII(t *testing.T, raw string, forbiddenSubstrings ...string) {
	t.Helper()
	var parsed any
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		t.Fatalf("unmarshal public schedule JSON: %v", err)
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
					t.Fatalf("public schedule JSON exposed PII key %q at %s: %s", k, path, raw)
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
			t.Fatalf("public schedule JSON leaked %q: %s", needle, raw)
		}
	}
}

func TestSchedulesOpenAPIContract(t *testing.T) {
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
		"/events/{id}/schedule",
		"/events/{id}/schedule/blocks",
		"/events/{id}/schedule/blocks/{blockId}",
		"/schedule-spaces",
		"/public/schools/{slug}/events/{eventId}/schedule",
	}
	for _, p := range requiredPaths {
		if _, ok := paths[p]; !ok {
			t.Fatalf("missing path %q in openapi.yaml", p)
		}
	}

	pubPath := "/public/schools/{slug}/events/{eventId}/schedule"
	getOp := obj(obj(paths[pubPath], pubPath)["get"], pubPath+".get")
	responses := obj(getOp["responses"], pubPath+".responses")
	ref := fmt.Sprint(obj(obj(obj(obj(responses["404"], pubPath+".404")["content"], "content")["application/json"], "json")["schema"], "schema")["$ref"])
	if ref != "#/components/schemas/NotFoundError" {
		t.Fatalf("%s 404 schema $ref = %q, want #/components/schemas/NotFoundError", pubPath, ref)
	}

	schemas := obj(obj(spec["components"], "components")["schemas"], "schemas")
	for _, name := range []string{
		"SetEventScheduleRequest",
		"CreateScheduleBlockRequest",
		"UpdateScheduleBlockRequest",
		"ScheduleBlock",
		"EventScheduleResponse",
		"ScheduleSpacesResponse",
		"PublicScheduleBlock",
		"PublicEventScheduleResponse",
	} {
		s := obj(schemas[name], name)
		if ap, ok := s["additionalProperties"].(bool); !ok || ap {
			t.Fatalf("%s.additionalProperties = %v, want false", name, s["additionalProperties"])
		}
	}
}

func TestSchedulesLifecycleRescheduleSpacesAndPublicPortal(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)

	const (
		minorName    = "Sofía Menor"
		minorDNI     = "48999111"
		officerEmail = "delegado-sch@example.com"
	)
	_, studentTok := f.signIn(t, ctx, "student")
	_, officerNoMFATok := f.signIn(t, ctx, "officer")
	_, adminTok, _, _ := f.signInMFA(t, ctx, "school_admin")
	_, veedorTok, _, _ := f.signInMFA(t, ctx, "veedor")
	f.seedUser(t, ctx, officerEmail, "officer")
	offLogin := f.loginOK(t, officerEmail)
	secret := f.enroll(t, offLogin)
	officerTok, _ := f.confirm(t, offLogin, secret)

	if _, err := tdb.Super.Exec(ctx,
		`INSERT INTO roster_members (tenant_id, full_name, document_number) VALUES ($1, $2, $3)`,
		f.tenant, minorName, minorDNI); err != nil {
		t.Fatal(err)
	}
	if err := portal.SetSchoolSlug(ctx, tdb.Super, f.tenant, "normal-sch"); err != nil {
		t.Fatal(err)
	}

	// Active School year + Courses (2 active, 1 archived) + Stage/Discipline + Events (draft, published, cancelled).
	sy := decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years", `{"name":"2026"}`, schedulesIP, officerTok, nil), http.StatusCreated)
	c5A := decodeRankingStrict[courseJSON](t, f.do(http.MethodPost, "/api/courses", `{"name":"5° A","color":"#1b4332","badge":"5A"}`, schedulesIP, adminTok, nil), http.StatusCreated)
	c5B := decodeRankingStrict[courseJSON](t, f.do(http.MethodPost, "/api/courses", `{"name":"5° B"}`, schedulesIP, adminTok, nil), http.StatusCreated)
	cArch := decodeRankingStrict[courseJSON](t, f.do(http.MethodPost, "/api/courses", `{"name":"6° Z"}`, schedulesIP, adminTok, nil), http.StatusCreated)
	decodeRankingStrict[courseJSON](t, f.do(http.MethodPost, "/api/courses/"+cArch.ID+"/archive", "", schedulesIP, adminTok, nil), http.StatusOK)

	st := decodeRankingStrict[rankingStageJSON](t, f.do(http.MethodPost, "/api/ranking/stages", `{"name":"Semana Estudiantil"}`, schedulesIP, officerTok, nil), http.StatusCreated)
	disc := decodeRankingStrict[rankingDisciplineJSON](t, f.do(http.MethodPost, "/api/ranking/stages/"+st.ID+"/disciplines", `{"name":"Vóley mixto"}`, schedulesIP, officerTok, nil), http.StatusCreated)

	evDraft := decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events", `{"title":"Semana del Estudiante","startsOn":"2026-09-21","endsOn":"2026-09-25","category":"deportiva","awardsPoints":true}`, schedulesIP, officerTok, nil), http.StatusCreated)
	evCancelled := decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events", `{"title":"Kermesse","startsOn":"2026-10-01","endsOn":"2026-10-01","category":"recreativa"}`, schedulesIP, officerTok, nil), http.StatusCreated)
	decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events/"+evCancelled.ID+"/publish", "", schedulesIP, officerTok, nil), http.StatusOK)
	evCancelled = decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events/"+evCancelled.ID+"/cancel", `{"cancellationReason":"Lluvia"}`, schedulesIP, officerTok, nil), http.StatusOK)

	// Role/MFA matrix on schedule toggle & blocks.
	wantResponse(t, f.do(http.MethodGet, "/api/events/"+evDraft.ID+"/schedule", "", schedulesIP, studentTok, nil), http.StatusForbidden, forbiddenBody)
	wantResponse(t, f.do(http.MethodPatch, "/api/events/"+evDraft.ID+"/schedule", `{"scheduleEnabled":true}`, schedulesIP, officerNoMFATok, nil), http.StatusForbidden, mfaBody)
	wantResponse(t, f.do(http.MethodPatch, "/api/events/"+evDraft.ID+"/schedule", `{"scheduleEnabled":true}`, schedulesIP, adminTok, nil), http.StatusForbidden, forbiddenBody)
	wantResponse(t, f.do(http.MethodPatch, "/api/events/"+evDraft.ID+"/schedule", `{"scheduleEnabled":true}`, schedulesIP, veedorTok, nil), http.StatusForbidden, forbiddenBody)

	veedorRead := decodeScheduleStrict[eventScheduleJSON](t, f.do(http.MethodGet, "/api/events/"+evDraft.ID+"/schedule", "", schedulesIP, veedorTok, nil), http.StatusOK)
	if veedorRead.CanManage || len(veedorRead.Blocks) != 0 {
		t.Fatalf("veedor schedule read = %+v", veedorRead)
	}

	// Creating a block while scheduleEnabled=false fails 409 schedule_disabled.
	wantResponse(t, f.do(http.MethodPost, "/api/events/"+evDraft.ID+"/schedule/blocks", fmt.Sprintf(`{"day":"2026-09-21","startTime":"09:00","title":"Sin habilitar","participantMode":"all"}`), schedulesIP, officerTok, nil),
		http.StatusConflict, `{"error":"schedule_disabled"}`)

	// R2: Enable schedule on draft AND cancelled Events.
	evDraft = decodeCalendarEvent(t, f.do(http.MethodPatch, "/api/events/"+evDraft.ID+"/schedule", `{"scheduleEnabled":true}`, schedulesIP, officerTok, nil), http.StatusOK)
	if !evDraft.ScheduleEnabled {
		t.Fatalf("expected scheduleEnabled=true on draft event")
	}
	evCancelled = decodeCalendarEvent(t, f.do(http.MethodPatch, "/api/events/"+evCancelled.ID+"/schedule", `{"scheduleEnabled":true}`, schedulesIP, officerTok, nil), http.StatusOK)
	if !evCancelled.ScheduleEnabled {
		t.Fatalf("expected scheduleEnabled=true on cancelled event")
	}

	// Public endpoint answers 404 for draft events even when scheduleEnabled=true.
	wantResponse(t, f.do(http.MethodGet, "/api/public/schools/normal-sch/events/"+evDraft.ID+"/schedule", "", schedulesIP, "", nil), http.StatusNotFound, `{"error":"not_found"}`)

	// Create validation errors: out-of-range day, empty courses on mode="courses", archived course.
	wantResponse(t, f.do(http.MethodPost, "/api/events/"+evDraft.ID+"/schedule/blocks", `{"day":"2026-09-20","startTime":"09:00","title":"Fuera de rango","participantMode":"all"}`, schedulesIP, officerTok, nil),
		http.StatusUnprocessableEntity, `{"error":"day_out_of_event_range"}`)
	wantResponse(t, f.do(http.MethodPost, "/api/events/"+evDraft.ID+"/schedule/blocks", `{"day":"2026-09-21","startTime":"09:00","title":"Vacío","participantMode":"courses","courseIds":[]}`, schedulesIP, officerTok, nil),
		http.StatusUnprocessableEntity, `{"error":"invalid_participants"}`)
	wantResponse(t, f.do(http.MethodPost, "/api/events/"+evDraft.ID+"/schedule/blocks", fmt.Sprintf(`{"day":"2026-09-21","startTime":"09:00","title":"Archivado","participantMode":"courses","courseIds":[%q]}`, cArch.ID), schedulesIP, officerTok, nil),
		http.StatusConflict, `{"error":"course_archived"}`)

	// Create 1v1 matchup block & "all" block.
	bMatch := decodeScheduleStrict[scheduleBlockJSON](t, f.do(http.MethodPost, "/api/events/"+evDraft.ID+"/schedule/blocks", fmt.Sprintf(`{
		"day":"2026-09-22",
		"startTime":"10:00",
		"endTime":"11:00",
		"shift":"morning",
		"title":"Semifinal Vóley",
		"stageId":%q,
		"disciplineId":%q,
		"participantMode":"courses",
		"courseIds":[%q,%q],
		"space":" Patio Central ",
		"pointsAtStake":15
	}`, st.ID, disc.ID, c5A.ID, c5B.ID), schedulesIP, officerTok, nil), http.StatusCreated)
	if bMatch.Space != "Patio Central" || bMatch.Status != "scheduled" || len(bMatch.Courses) != 2 || bMatch.PointsAtStake == nil || *bMatch.PointsAtStake != 15 {
		t.Fatalf("created 1v1 block = %+v", bMatch)
	}

	bAll := decodeScheduleStrict[scheduleBlockJSON](t, f.do(http.MethodPost, "/api/events/"+evDraft.ID+"/schedule/blocks", `{
		"day":"2026-09-21",
		"startTime":"14:30",
		"shift":"afternoon",
		"title":"Acto apertura",
		"participantMode":"all",
		"space":"Salón de Actos"
	}`, schedulesIP, officerTok, nil), http.StatusCreated)
	if bAll.ParticipantMode != "all" || len(bAll.Courses) != 0 {
		t.Fatalf("created all-courses block = %+v", bAll)
	}

	// R3: Quick in-place reschedule PATCH + statusNote in a single request, and explicit null clear.
	bRescheduled := decodeScheduleStrict[scheduleBlockJSON](t, f.do(http.MethodPatch, "/api/events/"+evDraft.ID+"/schedule/blocks/"+bMatch.ID, `{
		"status":"rescheduled",
		"day":"2026-09-23",
		"startTime":"15:00",
		"endTime":null,
		"shift":"afternoon",
		"space":"SUM Cubierto",
		"statusNote":"Movido al salón por lluvia"
	}`, schedulesIP, officerTok, nil), http.StatusOK)
	if bRescheduled.Status != "rescheduled" || bRescheduled.Day != "2026-09-23" || bRescheduled.StartTime != "15:00" || bRescheduled.EndTime != nil || bRescheduled.Shift == nil || *bRescheduled.Shift != "afternoon" || bRescheduled.Space != "SUM Cubierto" || bRescheduled.StatusNote == nil || *bRescheduled.StatusNote != "Movido al salón por lluvia" {
		t.Fatalf("rescheduled block = %+v", bRescheduled)
	}

	// Transition block to finished & test DELETE.
	bFinished := decodeScheduleStrict[scheduleBlockJSON](t, f.do(http.MethodPatch, "/api/events/"+evDraft.ID+"/schedule/blocks/"+bRescheduled.ID, `{"status":"finished"}`, schedulesIP, officerTok, nil), http.StatusOK)
	if bFinished.Status != "finished" || bFinished.StatusNote == nil {
		t.Fatalf("finished block lost note or status: %+v", bFinished)
	}

	bTemp := decodeScheduleStrict[scheduleBlockJSON](t, f.do(http.MethodPost, "/api/events/"+evDraft.ID+"/schedule/blocks", `{"day":"2026-09-24","startTime":"08:00","title":"Temporal","participantMode":"all","space":"Patio Temporal"}`, schedulesIP, officerTok, nil), http.StatusCreated)
	wantResponse(t, f.do(http.MethodDelete, "/api/events/"+evDraft.ID+"/schedule/blocks/"+bTemp.ID, "", schedulesIP, officerTok, nil), http.StatusNoContent, "")

	// R3: Space autocomplete strictly scoped to current tenant (tenant B's space never leaks into tenant A).
	other := newFixture(t, ctx)
	_, otherTok, _, _ := other.signInMFA(t, ctx, "officer")
	decodeSchoolYear(t, other.do(http.MethodPost, "/api/school-years", `{"name":"2026 Otra"}`, schedulesIP, otherTok, nil), http.StatusCreated)
	otherEv := decodeCalendarEvent(t, other.do(http.MethodPost, "/api/events", `{"title":"Otro","startsOn":"2026-09-21","endsOn":"2026-09-22","category":"deportiva","scheduleEnabled":true}`, schedulesIP, otherTok, nil), http.StatusCreated)
	decodeScheduleStrict[scheduleBlockJSON](t, other.do(http.MethodPost, "/api/events/"+otherEv.ID+"/schedule/blocks", `{"day":"2026-09-21","startTime":"09:00","title":"Privado B","participantMode":"all","space":"Cancha Secreta Escuela B"}`, schedulesIP, otherTok, nil), http.StatusCreated)

	spacesAll := decodeScheduleStrict[scheduleSpacesJSON](t, f.do(http.MethodGet, "/api/schedule-spaces", "", schedulesIP, adminTok, nil), http.StatusOK)
	if !slices.Contains(spacesAll.Spaces, "SUM Cubierto") || !slices.Contains(spacesAll.Spaces, "Salón de Actos") || slices.Contains(spacesAll.Spaces, "Cancha Secreta Escuela B") {
		t.Fatalf("unexpected spaces = %+v", spacesAll.Spaces)
	}
	spacesQ := decodeScheduleStrict[scheduleSpacesJSON](t, f.do(http.MethodGet, "/api/schedule-spaces?q=cubier", "", schedulesIP, adminTok, nil), http.StatusOK)
	if !slices.Equal(spacesQ.Spaces, []string{"SUM Cubierto"}) {
		t.Fatalf("filtered spaces = %+v, want [SUM Cubierto]", spacesQ.Spaces)
	}

	// Publish evDraft -> Public endpoint becomes readable without auth, supports day/shift filters, zero PII.
	decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events/"+evDraft.ID+"/publish", "", schedulesIP, officerTok, nil), http.StatusOK)

	recPub := f.do(http.MethodGet, "/api/public/schools/normal-sch/events/"+evDraft.ID+"/schedule", "", schedulesIP, "", nil)
	pub := decodeScheduleStrict[publicEventScheduleJSON](t, recPub, http.StatusOK)
	if pub.Event.ID != evDraft.ID || len(pub.Blocks) != 2 {
		t.Fatalf("public schedule = %+v", pub)
	}
	if pub.Blocks[0].ID != bAll.ID || pub.Blocks[1].ID != bFinished.ID {
		t.Fatalf("public ordering expected day/time asc (bAll first, bFinished second): %+v", pub.Blocks)
	}
	if pub.Blocks[1].StageID == nil || *pub.Blocks[1].StageID != st.ID || pub.Blocks[1].DisciplineID == nil || *pub.Blocks[1].DisciplineID != disc.ID {
		t.Fatalf("public block missing ranking link metadata: %+v", pub.Blocks[1])
	}
	assertNoPublicSchedulePII(t, recPub.Body.String(), minorName, minorDNI, officerEmail, "Cancha Secreta Escuela B")

	// Day and shift filtering + invalid query params.
	pubFiltered := decodeScheduleStrict[publicEventScheduleJSON](t, f.do(http.MethodGet, "/api/public/schools/normal-sch/events/"+evDraft.ID+"/schedule?day=2026-09-23&shift=afternoon", "", schedulesIP, "", nil), http.StatusOK)
	if len(pubFiltered.Blocks) != 1 || pubFiltered.Blocks[0].ID != bFinished.ID {
		t.Fatalf("filtered public blocks = %+v", pubFiltered.Blocks)
	}
	wantResponse(t, f.do(http.MethodGet, "/api/public/schools/normal-sch/events/"+evDraft.ID+"/schedule?shift=evening", "", schedulesIP, "", nil), http.StatusUnprocessableEntity, `{"error":"invalid_shift"}`)
	wantResponse(t, f.do(http.MethodGet, "/api/public/schools/normal-sch/events/"+evDraft.ID+"/schedule?day=bad", "", schedulesIP, "", nil), http.StatusUnprocessableEntity, `{"error":"invalid_date"}`)

	// Cross-tenant / disabled / unknown event -> 404.
	wantResponse(t, f.do(http.MethodGet, "/api/public/schools/normal-sch/events/"+otherEv.ID+"/schedule", "", schedulesIP, "", nil), http.StatusNotFound, `{"error":"not_found"}`)
	decodeCalendarEvent(t, f.do(http.MethodPatch, "/api/events/"+evCancelled.ID+"/schedule", `{"scheduleEnabled":false}`, schedulesIP, officerTok, nil), http.StatusOK)
	wantResponse(t, f.do(http.MethodGet, "/api/public/schools/normal-sch/events/"+evCancelled.ID+"/schedule", "", schedulesIP, "", nil), http.StatusNotFound, `{"error":"not_found"}`)

	// R4: Closing School year rejects all schedule writes with 409 school_year_closed while keeping reads open.
	decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years/"+sy.ID+"/close", "", schedulesIP, officerTok, nil), http.StatusOK)
	wantResponse(t, f.do(http.MethodPatch, "/api/events/"+evDraft.ID+"/schedule", `{"scheduleEnabled":false}`, schedulesIP, officerTok, nil), http.StatusConflict, `{"error":"school_year_closed"}`)
	wantResponse(t, f.do(http.MethodPost, "/api/events/"+evDraft.ID+"/schedule/blocks", `{"day":"2026-09-21","startTime":"09:00","title":"Tardío","participantMode":"all"}`, schedulesIP, officerTok, nil), http.StatusConflict, `{"error":"school_year_closed"}`)
	wantResponse(t, f.do(http.MethodPatch, "/api/events/"+evDraft.ID+"/schedule/blocks/"+bAll.ID, `{"status":"finished"}`, schedulesIP, officerTok, nil), http.StatusConflict, `{"error":"school_year_closed"}`)
	wantResponse(t, f.do(http.MethodDelete, "/api/events/"+evDraft.ID+"/schedule/blocks/"+bAll.ID, "", schedulesIP, officerTok, nil), http.StatusConflict, `{"error":"school_year_closed"}`)

	pubClosed := decodeScheduleStrict[publicEventScheduleJSON](t, f.do(http.MethodGet, "/api/public/schools/normal-sch/events/"+evDraft.ID+"/schedule", "", schedulesIP, "", nil), http.StatusOK)
	if len(pubClosed.Blocks) != 2 {
		t.Fatalf("closed school year public blocks = %d, want 2", len(pubClosed.Blocks))
	}
}

func TestSchedulesHeadlessFallbackAndOutgoingBoardAuth(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)

	const (
		adminEmail   = "directora-schfb@example.com"
		officerEmail = "presidente-schfb@example.com"
	)
	f.seedUser(t, ctx, adminEmail, "school_admin")
	adminLogin := f.loginOK(t, adminEmail)
	adminSecret := f.enroll(t, adminLogin)
	adminTok, _ := f.confirm(t, adminLogin, adminSecret)

	// R4: Headless center (zero officers) -> school_admin manages schedule toggle and blocks.
	decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years", `{"name":"2026"}`, schedulesIP, adminTok, nil), http.StatusCreated)
	ev := decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events", `{"title":"Aniversario","startsOn":"2026-06-15","endsOn":"2026-06-15","category":"institucional"}`, schedulesIP, adminTok, nil), http.StatusCreated)
	ev = decodeCalendarEvent(t, f.do(http.MethodPatch, "/api/events/"+ev.ID+"/schedule", `{"scheduleEnabled":true}`, schedulesIP, adminTok, nil), http.StatusOK)
	b := decodeScheduleStrict[scheduleBlockJSON](t, f.do(http.MethodPost, "/api/events/"+ev.ID+"/schedule/blocks", `{"day":"2026-06-15","startTime":"10:00","title":"Acto","participantMode":"all"}`, schedulesIP, adminTok, nil), http.StatusCreated)

	// Once an officer joins, school_admin loses Student life authority.
	f.seedUser(t, ctx, officerEmail, "officer")
	offLogin := f.loginOK(t, officerEmail)
	offSecret := f.enroll(t, offLogin)
	_, _ = f.confirm(t, offLogin, offSecret)
	wantResponse(t, f.do(http.MethodPatch, "/api/events/"+ev.ID+"/schedule/blocks/"+b.ID, `{"status":"in_progress"}`, schedulesIP, adminTok, nil), http.StatusForbidden, forbiddenBody)
}

func TestSchedulesHandoverAfterElectionCloses(t *testing.T) {
	ctx := integration(t)
	v := handoverSchool(t, ctx, []string{"Presidente"})
	incoming := v.voter(t, ctx, "Candidate Schedule", "30999011")
	seedCandidates(t, ctx, v.tenant, v.electionID, v.blue, incoming.member)
	seedBallots(t, ctx, v.tenant, v.electionID, v.blue, 1)

	decodeSchoolYear(t, v.do(http.MethodPost, "/api/school-years", `{"name":"2025"}`, schedulesIP, v.presidente, nil), http.StatusCreated)
	ev := decodeCalendarEvent(t, v.do(http.MethodPost, "/api/events", `{"title":"Semana Estudiantil","startsOn":"2025-09-21","endsOn":"2025-09-25","category":"deportiva"}`, schedulesIP, v.presidente, nil), http.StatusCreated)
	ev = decodeCalendarEvent(t, v.do(http.MethodPatch, "/api/events/"+ev.ID+"/schedule", `{"scheduleEnabled":true}`, schedulesIP, v.presidente, nil), http.StatusOK)
	b := decodeScheduleStrict[scheduleBlockJSON](t, v.do(http.MethodPost, "/api/events/"+ev.ID+"/schedule/blocks", `{"day":"2025-09-21","startTime":"10:00","title":"Apertura","participantMode":"all"}`, schedulesIP, v.presidente, nil), http.StatusCreated)

	// ADR 0007: Outgoing Officers & school_admin lose authority once voting ends, and blocked writes never publish.
	v.clk.t = vEnd
	for _, tc := range []struct{ name, token string }{
		{"outgoing position officer", v.presidente},
		{"outgoing legacy officer", v.officer},
		{"school admin when winning board exists", v.admin},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantResponse(t, v.do(http.MethodPatch, "/api/events/"+ev.ID+"/schedule", `{"scheduleEnabled":false}`, schedulesIP, tc.token, nil), http.StatusForbidden, forbiddenBody)
			wantResponse(t, v.do(http.MethodPatch, "/api/events/"+ev.ID+"/schedule/blocks/"+b.ID, `{"status":"in_progress"}`, schedulesIP, tc.token, nil), http.StatusForbidden, forbiddenBody)
		})
	}
	if published, _, _ := publication(t, ctx, v.electionID); published {
		t.Fatal("refused schedule writes must not publish the election")
	}

	incomingTok := v.rosterLogin(t, ctx, incoming.member)
	wantResponse(t, v.do(http.MethodPatch, "/api/events/"+ev.ID+"/schedule/blocks/"+b.ID, `{"status":"finished"}`, schedulesIP, incomingTok, nil), http.StatusForbidden, mfaBody)
	if published, _, _ := publication(t, ctx, v.electionID); published {
		t.Fatal("mfa refusal must not publish the election")
	}

	incomingTok, _ = v.confirm(t, incomingTok, v.enroll(t, incomingTok))
	bIncoming := decodeScheduleStrict[scheduleBlockJSON](t, v.do(http.MethodPatch, "/api/events/"+ev.ID+"/schedule/blocks/"+b.ID, `{"status":"finished"}`, schedulesIP, incomingTok, nil), http.StatusOK)
	if bIncoming.Status != "finished" {
		t.Fatalf("incoming officer status = %q, want finished", bIncoming.Status)
	}
	if published, winner, ended := publication(t, ctx, v.electionID); !published || winner != v.blue || !ended {
		t.Fatalf("publication = (%v, %q, %v), want (true, %q, true)", published, winner, ended, v.blue)
	}
}
