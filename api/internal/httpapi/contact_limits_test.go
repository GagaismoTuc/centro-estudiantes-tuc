package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/contacts"
	yaml "go.yaml.in/yaml/v3"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestContactFieldCaps(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)
	headings := seedHeadingsForTenant(t, ctx, f.tenant)
	_, officer, _, _ := f.signInMFA(t, ctx, "officer")
	const ip = "198.51.100.90"
	for _, tc := range []struct {
		field string
		max   int
		code  string
	}{
		{"name", 120, "name_too_long"}, {"zone", 120, "zone_too_long"},
		{"phone", 30, "phone_too_long"}, {"notes", 2000, "notes_too_long"},
	} {
		t.Run(tc.field, func(t *testing.T) {
			value := strings.Repeat("\u00f1", tc.max)
			if tc.field == "phone" {
				value = strings.Repeat("1-", 15)
			}
			body := map[string]string{"name": "Example", "headingId": headings["gazebos"], tc.field: value}
			raw, _ := json.Marshal(body)
			rec := f.do(http.MethodPost, "/api/contacts", string(raw), ip, officer, nil)
			if rec.Code != http.StatusCreated {
				t.Fatalf("at max: %d %s", rec.Code, rec.Body)
			}
			var contact contactDTO
			if err := json.Unmarshal(rec.Body.Bytes(), &contact); err != nil {
				t.Fatal(err)
			}
			validPatch, _ := json.Marshal(map[string]string{tc.field: value})
			if patched := f.do(http.MethodPatch, "/api/contacts/"+contact.ID, string(validPatch), ip, officer, nil); patched.Code != 200 {
				t.Fatalf("patch at max: %d %s", patched.Code, patched.Body)
			}
			over := strings.Repeat("\u00f1", tc.max+1)
			if tc.field == "phone" {
				over = strings.Repeat("1", 31)
			}
			body[tc.field] = over
			raw, _ = json.Marshal(body)
			wantResponse(t, f.do(http.MethodPost, "/api/contacts", string(raw), ip, officer, nil), 422, fmt.Sprintf(`{"error":%q}`, tc.code))
			patch, _ := json.Marshal(map[string]string{tc.field: over})
			wantResponse(t, f.do(http.MethodPatch, "/api/contacts/"+contact.ID, string(patch), ip, officer, nil), 422, fmt.Sprintf(`{"error":%q}`, tc.code))
		})
	}
}

func TestContactBodyLimit(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)
	h := seedHeadingsForTenant(t, ctx, f.tenant)
	_, officer, _, _ := f.signInMFA(t, ctx, "officer")
	body, _ := json.Marshal(map[string]string{"name": strings.Repeat("\u00f1", 120), "headingId": h["gazebos"], "zone": strings.Repeat("\u00f1", 120), "notes": strings.Repeat("\u00f1", 2000), "phone": strings.Repeat("1-", 15), "email": strings.Repeat("a", 240) + "@example.com"})
	rec := f.do(http.MethodPost, "/api/contacts", string(body), "198.51.100.90", officer, nil)
	if rec.Code != 201 {
		t.Fatalf("full body: %d %s", rec.Code, rec.Body)
	}
	wantResponse(t, f.do(http.MethodPost, "/api/contacts", `{"notes":"`+strings.Repeat("a", 70000)+`"}`, "198.51.100.90", officer, nil), 413, `{"error":"body_too_large"}`)
	var c contactDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ method, path string }{{http.MethodPost, "/api/contacts"}, {http.MethodPatch, "/api/contacts/" + c.ID}} {
		wantResponse(t, f.do(tc.method, tc.path, `{"notes":"`+strings.Repeat("a", 70000)+`"}`, "198.51.100.90", officer, nil), 413, `{"error":"body_too_large"}`)
		wantResponse(t, f.do(tc.method, tc.path, `}`+strings.Repeat("x", 70000), "198.51.100.90", officer, nil), 413, `{"error":"body_too_large"}`)
		for _, body := range []string{`{`, `{"unknown":true}`, `{ } { }`} {
			wantResponse(t, f.do(tc.method, tc.path, body, "198.51.100.90", officer, nil), 400, `{"error":"bad_request"}`)
		}
	}
}

func TestContactPhoneValidationAndStorage(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)
	h := seedHeadingsForTenant(t, ctx, f.tenant)
	_, officer, _, _ := f.signInMFA(t, ctx, "officer")
	const ip = "198.51.100.90"
	for _, tc := range []struct {
		phone string
		valid bool
	}{{"abc", false}, {"12", false}, {"+54 381 555-1234", true}, {"(0381) 555.1234", true}, {"1234567890123456", false}, {"+1 202 555 0100", true}, {"", true}, {"123/456", false}} {
		t.Run(fmt.Sprintf("%q", tc.phone), func(t *testing.T) {
			raw, _ := json.Marshal(map[string]string{"name": "Example", "headingId": h["gazebos"], "phone": " " + tc.phone + " "})
			rec := f.do(http.MethodPost, "/api/contacts", string(raw), ip, officer, nil)
			if !tc.valid {
				wantResponse(t, rec, 422, `{"error":"invalid_phone"}`)
				good, _ := json.Marshal(map[string]string{"name": "Example", "headingId": h["gazebos"]})
				created := f.do(http.MethodPost, "/api/contacts", string(good), ip, officer, nil)
				var c contactDTO
				if err := json.Unmarshal(created.Body.Bytes(), &c); err != nil {
					t.Fatal(err)
				}
				patch, _ := json.Marshal(map[string]string{"phone": tc.phone})
				wantResponse(t, f.do(http.MethodPatch, "/api/contacts/"+c.ID, string(patch), ip, officer, nil), 422, `{"error":"invalid_phone"}`)
				return
			}
			if rec.Code != 201 {
				t.Fatalf("create: %d %s", rec.Code, rec.Body)
			}
			var c contactDTO
			if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
				t.Fatal(err)
			}
			if c.Phone != tc.phone {
				t.Fatalf("stored %q want %q", c.Phone, tc.phone)
			}
			patch, _ := json.Marshal(map[string]string{"phone": " " + tc.phone + " "})
			rec = f.do(http.MethodPatch, "/api/contacts/"+c.ID, string(patch), ip, officer, nil)
			if rec.Code != 200 {
				t.Fatalf("patch: %d %s", rec.Code, rec.Body)
			}
			var updated contactDTO
			if err := json.Unmarshal(rec.Body.Bytes(), &updated); err != nil {
				t.Fatal(err)
			}
			if updated.Phone != tc.phone {
				t.Fatalf("updated phone = %q, want %q", updated.Phone, tc.phone)
			}
		})
	}
}

func TestContactLongNotesAndRejectedWritesPreserveDirectory(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)
	h := seedHeadingsForTenant(t, ctx, f.tenant)
	_, officer, _, _ := f.signInMFA(t, ctx, "officer")
	const ip = "198.51.100.90"
	raw, _ := json.Marshal(map[string]string{"name": "Example", "headingId": h["gazebos"]})
	rec := f.do(http.MethodPost, "/api/contacts", string(raw), ip, officer, nil)
	if rec.Code != 201 {
		t.Fatal(rec.Body.String())
	}
	var c contactDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
		t.Fatal(err)
	}
	before := f.do(http.MethodGet, "/api/contacts", "", ip, officer, nil)
	if before.Code != 200 {
		t.Fatal(before.Body.String())
	}
	for _, method := range []string{http.MethodPost, http.MethodPatch} {
		body := map[string]string{"notes": strings.Repeat("x", 5000)}
		path := "/api/contacts/" + c.ID
		if method == http.MethodPost {
			path = "/api/contacts"
			body["name"] = "Another"
			body["headingId"] = h["gazebos"]
		}
		data, _ := json.Marshal(body)
		wantResponse(t, f.do(method, path, string(data), ip, officer, nil), 422, `{"error":"notes_too_long"}`)
		after := f.do(http.MethodGet, "/api/contacts", "", ip, officer, nil)
		if after.Code != 200 || after.Body.String() != before.Body.String() {
			t.Fatal("rejected write changed directory")
		}
	}
}

func TestContactLimitsAuthorizationFirst(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)
	_, officer := f.signIn(t, ctx, "officer")
	_, admin, _, _ := f.signInMFA(t, ctx, "school_admin")
	_, student := f.signIn(t, ctx, "student")
	_, veedor, _, _ := f.signInMFA(t, ctx, "veedor")
	const ip = "198.51.100.90"
	body, _ := json.Marshal(map[string]string{"name": strings.Repeat("x", 121)})
	for _, method := range []string{http.MethodPost, http.MethodPatch} {
		path := "/api/contacts"
		if method == http.MethodPatch {
			path += "/00000000-0000-0000-0000-000000000000"
		}
		wantResponse(t, f.do(method, path, string(body), ip, officer, nil), 403, `{"error":"mfa_required"}`)
		for _, session := range []string{admin, student, veedor} {
			rec := f.do(method, path, string(body), ip, session, nil)
			if rec.Code != 403 {
				t.Fatalf("%s unauthorized: %d %s", method, rec.Code, rec.Body)
			}
		}
	}
}

func TestSharedContactFieldLimits(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)
	h := seedHeadingsForTenant(t, ctx, f.tenant)
	_, officer, _, _ := f.signInMFA(t, ctx, "officer")
	_, admin, _, _ := f.signInMFA(t, ctx, "school_admin")
	_, veedor, _, _ := f.signInMFA(t, ctx, "veedor")
	const ip = "198.51.100.90"
	name := strings.Repeat("\u00f1", 120)
	zone := strings.Repeat("\u00f1", 120)
	phone := strings.Repeat("1-", 15)
	raw, _ := json.Marshal(map[string]string{"name": name, "headingId": h["gazebos"], "zone": zone, "phone": phone})
	c := decodeJSON[contactDTO](t, f.do(http.MethodPost, "/api/contacts", string(raw), ip, officer, nil), 201)
	share := decodeJSON[shareResponseDTO](t, f.do(http.MethodPost, "/api/contacts/"+c.ID+"/share", "", ip, officer, nil), 201)
	t.Cleanup(func() {
		_, _ = tdb.Super.Exec(context.Background(), `DELETE FROM shared_contacts WHERE id = $1`, share.ID)
	})
	if err := contacts.ApproveShared(ctx, tdb.Super, share.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{officer, admin, veedor} {
		page := decodeJSON[sharedContactPageDTO](t, f.do(http.MethodGet, "/api/shared-contacts", "", ip, token, nil), 200)
		found := false
		for _, item := range page.Items {
			if item.ID == share.ID {
				found = true
				if item.Name != name || item.Zone != zone || item.Phone != phone {
					t.Fatal("shared fields changed")
				}
			}
		}
		if !found {
			t.Fatal("shared contact missing")
		}
	}
}

func TestContactOpenAPIContract(t *testing.T) {
	data, err := os.ReadFile("../../../openapi/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var spec map[string]any
	if err = yaml.Unmarshal(data, &spec); err != nil {
		t.Fatal(err)
	}
	obj := func(v any) map[string]any { return v.(map[string]any) }
	schemas := obj(obj(spec["components"])["schemas"])
	for _, name := range []string{"CreateContactRequest", "UpdateContactRequest"} {
		props := obj(obj(schemas[name])["properties"])
		for field, max := range map[string]int{"name": 120, "phone": 30, "zone": 120, "notes": 2000} {
			if got := obj(props[field])["maxLength"]; got != max {
				t.Fatalf("%s %s = %v", name, field, got)
			}
		}
	}
	paths := obj(spec["paths"])
	for _, op := range [][2]string{{"/contacts", "post"}, {"/contacts/{id}", "patch"}} {
		responses := obj(obj(obj(paths[op[0]])[op[1]])["responses"])
		if !strings.Contains(fmt.Sprint(responses["413"]), "body_too_large") {
			t.Fatalf("%v missing 413", op)
		}
		desc := fmt.Sprint(responses["422"])
		for _, code := range []string{"name_too_long", "zone_too_long", "phone_too_long", "notes_too_long", "invalid_phone"} {
			if !strings.Contains(desc, code) {
				t.Fatalf("%v missing %s", op, code)
			}
		}
	}
}
