package httpapi_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	yaml "go.yaml.in/yaml/v3"
)

type eventTaggedEntryDTO struct {
	ID              string `json:"id"`
	CategoryID      string `json:"categoryId"`
	Direction       string `json:"direction"`
	Date            string `json:"date"`
	AmountCents     int64  `json:"amountCents"`
	Description     string `json:"description"`
	RecordedBy      string `json:"recordedBy"`
	ReversesID      string `json:"reversesId"`
	EventID         string `json:"eventId"`
	EventTitle      string `json:"eventTitle"`
	EventBudgetID   string `json:"eventBudgetId"`
	EventBudgetName string `json:"eventBudgetName"`
	HeadingID       string `json:"headingId"`
	HeadingName     string `json:"headingName"`
}

type eventTotalDTO struct {
	EventID      string `json:"eventId"`
	EventTitle   string `json:"eventTitle"`
	IncomeCents  int64  `json:"incomeCents"`
	ExpenseCents int64  `json:"expenseCents"`
	NetCents     int64  `json:"netCents"`
}

type filteredReportDTO struct {
	From         string                `json:"from"`
	To           string                `json:"to"`
	EventID      string                `json:"eventId"`
	EventTitle   string                `json:"eventTitle"`
	OpeningCents int64                 `json:"openingCents"`
	ClosingCents int64                 `json:"closingCents"`
	IncomeCents  int64                 `json:"incomeCents"`
	ExpenseCents int64                 `json:"expenseCents"`
	NetCents     *int64                `json:"netCents"`
	EventTotals  []eventTotalDTO       `json:"eventTotals"`
	Entries      []eventTaggedEntryDTO `json:"entries"`
}

type acctEventReportDTO struct {
	ID          string                `json:"id"`
	EventTotals []eventTotalDTO       `json:"eventTotals"`
	Entries     []eventTaggedEntryDTO `json:"entries"`
}

type financeEventOptionDTO struct {
	ID           string `json:"id"`
	SchoolYearID string `json:"schoolYearId"`
	Title        string `json:"title"`
	StartsOn     string `json:"startsOn"`
	EndsOn       string `json:"endsOn"`
}

func TestFinanceEventTaggingOpenAPIContract(t *testing.T) {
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
	if _, ok := paths["/finance/events"]; !ok {
		t.Fatalf(`missing path "/finance/events" in openapi.yaml`)
	}

	components := obj(spec["components"], "components")
	schemas := obj(components["schemas"], "schemas")
	params := obj(components["parameters"], "parameters")
	if _, ok := params["ReportEventId"]; !ok {
		t.Fatalf(`missing parameter "ReportEventId" in openapi.yaml`)
	}

	newEntryProps := obj(obj(schemas["NewFinanceEntry"], "NewFinanceEntry")["properties"], "NewFinanceEntry.properties")
	if _, ok := newEntryProps["eventId"]; !ok {
		t.Fatalf(`missing NewFinanceEntry.properties.eventId`)
	}
	entryProps := obj(obj(schemas["FinanceEntry"], "FinanceEntry")["properties"], "FinanceEntry.properties")
	for _, field := range []string{"eventId", "eventTitle"} {
		if _, ok := entryProps[field]; !ok {
			t.Fatalf("missing FinanceEntry.properties.%s", field)
		}
	}

	reportProps := obj(obj(schemas["FinanceReport"], "FinanceReport")["properties"], "FinanceReport.properties")
	for _, field := range []string{"eventId", "eventTitle", "netCents", "eventTotals"} {
		if _, ok := reportProps[field]; !ok {
			t.Fatalf("missing FinanceReport.properties.%s", field)
		}
	}

	if _, ok := schemas["AccountabilityEventTotal"]; !ok {
		t.Fatalf(`missing schema "AccountabilityEventTotal"`)
	}
	if _, ok := schemas["FinanceEventOption"]; !ok {
		t.Fatalf(`missing schema "FinanceEventOption"`)
	}

	accSchema := obj(schemas["AccountabilityReport"], "AccountabilityReport")
	allOf, ok := accSchema["allOf"].([]any)
	if !ok || len(allOf) < 2 {
		t.Fatalf("unexpected AccountabilityReport allOf: %v", accSchema["allOf"])
	}
	accProps := obj(obj(allOf[1], "AccountabilityReport.allOf[1]")["properties"], "AccountabilityReport.properties")
	if _, ok := accProps["eventTotals"]; !ok {
		t.Fatalf("missing AccountabilityReport.properties.eventTotals")
	}
}

func seedTestCalendarEvent(t *testing.T, f *fixture, officerToken, title, startsOn, endsOn, category string, publish bool) string {
	t.Helper()
	body := fmt.Sprintf(`{"title":%q,"startsOn":%q,"endsOn":%q,"category":%q,"awardsPoints":true}`, title, startsOn, endsOn, category)
	rec := f.do(http.MethodPost, "/api/events", body, eventsIP, officerToken, nil)
	ev := decodeCalendarEvent(t, rec, http.StatusCreated)
	if publish {
		pubRec := f.do(http.MethodPost, "/api/events/"+ev.ID+"/publish", "", eventsIP, officerToken, nil)
		decodeCalendarEvent(t, pubRec, http.StatusOK)
	}
	return ev.ID
}

func TestFinanceEventTaggingEntriesAndReversal(t *testing.T) {
	ctx := integration(t)
	f, officer, _, _, _, alquileres, ventas, headings := setupBudgetActualFixture(t, ctx)
	if rec := f.do(http.MethodPost, "/api/school-years", `{"name":"2026"}`, eventsIP, officer, nil); rec.Code != 201 {
		t.Fatalf("create school year = %d %s", rec.Code, rec.Body)
	}

	other := newTenant(t, ctx)
	var foreignSY, foreignEv string
	if err := tdb.Super.QueryRow(ctx, `INSERT INTO school_years(tenant_id, name) VALUES ($1, '2026') RETURNING id::text`, other).Scan(&foreignSY); err != nil {
		t.Fatal(err)
	}
	if err := tdb.Super.QueryRow(ctx, `INSERT INTO events(tenant_id, school_year_id, title, starts_on, ends_on, category) VALUES ($1, $2, 'Ajeno', '2026-09-10', '2026-09-10', 'cultural') RETURNING id::text`, other, foreignSY).Scan(&foreignEv); err != nil {
		t.Fatal(err)
	}

	unbudgetedEv := seedTestCalendarEvent(t, f, officer, "Torneo Intercolegial", "2026-10-05", "2026-10-06", "deportiva", true)
	budgetedEv := seedTestCalendarEvent(t, f, officer, "Peña Primavera", "2026-09-21", "2026-09-22", "cultural", true)

	budgetRec := f.do(http.MethodPost, "/api/event-budgets", fmt.Sprintf(`{"name":"Peña Primavera","startsOn":"2026-09-21","endsOn":"2026-09-22","eventId":%q}`, budgetedEv), eventsIP, officer, nil)
	if budgetRec.Code != 201 {
		t.Fatalf("create budget = %d %s", budgetRec.Code, budgetRec.Body)
	}
	var budget struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(budgetRec.Body.Bytes(), &budget); err != nil {
		t.Fatal(err)
	}
	lineBody := fmt.Sprintf(`{"kind":"cost","headingId":%q,"description":"Sillas","quantity":1,"unitAmountCents":100000}`, headings["mesas y sillas"])
	if rec := f.do(http.MethodPost, "/api/event-budgets/"+budget.ID+"/lines", lineBody, eventsIP, officer, nil); rec.Code != 201 {
		t.Fatalf("add line = %d %s", rec.Code, rec.Body)
	}

	snapshotCount := func() int {
		var n int
		if err := tdb.Super.QueryRow(ctx, `SELECT count(*) FROM finance_entries WHERE tenant_id = $1`, f.tenant).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	decodeEntry := func(recCode int, body []byte) eventTaggedEntryDTO {
		t.Helper()
		if recCode != 201 && recCode != 200 {
			t.Fatalf("entry status = %d %s", recCode, string(body))
		}
		var out eventTaggedEntryDTO
		if err := json.Unmarshal(body, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	// R2: Unbudgeted Event without heading succeeds and stores eventId + eventTitle.
	rec := f.do(http.MethodPost, "/api/finance/entries", fmt.Sprintf(`{"categoryId":%q,"direction":"income","date":"2026-10-05","amountCents":45000,"description":"Inscripción equipos","eventId":%q}`, ventas, unbudgetedEv), eventsIP, officer, nil)
	unbudgetedEntry := decodeEntry(rec.Code, rec.Body.Bytes())
	if unbudgetedEntry.EventID != unbudgetedEv || unbudgetedEntry.EventTitle != "Torneo Intercolegial" || unbudgetedEntry.EventBudgetID != "" || unbudgetedEntry.HeadingID != "" {
		t.Fatalf("unexpected unbudgeted entry: %+v", unbudgetedEntry)
	}

	// R2: Budgeted Event without heading succeeds, attaches eventBudgetId cleanly, and blocks budget delete (409).
	rec = f.do(http.MethodPost, "/api/finance/entries", fmt.Sprintf(`{"categoryId":%q,"direction":"expense","date":"2026-09-21","amountCents":30000,"description":"Decoración general","eventId":%q}`, alquileres, budgetedEv), eventsIP, officer, nil)
	budgetedNoHeading := decodeEntry(rec.Code, rec.Body.Bytes())
	if budgetedNoHeading.EventID != budgetedEv || budgetedNoHeading.EventTitle != "Peña Primavera" || budgetedNoHeading.EventBudgetID != budget.ID || budgetedNoHeading.HeadingID != "" {
		t.Fatalf("unexpected budgeted no-heading entry: %+v", budgetedNoHeading)
	}
	wantResponse(t, f.do(http.MethodDelete, "/api/event-budgets/"+budget.ID, "", eventsIP, officer, nil), 409, `{"error":"budget_has_entries"}`)

	// R2: Budgeted Event with valid heading succeeds; invalid heading is rejected (422 heading_not_in_budget).
	rec = f.do(http.MethodPost, "/api/finance/entries", fmt.Sprintf(`{"categoryId":%q,"direction":"expense","date":"2026-09-21","amountCents":20000,"description":"Sillas","eventId":%q,"headingId":%q}`, alquileres, budgetedEv, headings["mesas y sillas"]), eventsIP, officer, nil)
	budgetedWithHeading := decodeEntry(rec.Code, rec.Body.Bytes())
	if budgetedWithHeading.HeadingID != headings["mesas y sillas"] || budgetedWithHeading.EventBudgetID != budget.ID || budgetedWithHeading.EventID != budgetedEv {
		t.Fatalf("unexpected budgeted with-heading entry: %+v", budgetedWithHeading)
	}

	// Rejections write nothing.
	before := snapshotCount()
	wantResponse(t, f.do(http.MethodPost, "/api/finance/entries", fmt.Sprintf(`{"categoryId":%q,"direction":"expense","date":"2026-09-21","amountCents":1000,"description":"Inválido","eventId":%q,"headingId":%q}`, alquileres, unbudgetedEv, headings["mesas y sillas"]), eventsIP, officer, nil), 422, `{"error":"invalid_event_link"}`)
	wantResponse(t, f.do(http.MethodPost, "/api/finance/entries", fmt.Sprintf(`{"categoryId":%q,"direction":"expense","date":"2026-09-21","amountCents":1000,"description":"Inválido","headingId":%q}`, alquileres, headings["mesas y sillas"]), eventsIP, officer, nil), 422, `{"error":"invalid_event_link"}`)
	wantResponse(t, f.do(http.MethodPost, "/api/finance/entries", fmt.Sprintf(`{"categoryId":%q,"direction":"expense","date":"2026-09-21","amountCents":1000,"description":"Inválido","eventId":%q,"headingId":%q}`, alquileres, budgetedEv, headings["artistas"]), eventsIP, officer, nil), 422, `{"error":"heading_not_in_budget"}`)
	wantResponse(t, f.do(http.MethodPost, "/api/finance/entries", fmt.Sprintf(`{"categoryId":%q,"direction":"expense","date":"2026-09-21","amountCents":1000,"description":"Ajeno","eventId":%q}`, alquileres, foreignEv), eventsIP, officer, nil), 404, `{"error":"not_found"}`)
	if got := snapshotCount(); got != before {
		t.Fatalf("rejected posts mutated entries: before=%d after=%d", before, got)
	}

	// R3: Reversing tagged entries copies eventId (and eventBudgetId when set) immutably onto the Reversal.
	for _, orig := range []eventTaggedEntryDTO{unbudgetedEntry, budgetedNoHeading} {
		revRec := f.do(http.MethodPost, "/api/finance/entries/"+orig.ID+"/reversal", "", eventsIP, officer, nil)
		rev := decodeEntry(revRec.Code, revRec.Body.Bytes())
		if rev.EventID != orig.EventID || rev.EventTitle != orig.EventTitle || rev.EventBudgetID != orig.EventBudgetID || rev.HeadingID != orig.HeadingID {
			t.Fatalf("reversal did not copy event tag: orig=%+v rev=%+v", orig, rev)
		}
		persisted := decodeEntry(200, f.do(http.MethodGet, "/api/finance/entries/"+rev.ID, "", eventsIP, officer, nil).Body.Bytes())
		if persisted.EventID != orig.EventID || persisted.EventTitle != orig.EventTitle || persisted.EventBudgetID != orig.EventBudgetID {
			t.Fatalf("persisted reversal missing event tag: %+v", persisted)
		}
	}
}

func TestFinanceReportEventFilterAndVisibility(t *testing.T) {
	ctx := integration(t)
	f, officer, student, _, _, alquileres, ventas, _ := setupBudgetActualFixture(t, ctx)
	if rec := f.do(http.MethodPost, "/api/school-years", `{"name":"2026"}`, eventsIP, officer, nil); rec.Code != 201 {
		t.Fatalf("create school year = %d %s", rec.Code, rec.Body)
	}

	pubEv := seedTestCalendarEvent(t, f, officer, "Festival de Bandas", "2026-10-01", "2026-10-15", "cultural", true)
	draftWithEntry := seedTestCalendarEvent(t, f, officer, "Borrador con Movimiento", "2026-10-10", "2026-10-10", "recreativa", false)
	privateDraft := seedTestCalendarEvent(t, f, officer, "Borrador Privado", "2026-10-20", "2026-10-20", "institucional", false)

	postEntry := func(cat, dir, date string, amount int64, desc, evID string) {
		evField := ""
		if evID != "" {
			evField = fmt.Sprintf(`,"eventId":%q`, evID)
		}
		body := fmt.Sprintf(`{"categoryId":%q,"direction":%q,"date":%q,"amountCents":%d,"description":%q%s}`, cat, dir, date, amount, desc, evField)
		if rec := f.do(http.MethodPost, "/api/finance/entries", body, eventsIP, officer, nil); rec.Code != 201 {
			t.Fatalf("post entry = %d %s", rec.Code, rec.Body)
		}
	}

	postEntry(ventas, "income", "2026-09-25", 10000, "Preventa", pubEv)
	postEntry(ventas, "income", "2026-10-05", 50000, "Entradas", pubEv)
	postEntry(alquileres, "expense", "2026-10-06", 15000, "Luces", pubEv)
	postEntry(ventas, "income", "2026-10-10", 8000, "Seña", draftWithEntry)
	postEntry(ventas, "income", "2026-10-12", 99000, "Otro ingreso general", "")

	// GET /finance/events visibility: officer sees all 3; student sees published + draftWithEntry, never privateDraft.
	offRec := f.do(http.MethodGet, "/api/finance/events", "", eventsIP, officer, nil)
	if offRec.Code != 200 {
		t.Fatalf("officer events = %d %s", offRec.Code, offRec.Body)
	}
	var offOpts []financeEventOptionDTO
	if err := json.Unmarshal(offRec.Body.Bytes(), &offOpts); err != nil {
		t.Fatal(err)
	}
	if len(offOpts) != 3 {
		t.Fatalf("officer visible events = %d, want 3", len(offOpts))
	}

	stuRec := f.do(http.MethodGet, "/api/finance/events", "", eventsIP, student, nil)
	if stuRec.Code != 200 {
		t.Fatalf("student events = %d %s", stuRec.Code, stuRec.Body)
	}
	var stuOpts []financeEventOptionDTO
	if err := json.Unmarshal(stuRec.Body.Bytes(), &stuOpts); err != nil {
		t.Fatal(err)
	}
	if len(stuOpts) != 2 {
		t.Fatalf("student visible events = %d (%+v), want 2", len(stuOpts), stuOpts)
	}
	for _, opt := range stuOpts {
		if opt.ID == privateDraft {
			t.Fatalf("student list exposed private draft with no entries: %+v", opt)
		}
	}

	// Student cannot query report for invisible draft Event (404 not_found).
	wantResponse(t, f.do(http.MethodGet, "/api/finance/report?eventId="+privateDraft, "", eventsIP, student, nil), 404, `{"error":"not_found"}`)
	wantResponse(t, f.do(http.MethodGet, "/api/finance/report?eventId=00000000-0000-4000-8000-000000000099", "", eventsIP, officer, nil), 404, `{"error":"not_found"}`)
	wantResponse(t, f.do(http.MethodGet, "/api/finance/report?from=2026-10-01&eventId="+pubEv, "", eventsIP, officer, nil), 422, `{"error":"invalid_range"}`)

	// Full Event filter without date range sums all 3 entries of pubEv (60000 income, -15000 expense, 45000 net).
	allRec := f.do(http.MethodGet, "/api/finance/report?eventId="+pubEv, "", eventsIP, student, nil)
	if allRec.Code != 200 {
		t.Fatalf("event report = %d %s", allRec.Code, allRec.Body)
	}
	var allRep filteredReportDTO
	if err := json.Unmarshal(allRec.Body.Bytes(), &allRep); err != nil {
		t.Fatal(err)
	}
	if allRep.EventID != pubEv || allRep.EventTitle != "Festival de Bandas" || allRep.OpeningCents != 0 || allRep.IncomeCents != 60000 || allRep.ExpenseCents != -15000 || allRep.ClosingCents != 45000 || allRep.NetCents == nil || *allRep.NetCents != 45000 || len(allRep.Entries) != 3 {
		t.Fatalf("unexpected all-dates event report: %+v", allRep)
	}
	if len(allRep.EventTotals) != 1 || allRep.EventTotals[0].NetCents != 45000 {
		t.Fatalf("unexpected eventTotals in event report: %+v", allRep.EventTotals)
	}

	// Combined date range + eventId isolates September opening balance of pubEv only.
	octRec := f.do(http.MethodGet, "/api/finance/report?from=2026-10-01&to=2026-10-31&eventId="+pubEv, "", eventsIP, officer, nil)
	if octRec.Code != 200 {
		t.Fatalf("oct event report = %d %s", octRec.Code, octRec.Body)
	}
	var octRep filteredReportDTO
	if err := json.Unmarshal(octRec.Body.Bytes(), &octRep); err != nil {
		t.Fatal(err)
	}
	if octRep.OpeningCents != 10000 || octRep.IncomeCents != 50000 || octRep.ExpenseCents != -15000 || octRep.ClosingCents != 45000 || len(octRep.Entries) != 2 {
		t.Fatalf("unexpected october event report: %+v", octRep)
	}

	csvRec := f.do(http.MethodGet, "/api/finance/report.csv?eventId="+pubEv, "", eventsIP, student, nil)
	if csvRec.Code != 200 || !strings.Contains(csvRec.Body.String(), "Entradas") || strings.Contains(csvRec.Body.String(), "Otro ingreso general") {
		t.Fatalf("unexpected event CSV: %d %s", csvRec.Code, csvRec.Body.String())
	}
}

func TestAccountabilityReportEventTotalsAndLegacyCompat(t *testing.T) {
	ctx := integration(t)
	f, officer, student, _, _, alquileres, ventas, _ := setupBudgetActualFixture(t, ctx)
	if rec := f.do(http.MethodPost, "/api/school-years", `{"name":"2026"}`, eventsIP, officer, nil); rec.Code != 201 {
		t.Fatalf("create school year = %d %s", rec.Code, rec.Body)
	}

	ev1 := seedTestCalendarEvent(t, f, officer, "Peña Original", "2026-10-02", "2026-10-02", "cultural", false)
	ev2 := seedTestCalendarEvent(t, f, officer, "Feria Solidaria", "2026-10-03", "2026-10-03", "solidaria", true)

	postEntry := func(cat, dir, date string, amount int64, desc, evID string) string {
		evField := ""
		if evID != "" {
			evField = fmt.Sprintf(`,"eventId":%q`, evID)
		}
		rec := f.do(http.MethodPost, "/api/finance/entries", fmt.Sprintf(`{"categoryId":%q,"direction":%q,"date":%q,"amountCents":%d,"description":%q%s}`, cat, dir, date, amount, desc, evField), eventsIP, officer, nil)
		if rec.Code != 201 {
			t.Fatalf("post entry = %d %s", rec.Code, rec.Body)
		}
		var out struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out.ID
	}

	postEntry(ventas, "income", "2026-10-02", 40000, "Buffet", ev1)
	expID := postEntry(alquileres, "expense", "2026-10-02", 12000, "Flete", ev1)
	// Reversing Flete cancels ev1's expenseCents back to 0 cleanly without inflating incomeCents.
	if rec := f.do(http.MethodPost, "/api/finance/entries/"+expID+"/reversal", "", eventsIP, officer, nil); rec.Code != 201 {
		t.Fatalf("reverse flete = %d %s", rec.Code, rec.Body)
	}
	postEntry(ventas, "income", "2026-10-03", 10000, "Donación", ev2)
	postEntry(alquileres, "expense", "2026-10-03", 25000, "Cajas", ev2)
	postEntry(ventas, "income", "2026-10-04", 5000, "Rifa sin evento", "")

	pubRec := f.do(http.MethodPost, acctPath, `{"from":"2026-10-01","to":"2026-11-14","term":"Gestión 2026"}`, eventsIP, officer, nil)
	if pubRec.Code != 201 {
		t.Fatalf("publish accountability = %d %s", pubRec.Code, pubRec.Body)
	}
	var published acctEventReportDTO
	if err := json.Unmarshal(pubRec.Body.Bytes(), &published); err != nil {
		t.Fatal(err)
	}
	if len(published.EventTotals) != 2 {
		t.Fatalf("eventTotals = %+v, want 2 items", published.EventTotals)
	}
	// Sorted alphabetically: Feria Solidaria, Peña Original.
	if published.EventTotals[0].EventID != ev2 || published.EventTotals[0].IncomeCents != 10000 || published.EventTotals[0].ExpenseCents != -25000 || published.EventTotals[0].NetCents != -15000 {
		t.Fatalf("unexpected Feria Solidaria totals: %+v", published.EventTotals[0])
	}
	if published.EventTotals[1].EventID != ev1 || published.EventTotals[1].EventTitle != "Peña Original" || published.EventTotals[1].IncomeCents != 40000 || published.EventTotals[1].ExpenseCents != 0 || published.EventTotals[1].NetCents != 40000 {
		t.Fatalf("unexpected Peña Original totals (reversal check): %+v", published.EventTotals[1])
	}

	// Rename ev1 after publishing -> frozen accountability snapshot retains "Peña Original".
	patchRec := f.do(http.MethodPatch, "/api/events/"+ev1, `{"title":"Peña Renombrada"}`, eventsIP, officer, nil)
	decodeCalendarEvent(t, patchRec, http.StatusOK)

	getRec := f.do(http.MethodGet, acctPath+"/"+published.ID, "", eventsIP, student, nil)
	if getRec.Code != 200 {
		t.Fatalf("get published report = %d %s", getRec.Code, getRec.Body)
	}
	var reread acctEventReportDTO
	if err := json.Unmarshal(getRec.Body.Bytes(), &reread); err != nil {
		t.Fatal(err)
	}
	if reread.EventTotals[1].EventTitle != "Peña Original" {
		t.Fatalf("frozen snapshot mutated title to %q", reread.EventTotals[1].EventTitle)
	}

	// Pre-existing report JSON without eventTotals still deserializes cleanly with empty array.
	var officerUser, legacyID string
	if err := tdb.Super.QueryRow(ctx, `SELECT id::text FROM users LIMIT 1`).Scan(&officerUser); err != nil {
		t.Fatal(err)
	}
	if err := tdb.Super.QueryRow(ctx, `
		INSERT INTO finance_accountability_reports(tenant_id, period_from, period_to, term, published_by, published_by_name, report)
		VALUES ($1, '2025-03-01', '2025-11-30', 'Gestión 2025', $2, 'Ana Ficticia', '{"openingCents":0,"closingCents":1000,"entries":[],"totals":[],"dues":[]}'::jsonb)
		RETURNING id::text`, f.tenant, officerUser).Scan(&legacyID); err != nil {
		t.Fatal(err)
	}
	legacyRec := f.do(http.MethodGet, acctPath+"/"+legacyID, "", eventsIP, student, nil)
	if legacyRec.Code != 200 {
		t.Fatalf("legacy accountability read = %d %s", legacyRec.Code, legacyRec.Body)
	}
	var legacyDTO acctEventReportDTO
	if err := json.Unmarshal(legacyRec.Body.Bytes(), &legacyDTO); err != nil {
		t.Fatal(err)
	}
	if legacyDTO.EventTotals == nil || len(legacyDTO.EventTotals) != 0 {
		t.Fatalf("expected non-nil empty eventTotals for legacy report, got %#v", legacyDTO.EventTotals)
	}
}
