package db_test

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/pressly/goose/v3"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/db"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/migrations"
)

func TestSchoolYearsMigrationConstraints(t *testing.T) {
	ctx := integration(t)
	if _, err := migrations.FS.ReadFile("00047_school_years.sql"); err != nil {
		t.Fatalf("missing migration 00047_school_years.sql: %v", err)
	}
	t.Cleanup(func() {
		_, _ = env.super.Exec(context.Background(), `DELETE FROM school_years WHERE tenant_id IN ($1, $2)`, env.tenantA, env.tenantB)
	})

	var grants string
	if err := env.super.QueryRow(ctx, `
		SELECT coalesce(string_agg(privilege_type, ',' ORDER BY privilege_type), '')
		FROM information_schema.role_table_grants
		WHERE grantee = 'ce_app' AND table_name = 'school_years'`).Scan(&grants); err != nil {
		t.Fatal(err)
	}
	if grants != "INSERT,SELECT,UPDATE" {
		t.Fatalf("ce_app grants = %q, want INSERT,SELECT,UPDATE", grants)
	}

	var forced bool
	if err := env.super.QueryRow(ctx, `SELECT relforcerowsecurity FROM pg_class WHERE relname = 'school_years'`).Scan(&forced); err != nil || !forced {
		t.Fatalf("relforcerowsecurity = %v err = %v, want true", forced, err)
	}

	for _, q := range []string{
		`INSERT INTO school_years (tenant_id, name) VALUES ($1, '')`,
		`INSERT INTO school_years (tenant_id, name) VALUES ($1, '   ')`,
		fmt.Sprintf(`INSERT INTO school_years (tenant_id, name) VALUES ($1, '%s')`, strings.Repeat("a", 81)),
		`INSERT INTO school_years (tenant_id, name, status) VALUES ($1, '2026', 'draft')`,
		`INSERT INTO school_years (tenant_id, name, status, closed_at) VALUES ($1, '2026', 'active', now())`,
		`INSERT INTO school_years (tenant_id, name, status, closed_at) VALUES ($1, '2026', 'closed', NULL)`,
		`INSERT INTO school_years (tenant_id, name, champion_course_ids) VALUES ($1, '2026', '{}'::jsonb)`,
	} {
		err := db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
			_, execErr := tx.Exec(ctx, q, env.tenantA)
			return execErr
		})
		wantPgError(t, err, "23514")
	}

	var yearA1, yearB1 string
	if err := db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO school_years (tenant_id, name) VALUES ($1, '2026') RETURNING id::text`, env.tenantA).Scan(&yearA1)
	}); err != nil {
		t.Fatalf("insert tenant A active year: %v", err)
	}

	// Only one active School year per School.
	err := db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(ctx, `INSERT INTO school_years (tenant_id, name) VALUES ($1, '2027')`, env.tenantA)
		return execErr
	})
	wantPgError(t, err, "23505")

	// Another School can hold its own active School year with the same name.
	if err := db.WithTenant(ctx, env.app, env.tenantB, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO school_years (tenant_id, name) VALUES ($1, '2026') RETURNING id::text`, env.tenantB).Scan(&yearB1)
	}); err != nil {
		t.Fatalf("insert tenant B active year: %v", err)
	}

	// DELETE is not granted to ce_app.
	wantPgError(t, db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(ctx, `DELETE FROM school_years WHERE id = $1`, yearA1)
		return execErr
	}), "42501")

	// Closing tenant A's active year frees the active slot while keeping trimmed name uniqueness.
	if err := db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(ctx, `UPDATE school_years SET status = 'closed', closed_at = now() WHERE tenant_id = $1 AND id = $2`, env.tenantA, yearA1)
		return execErr
	}); err != nil {
		t.Fatalf("close tenant A year: %v", err)
	}

	wantPgError(t, db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(ctx, `INSERT INTO school_years (tenant_id, name) VALUES ($1, ' 2026 ')`, env.tenantA)
		return execErr
	}), "23505")

	if err := db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(ctx, `INSERT INTO school_years (tenant_id, name) VALUES ($1, '2027')`, env.tenantA)
		return execErr
	}); err != nil {
		t.Fatalf("insert tenant A next active year after close: %v", err)
	}

	// Cross-tenant isolation under forced RLS.
	if err := db.WithTenant(ctx, env.app, env.tenantB, func(tx pgx.Tx) error {
		var foreignCount int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM school_years WHERE tenant_id = $1`, env.tenantA).Scan(&foreignCount); err != nil {
			return err
		}
		if foreignCount != 0 {
			t.Fatalf("tenant B saw %d rows of tenant A", foreignCount)
		}
		tag, err := tx.Exec(ctx, `UPDATE school_years SET name = 'Hijacked' WHERE id = $1`, yearA1)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 0 {
			t.Fatalf("cross-tenant update affected %d rows, want 0", tag.RowsAffected())
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	wantPgError(t, db.WithTenant(ctx, env.app, env.tenantB, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(ctx, `INSERT INTO school_years (tenant_id, name) VALUES ($1, '2028')`, env.tenantA)
		return execErr
	}), "42501")
}

func TestSchoolYearsMigrationUpAndDown(t *testing.T) {
	ctx := integration(t)
	if _, err := env.super.Exec(ctx, `CREATE DATABASE school_years_migration_check`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = env.super.Exec(context.Background(), `DROP DATABASE IF EXISTS school_years_migration_check`)
	})
	cfg, err := pgx.ParseConfig(env.superDSN)
	if err != nil {
		t.Fatal(err)
	}
	dsn := fmt.Sprintf("postgres://%s:%s@%s:%d/school_years_migration_check?sslmode=disable", cfg.User, cfg.Password, cfg.Host, cfg.Port)
	sqlDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	state := func() (table, forced, activeIdx, nameIdx bool) {
		t.Helper()
		if err := sqlDB.QueryRowContext(ctx, `
			SELECT to_regclass('school_years') IS NOT NULL,
			       coalesce((SELECT relforcerowsecurity FROM pg_class WHERE relname = 'school_years'), false),
			       EXISTS (SELECT FROM pg_indexes WHERE tablename = 'school_years' AND indexname = 'school_years_one_active_per_tenant_idx'),
			       EXISTS (SELECT FROM pg_indexes WHERE tablename = 'school_years' AND indexname = 'school_years_tenant_name_ci_idx')`).
			Scan(&table, &forced, &activeIdx, &nameIdx); err != nil {
			t.Fatal(err)
		}
		return table, forced, activeIdx, nameIdx
	}

	if _, err := p.UpTo(ctx, 46); err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 47); err != nil {
		t.Fatalf("up: %v", err)
	}
	if tbl, forced, activeIdx, nameIdx := state(); !tbl || !forced || !activeIdx || !nameIdx {
		t.Fatalf("after up: table=%t forced=%t activeIdx=%t nameIdx=%t; want all true", tbl, forced, activeIdx, nameIdx)
	}
	if _, err := p.DownTo(ctx, 46); err != nil {
		t.Fatalf("down: %v", err)
	}
	if tbl, _, _, _ := state(); tbl {
		t.Fatalf("after down: school_years still exists")
	}
	if _, err := p.UpTo(ctx, 47); err != nil {
		t.Fatalf("re-up: %v", err)
	}
}
