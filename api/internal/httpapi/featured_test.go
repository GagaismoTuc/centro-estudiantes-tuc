package httpapi_test

import (
	"fmt"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/oapi"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal"
)

const featuredPath = "/api/featured-event"

func (f *fixture) highlight(t *testing.T, token, id string) oapi.FeaturedEventResponse {
	t.Helper()
	res := decodeScheduleStrict[oapi.FeaturedEventResponse](t, f.do("GET", featuredPath, "", eventsIP, token, nil), 200)
	if id == "" && res.Event != nil || id != "" && (res.Event == nil || res.Event.Id != id) {
		t.Fatalf("highlight = %+v, want ID %q", res.Event, id)
	}
	return res
}

func TestFeaturedAutomaticExcludesDraftAndCancelled(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)
	_, student := f.signIn(t, ctx, "student")
	_, officer, _, _ := f.signInMFA(t, ctx, "officer")
	if err := portal.SetSchoolSlug(ctx, tdb.Super, f.tenant, "featured-eligibility"); err != nil {
		t.Fatal(err)
	}
	decodeSchoolYear(t, f.do("POST", "/api/school-years", `{"name":"2026"}`, eventsIP, officer, nil), 201)
	post := func(path, body string, status int) calendarEventJSON {
		t.Helper()
		return decodeCalendarEvent(t, f.do("POST", "/api/events"+path, body, eventsIP, officer, nil), status)
	}
	const neutral = `{"privateCalendar":false,"publicSlug":"featured-eligibility"}`
	early := post("", `{"title":"Early","location":"Hall","category":"cultural","startsOn":"2026-11-14","endsOn":"2026-11-14"}`, 201)
	wantResponse(t, f.do("GET", featuredPath, "", eventsIP, student, nil), 200, neutral)
	post("/"+early.ID+"/publish", "", 200)
	f.highlight(t, student, early.ID)
	post("/"+early.ID+"/cancel", `{"cancellationReason":"Unavailable"}`, 200)
	wantResponse(t, f.do("GET", featuredPath, "", eventsIP, student, nil), 200, neutral)

	post("", `{"title":"Draft","category":"cultural","startsOn":"2026-11-15","endsOn":"2026-11-15"}`, 201)
	fallback := post("", `{"title":"Fallback","category":"cultural","startsOn":"2026-11-16","endsOn":"2026-11-16"}`, 201)
	post("/"+fallback.ID+"/publish", "", 200)
	res := f.highlight(t, student, fallback.ID)
	if res.PrivateCalendar || res.PublicSlug == nil || *res.PublicSlug != "featured-eligibility" || res.Event.Title != fallback.Title || res.Event.StartsOn != fallback.StartsOn || res.Event.Location != nil {
		t.Fatalf("unexpected public fallback: %+v", res.Event)
	}
}

func TestFeaturedVisibilityAndSelection(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)
	_, student := f.signIn(t, ctx, "student")
	_, admin := f.signIn(t, ctx, "school_admin")
	_, manager, _, _ := f.signInMFA(t, ctx, "school_admin")
	_, observer, _, _ := f.signInMFA(t, ctx, "veedor")
	wantResponse(t, f.do("GET", featuredPath, "", eventsIP, "", nil), 401, unauthBody)
	wantResponse(t, f.do("PUT", featuredPath, "{}", eventsIP, "", nil), 401, unauthBody)
	wantResponse(t, f.do("PUT", featuredPath, "{}", eventsIP, admin, nil), 403, mfaBody)
	for _, tok := range []string{student, observer} {
		wantResponse(t, f.do("PUT", featuredPath, "{}", eventsIP, tok, nil), 403, forbiddenBody)
	}
	wantResponse(t, f.do("GET", featuredPath, "", eventsIP, observer, nil), 200, `{"privateCalendar":true}`)
	sy := decodeSchoolYear(t, f.do("POST", "/api/school-years", `{"name":"2026"}`, eventsIP, manager, nil), 201)
	call := func(method, path, body string) *httptest.ResponseRecorder {
		return f.do(method, "/api/events"+path, body, eventsIP, manager, nil)
	}
	create := func(body string) calendarEventJSON {
		return decodeCalendarEvent(t, call("POST", "", body), 201)
	}
	fair := create(`{"title":"Feria del libro","category":"cultural","startsOn":"2026-11-14","endsOn":"2026-11-14"}`)
	decodeCalendarEvent(t, call("POST", "/"+fair.ID+"/publish", ""), 200)
	wantResponse(t, call("POST", "", `{"title":"Bad","category":"cultural","startsOn":"2026-11-14","endsOn":"2026-11-14","sport":"football"}`), 422, `{"error":"invalid_sport"}`)
	cup := create(`{"title":"Torneo de fútbol","category":"deportiva","sport":"football","location":"Patio","startsOn":"2026-11-15","endsOn":"2026-11-16","scheduleEnabled":true}`)
	path := "/" + cup.ID
	if cup.Sport == nil || *cup.Sport != "football" {
		t.Fatal("missing sport on create")
	}
	wantResponse(t, call("PATCH", path, `{"sport":"other"}`), 422, `{"error":"invalid_sport"}`)
	if ev := decodeCalendarEvent(t, call("PATCH", path, `{"sport":null}`), 200); ev.Sport != nil {
		t.Fatal("sport not cleared")
	}
	decodeCalendarEvent(t, call("PATCH", path, `{"sport":"football"}`), 200)
	if ev := decodeCalendarEvent(t, call("PATCH", path, `{"category":"cultural"}`), 200); ev.Sport != nil {
		t.Fatal("sport survived category change")
	}
	decodeCalendarEvent(t, call("PATCH", path, `{"category":"deportiva","sport":"football"}`), 200)
	pick := func(id string) *httptest.ResponseRecorder {
		return f.do("PUT", featuredPath, fmt.Sprintf(`{"schoolYearId":%q,"eventId":%q}`, sy.ID, id), eventsIP, manager, nil)
	}
	wantResponse(t, pick(cup.ID), 404, `{"error":"not_found"}`)
	decodeCalendarEvent(t, call("POST", path+"/publish", ""), 200)
	f.highlight(t, manager, fair.ID)
	wantResponse(t, pick(cup.ID), 204, "")
	duplicate := fmt.Sprintf(`{"schoolYearId":%q,"eventId":%q,"eventId":null}`, sy.ID, fair.ID)
	wantResponse(t, f.do("PUT", featuredPath, duplicate, eventsIP, manager, nil), 400, `{"error":"bad_request"}`)
	wantResponse(t, call("PATCH", path, `{"title":"Changed","Sport":null}`), 400, `{"error":"bad_request"}`)
	if got := f.highlight(t, manager, cup.ID).Event; got.Title != cup.Title || got.Sport == nil || *got.Sport != "football" {
		t.Fatal("rejected input changed the highlight")
	}
	wantResponse(t, pick("00000000-0000-0000-0000-000000000000"), 404, `{"error":"not_found"}`)
	wantResponse(t, f.do("PUT", featuredPath, `{"schoolYearId":"`+sy.ID+`"}`, eventsIP, manager, nil), 400, `{"error":"bad_request"}`)
	wantResponse(t, f.do("GET", featuredPath, "", eventsIP, student, nil), 200, `{"privateCalendar":false}`)
	if err := portal.SetSchoolSlug(ctx, tdb.Super, f.tenant, "featured-school"); err != nil {
		t.Fatal(err)
	}
	if res := f.highlight(t, observer, cup.ID); !res.PrivateCalendar || res.PublicSlug != nil || res.Event.HasSchedule {
		t.Fatal("expected private calendar without empty fixture")
	}
	block := decodeScheduleStrict[scheduleBlockJSON](t, call("POST", path+"/schedule/blocks", `{"day":"2026-11-15","startTime":"09:00","title":"Final","participantMode":"all"}`), 201)
	res := f.highlight(t, student, cup.ID)
	ev := res.Event
	if res.PrivateCalendar || res.PublicSlug == nil || *res.PublicSlug != "featured-school" || !ev.HasSchedule || ev.Sport == nil || *ev.Sport != "football" || ev.Location == nil || *ev.Location != "Patio" || ev.Title != cup.Title || ev.StartsOn != cup.StartsOn || ev.EndsOn != cup.EndsOn || ev.Category != "deportiva" {
		t.Fatalf("unexpected public highlight: %+v", ev)
	}
	schedulePath := "/api/public/schools/" + *res.PublicSlug + "/events/" + ev.Id + "/schedule"
	schedule := decodeScheduleStrict[publicEventScheduleJSON](t, f.do("GET", schedulePath, "", eventsIP, "", nil), 200)
	if schedule.Event.ID != cup.ID || len(schedule.Blocks) != 1 || schedule.Blocks[0].ID != block.ID || schedule.Blocks[0].Title != "Final" {
		t.Fatal("highlight did not lead to the published fixture")
	}
	wantResponse(t, f.do("GET", "/api/events", "", eventsIP, student, nil), 403, forbiddenBody)
	decodeCalendarEvent(t, call("PATCH", path, `{"scheduleEnabled":false}`), 200)
	if f.highlight(t, student, cup.ID).Event.HasSchedule {
		t.Fatal("disabled schedule visible")
	}
	wantResponse(t, f.do("GET", schedulePath, "", eventsIP, "", nil), 404, `{"error":"not_found"}`)
	other := newFixture(t, ctx)
	_, officer, _, _ := other.signInMFA(t, ctx, "officer")
	otherYear := decodeSchoolYear(t, other.do("POST", "/api/school-years", `{"name":"2026"}`, eventsIP, officer, nil), 201)
	otherPick := func(id string) *httptest.ResponseRecorder {
		return other.do("PUT", featuredPath, fmt.Sprintf(`{"schoolYearId":%q,"eventId":%q}`, otherYear.ID, id), eventsIP, officer, nil)
	}
	wantResponse(t, otherPick(cup.ID), 404, `{"error":"not_found"}`)
	other.highlight(t, officer, "")
	otherPublish := func(day string) string {
		t.Helper()
		body := fmt.Sprintf(`{"title":"Other","category":"cultural","startsOn":%q,"endsOn":%q}`, day, day)
		draft := decodeCalendarEvent(t, other.do("POST", "/api/events", body, eventsIP, officer, nil), 201)
		return decodeCalendarEvent(t, other.do("POST", "/api/events/"+draft.ID+"/publish", "", eventsIP, officer, nil), 200).ID
	}
	first := otherPublish("2026-11-14")
	manual := otherPublish("2026-11-16")
	other.highlight(t, officer, first)
	wantResponse(t, otherPick(manual), 204, "")
	wantResponse(t, otherPick(cup.ID), 404, `{"error":"not_found"}`)
	other.highlight(t, officer, manual)
	f.highlight(t, student, cup.ID)
	clear := func() *httptest.ResponseRecorder {
		return f.do("PUT", featuredPath, fmt.Sprintf(`{"schoolYearId":%q,"eventId":null}`, sy.ID), eventsIP, manager, nil)
	}
	wantResponse(t, clear(), 204, "")
	f.highlight(t, student, fair.ID)
	results := make(chan *httptest.ResponseRecorder, 2)
	for _, id := range []string{fair.ID, cup.ID} {
		go func() { results <- pick(id) }()
	}
	wantResponse(t, <-results, 204, "")
	wantResponse(t, <-results, 204, "")
	list := decodeCalendarEventsList(t, call("GET", "", ""), 200)
	if len(list.Events) != 2 || list.Events[0].Featured == list.Events[1].Featured {
		t.Fatal("expected exactly one manual selection")
	}
	wantResponse(t, pick(cup.ID), 204, "")
	decodeCalendarEvent(t, call("POST", path+"/cancel", ""), 200)
	wantResponse(t, pick(cup.ID), 404, `{"error":"not_found"}`)
	f.highlight(t, student, fair.ID)
	decodeSchoolYear(t, f.do("POST", "/api/school-years/"+sy.ID+"/close", "", eventsIP, manager, nil), 200)
	wantResponse(t, clear(), 409, `{"error":"school_year_closed"}`)
	wantResponse(t, f.do("GET", featuredPath, "", eventsIP, student, nil), 200, `{"privateCalendar":false,"publicSlug":"featured-school"}`)
}

func TestFeaturedTucumanBoundaries(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)
	f.clk.t = time.Date(2026, 11, 14, 2, 58, 0, 0, time.UTC)
	_, tok, _, _ := f.signInMFA(t, ctx, "officer")
	f.clk.t = time.Date(2026, 11, 14, 2, 59, 59, 0, time.UTC)
	sy := decodeSchoolYear(t, f.do("POST", "/api/school-years", `{"name":"2026"}`, eventsIP, tok, nil), 201)
	publish := func(title, times string) string {
		body := fmt.Sprintf(`{"title":%q,"category":"cultural",%s}`, title, times)
		ev := decodeCalendarEvent(t, f.do("POST", "/api/events", body, eventsIP, tok, nil), 201)
		return decodeCalendarEvent(t, f.do("POST", "/api/events/"+ev.ID+"/publish", "", eventsIP, tok, nil), 200).ID
	}
	day := publish("Day", `"startsOn":"2026-11-12","endsOn":"2026-11-13"`)
	late := publish("Late", `"startsOn":"2026-11-13","endsOn":"2026-11-14","startTime":"23:59","endTime":"00:00"`)
	const next = `"startsOn":"2026-11-14","endsOn":"2026-11-14","startTime":"00:01"`
	publish("Z", next)
	a, b := publish("A", next), publish("A", next)
	publish("Later", `"startsOn":"2026-11-14","endsOn":"2026-11-14","startTime":"00:02"`)
	f.highlight(t, tok, late)
	pick := func(id string) *httptest.ResponseRecorder {
		return f.do("PUT", featuredPath, fmt.Sprintf(`{"schoolYearId":%q,"eventId":%q}`, sy.ID, id), eventsIP, tok, nil)
	}
	wantResponse(t, pick(day), 204, "")
	f.highlight(t, tok, day)
	f.clk.t = f.clk.t.Add(time.Second)
	wantResponse(t, pick(late), 404, `{"error":"not_found"}`)
	f.highlight(t, tok, min(a, b))
	ongoing := publish("Ongoing", `"startsOn":"2026-11-14","endsOn":"2026-11-14"`)
	f.highlight(t, tok, ongoing)
	f.clk.t = f.clk.t.Add(time.Minute)
	f.highlight(t, tok, min(a, b))
}
