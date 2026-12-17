package httpapi_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestOfficerFieldLimits(t *testing.T) {
	ctx := integration(t)
	f, officer, student, admin, noMFA, _, _, _ := setupBudgetActualFixture(t, ctx)
	_, veedor, _, _ := f.signInMFA(t, ctx, "veedor")
	const (
		ip         = "198.51.100.165"
		headings   = "/api/contacts/headings"
		categories = "/api/finance/categories"
		budgets    = "/api/event-budgets"
		entries    = "/api/finance/entries"
	)

	type result struct{ ID, EventID, Name, Description string }
	type operation struct {
		label, method, path, format string
		max, bodyLimit              int
	}
	var writes []operation
	atMax := func(label, method, path, format string, max, bodyLimit int) result {
		t.Helper()
		writes = append(writes, operation{label, method, path, format, max, bodyLimit})
		status, char := 201, "🌍"
		if method != "POST" {
			status, char = 200, "🌎"
		}
		value := strings.Repeat(char, max)
		body := fmt.Sprintf(format, " "+value+" ")
		got := decodeJSON[result](t, f.do(method, path, body, ip, officer, nil), status)
		if got.ID == "" || strings.TrimSpace(got.Name+got.Description) != value {
			t.Fatalf("%s: missing ID or changed value at maximum", label)
		}
		return got
	}

	const name = `{"name":%q}`
	const category = `{"name":%q,"direction":"expense"}`
	h := atMax("create heading", "POST", headings, name, 60, 4096)
	atMax("rename heading", "PATCH", headings+"/"+h.ID, name, 60, 4096)
	c := atMax("add category", "POST", categories, category, 60, 4096)
	atMax("rename category", "PATCH", categories+"/"+c.ID, name, 60, 4096)

	const budget = `{"name":%q,"startsOn":"2026-09-21","endsOn":"2026-09-25"}`
	decodeJSON[result](t, f.do("POST", "/api/school-years", `{"name":"2026"}`, ip, officer, nil), 201)
	eventID := seedTestCalendarEvent(t, f, officer, "Example", "2026-09-21", "2026-09-25", "cultural", false)
	createBudget := fmt.Sprintf(`{"name":%%q,"startsOn":"2026-09-21","endsOn":"2026-09-25","eventId":%q}`, eventID)
	b := atMax("create budget", "POST", budgets, createBudget, 120, 4096)
	detail := budgets + "/" + b.ID
	atMax("edit budget", "PUT", detail, budget, 120, 4096)
	contact := decodeJSON[contactDTO](t, f.do("POST", "/api/contacts",
		fmt.Sprintf(`{"name":"Example","headingId":%q}`, h.ID), ip, officer, nil), 201)
	price := decodeJSON[referencePriceDTO](t, f.do("POST", "/api/contacts/"+contact.ID+"/reference-prices",
		`{"description":"Example","amountCents":100,"date":"2026-09-01"}`, ip, officer, nil), 201)
	line := fmt.Sprintf(`{"kind":"cost","description":%%q,"headingId":%q,"contactId":%q,"referencePriceId":%q,"quantity":1,"unitAmountCents":100,"day":"2026-09-21"}`,
		h.ID, contact.ID, price.ID)
	l := atMax("add line", "POST", detail+"/lines", line, 200, 4096)
	atMax("edit line", "PUT", detail+"/lines/"+l.ID, line, 200, 4096)
	entry := fmt.Sprintf(`{"description":%%q,"direction":"expense","date":"2026-09-21","amountCents":100,"categoryId":%q,"eventId":%q,"eventBudgetId":%q,"headingId":%q}`,
		c.ID, b.EventID, b.ID, h.ID)
	atMax("record entry", "POST", entries, entry, 500, 8192)

	t.Run("same names in another school", func(t *testing.T) {
		other := newFixture(t, ctx)
		_, token, _, _ := other.signInMFA(t, ctx, "officer")
		value := strings.Repeat("🌎", 60)
		for path, format := range map[string]string{headings: name, categories: category} {
			got := decodeJSON[result](t, other.do("POST", path, fmt.Sprintf(format, value), ip, token, nil), 201)
			if got.Name != value || got.ID == h.ID || got.ID == c.ID {
				t.Fatalf("%s: expected an independent record", path)
			}
		}
	})

	before := make(map[string]string)
	for _, path := range []string{headings, "/api/contacts", categories, budgets, detail, entries} {
		rec := f.do("GET", path, "", ip, officer, nil)
		if rec.Code != 200 {
			t.Fatalf("snapshot %s: %d", path, rec.Code)
		}
		before[path] = rec.Body.String()
	}
	for _, op := range writes {
		t.Run(op.label, func(t *testing.T) {
			reject := func(t *testing.T, token, body string, status int, code string) {
				t.Helper()
				wantResponse(t, f.do(op.method, op.path, body, ip, token, nil), status, fmt.Sprintf(`{"error":%q}`, code))
				for path, snapshot := range before {
					rec := f.do("GET", path, "", ip, officer, nil)
					if rec.Code != 200 || rec.Body.String() != snapshot {
						t.Fatalf("%s after %s: status %d or changed state", path, code, rec.Code)
					}
				}
			}
			over := fmt.Sprintf(op.format, strings.Repeat("ñ", op.max+1))
			t.Run("max plus one", func(t *testing.T) {
				code := "name_too_long"
				if strings.Contains(op.format, `"description"`) {
					code = "description_too_long"
				}
				reject(t, officer, over, 422, code)
			})
			if strings.HasPrefix(op.path, categories) {
				t.Run("318 characters", func(t *testing.T) {
					reject(t, officer, fmt.Sprintf(op.format, strings.Repeat("x", 318)), 422, "name_too_long")
				})
			}
			large := over + strings.Repeat(" ", op.bodyLimit+1-len(over))
			t.Run("authorization first", func(t *testing.T) {
				reject(t, noMFA, over, 403, "mfa_required")
				reject(t, noMFA, large, 403, "mfa_required")
				for _, token := range []string{student, admin, veedor} {
					reject(t, token, over, 403, "forbidden")
				}
			})
			t.Run("body cap", func(t *testing.T) {
				reject(t, officer, large, 413, "body_too_large")
				reject(t, officer, "{"+strings.Repeat(" ", op.bodyLimit-1), 400, "bad_request")
				reject(t, officer, "}"+large[1:], 413, "body_too_large")
			})
			t.Run("strict JSON", func(t *testing.T) {
				for _, body := range []string{"{", `{"unknown":true}`, "{} {}"} {
					reject(t, officer, body, 400, "bad_request")
				}
			})
		})
	}
}
