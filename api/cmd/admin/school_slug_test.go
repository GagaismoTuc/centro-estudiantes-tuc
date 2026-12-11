package main

import (
	"context"
	"crypto/rand"
	"strings"
	"testing"
)

func TestSchoolSlugCLI(t *testing.T) {
	ctx := integration(t)
	suffix := strings.ToLower(rand.Text())[:8]
	slugA1 := "normal-" + suffix + "-a"
	slugA2 := "normal-" + suffix + "-b"

	var schoolA, schoolB, muniID string
	for _, row := range []struct {
		dst  *string
		kind string
		name string
	}{
		{&schoolA, "school", "CLI School A " + suffix},
		{&schoolB, "school", "CLI School B " + suffix},
		{&muniID, "municipality", "CLI Muni " + suffix},
	} {
		if err := tdb.Super.QueryRow(ctx,
			`INSERT INTO organizations (kind, name) VALUES ($1, $2) RETURNING id::text`,
			row.kind, row.name,
		).Scan(row.dst); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = tdb.Super.Exec(context.Background(), `DELETE FROM organizations WHERE id IN ($1, $2, $3)`, schoolA, schoolB, muniID)
	})

	for _, args := range [][]string{
		{"school"},
		{"school", "other"},
		{"school", "slug"},
		{"school", "slug", "--org-id", schoolA},
		{"school", "slug", "--slug", slugA1},
		{"school", "slug", "--org-id", schoolA, "--slug", slugA1, "extra"},
	} {
		if code, stdout, stderr := runAdminWithEnv(tdb.AppDSN, tdb.SuperDSN, "", args...); code != 2 || stdout != "" || !strings.Contains(stderr, "usage: admin") {
			t.Fatalf("%v: exit=%d stdout=%q stderr=%q; want usage error", args, code, stdout, stderr)
		}
	}

	for _, bad := range []string{"", "Upper", "bad_slug", "-lead", "a--b"} {
		code, stdout, stderr := runAdminWithEnv(tdb.AppDSN, tdb.SuperDSN, "", "school", "slug", "--org-id", schoolA, "--slug", bad)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "slug_invalid") {
			t.Fatalf("bad slug %q: exit=%d stdout=%q stderr=%q; want 2 + slug_invalid", bad, code, stdout, stderr)
		}
	}

	// MIGRATE_DATABASE_URL must connect as the table owner, never ce_app.
	code, stdout, stderr := runAdminWithEnv(tdb.AppDSN, tdb.AppDSN, "", "school", "slug", "--org-id", schoolA, "--slug", slugA1)
	if code != 1 || stdout != "" || !strings.Contains(stderr, "table owner") {
		t.Fatalf("ce_app migrate dsn: exit=%d stdout=%q stderr=%q; want 1 + table owner", code, stdout, stderr)
	}

	code, stdout, stderr = runAdminWithEnv(tdb.AppDSN, tdb.SuperDSN, "", "school", "slug", "--org-id", schoolA, "--slug", slugA1)
	if code != 0 || stderr != "" || stdout != "set school "+schoolA+" slug to "+slugA1+"\n" {
		t.Fatalf("set slugA1: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// Updating School A a second time replaces and frees slugA1 so School B can claim it.
	code, stdout, stderr = runAdminWithEnv(tdb.AppDSN, tdb.SuperDSN, "", "school", "slug", "--org-id", schoolA, "--slug", slugA2)
	if code != 0 || stderr != "" || stdout != "set school "+schoolA+" slug to "+slugA2+"\n" {
		t.Fatalf("set slugA2: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	code, stdout, stderr = runAdminWithEnv(tdb.AppDSN, tdb.SuperDSN, "", "school", "slug", "--org-id", schoolB, "--slug", slugA1)
	if code != 0 || stderr != "" || stdout != "set school "+schoolB+" slug to "+slugA1+"\n" {
		t.Fatalf("claim freed slugA1: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// Assigning an already-used slug fails cleanly without modifying either School.
	code, stdout, stderr = runAdminWithEnv(tdb.AppDSN, tdb.SuperDSN, "", "school", "slug", "--org-id", schoolA, "--slug", slugA1)
	if code != 1 || stdout != "" || stderr != "admin: slug already in use\n" {
		t.Fatalf("duplicate slug: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	var gotA, gotB string
	if err := tdb.Super.QueryRow(ctx, `SELECT slug FROM organizations WHERE id = $1`, schoolA).Scan(&gotA); err != nil {
		t.Fatal(err)
	}
	if err := tdb.Super.QueryRow(ctx, `SELECT slug FROM organizations WHERE id = $1`, schoolB).Scan(&gotB); err != nil {
		t.Fatal(err)
	}
	if gotA != slugA2 || gotB != slugA1 {
		t.Fatalf("slugs after duplicate rejection: A=%q B=%q; want %q / %q", gotA, gotB, slugA2, slugA1)
	}

	for _, id := range []string{"not-a-uuid", "00000000-0000-0000-0000-000000000000", muniID} {
		code, stdout, stderr = runAdminWithEnv(tdb.AppDSN, tdb.SuperDSN, "", "school", "slug", "--org-id", id, "--slug", "free-"+suffix)
		if code != 1 || stdout != "" || stderr != "admin: school not found\n" {
			t.Fatalf("unknown/muni org %q: exit=%d stdout=%q stderr=%q", id, code, stdout, stderr)
		}
	}
}

func TestBootstrapWithSlug(t *testing.T) {
	ctx := integration(t)
	suffix := strings.ToLower(rand.Text())[:8]
	bootSlug := "boot-" + suffix
	email1 := "boot-" + suffix + "@example.com"
	email2 := "boot2-" + suffix + "@example.com"

	code, stdout, stderr := runCLI(adminPassword+"\n",
		"bootstrap", "--org-name", "Bootstrap Slug "+suffix, "--email", email1, "--slug", bootSlug)
	if code != 0 || stderr != "Password: " || !strings.HasPrefix(stdout, "created organization ") {
		t.Fatalf("bootstrap --slug: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	var orgID, gotSlug string
	if err := tdb.Super.QueryRow(ctx,
		`SELECT id::text, slug FROM organizations WHERE name = $1`,
		"Bootstrap Slug "+suffix).Scan(&orgID, &gotSlug); err != nil {
		t.Fatalf("query bootstrapped org: %v", err)
	}
	if gotSlug != bootSlug {
		t.Fatalf("stored slug = %q, want %q", gotSlug, bootSlug)
	}

	orgs, users, members := counts(t, ctx)

	for _, bad := range []string{"", "Upper_Slug"} {
		code, stdout, stderr = runCLI(adminPassword+"\n",
			"bootstrap", "--org-name", "Bad Slug "+suffix, "--email", email2, "--slug", bad)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "slug_invalid") {
			t.Fatalf("invalid bootstrap slug %q: exit=%d stdout=%q stderr=%q", bad, code, stdout, stderr)
		}
	}

	code, stdout, stderr = runCLI(adminPassword+"\n",
		"bootstrap", "--org-name", "Dup Slug "+suffix, "--email", email2, "--slug", bootSlug)
	if code != 1 || stdout != "" || stderr != "Password: admin: slug already in use\n" {
		t.Fatalf("duplicate bootstrap slug: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	if o, u, m := counts(t, ctx); o != orgs || u != users || m != members {
		t.Fatalf("counts changed to %d/%d/%d, want %d/%d/%d", o, u, m, orgs, users, members)
	}
}
