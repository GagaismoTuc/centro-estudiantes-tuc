package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	yaml "go.yaml.in/yaml/v3"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal"
)

const eventsIP = "198.51.100.186"

type calendarEventJSON struct {
	ID                 string    `json:"id"`
	SchoolYearID       string    `json:"schoolYearId"`
	Title              string    `json:"title"`
	StartsOn           string    `json:"startsOn"`
	EndsOn             string    `json:"endsOn"`
	StartTime          *string   `json:"startTime"`
	EndTime            *string   `json:"endTime"`
	Location           *string   `json:"location"`
	Description        *string   `json:"description"`
	Category           string    `json:"category"`
	AwardsPoints       bool      `json:"awardsPoints"`
	Status             string    `json:"status"`
	CancellationReason *string   `json:"cancellationReason"`
	ScheduleEnabled    bool      `json:"scheduleEnabled"`
	Featured           bool      `json:"featured"`
	Sport              *string   `json:"sport"`
	HasBudget          bool      `json:"hasBudget"`
	BudgetID           *string   `json:"budgetId"`
	StageID            *string   `json:"stageId"`
	CreatedAt          time.Time `json:"createdAt"`
	UpdatedAt          time.Time `json:"updatedAt"`
}

type calendarEventsListJSON struct {
	SchoolYearID *string             `json:"schoolYearId"`
	Events       []calendarEventJSON `json:"events"`
	CanManage    bool                `json:"canManage"`
}

type publicEventJSON struct {
	ID                 string  `json:"id"`
	SchoolYearID       string  `json:"schoolYearId"`
	Title              string  `json:"title"`
	StartsOn           string  `json:"startsOn"`
	EndsOn             string  `json:"endsOn"`
	StartTime          *string `json:"startTime"`
	EndTime            *string `json:"endTime"`
	Location           *string `json:"location"`
	Description        *string `json:"description"`
	Category           string  `json:"category"`
	AwardsPoints       bool    `json:"awardsPoints"`
	Status             string  `json:"status"`
	CancellationReason *string `json:"cancellationReason"`
	HasSchedule        bool    `json:"hasSchedule"`
	StageID            *string `json:"stageId"`
}

type publicEventsListJSON struct {
	SchoolYearID *string           `json:"schoolYearId"`
	Events       []publicEventJSON `json:"events"`
}

func decodeCalendarEvent(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) calendarEventJSON {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d (body %s)", rec.Code, wantStatus, rec.Body)
	}
	var out calendarEventJSON
	dec := json.NewDecoder(rec.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		t.Fatalf("decode event: %v (body %s)", err, rec.Body)
	}
	return out
}

func decodeCalendarEventsList(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) calendarEventsListJSON {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d (body %s)", rec.Code, wantStatus, rec.Body)
	}
	var out calendarEventsListJSON
	dec := json.NewDecoder(rec.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		t.Fatalf("decode events list: %v (body %s)", err, rec.Body)
	}
	return out
}

func decodePublicEventsList(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) publicEventsListJSON {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d (body %s)", rec.Code, wantStatus, rec.Body)
	}
	var out publicEventsListJSON
	dec := json.NewDecoder(rec.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		t.Fatalf("decode public events list: %v (body %s)", err, rec.Body)
	}
	return out
}

func eventsCount(t *testing.T, ctx context.Context, tenant string) int {
	t.Helper()
	var n int
	if err := tdb.Super.QueryRow(ctx, `SELECT count(*) FROM events WHERE tenant_id = $1`, tenant).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestEventsOpenAPIContract(t *testing.T) {
	data, err := os.ReadFile("../../../openapi/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var spec map[string]any
	if err := yaml.Unmarshal(data, &spec); err != nil {
		t.Fatal(err)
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
	for _, p := range []string{
		"/events",
		"/events/{id}",
		"/events/{id}/publish",
		"/events/{id}/cancel",
		"/public/schools/{slug}/events",
	} {
		if _, ok := paths[p]; !ok {
			t.Fatalf("missing path %q in openapi.yaml", p)
		}
	}

	pubPath := obj(obj(paths["/public/schools/{slug}/events"], "public events")["get"], "public events.get")
	pubResponses := obj(pubPath["responses"], "public events.responses")
	if got := fmt.Sprint(obj(obj(obj(obj(pubResponses["404"], "404")["content"], "content")["application/json"], "json")["schema"], "schema")["$ref"]); got != "#/components/schemas/NotFoundError" {
		t.Fatalf("public events 404 schema $ref = %q, want #/components/schemas/NotFoundError", got)
	}

	schemas := obj(obj(spec["components"], "components")["schemas"], "schemas")
	pubEv := obj(schemas["PublicEvent"], "PublicEvent")
	if ap, ok := pubEv["additionalProperties"].(bool); !ok || ap {
		t.Fatalf("PublicEvent.additionalProperties = %v, want false", pubEv["additionalProperties"])
	}
	props := obj(pubEv["properties"], "PublicEvent.properties")
	for _, forbidden := range []string{"budgetId", "hasBudget", "recordedBy", "recordedByName", "userId", "email", "fullName", "documentNumber"} {
		if _, exists := props[forbidden]; exists {
			t.Fatalf("PublicEvent must exclude internal/PII key %q", forbidden)
		}
	}

	pubStatus := obj(schemas["PublicEventStatus"], "PublicEventStatus")
	rawEnum, ok := pubStatus["enum"].([]any)
	if !ok {
		t.Fatalf("PublicEventStatus.enum missing: %T", pubStatus["enum"])
	}
	gotEnum := make([]string, len(rawEnum))
	for i, v := range rawEnum {
		gotEnum[i] = fmt.Sprint(v)
	}
	slices.Sort(gotEnum)
	if !slices.Equal(gotEnum, []string{"cancelled", "published"}) {
		t.Fatalf("PublicEventStatus.enum = %v, want [cancelled published] (never draft)", gotEnum)
	}
}

func TestEventsLifecycleAndValidation(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)
	_, officerTok, _, _ := f.signInMFA(t, ctx, "officer")

	wantResponse(t, f.do(http.MethodPost, "/api/events", `{"title":"Sin año","startsOn":"2026-09-21","endsOn":"2026-09-21","category":"cultural"}`, eventsIP, officerTok, nil),
		http.StatusConflict, `{"error":"no_active_school_year"}`)

	sy := decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years", `{"name":"2026"}`, eventsIP, officerTok, nil), http.StatusCreated)

	for _, tc := range []struct {
		name   string
		body   string
		status int
		code   string
	}{
		{"blank title", `{"title":"   ","startsOn":"2026-09-21","endsOn":"2026-09-21","category":"cultural"}`, http.StatusUnprocessableEntity, "invalid_title"},
		{"long title", fmt.Sprintf(`{"title":%q,"startsOn":"2026-09-21","endsOn":"2026-09-21","category":"cultural"}`, strings.Repeat("a", 201)), http.StatusUnprocessableEntity, "invalid_title"},
		{"reversed range", `{"title":"Torneo","startsOn":"2026-09-22","endsOn":"2026-09-21","category":"deportiva"}`, http.StatusUnprocessableEntity, "invalid_range"},
		{"endTime without startTime", `{"title":"Torneo","startsOn":"2026-09-21","endsOn":"2026-09-21","endTime":"12:00","category":"deportiva"}`, http.StatusUnprocessableEntity, "invalid_time"},
		{"reversed same-day times", `{"title":"Torneo","startsOn":"2026-09-21","endsOn":"2026-09-21","startTime":"14:00","endTime":"12:00","category":"deportiva"}`, http.StatusUnprocessableEntity, "invalid_time"},
		{"bad category", `{"title":"Torneo","startsOn":"2026-09-21","endsOn":"2026-09-21","category":"academica"}`, http.StatusUnprocessableEntity, "invalid_category"},
		{"long location", fmt.Sprintf(`{"title":"Torneo","startsOn":"2026-09-21","endsOn":"2026-09-21","location":%q,"category":"deportiva"}`, strings.Repeat("b", 201)), http.StatusUnprocessableEntity, "invalid_location"},
		{"long description", fmt.Sprintf(`{"title":"Torneo","startsOn":"2026-09-21","endsOn":"2026-09-21","description":%q,"category":"deportiva"}`, strings.Repeat("c", 2001)), http.StatusUnprocessableEntity, "invalid_description"},
		{"unknown schoolYearId", `{"schoolYearId":"00000000-0000-0000-0000-000000000099","title":"Torneo","startsOn":"2026-09-21","endsOn":"2026-09-21","category":"deportiva"}`, http.StatusNotFound, "not_found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantResponse(t, f.do(http.MethodPost, "/api/events", tc.body, eventsIP, officerTok, nil), tc.status, `{"error":"`+tc.code+`"}`)
		})
	}
	if n := eventsCount(t, ctx, f.tenant); n != 0 {
		t.Fatalf("events count = %d after invalid creates, want 0", n)
	}

	ev := decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events", `{
		"title":" Semana del Estudiante ",
		"startsOn":"2026-09-21",
		"endsOn":"2026-09-25",
		"startTime":"09:00",
		"endTime":"18:30",
		"location":" Patio Central ",
		"description":" Competencias y peña ",
		"category":"recreativa",
		"awardsPoints":true,
		"scheduleEnabled":true
	}`, eventsIP, officerTok, nil), http.StatusCreated)
	if ev.Status != "draft" || ev.SchoolYearID != sy.ID || ev.Title != "Semana del Estudiante" ||
		ev.StartTime == nil || *ev.StartTime != "09:00" || ev.EndTime == nil || *ev.EndTime != "18:30" ||
		ev.Location == nil || *ev.Location != "Patio Central" || !ev.AwardsPoints || !ev.ScheduleEnabled || ev.HasBudget {
		t.Fatalf("created draft = %+v", ev)
	}

	// Null on required non-nullable field is rejected; null / "" clear optional fields cleanly.
	wantResponse(t, f.do(http.MethodPatch, "/api/events/"+ev.ID, `{"title":null}`, eventsIP, officerTok, nil), http.StatusBadRequest, `{"error":"bad_request"}`)
	ev = decodeCalendarEvent(t, f.do(http.MethodPatch, "/api/events/"+ev.ID, `{"title":"Semana Estudiantil 2026","category":"cultural","location":null,"description":""}`, eventsIP, officerTok, nil), http.StatusOK)
	if ev.Title != "Semana Estudiantil 2026" || ev.Category != "cultural" || ev.Location != nil || ev.Description != nil || ev.StartTime == nil || *ev.StartTime != "09:00" {
		t.Fatalf("patched draft = %+v", ev)
	}

	// Cannot cancel a draft Event.
	wantResponse(t, f.do(http.MethodPost, "/api/events/"+ev.ID+"/cancel", `{"cancellationReason":"Mal clima"}`, eventsIP, officerTok, nil),
		http.StatusConflict, `{"error":"event_not_published"}`)

	// Publish draft -> published.
	ev = decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events/"+ev.ID+"/publish", "", eventsIP, officerTok, nil), http.StatusOK)
	if ev.Status != "published" {
		t.Fatalf("published status = %q, want published", ev.Status)
	}
	wantResponse(t, f.do(http.MethodPost, "/api/events/"+ev.ID+"/publish", "", eventsIP, officerTok, nil),
		http.StatusConflict, `{"error":"event_not_draft"}`)

	// Published Event remains editable before cancellation.
	ev = decodeCalendarEvent(t, f.do(http.MethodPatch, "/api/events/"+ev.ID, `{"location":"SUM","endTime":"19:00"}`, eventsIP, officerTok, nil), http.StatusOK)
	if ev.Location == nil || *ev.Location != "SUM" || ev.EndTime == nil || *ev.EndTime != "19:00" {
		t.Fatalf("patched published = %+v", ev)
	}

	// Cancellation reason length limit and published -> cancelled transition.
	wantResponse(t, f.do(http.MethodPost, "/api/events/"+ev.ID+"/cancel", fmt.Sprintf(`{"cancellationReason":%q}`, strings.Repeat("x", 501)), eventsIP, officerTok, nil),
		http.StatusUnprocessableEntity, `{"error":"invalid_cancellation_reason"}`)
	ev = decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events/"+ev.ID+"/cancel", `{"cancellationReason":" Suspendido por paro docente "}`, eventsIP, officerTok, nil), http.StatusOK)
	if ev.Status != "cancelled" || ev.CancellationReason == nil || *ev.CancellationReason != "Suspendido por paro docente" {
		t.Fatalf("cancelled = %+v", ev)
	}
	wantResponse(t, f.do(http.MethodPatch, "/api/events/"+ev.ID, `{"title":"Intento"}`, eventsIP, officerTok, nil),
		http.StatusConflict, `{"error":"event_cancelled"}`)
	wantResponse(t, f.do(http.MethodPost, "/api/events/"+ev.ID+"/cancel", "", eventsIP, officerTok, nil),
		http.StatusConflict, `{"error":"event_not_published"}`)

	// Create one more draft before closing School year so closed-year guards cover all transitions.
	draft2 := decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events", `{"title":"Peña","startsOn":"2026-10-10","endsOn":"2026-10-10","category":"cultural"}`, eventsIP, officerTok, nil), http.StatusCreated)
	pub2 := decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events", `{"title":"Feria","startsOn":"2026-10-15","endsOn":"2026-10-15","category":"solidaria"}`, eventsIP, officerTok, nil), http.StatusCreated)
	decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events/"+pub2.ID+"/publish", "", eventsIP, officerTok, nil), http.StatusOK)

	// Cross-tenant isolation.
	other := newFixture(t, ctx)
	_, otherTok, _, _ := other.signInMFA(t, ctx, "officer")
	wantResponse(t, other.do(http.MethodPatch, "/api/events/"+draft2.ID, `{"title":"Hijack"}`, eventsIP, otherTok, nil), http.StatusNotFound, `{"error":"not_found"}`)
	wantResponse(t, other.do(http.MethodPost, "/api/events/"+draft2.ID+"/publish", "", eventsIP, otherTok, nil), http.StatusNotFound, `{"error":"not_found"}`)
	wantResponse(t, other.do(http.MethodPost, "/api/events/"+pub2.ID+"/cancel", "", eventsIP, otherTok, nil), http.StatusNotFound, `{"error":"not_found"}`)
	wantResponse(t, f.do(http.MethodPatch, "/api/events/not-a-uuid", `{"title":"Bad ID"}`, eventsIP, officerTok, nil), http.StatusNotFound, `{"error":"not_found"}`)

	// Closing School year freezes all mutations to that year's Events.
	decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years/"+sy.ID+"/close", "", eventsIP, officerTok, nil), http.StatusOK)
	wantResponse(t, f.do(http.MethodPost, "/api/events", fmt.Sprintf(`{"schoolYearId":%q,"title":"Nuevo","startsOn":"2026-11-01","endsOn":"2026-11-01","category":"deportiva"}`, sy.ID), eventsIP, officerTok, nil),
		http.StatusConflict, `{"error":"school_year_closed"}`)
	wantResponse(t, f.do(http.MethodPatch, "/api/events/"+draft2.ID, `{"title":"Editado"}`, eventsIP, officerTok, nil),
		http.StatusConflict, `{"error":"school_year_closed"}`)
	wantResponse(t, f.do(http.MethodPost, "/api/events/"+draft2.ID+"/publish", "", eventsIP, officerTok, nil),
		http.StatusConflict, `{"error":"school_year_closed"}`)
	wantResponse(t, f.do(http.MethodPost, "/api/events/"+pub2.ID+"/cancel", "", eventsIP, officerTok, nil),
		http.StatusConflict, `{"error":"school_year_closed"}`)

	listed := decodeCalendarEventsList(t, f.do(http.MethodGet, "/api/events?schoolYearId="+sy.ID, "", eventsIP, officerTok, nil), http.StatusOK)
	if len(listed.Events) != 3 {
		t.Fatalf("listed events count = %d, want 3", len(listed.Events))
	}
}

func TestEventsAuthorizationHandoverAndFallback(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)

	wantResponse(t, f.do(http.MethodGet, "/api/events", "", eventsIP, "", nil), http.StatusUnauthorized, unauthBody)
	wantResponse(t, f.do(http.MethodPost, "/api/events", `{"title":"X","startsOn":"2026-09-21","endsOn":"2026-09-21","category":"cultural"}`, eventsIP, "", nil), http.StatusUnauthorized, unauthBody)

	_, studentTok := f.signIn(t, ctx, "student")
	_, adminNoMFATok := f.signIn(t, ctx, "school_admin")
	_, veedorNoMFATok := f.signIn(t, ctx, "veedor")
	_, veedorTok, _, _ := f.signInMFA(t, ctx, "veedor")
	_, adminTok, _, _ := f.signInMFA(t, ctx, "school_admin")

	// Unauthorized callers fail 403 before strict JSON decoding (unknown field {"extra":1} returns 403, not 400).
	wantResponse(t, f.do(http.MethodGet, "/api/events", "", eventsIP, studentTok, nil), http.StatusForbidden, forbiddenBody)
	wantResponse(t, f.do(http.MethodPost, "/api/events", `{"extra":1}`, eventsIP, studentTok, nil), http.StatusForbidden, forbiddenBody)
	wantResponse(t, f.do(http.MethodGet, "/api/events", "", eventsIP, adminNoMFATok, nil), http.StatusForbidden, mfaBody)
	wantResponse(t, f.do(http.MethodGet, "/api/events", "", eventsIP, veedorNoMFATok, nil), http.StatusForbidden, mfaBody)
	wantResponse(t, f.do(http.MethodPost, "/api/events", `{"extra":1}`, eventsIP, adminNoMFATok, nil), http.StatusForbidden, mfaBody)

	// Headless fallback: zero Officers lets school_admin create/publish/cancel.
	decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years", `{"name":"2025"}`, eventsIP, adminTok, nil), http.StatusCreated)
	ev := decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events", `{"title":"Acto","startsOn":"2025-05-25","endsOn":"2025-05-25","category":"institucional"}`, eventsIP, adminTok, nil), http.StatusCreated)
	decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events/"+ev.ID+"/publish", "", eventsIP, adminTok, nil), http.StatusOK)

	vList := decodeCalendarEventsList(t, f.do(http.MethodGet, "/api/events", "", eventsIP, veedorTok, nil), http.StatusOK)
	if vList.CanManage || len(vList.Events) != 1 {
		t.Fatalf("veedor list = %+v", vList)
	}
	wantResponse(t, f.do(http.MethodPost, "/api/events/"+ev.ID+"/cancel", "", eventsIP, veedorTok, nil), http.StatusForbidden, forbiddenBody)

	// Once an Officer holds office, school_admin loses fallback authority.
	_, officerTok, _, _ := f.signInMFA(t, ctx, "officer")
	aList := decodeCalendarEventsList(t, f.do(http.MethodGet, "/api/events", "", eventsIP, adminTok, nil), http.StatusOK)
	if aList.CanManage {
		t.Fatal("school_admin kept canManage=true while Officer holds office")
	}
	wantResponse(t, f.do(http.MethodPatch, "/api/events/"+ev.ID, `{"title":"Admin Blocked"}`, eventsIP, adminTok, nil), http.StatusForbidden, forbiddenBody)
	decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events/"+ev.ID+"/cancel", `{"cancellationReason":"Cierre"}`, eventsIP, officerTok, nil), http.StatusOK)

	// ADR 0007 handover at vEnd: outgoing Officers & school_admin fail 403, incoming Officer requires 2FA then publishes election.
	v := handoverSchool(t, ctx, []string{"Presidente"})
	incoming := v.voter(t, ctx, "Candidate Incoming", "30999002")
	seedCandidates(t, ctx, v.tenant, v.electionID, v.blue, incoming.member)
	seedBallots(t, ctx, v.tenant, v.electionID, v.blue, 1)

	decodeSchoolYear(t, v.do(http.MethodPost, "/api/school-years", `{"name":"2025"}`, eventsIP, v.presidente, nil), http.StatusCreated)
	handoverEv := decodeCalendarEvent(t, v.do(http.MethodPost, "/api/events", `{"title":"Festival","startsOn":"2025-11-10","endsOn":"2025-11-10","category":"cultural"}`, eventsIP, v.presidente, nil), http.StatusCreated)

	v.clk.t = vEnd
	for _, tc := range []struct{ name, token string }{
		{"outgoing position officer", v.presidente},
		{"outgoing legacy officer", v.officer},
		{"school admin with winning board", v.admin},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantResponse(t, v.do(http.MethodPost, "/api/events", `{"title":"Post","startsOn":"2025-11-11","endsOn":"2025-11-11","category":"cultural"}`, eventsIP, tc.token, nil), http.StatusForbidden, forbiddenBody)
			wantResponse(t, v.do(http.MethodPost, "/api/events/"+handoverEv.ID+"/publish", "", eventsIP, tc.token, nil), http.StatusForbidden, forbiddenBody)
		})
	}
	if published, _, _ := publication(t, ctx, v.electionID); published {
		t.Fatal("refused event writes must not publish the closed election")
	}

	incomingTok := v.rosterLogin(t, ctx, incoming.member)
	wantResponse(t, v.do(http.MethodPost, "/api/events/"+handoverEv.ID+"/publish", "", eventsIP, incomingTok, nil), http.StatusForbidden, mfaBody)
	incomingTok, _ = v.confirm(t, incomingTok, v.enroll(t, incomingTok))
	decodeCalendarEvent(t, v.do(http.MethodPost, "/api/events/"+handoverEv.ID+"/publish", "", eventsIP, incomingTok, nil), http.StatusOK)
	if published, winner, ended := publication(t, ctx, v.electionID); !published || winner != v.blue || !ended {
		t.Fatalf("publication = (%v, %q, %v), want (true, %q, true)", published, winner, ended, v.blue)
	}
}

func TestEventsPublicPortalPrivacyAndFilters(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)
	const (
		adminEmail   = "directora-ev@example.com"
		officerEmail = "presidente-ev@example.com"
		minorName    = "Lucía Menor"
		minorDNI     = "47111222"
	)
	f.seedUser(t, ctx, adminEmail, "school_admin")
	f.seedUser(t, ctx, officerEmail, "officer")
	officerLogin := f.loginOK(t, officerEmail)
	secret := f.enroll(t, officerLogin)
	officerTok, _ := f.confirm(t, officerLogin, secret)
	if _, err := tdb.Super.Exec(ctx,
		`INSERT INTO roster_members (tenant_id, full_name, document_number) VALUES ($1, $2, $3)`,
		f.tenant, minorName, minorDNI); err != nil {
		t.Fatal(err)
	}
	if err := portal.SetSchoolSlug(ctx, tdb.Super, f.tenant, "comercio-ev"); err != nil {
		t.Fatal(err)
	}

	// Historical closed 2025 year: 1 published + 1 draft (draft must never appear).
	y2025 := decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years", `{"name":"2025"}`, eventsIP, officerTok, nil), http.StatusCreated)
	ev2025Pub := decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events", `{"title":"Acto 2025","startsOn":"2025-07-09","endsOn":"2025-07-09","category":"institucional"}`, eventsIP, officerTok, nil), http.StatusCreated)
	decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events/"+ev2025Pub.ID+"/publish", "", eventsIP, officerTok, nil), http.StatusOK)
	decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events", `{"title":"Borrador 2025","startsOn":"2025-08-01","endsOn":"2025-08-01","category":"cultural"}`, eventsIP, officerTok, nil), http.StatusCreated)
	decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years/"+y2025.ID+"/close", "", eventsIP, officerTok, nil), http.StatusOK)

	// Active 2026 year: 1 draft (hidden), 1 draft-from-budget (hidden), 2 published, 1 cancelled.
	y2026 := decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years", `{"name":"2026"}`, eventsIP, officerTok, nil), http.StatusCreated)
	decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events", `{"title":"Borrador Oculto 2026","startsOn":"2026-09-01","endsOn":"2026-09-01","category":"deportiva"}`, eventsIP, officerTok, nil), http.StatusCreated)
	wantBudget := f.do(http.MethodPost, "/api/event-budgets", `{"name":"Presupuesto Interno Confidencial","startsOn":"2026-09-10","endsOn":"2026-09-12"}`, eventsIP, officerTok, nil)
	if wantBudget.Code != http.StatusCreated {
		t.Fatalf("create budget = %d %s", wantBudget.Code, wantBudget.Body)
	}

	evSport := decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events", `{
		"title":"Intercursos Fútbol",
		"startsOn":"2026-09-21",
		"endsOn":"2026-09-22",
		"startTime":"08:30",
		"location":"Cancha",
		"category":"deportiva",
		"awardsPoints":true,
		"scheduleEnabled":true
	}`, eventsIP, officerTok, nil), http.StatusCreated)
	decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events/"+evSport.ID+"/publish", "", eventsIP, officerTok, nil), http.StatusOK)

	evCancelled := decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events", `{
		"title":"Colecta Solidaria",
		"startsOn":"2026-10-05",
		"endsOn":"2026-10-05",
		"category":"solidaria"
	}`, eventsIP, officerTok, nil), http.StatusCreated)
	decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events/"+evCancelled.ID+"/publish", "", eventsIP, officerTok, nil), http.StatusOK)
	decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events/"+evCancelled.ID+"/cancel", `{"cancellationReason":"Lluvia intensa"}`, eventsIP, officerTok, nil), http.StatusOK)

	other := newFixture(t, ctx)
	_, otherTok, _, _ := other.signInMFA(t, ctx, "officer")
	otherY := decodeSchoolYear(t, other.do(http.MethodPost, "/api/school-years", `{"name":"2026 Otra"}`, eventsIP, otherTok, nil), http.StatusCreated)
	otherEv := decodeCalendarEvent(t, other.do(http.MethodPost, "/api/events", `{"title":"Otro Colegio","startsOn":"2026-09-15","endsOn":"2026-09-15","category":"deportiva"}`, eventsIP, otherTok, nil), http.StatusCreated)
	decodeCalendarEvent(t, other.do(http.MethodPost, "/api/events/"+otherEv.ID+"/publish", "", eventsIP, otherTok, nil), http.StatusOK)

	rec := f.do(http.MethodGet, "/api/public/schools/comercio-ev/events", "", eventsIP, "", nil)
	pubActive := decodePublicEventsList(t, rec, http.StatusOK)
	if pubActive.SchoolYearID == nil || *pubActive.SchoolYearID != y2026.ID || len(pubActive.Events) != 2 {
		t.Fatalf("public active = %+v", pubActive)
	}
	if pubActive.Events[0].ID != evSport.ID || !pubActive.Events[0].AwardsPoints || !pubActive.Events[0].HasSchedule || pubActive.Events[0].StageID != nil {
		t.Fatalf("first public event = %+v", pubActive.Events[0])
	}
	if pubActive.Events[1].ID != evCancelled.ID || pubActive.Events[1].Status != "cancelled" || pubActive.Events[1].CancellationReason == nil || *pubActive.Events[1].CancellationReason != "Lluvia intensa" {
		t.Fatalf("second public event = %+v", pubActive.Events[1])
	}

	raw := rec.Body.String()
	for _, forbidden := range []string{"Borrador", "Presupuesto Interno Confidencial", "Otro Colegio", minorName, minorDNI, adminEmail, officerEmail, "budgetId", "hasBudget"} {
		if strings.Contains(raw, forbidden) {
			t.Fatalf("public events leaked %q: %s", forbidden, raw)
		}
	}

	// Category filter & archived year read.
	filtered := decodePublicEventsList(t, f.do(http.MethodGet, "/api/public/schools/comercio-ev/events?category=deportiva", "", eventsIP, "", nil), http.StatusOK)
	if len(filtered.Events) != 1 || filtered.Events[0].ID != evSport.ID {
		t.Fatalf("filtered events = %+v", filtered.Events)
	}
	pub2025 := decodePublicEventsList(t, f.do(http.MethodGet, "/api/public/schools/comercio-ev/events?schoolYearId="+y2025.ID, "", eventsIP, "", nil), http.StatusOK)
	if pub2025.SchoolYearID == nil || *pub2025.SchoolYearID != y2025.ID || len(pub2025.Events) != 1 || pub2025.Events[0].ID != ev2025Pub.ID {
		t.Fatalf("public 2025 = %+v", pub2025)
	}

	// Error cases without leaking across tenants.
	wantResponse(t, f.do(http.MethodGet, "/api/public/schools/no-existe/events", "", eventsIP, "", nil), http.StatusNotFound, `{"error":"not_found"}`)
	wantResponse(t, f.do(http.MethodGet, "/api/public/schools/comercio-ev/events?schoolYearId="+otherY.ID, "", eventsIP, "", nil), http.StatusNotFound, `{"error":"not_found"}`)
	wantResponse(t, f.do(http.MethodGet, "/api/public/schools/comercio-ev/events?category=invalida", "", eventsIP, "", nil), http.StatusUnprocessableEntity, `{"error":"invalid_category"}`)
}

func TestEventBudgetUnificationWithEvents(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)
	_, officerTok, _, _ := f.signInMFA(t, ctx, "officer")
	if err := portal.SetSchoolSlug(ctx, tdb.Super, f.tenant, "comercio-unif"); err != nil {
		t.Fatal(err)
	}

	// 1. Legacy budget create without eventId creates an active year (if absent) and backing draft Event.
	rec := f.do(http.MethodPost, "/api/event-budgets", `{"name":"Presupuesto Auto","startsOn":"2026-09-21","endsOn":"2026-09-25"}`, eventsIP, officerTok, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create auto budget = %d %s", rec.Code, rec.Body)
	}
	var autoBudget struct {
		ID      string  `json:"id"`
		EventID *string `json:"eventId"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &autoBudget); err != nil || autoBudget.EventID == nil || *autoBudget.EventID == "" {
		t.Fatalf("auto budget payload = %s, err = %v", rec.Body, err)
	}
	evList := decodeCalendarEventsList(t, f.do(http.MethodGet, "/api/events", "", eventsIP, officerTok, nil), http.StatusOK)
	if len(evList.Events) != 1 || evList.Events[0].ID != *autoBudget.EventID || evList.Events[0].Status != "draft" || !evList.Events[0].HasBudget || evList.Events[0].BudgetID == nil || *evList.Events[0].BudgetID != autoBudget.ID {
		t.Fatalf("events after auto budget = %+v", evList.Events)
	}
	pub := decodePublicEventsList(t, f.do(http.MethodGet, "/api/public/schools/comercio-unif/events", "", eventsIP, "", nil), http.StatusOK)
	if len(pub.Events) != 0 {
		t.Fatalf("auto budget backing draft leaked publicly: %+v", pub.Events)
	}

	// 2. Attach budget to an explicit Calendar Event; duplicate budget is rejected 409 event_already_has_budget.
	calEv := decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events", `{"title":"Semana Estudiantil","startsOn":"2026-09-21","endsOn":"2026-09-25","category":"recreativa"}`, eventsIP, officerTok, nil), http.StatusCreated)
	linkedRec := f.do(http.MethodPost, "/api/event-budgets", fmt.Sprintf(`{"name":"Presupuesto Semana","startsOn":"2026-09-21","endsOn":"2026-09-25","eventId":%q}`, calEv.ID), eventsIP, officerTok, nil)
	if linkedRec.Code != http.StatusCreated {
		t.Fatalf("linked budget = %d %s", linkedRec.Code, linkedRec.Body)
	}
	wantResponse(t, f.do(http.MethodPost, "/api/event-budgets", fmt.Sprintf(`{"name":"Duplicado","startsOn":"2026-09-21","endsOn":"2026-09-25","eventId":%q}`, calEv.ID), eventsIP, officerTok, nil),
		http.StatusConflict, `{"error":"event_already_has_budget"}`)

	// Cross-tenant eventId returns 404.
	other := newFixture(t, ctx)
	_, otherTok, _, _ := other.signInMFA(t, ctx, "officer")
	wantResponse(t, other.do(http.MethodPost, "/api/event-budgets", fmt.Sprintf(`{"name":"Cross","startsOn":"2026-09-21","endsOn":"2026-09-25","eventId":%q}`, calEv.ID), eventsIP, otherTok, nil),
		http.StatusNotFound, `{"error":"not_found"}`)

	// 3. Attaching a budget to an Event whose School year is closed returns 409 school_year_closed.
	evNoBudget := decodeCalendarEvent(t, f.do(http.MethodPost, "/api/events", `{"title":"Peña Cerrada","startsOn":"2026-10-10","endsOn":"2026-10-10","category":"cultural"}`, eventsIP, officerTok, nil), http.StatusCreated)
	syID := *evList.SchoolYearID
	decodeSchoolYear(t, f.do(http.MethodPost, "/api/school-years/"+syID+"/close", "", eventsIP, officerTok, nil), http.StatusOK)
	wantResponse(t, f.do(http.MethodPost, "/api/event-budgets", fmt.Sprintf(`{"name":"Tardío","startsOn":"2026-10-10","endsOn":"2026-10-10","eventId":%q}`, evNoBudget.ID), eventsIP, officerTok, nil),
		http.StatusConflict, `{"error":"school_year_closed"}`)
}
