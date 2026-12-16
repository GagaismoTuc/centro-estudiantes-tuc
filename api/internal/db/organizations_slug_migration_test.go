package db_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pressly/goose/v3"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/migrations"
)

func TestOrganizationsSlugMigrationConstraints(t *testing.T) {
	ctx := integration(t)
	var created []string
	t.Cleanup(func() {
		for _, id := range created {
			_, _ = env.super.Exec(context.Background(), `DELETE FROM organizations WHERE id = $1`, id)
		}
	})

	insertOrg := func(kind, name string, slug *string) (string, error) {
		var id string
		err := env.super.QueryRow(ctx,
			`INSERT INTO organizations (kind, name, slug) VALUES ($1, $2, $3) RETURNING id::text`,
			kind, name, slug,
		).Scan(&id)
		if err == nil {
			created = append(created, id)
		}
		return id, err
	}

	if _, err := insertOrg("school", "Null Slug 1", nil); err != nil {
		t.Fatalf("first NULL slug: %v", err)
	}
	if _, err := insertOrg("school", "Null Slug 2", nil); err != nil {
		t.Fatalf("second NULL slug: %v", err)
	}

	for _, bad := range []string{"", "-a", "a-", "a--b", "Upper", "escuela_1", "escuela 1", strings.Repeat("a", 65)} {
		s := bad
		_, err := insertOrg("school", "Invalid "+bad, &s)
		wantPgError(t, err, "23514")
	}

	sMax := strings.Repeat("a", 64)
	if _, err := insertOrg("school", "Max Slug", &sMax); err != nil {
		t.Fatalf("64-char slug rejected: %v", err)
	}
	sOne := "z"
	if _, err := insertOrg("school", "One Char Slug", &sOne); err != nil {
		t.Fatalf("1-char slug rejected: %v", err)
	}

	sA := "escuela-normal-1"
	idA, err := insertOrg("school", "Escuela Normal 1", &sA)
	if err != nil {
		t.Fatalf("valid slug: %v", err)
	}
	_, err = insertOrg("school", "Duplicate", &sA)
	wantPgError(t, err, "23505")

	// Updating a school's slug twice replaces and frees its prior slug, and ce_app cannot UPDATE organizations.
	var pgErr *pgconn.PgError
	if _, err := env.app.Exec(ctx, `UPDATE organizations SET slug = 'hijack' WHERE id = $1`, idA); !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Fatalf("ce_app update organizations err = %v, want SQLSTATE 42501", err)
	}
	if _, err := env.super.Exec(ctx, `UPDATE organizations SET slug = 'normal-tuc' WHERE id = $1`, idA); err != nil {
		t.Fatalf("update slug: %v", err)
	}
	idB, err := insertOrg("school", "Reclaimed Slug", &sA)
	if err != nil || idB == "" {
		t.Fatalf("reuse freed slug: %v", err)
	}
}

func TestOrganizationsSlugMigrationUpAndDown(t *testing.T) {
	ctx := integration(t)
	if _, err := env.super.Exec(ctx, `CREATE DATABASE organizations_slug_migration_check`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = env.super.Exec(context.Background(), `DROP DATABASE IF EXISTS organizations_slug_migration_check`)
	})
	cfg, err := pgx.ParseConfig(env.superDSN)
	if err != nil {
		t.Fatal(err)
	}
	dsn := fmt.Sprintf("postgres://%s:%s@%s:%d/organizations_slug_migration_check?sslmode=disable", cfg.User, cfg.Password, cfg.Host, cfg.Port)
	sqlDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	state := func() (col, check, idx bool) {
		t.Helper()
		if err := sqlDB.QueryRowContext(ctx, `
			SELECT EXISTS (SELECT FROM information_schema.columns WHERE table_name = 'organizations' AND column_name = 'slug'),
			       EXISTS (SELECT FROM pg_constraint WHERE conname = 'organizations_slug_format_check'),
			       EXISTS (SELECT FROM pg_indexes WHERE tablename = 'organizations' AND indexname = 'organizations_slug_key')`).
			Scan(&col, &check, &idx); err != nil {
			t.Fatal(err)
		}
		return col, check, idx
	}

	if _, err := p.UpTo(ctx, 45); err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 46); err != nil {
		t.Fatalf("up: %v", err)
	}
	if col, check, idx := state(); !col || !check || !idx {
		t.Fatalf("after up: col=%t check=%t idx=%t; want all true", col, check, idx)
	}
	if _, err := p.DownTo(ctx, 45); err != nil {
		t.Fatalf("down: %v", err)
	}
	if col, check, idx := state(); col || check || idx {
		t.Fatalf("after down: col=%t check=%t idx=%t; want all false", col, check, idx)
	}
}
