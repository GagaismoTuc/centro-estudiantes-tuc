package db_test

import (
	"context"
	"database/sql"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/pressly/goose/v3"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/db"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/migrations"
)

func TestRankingMigrationUpDownRLSAndAppendOnly(t *testing.T) {
	ctx := integration(t)
	if _, err := migrations.FS.ReadFile("00050_ranking.sql"); err != nil {
		t.Fatalf("missing migration 00050_ranking.sql: %v", err)
	}

	// Verify ce_app table grants and forced RLS across all four tables.
	wantGrants := map[string]string{
		"courses":             "INSERT,SELECT,UPDATE",
		"ranking_stages":      "INSERT,SELECT,UPDATE",
		"ranking_disciplines": "INSERT,SELECT,UPDATE",
		"point_entries":       "INSERT,SELECT",
	}
	for table, want := range wantGrants {
		var grants string
		if err := env.super.QueryRow(ctx, `
			SELECT coalesce(string_agg(privilege_type, ',' ORDER BY privilege_type), '')
			FROM information_schema.role_table_grants
			WHERE grantee = 'ce_app' AND table_name = $1`, table).Scan(&grants); err != nil {
			t.Fatal(err)
		}
		if grants != want {
			t.Fatalf("%s ce_app grants = %q, want %q", table, grants, want)
		}
		var forced bool
		if err := env.super.QueryRow(ctx, `SELECT relforcerowsecurity FROM pg_class WHERE relname = $1`, table).Scan(&forced); err != nil || !forced {
			t.Fatalf("%s relforcerowsecurity = %v err = %v, want true", table, forced, err)
		}
	}

	var yearA1, yearA2, yearB, evA1, evA2, evB, userID string
	if err := env.super.QueryRow(ctx, `INSERT INTO school_years (tenant_id, name) VALUES ($1, '2026-rnk') RETURNING id::text`, env.tenantA).Scan(&yearA1); err != nil {
		t.Fatal(err)
	}
	if err := env.super.QueryRow(ctx, `INSERT INTO school_years (tenant_id, name, status, closed_at) VALUES ($1, '2025-rnk', 'closed', now()) RETURNING id::text`, env.tenantA).Scan(&yearA2); err != nil {
		t.Fatal(err)
	}
	if err := env.super.QueryRow(ctx, `INSERT INTO school_years (tenant_id, name) VALUES ($1, '2026-rnk') RETURNING id::text`, env.tenantB).Scan(&yearB); err != nil {
		t.Fatal(err)
	}
	if err := env.super.QueryRow(ctx, `INSERT INTO events (tenant_id, school_year_id, title, starts_on, ends_on, category) VALUES ($1, $2, 'Semana', '2026-09-21', '2026-09-25', 'deportiva') RETURNING id::text`, env.tenantA, yearA1).Scan(&evA1); err != nil {
		t.Fatal(err)
	}
	if err := env.super.QueryRow(ctx, `INSERT INTO events (tenant_id, school_year_id, title, starts_on, ends_on, category) VALUES ($1, $2, 'Viejo', '2025-09-21', '2025-09-25', 'deportiva') RETURNING id::text`, env.tenantA, yearA2).Scan(&evA2); err != nil {
		t.Fatal(err)
	}
	if err := env.super.QueryRow(ctx, `INSERT INTO events (tenant_id, school_year_id, title, starts_on, ends_on, category) VALUES ($1, $2, 'Otro', '2026-09-21', '2026-09-25', 'deportiva') RETURNING id::text`, env.tenantB, yearB).Scan(&evB); err != nil {
		t.Fatal(err)
	}
	if err := env.super.QueryRow(ctx, `INSERT INTO users (email, password_hash) VALUES ('rnk-mig@example.invalid', 'x') RETURNING id::text`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = env.super.Exec(context.Background(), `DELETE FROM point_entries WHERE tenant_id IN ($1, $2)`, env.tenantA, env.tenantB)
		_, _ = env.super.Exec(context.Background(), `DELETE FROM ranking_disciplines WHERE tenant_id IN ($1, $2)`, env.tenantA, env.tenantB)
		_, _ = env.super.Exec(context.Background(), `DELETE FROM ranking_stages WHERE tenant_id IN ($1, $2)`, env.tenantA, env.tenantB)
		_, _ = env.super.Exec(context.Background(), `DELETE FROM courses WHERE tenant_id IN ($1, $2)`, env.tenantA, env.tenantB)
		_, _ = env.super.Exec(context.Background(), `DELETE FROM events WHERE tenant_id IN ($1, $2)`, env.tenantA, env.tenantB)
		_, _ = env.super.Exec(context.Background(), `DELETE FROM school_years WHERE id IN ($1, $2, $3)`, yearA1, yearA2, yearB)
		_, _ = env.super.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, userID)
	})

	var courseA, stageA, stageA2, discA, discAOther, entryID, revID string
	if err := db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO courses (tenant_id, school_year_id, name, color) VALUES ($1, $2, '1° A', '#ff0000') RETURNING id::text`, env.tenantA, yearA1).Scan(&courseA); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO ranking_stages (tenant_id, school_year_id, name, sort_order, event_id) VALUES ($1, $2, 'Semana', 1, $3) RETURNING id::text`, env.tenantA, yearA1, evA1).Scan(&stageA); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO ranking_stages (tenant_id, school_year_id, name, sort_order) VALUES ($1, $2, 'Cumpleaños', 2) RETURNING id::text`, env.tenantA, yearA1).Scan(&stageA2); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO ranking_disciplines (tenant_id, stage_id, name) VALUES ($1, $2, 'Vóley') RETURNING id::text`, env.tenantA, stageA).Scan(&discA); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO ranking_disciplines (tenant_id, stage_id, name) VALUES ($1, $2, 'Ajedrez') RETURNING id::text`, env.tenantA, stageA2).Scan(&discAOther); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `
			INSERT INTO point_entries (tenant_id, school_year_id, stage_id, discipline_id, course_id, points, occurred_on, reason, recorded_by, recorded_by_name)
			VALUES ($1, $2, $3, $4, $5, 10, '2026-09-21', 'Primer puesto', $6, 'Delegado')
			RETURNING id::text`, env.tenantA, yearA1, stageA, discA, courseA, userID).Scan(&entryID)
	}); err != nil {
		t.Fatalf("seed ranking in tenantA: %v", err)
	}

	// Stage cannot link an Event from another tenant or another school year.
	wantPgError(t, db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO ranking_stages (tenant_id, school_year_id, name, sort_order, event_id) VALUES ($1, $2, 'Ajeno', 3, $3)`, env.tenantA, yearA1, evB)
		return err
	}), "23503")
	wantPgError(t, db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO ranking_stages (tenant_id, school_year_id, name, sort_order, event_id) VALUES ($1, $2, 'Otro Ciclo', 3, $3)`, env.tenantA, yearA1, evA2)
		return err
	}), "23503")

	// Point entry cannot have 0 points or link a discipline belonging to a different stage.
	wantPgError(t, db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO point_entries (tenant_id, school_year_id, stage_id, course_id, points, occurred_on, reason, recorded_by, recorded_by_name)
			VALUES ($1, $2, $3, $4, 0, '2026-09-21', 'Cero', $5, 'Delegado')`, env.tenantA, yearA1, stageA, courseA, userID)
		return err
	}), "23514")
	wantPgError(t, db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO point_entries (tenant_id, school_year_id, stage_id, discipline_id, course_id, points, occurred_on, reason, recorded_by, recorded_by_name)
			VALUES ($1, $2, $3, $4, $5, 5, '2026-09-21', 'Disciplina cruzada', $6, 'Delegado')`, env.tenantA, yearA1, stageA, discAOther, courseA, userID)
		return err
	}), "23503")

	// RLS blocks tenant B from seeing tenant A's courses/stages/disciplines/points.
	var visCount int
	if err := db.WithTenant(ctx, env.app, env.tenantB, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM point_entries WHERE id = $1`, entryID).Scan(&visCount)
	}); err != nil || visCount != 0 {
		t.Fatalf("RLS leaked point_entry to tenantB: count=%d err=%v", visCount, err)
	}

	// Double reversal violates partial unique index.
	if err := db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			INSERT INTO point_entries (tenant_id, school_year_id, stage_id, discipline_id, course_id, points, occurred_on, reason, recorded_by, recorded_by_name, reverses_entry_id)
			VALUES ($1, $2, $3, $4, $5, -10, '2026-09-22', 'Corrección', $6, 'Delegado', $7)
			RETURNING id::text`, env.tenantA, yearA1, stageA, discA, courseA, userID, entryID).Scan(&revID)
	}); err != nil {
		t.Fatalf("first reversal: %v", err)
	}
	wantPgError(t, db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO point_entries (tenant_id, school_year_id, stage_id, discipline_id, course_id, points, occurred_on, reason, recorded_by, recorded_by_name, reverses_entry_id)
			VALUES ($1, $2, $3, $4, $5, -10, '2026-09-22', 'Doble', $6, 'Delegado', $7)`, env.tenantA, yearA1, stageA, discA, courseA, userID, entryID)
		return err
	}), "23505")

	// ce_app cannot UPDATE or DELETE point_entries (SQLSTATE 42501).
	wantPgError(t, db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE point_entries SET points = 999 WHERE id = $1`, entryID)
		return err
	}), "42501")
	wantPgError(t, db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM point_entries WHERE id = $1`, revID)
		return err
	}), "42501")

	// Superuser cannot delete an Event while a ranking_stage references it (ON DELETE RESTRICT).
	_, delErr := env.super.Exec(ctx, `DELETE FROM events WHERE id = $1`, evA1)
	wantPgError(t, delErr, "23001")
}

func TestRankingMigrationDownAndUpCleanly(t *testing.T) {
	ctx := integration(t)
	if _, err := migrations.FS.ReadFile("00050_ranking.sql"); err != nil {
		t.Fatalf("missing migration 00050_ranking.sql: %v", err)
	}
	if _, err := env.super.Exec(ctx, `CREATE DATABASE ranking_migration_check`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = env.super.Exec(context.Background(), `DROP DATABASE IF EXISTS ranking_migration_check`)
	})
	cfg, err := pgx.ParseConfig(env.superDSN)
	if err != nil {
		t.Fatal(err)
	}
	dsn := fmt.Sprintf("postgres://%s:%s@%s:%d/ranking_migration_check?sslmode=disable", cfg.User, cfg.Password, cfg.Host, cfg.Port)
	sqlDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()

	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 50); err != nil {
		t.Fatalf("up to 50: %v", err)
	}
	if _, err := p.DownTo(ctx, 49); err != nil {
		t.Fatalf("down to 49: %v", err)
	}
	for _, tbl := range []string{"courses", "ranking_stages", "ranking_disciplines", "point_entries"} {
		var reg *string
		if err := sqlDB.QueryRowContext(ctx, `SELECT to_regclass($1)::text`, tbl).Scan(&reg); err != nil || reg != nil {
			t.Fatalf("table %s still present after down: %v err=%v", tbl, reg, err)
		}
	}
	var constraintCount int
	if err := sqlDB.QueryRowContext(ctx, `
		SELECT count(*) FROM pg_constraint WHERE conname = 'events_tenant_year_id_key'`).Scan(&constraintCount); err != nil || constraintCount != 0 {
		t.Fatalf("events_tenant_year_id_key after down = %d err=%v, want 0", constraintCount, err)
	}
	if _, err := p.UpTo(ctx, 50); err != nil {
		t.Fatalf("re-up to 50: %v", err)
	}
	for _, tbl := range []string{"courses", "ranking_stages", "ranking_disciplines", "point_entries"} {
		var reg *string
		if err := sqlDB.QueryRowContext(ctx, `SELECT to_regclass($1)::text`, tbl).Scan(&reg); err != nil || reg == nil {
			t.Fatalf("table %s missing after re-up: %v err=%v", tbl, reg, err)
		}
	}
	if err := sqlDB.QueryRowContext(ctx, `
		SELECT count(*) FROM pg_constraint WHERE conname = 'events_tenant_year_id_key'`).Scan(&constraintCount); err != nil || constraintCount != 1 {
		t.Fatalf("events_tenant_year_id_key after re-up = %d err=%v, want 1", constraintCount, err)
	}
}
