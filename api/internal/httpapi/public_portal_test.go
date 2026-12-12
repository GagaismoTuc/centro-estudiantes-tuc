package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	yaml "go.yaml.in/yaml/v3"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal"
)

func TestPublicSchoolOpenAPIContract(t *testing.T) {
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
	getOp := obj(obj(paths["/public/schools/{slug}"], "paths./public/schools/{slug}")["get"], "get")
	responses := obj(getOp["responses"], "responses")
	if got := fmt.Sprint(obj(obj(obj(obj(responses["200"], "200")["content"], "200.content")["application/json"], "200.json")["schema"], "200.schema")["$ref"]); got != "#/components/schemas/PublicSchool" {
		t.Fatalf("200 schema $ref = %q, want #/components/schemas/PublicSchool", got)
	}
	if got := fmt.Sprint(obj(obj(obj(obj(responses["404"], "404")["content"], "404.content")["application/json"], "404.json")["schema"], "404.schema")["$ref"]); got != "#/components/schemas/NotFoundError" {
		t.Fatalf("404 schema $ref = %q, want #/components/schemas/NotFoundError", got)
	}

	schemas := obj(obj(spec["components"], "components")["schemas"], "schemas")
	pub := obj(schemas["PublicSchool"], "PublicSchool")
	if ap, ok := pub["additionalProperties"].(bool); !ok || ap {
		t.Fatalf("PublicSchool.additionalProperties = %v, want false", pub["additionalProperties"])
	}

	props := obj(pub["properties"], "PublicSchool.properties")
	wantKeys := []string{"publicAccountabilityEnabled", "schoolName", "schoolYears", "slug"}
	gotKeys := make([]string, 0, len(props))
	for k := range props {
		gotKeys = append(gotKeys, k)
	}
	slices.Sort(gotKeys)
	if !slices.Equal(gotKeys, wantKeys) {
		t.Fatalf("PublicSchool properties = %v, want %v", gotKeys, wantKeys)
	}
	for _, piiKey := range []string{"id", "email", "fullName", "documentNumber", "recordedByName", "publishedByName"} {
		if _, exists := props[piiKey]; exists {
			t.Fatalf("PublicSchool must exclude PII key %q", piiKey)
		}
	}

	rawReq, ok := pub["required"].([]any)
	if !ok {
		t.Fatalf("PublicSchool.required missing or not a list: %T", pub["required"])
	}
	gotReq := make([]string, len(rawReq))
	for i, v := range rawReq {
		gotReq[i] = fmt.Sprint(v)
	}
	slices.Sort(gotReq)
	if !slices.Equal(gotReq, wantKeys) {
		t.Fatalf("PublicSchool.required = %v, want %v", gotReq, wantKeys)
	}

	psy := obj(schemas["PublicSchoolYear"], "PublicSchoolYear")
	if ap, ok := psy["additionalProperties"].(bool); !ok || ap {
		t.Fatalf("PublicSchoolYear.additionalProperties = %v, want false", psy["additionalProperties"])
	}
	psyProps := obj(psy["properties"], "PublicSchoolYear.properties")
	wantYearKeys := []string{"championCourseIds", "closedAt", "id", "name", "status"}
	gotYearKeys := make([]string, 0, len(psyProps))
	for k := range psyProps {
		gotYearKeys = append(gotYearKeys, k)
	}
	slices.Sort(gotYearKeys)
	if !slices.Equal(gotYearKeys, wantYearKeys) {
		t.Fatalf("PublicSchoolYear properties = %v, want %v", gotYearKeys, wantYearKeys)
	}
	for _, piiKey := range []string{"recordedBy", "recordedByName", "publishedBy", "publishedByName", "fullName", "documentNumber", "email"} {
		if _, exists := psyProps[piiKey]; exists {
			t.Fatalf("PublicSchoolYear must exclude PII key %q", piiKey)
		}
	}
	rawYearReq, ok := psy["required"].([]any)
	if !ok {
		t.Fatalf("PublicSchoolYear.required missing or not a list: %T", psy["required"])
	}
	gotYearReq := make([]string, len(rawYearReq))
	for i, v := range rawYearReq {
		gotYearReq[i] = fmt.Sprint(v)
	}
	slices.Sort(gotYearReq)
	if !slices.Equal(gotYearReq, wantYearKeys) {
		t.Fatalf("PublicSchoolYear.required = %v, want %v", gotYearReq, wantYearKeys)
	}
}

func TestPortalWithSchoolReadOnly(t *testing.T) {
	ctx := integration(t)
	var schoolA, schoolB string
	if err := tdb.Super.QueryRow(ctx, `INSERT INTO organizations (kind, name, slug) VALUES ('school', 'Portal RO A', 'portal-ro-a') RETURNING id::text`).Scan(&schoolA); err != nil {
		t.Fatal(err)
	}
	if err := tdb.Super.QueryRow(ctx, `INSERT INTO organizations (kind, name, slug) VALUES ('school', 'Portal RO B', 'portal-ro-b') RETURNING id::text`).Scan(&schoolB); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = tdb.Super.Exec(context.Background(), `DELETE FROM roster_members WHERE tenant_id IN ($1, $2)`, schoolA, schoolB)
		_, _ = tdb.Super.Exec(context.Background(), `DELETE FROM organizations WHERE id IN ($1, $2)`, schoolA, schoolB)
	})
	if _, err := tdb.Super.Exec(ctx, `
		INSERT INTO roster_members (tenant_id, full_name, document_number) VALUES
			($1, 'Ana Minor', '40111222'),
			($2, 'Beto Minor', '40222333')`, schoolA, schoolB); err != nil {
		t.Fatal(err)
	}

	store := portal.NewStore(tdb.App)
	if err := store.WithSchoolReadOnly(ctx, "portal-ro-a", func(tx pgx.Tx, school portal.SchoolIdentity) error {
		if school.ID != schoolA || school.Name != "Portal RO A" || school.Slug != "portal-ro-a" {
			t.Fatalf("unexpected identity: %+v", school)
		}
		var ro, tenantSetting string
		if err := tx.QueryRow(ctx, `SELECT current_setting('transaction_read_only'), current_setting('app.tenant_id', true)`).
			Scan(&ro, &tenantSetting); err != nil {
			return err
		}
		if ro != "on" || tenantSetting != schoolA {
			t.Fatalf("ro=%q app.tenant_id=%q; want on / %s", ro, tenantSetting, schoolA)
		}

		// Savepoint preserves the outer read-only tx while proving PostgreSQL refuses writes inside it.
		var writeErr error
		_ = pgx.BeginFunc(ctx, tx, func(sp pgx.Tx) error {
			_, writeErr = sp.Exec(ctx,
				`INSERT INTO roster_members (tenant_id, full_name, document_number) VALUES ($1, 'Should Fail', '49999999')`,
				schoolA)
			return writeErr
		})
		var pgErr *pgconn.PgError
		if !errors.As(writeErr, &pgErr) || pgErr.Code != "25006" {
			t.Fatalf("write err = %v, want SQLSTATE 25006", writeErr)
		}

		rows, err := tx.Query(ctx, `SELECT full_name FROM roster_members ORDER BY full_name`)
		if err != nil {
			return err
		}
		defer rows.Close()
		var names []string
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				return err
			}
			names = append(names, name)
		}
		if !slices.Equal(names, []string{"Ana Minor"}) {
			t.Fatalf("visible roster_members = %v, want [Ana Minor]", names)
		}
		return rows.Err()
	}); err != nil {
		t.Fatalf("WithSchoolReadOnly: %v", err)
	}
}

func TestPublicSchoolPortalFoundation(t *testing.T) {
	ctx := integration(t)
	f := newFixture(t, ctx)
	const ip = "198.51.100.184"
	const (
		adminEmail   = "directora-portal@example.com"
		officerEmail = "tesorero-portal@example.com"
		minorName    = "Juana Menor"
		minorDNI     = "45123456"
	)

	adminID := f.seedUser(t, ctx, adminEmail, "school_admin")
	officerID := f.seedUser(t, ctx, officerEmail, "officer")
	if _, err := tdb.Super.Exec(ctx,
		`INSERT INTO roster_members (tenant_id, full_name, document_number) VALUES ($1, $2, $3)`,
		f.tenant, minorName, minorDNI); err != nil {
		t.Fatal(err)
	}
	if err := portal.SetSchoolSlug(ctx, tdb.Super, f.tenant, "escuela-normal-1"); err != nil {
		t.Fatal(err)
	}

	var schoolB, muniID string
	if err := tdb.Super.QueryRow(ctx,
		`INSERT INTO organizations (kind, name) VALUES ('school', 'School B Unassigned') RETURNING id::text`).Scan(&schoolB); err != nil {
		t.Fatal(err)
	}
	if err := tdb.Super.QueryRow(ctx,
		`INSERT INTO organizations (kind, name, slug) VALUES ('municipality', 'Muni Tucuman', 'muni-tucuman') RETURNING id::text`).Scan(&muniID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = tdb.Super.Exec(context.Background(), `DELETE FROM organizations WHERE id IN ($1, $2)`, schoolB, muniID)
	})

	otherFixture := newFixture(t, ctx)
	otherFixture.seedUser(t, ctx, "otra-escuela-user@example.com", "student")
	tokenB := otherFixture.loginOK(t, "otra-escuela-user@example.com")

	checkPublicHit := func(token, slug, wantName string) {
		t.Helper()
		rec := f.do(http.MethodGet, "/api/public/schools/"+slug, "", ip, token, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /api/public/schools/%s status = %d, want 200 (body %s)", slug, rec.Code, rec.Body)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
			t.Fatalf("Content-Type = %q, want application/json", ct)
		}
		var payload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		keys := make([]string, 0, len(payload))
		for k := range payload {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		if !slices.Equal(keys, []string{"publicAccountabilityEnabled", "schoolName", "schoolYears", "slug"}) {
			t.Fatalf("keys = %v, want exact public DTO fields only", keys)
		}
		years, ok := payload["schoolYears"].([]any)
		if !ok || len(years) != 0 {
			t.Fatalf("schoolYears = %#v, want non-nil empty array", payload["schoolYears"])
		}
		if payload["slug"] != slug || payload["schoolName"] != wantName || payload["publicAccountabilityEnabled"] != false {
			t.Fatalf("unexpected payload: %v", payload)
		}
		raw := rec.Body.String()
		for _, forbidden := range []string{adminEmail, officerEmail, minorName, minorDNI, f.tenant, adminID, officerID} {
			if strings.Contains(raw, forbidden) {
				t.Fatalf("public response leaked sensitive value %q: %s", forbidden, raw)
			}
		}
	}

	checkPublicHit("", "escuela-normal-1", f.tenantName)
	checkPublicHit(tokenB, "escuela-normal-1", f.tenantName)

	for _, missing := range []string{
		"no-existe", "muni-tucuman", "UPPER", "bad_slug", "-leading", "trailing-", "double--hyphen",
		"dot.slug", strings.Repeat("a", 65),
	} {
		wantResponse(t, f.do(http.MethodGet, "/api/public/schools/"+missing, "", ip, "", nil), http.StatusNotFound, `{"error":"not_found"}`)
	}

	if err := portal.SetSchoolSlug(ctx, tdb.Super, f.tenant, "normal-2"); err != nil {
		t.Fatal(err)
	}
	wantResponse(t, f.do(http.MethodGet, "/api/public/schools/escuela-normal-1", "", ip, "", nil), http.StatusNotFound, `{"error":"not_found"}`)
	checkPublicHit("", "normal-2", f.tenantName)

	if err := portal.SetSchoolSlug(ctx, tdb.Super, schoolB, "escuela-normal-1"); err != nil {
		t.Fatal(err)
	}
	checkPublicHit("", "escuela-normal-1", "School B Unassigned")
}
