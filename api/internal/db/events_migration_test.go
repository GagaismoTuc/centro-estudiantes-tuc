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

func TestEventsMigrationConstraints(t *testing.T) {
	ctx := integration(t)
	if _, err := migrations.FS.ReadFile("00048_events.sql"); err != nil {
		t.Fatalf("missing migration 00048_events.sql: %v", err)
	}

	var yearA, yearB string
	if err := env.super.QueryRow(ctx, `INSERT INTO school_years (tenant_id, name) VALUES ($1, '2026-ev-test') RETURNING id::text`, env.tenantA).Scan(&yearA); err != nil {
		t.Fatal(err)
	}
	if err := env.super.QueryRow(ctx, `INSERT INTO school_years (tenant_id, name) VALUES ($1, '2026-ev-test') RETURNING id::text`, env.tenantB).Scan(&yearB); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = env.super.Exec(context.Background(), `DELETE FROM event_budgets WHERE tenant_id IN ($1, $2)`, env.tenantA, env.tenantB)
		_, _ = env.super.Exec(context.Background(), `DELETE FROM events WHERE tenant_id IN ($1, $2)`, env.tenantA, env.tenantB)
		_, _ = env.super.Exec(context.Background(), `DELETE FROM school_years WHERE id IN ($1, $2)`, yearA, yearB)
	})

	var grants string
	if err := env.super.QueryRow(ctx, `
		SELECT coalesce(string_agg(privilege_type, ',' ORDER BY privilege_type), '')
		FROM information_schema.role_table_grants
		WHERE grantee = 'ce_app' AND table_name = 'events'`).Scan(&grants); err != nil {
		t.Fatal(err)
	}
	if grants != "INSERT,SELECT,UPDATE" {
		t.Fatalf("ce_app grants = %q, want INSERT,SELECT,UPDATE", grants)
	}

	var forced bool
	if err := env.super.QueryRow(ctx, `SELECT relforcerowsecurity FROM pg_class WHERE relname = 'events'`).Scan(&forced); err != nil || !forced {
		t.Fatalf("relforcerowsecurity = %v err = %v, want true", forced, err)
	}

	invalidChecks := []string{
		`INSERT INTO events (tenant_id, school_year_id, title, starts_on, ends_on, category) VALUES ($1, $2, '', '2026-09-21', '2026-09-21', 'cultural')`,
		`INSERT INTO events (tenant_id, school_year_id, title, starts_on, ends_on, category) VALUES ($1, $2, '   ', '2026-09-21', '2026-09-21', 'cultural')`,
		fmt.Sprintf(`INSERT INTO events (tenant_id, school_year_id, title, starts_on, ends_on, category) VALUES ($1, $2, '%s', '2026-09-21', '2026-09-21', 'cultural')`, strings.Repeat("a", 201)),
		`INSERT INTO events (tenant_id, school_year_id, title, starts_on, ends_on, category) VALUES ($1, $2, 'Torneo', '2026-09-22', '2026-09-21', 'deportiva')`,
		`INSERT INTO events (tenant_id, school_year_id, title, starts_on, ends_on, end_time, category) VALUES ($1, $2, 'Torneo', '2026-09-21', '2026-09-21', '12:00', 'deportiva')`,
		`INSERT INTO events (tenant_id, school_year_id, title, starts_on, ends_on, start_time, end_time, category) VALUES ($1, $2, 'Torneo', '2026-09-21', '2026-09-21', '14:00', '12:00', 'deportiva')`,
		`INSERT INTO events (tenant_id, school_year_id, title, starts_on, ends_on, location, category) VALUES ($1, $2, 'Torneo', '2026-09-21', '2026-09-21', '   ', 'deportiva')`,
		`INSERT INTO events (tenant_id, school_year_id, title, starts_on, ends_on, category) VALUES ($1, $2, 'Torneo', '2026-09-21', '2026-09-21', 'academica')`,
		`INSERT INTO events (tenant_id, school_year_id, title, starts_on, ends_on, category, status) VALUES ($1, $2, 'Torneo', '2026-09-21', '2026-09-21', 'deportiva', 'archived')`,
		`INSERT INTO events (tenant_id, school_year_id, title, starts_on, ends_on, category, status, cancellation_reason) VALUES ($1, $2, 'Torneo', '2026-09-21', '2026-09-21', 'deportiva', 'published', 'Lluvia')`,
		`INSERT INTO events (tenant_id, school_year_id, title, starts_on, ends_on, category, status, cancellation_reason) VALUES ($1, $2, 'Torneo', '2026-09-21', '2026-09-21', 'deportiva', 'cancelled', '   ')`,
	}
	for _, q := range invalidChecks {
		err := db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
			_, execErr := tx.Exec(ctx, q, env.tenantA, yearA)
			return execErr
		})
		wantPgError(t, err, "23514")
	}

	var eventA, eventB string
	if err := db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			INSERT INTO events (tenant_id, school_year_id, title, starts_on, ends_on, category)
			VALUES ($1, $2, 'Semana del Estudiante', '2026-09-21', '2026-09-25', 'recreativa')
			RETURNING id::text`, env.tenantA, yearA).Scan(&eventA)
	}); err != nil {
		t.Fatalf("insert eventA: %v", err)
	}
	if err := db.WithTenant(ctx, env.app, env.tenantB, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			INSERT INTO events (tenant_id, school_year_id, title, starts_on, ends_on, category)
			VALUES ($1, $2, 'Peña Folklórica', '2026-10-10', '2026-10-10', 'cultural')
			RETURNING id::text`, env.tenantB, yearB).Scan(&eventB)
	}); err != nil {
		t.Fatalf("insert eventB: %v", err)
	}

	// DELETE on events is denied for ce_app.
	wantPgError(t, db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(ctx, `DELETE FROM events WHERE id = $1`, eventA)
		return execErr
	}), "42501")

	// Cross-tenant FK rejected even if target UUID exists in tenant B.
	wantPgError(t, db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(ctx, `
			INSERT INTO events (tenant_id, school_year_id, title, starts_on, ends_on, category)
			VALUES ($1, $2, 'Cross Year', '2026-09-21', '2026-09-21', 'institucional')`, env.tenantA, yearB)
		return execErr
	}), "23503")
	wantPgError(t, db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(ctx, `
			INSERT INTO event_budgets (tenant_id, event_id, name, starts_on, ends_on)
			VALUES ($1, $2, 'Cross Budget', '2026-09-21', '2026-09-25')`, env.tenantA, eventB)
		return execErr
	}), "23503")

	// Linking two budgets to the same Event fails unique index (23505).
	if err := db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(ctx, `
			INSERT INTO event_budgets (tenant_id, event_id, name, starts_on, ends_on)
			VALUES ($1, $2, 'Semana Budget', '2026-09-21', '2026-09-25')`, env.tenantA, eventA)
		return execErr
	}); err != nil {
		t.Fatalf("insert budget for eventA: %v", err)
	}
	wantPgError(t, db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(ctx, `
			INSERT INTO event_budgets (tenant_id, event_id, name, starts_on, ends_on)
			VALUES ($1, $2, 'Duplicate Budget', '2026-09-21', '2026-09-25')`, env.tenantA, eventA)
		return execErr
	}), "23505")

	// Deleting referenced Event via superuser hits ON DELETE RESTRICT (23001/23503).
	_, delErr := env.super.Exec(ctx, `DELETE FROM events WHERE tenant_id = $1 AND id = $2`, env.tenantA, eventA)
	wantPgError(t, delErr, "23001")

	// Cross-tenant RLS isolation.
	if err := db.WithTenant(ctx, env.app, env.tenantB, func(tx pgx.Tx) error {
		var foreignCount int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM events WHERE tenant_id = $1`, env.tenantA).Scan(&foreignCount); err != nil {
			return err
		}
		if foreignCount != 0 {
			t.Fatalf("tenant B saw %d tenant A events", foreignCount)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestEventsMigrationUpDownAndBackfill(t *testing.T) {
	ctx := integration(t)
	if _, err := env.super.Exec(ctx, `CREATE DATABASE events_migration_check`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = env.super.Exec(context.Background(), `DROP DATABASE IF EXISTS events_migration_check`)
	})
	cfg, err := pgx.ParseConfig(env.superDSN)
	if err != nil {
		t.Fatal(err)
	}
	dsn := fmt.Sprintf("postgres://%s:%s@%s:%d/events_migration_check?sslmode=disable", cfg.User, cfg.Password, cfg.Host, cfg.Port)
	sqlDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 47); err != nil {
		t.Fatalf("up to 47: %v", err)
	}

	var tNoYear, tWithActive, tClosedYear, userID, activeYearID string
	for _, dst := range []*string{&tNoYear, &tWithActive, &tClosedYear} {
		if err := sqlDB.QueryRowContext(ctx, `INSERT INTO organizations(kind, name) VALUES ('school', 'Backfill School') RETURNING id::text`).Scan(dst); err != nil {
			t.Fatal(err)
		}
		if _, err := sqlDB.ExecContext(ctx, `SELECT seed_finance_categories($1)`, *dst); err != nil {
			t.Fatal(err)
		}
	}
	if err := sqlDB.QueryRowContext(ctx, `INSERT INTO users(email, password_hash) VALUES ('backfill@example.invalid', 'hash') RETURNING id::text`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.QueryRowContext(ctx, `INSERT INTO school_years(tenant_id, name, status) VALUES ($1, '2026', 'active') RETURNING id::text`, tWithActive).Scan(&activeYearID); err != nil {
		t.Fatal(err)
	}
	// Closed year holding name '2026' tests collision-safe year creation during backfill.
	if _, err := sqlDB.ExecContext(ctx, `INSERT INTO school_years(tenant_id, name, status, closed_at) VALUES ($1, '2026', 'closed', now())`, tClosedYear); err != nil {
		t.Fatal(err)
	}

	var bNoYear, bActive, bClosed, headingNoYear, catNoYear string
	if err := sqlDB.QueryRowContext(ctx, `INSERT INTO event_budgets(tenant_id, name, starts_on, ends_on) VALUES ($1, 'Peña Sin Año', '2026-08-10', '2026-08-12') RETURNING id::text`, tNoYear).Scan(&bNoYear); err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.QueryRowContext(ctx, `INSERT INTO event_budgets(tenant_id, name, starts_on, ends_on) VALUES ($1, 'Torneo Con Año', '2026-09-01', '2026-09-05') RETURNING id::text`, tWithActive).Scan(&bActive); err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.QueryRowContext(ctx, `INSERT INTO event_budgets(tenant_id, name, starts_on, ends_on) VALUES ($1, 'Feria Año Cerrado', '2026-10-01', '2026-10-03') RETURNING id::text`, tClosedYear).Scan(&bClosed); err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.QueryRowContext(ctx, `INSERT INTO contact_headings(tenant_id, name) VALUES ($1, 'Sonido') RETURNING id::text`, tNoYear).Scan(&headingNoYear); err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.QueryRowContext(ctx, `SELECT id::text FROM finance_categories WHERE tenant_id = $1 AND name = 'Alquileres' AND direction = 'expense'`, tNoYear).Scan(&catNoYear); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.ExecContext(ctx, `
		INSERT INTO finance_entries(tenant_id, category_id, direction, entry_date, amount_cents, description, recorded_by, recorded_by_name, event_budget_id, heading_id)
		VALUES ($1, $2, 'expense', '2026-08-10', 45000, 'Consola', $3, 'Delegado', $4, $5)`,
		tNoYear, catNoYear, userID, bNoYear, headingNoYear); err != nil {
		t.Fatal(err)
	}

	if _, err := p.UpTo(ctx, 48); err != nil {
		t.Fatalf("up to 48: %v", err)
	}

	// Verify backfill: each budget got a draft Event under an active School year, preserving entries.
	for _, tc := range []struct {
		tenant, budgetID, wantTitle, wantYearID string
	}{
		{tNoYear, bNoYear, "Peña Sin Año", ""},
		{tWithActive, bActive, "Torneo Con Año", activeYearID},
		{tClosedYear, bClosed, "Feria Año Cerrado", ""},
	} {
		var evID, syID, title, status, category string
		if err := sqlDB.QueryRowContext(ctx, `
			SELECT e.id::text, e.school_year_id::text, e.title, e.status, e.category
			FROM event_budgets b
			JOIN events e ON e.tenant_id = b.tenant_id AND e.id = b.event_id
			WHERE b.tenant_id = $1 AND b.id = $2`, tc.tenant, tc.budgetID).Scan(&evID, &syID, &title, &status, &category); err != nil {
			t.Fatalf("backfill query %s: %v", tc.budgetID, err)
		}
		if evID == "" || syID == "" || title != tc.wantTitle || status != "draft" || category != "institucional" {
			t.Fatalf("backfill %s = (%q, %q, %q, %q, %q)", tc.budgetID, evID, syID, title, status, category)
		}
		if tc.wantYearID != "" && syID != tc.wantYearID {
			t.Fatalf("tenant with active year reused %q, want %q", syID, tc.wantYearID)
		}
	}

	var linkedEntries int
	if err := sqlDB.QueryRowContext(ctx, `SELECT count(*) FROM finance_entries WHERE tenant_id = $1 AND event_budget_id = $2`, tNoYear, bNoYear).Scan(&linkedEntries); err != nil || linkedEntries != 1 {
		t.Fatalf("linked finance_entries = %d, err = %v", linkedEntries, err)
	}

	// Down to 47 drops events & event_budgets.event_id while preserving budgets and finance entries.
	if _, err := p.DownTo(ctx, 47); err != nil {
		t.Fatalf("down to 47: %v", err)
	}
	var evReg *string
	var colExists bool
	var budgetsAfterDown, entriesAfterDown int
	if err := sqlDB.QueryRowContext(ctx, `SELECT to_regclass('events')::text, EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'event_budgets' AND column_name = 'event_id')`).Scan(&evReg, &colExists); err != nil || evReg != nil || colExists {
		t.Fatalf("after down: events=%v colExists=%t err=%v", evReg, colExists, err)
	}
	if err := sqlDB.QueryRowContext(ctx, `SELECT count(*) FROM event_budgets`).Scan(&budgetsAfterDown); err != nil || budgetsAfterDown != 3 {
		t.Fatalf("budgets after down = %d, err = %v", budgetsAfterDown, err)
	}
	if err := sqlDB.QueryRowContext(ctx, `SELECT count(*) FROM finance_entries WHERE tenant_id = $1 AND event_budget_id = $2`, tNoYear, bNoYear).Scan(&entriesAfterDown); err != nil || entriesAfterDown != 1 {
		t.Fatalf("entries after down = %d, err = %v", entriesAfterDown, err)
	}

	// Re-up cleanly.
	if _, err := p.UpTo(ctx, 48); err != nil {
		t.Fatalf("re-up to 48: %v", err)
	}
}
