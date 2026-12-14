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

func TestSchedulesMigrationUpDownRLSAndConstraints(t *testing.T) {
	ctx := integration(t)
	if _, err := migrations.FS.ReadFile("00051_schedules.sql"); err != nil {
		t.Fatalf("missing migration 00051_schedules.sql: %v", err)
	}

	wantGrants := map[string]string{
		"schedule_blocks":        "DELETE,INSERT,SELECT,UPDATE",
		"schedule_block_courses": "DELETE,INSERT,SELECT",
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

	var yearA1, yearA2, yearB, evA1, evB, stageA, stageB, discAOther, courseA, courseA2, courseB string
	if err := env.super.QueryRow(ctx, `INSERT INTO school_years (tenant_id, name) VALUES ($1, '2026-sch') RETURNING id::text`, env.tenantA).Scan(&yearA1); err != nil {
		t.Fatal(err)
	}
	if err := env.super.QueryRow(ctx, `INSERT INTO school_years (tenant_id, name, status, closed_at) VALUES ($1, '2025-sch', 'closed', now()) RETURNING id::text`, env.tenantA).Scan(&yearA2); err != nil {
		t.Fatal(err)
	}
	if err := env.super.QueryRow(ctx, `INSERT INTO school_years (tenant_id, name) VALUES ($1, '2026-sch') RETURNING id::text`, env.tenantB).Scan(&yearB); err != nil {
		t.Fatal(err)
	}
	if err := env.super.QueryRow(ctx, `INSERT INTO events (tenant_id, school_year_id, title, starts_on, ends_on, category, schedule_enabled) VALUES ($1, $2, 'Semana', '2026-09-21', '2026-09-25', 'deportiva', true) RETURNING id::text`, env.tenantA, yearA1).Scan(&evA1); err != nil {
		t.Fatal(err)
	}
	if err := env.super.QueryRow(ctx, `INSERT INTO events (tenant_id, school_year_id, title, starts_on, ends_on, category, schedule_enabled) VALUES ($1, $2, 'Otro Ev', '2026-09-21', '2026-09-25', 'deportiva', true) RETURNING id::text`, env.tenantB, yearB).Scan(&evB); err != nil {
		t.Fatal(err)
	}
	if err := env.super.QueryRow(ctx, `INSERT INTO ranking_stages (tenant_id, school_year_id, name, sort_order, event_id) VALUES ($1, $2, 'Semana', 1, $3) RETURNING id::text`, env.tenantA, yearA1, evA1).Scan(&stageA); err != nil {
		t.Fatal(err)
	}
	if err := env.super.QueryRow(ctx, `INSERT INTO ranking_stages (tenant_id, school_year_id, name, sort_order) VALUES ($1, $2, 'Otra Etapa', 2) RETURNING id::text`, env.tenantA, yearA1).Scan(&stageB); err != nil {
		t.Fatal(err)
	}
	if err := env.super.QueryRow(ctx, `INSERT INTO ranking_disciplines (tenant_id, stage_id, name) VALUES ($1, $2, 'Ajedrez') RETURNING id::text`, env.tenantA, stageB).Scan(&discAOther); err != nil {
		t.Fatal(err)
	}
	if err := env.super.QueryRow(ctx, `INSERT INTO courses (tenant_id, school_year_id, name) VALUES ($1, $2, '1° A') RETURNING id::text`, env.tenantA, yearA1).Scan(&courseA); err != nil {
		t.Fatal(err)
	}
	if err := env.super.QueryRow(ctx, `INSERT INTO courses (tenant_id, school_year_id, name) VALUES ($1, $2, '2° A') RETURNING id::text`, env.tenantA, yearA2).Scan(&courseA2); err != nil {
		t.Fatal(err)
	}
	if err := env.super.QueryRow(ctx, `INSERT INTO courses (tenant_id, school_year_id, name) VALUES ($1, $2, '1° B') RETURNING id::text`, env.tenantB, yearB).Scan(&courseB); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_, _ = env.super.Exec(context.Background(), `DELETE FROM schedule_block_courses WHERE tenant_id IN ($1, $2)`, env.tenantA, env.tenantB)
		_, _ = env.super.Exec(context.Background(), `DELETE FROM schedule_blocks WHERE tenant_id IN ($1, $2)`, env.tenantA, env.tenantB)
		_, _ = env.super.Exec(context.Background(), `DELETE FROM ranking_disciplines WHERE tenant_id IN ($1, $2)`, env.tenantA, env.tenantB)
		_, _ = env.super.Exec(context.Background(), `DELETE FROM ranking_stages WHERE tenant_id IN ($1, $2)`, env.tenantA, env.tenantB)
		_, _ = env.super.Exec(context.Background(), `DELETE FROM courses WHERE tenant_id IN ($1, $2)`, env.tenantA, env.tenantB)
		_, _ = env.super.Exec(context.Background(), `DELETE FROM events WHERE tenant_id IN ($1, $2)`, env.tenantA, env.tenantB)
		_, _ = env.super.Exec(context.Background(), `DELETE FROM school_years WHERE id IN ($1, $2, $3)`, yearA1, yearA2, yearB)
	})

	var blockID string
	if err := db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO schedule_blocks (
				tenant_id, school_year_id, event_id, day, start_time, end_time, shift,
				title, stage_id, participant_mode, space, status, points_at_stake, status_note
			)
			VALUES ($1, $2, $3, '2026-09-21', '09:00', '10:30', 'morning', 'Vóley fecha 1', $4, 'courses', 'Playón', 'scheduled', 15, 'Llevar pecheras')
			RETURNING id::text`, env.tenantA, yearA1, evA1, stageA).Scan(&blockID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO schedule_block_courses (tenant_id, school_year_id, block_id, course_id)
			VALUES ($1, $2, $3, $4)`, env.tenantA, yearA1, blockID, courseA)
		return err
	}); err != nil {
		t.Fatalf("seed schedule_block in tenantA: %v", err)
	}

	// CHECK constraint rejections (shift, participant_mode, status, end_time < start_time, points_at_stake <= 0, discipline without stage).
	badChecks := []string{
		fmt.Sprintf(`INSERT INTO schedule_blocks (tenant_id, school_year_id, event_id, day, start_time, shift, title, participant_mode) VALUES ('%s','%s','%s','2026-09-21','09:00','night','Mal turno','all')`, env.tenantA, yearA1, evA1),
		fmt.Sprintf(`INSERT INTO schedule_blocks (tenant_id, school_year_id, event_id, day, start_time, title, participant_mode) VALUES ('%s','%s','%s','2026-09-21','09:00','Mal modo','team')`, env.tenantA, yearA1, evA1),
		fmt.Sprintf(`INSERT INTO schedule_blocks (tenant_id, school_year_id, event_id, day, start_time, title, participant_mode, status) VALUES ('%s','%s','%s','2026-09-21','09:00','Mal estado','all','cancelled')`, env.tenantA, yearA1, evA1),
		fmt.Sprintf(`INSERT INTO schedule_blocks (tenant_id, school_year_id, event_id, day, start_time, end_time, title, participant_mode) VALUES ('%s','%s','%s','2026-09-21','11:00','09:00','Mal horario','all')`, env.tenantA, yearA1, evA1),
		fmt.Sprintf(`INSERT INTO schedule_blocks (tenant_id, school_year_id, event_id, day, start_time, title, participant_mode, points_at_stake) VALUES ('%s','%s','%s','2026-09-21','09:00','Puntos cero','all',0)`, env.tenantA, yearA1, evA1),
		fmt.Sprintf(`INSERT INTO schedule_blocks (tenant_id, school_year_id, event_id, day, start_time, title, discipline_id, participant_mode) VALUES ('%s','%s','%s','2026-09-21','09:00','Sin etapa','%s','all')`, env.tenantA, yearA1, evA1, discAOther),
	}
	for _, stmt := range badChecks {
		wantPgError(t, db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, stmt)
			return err
		}), "23514")
	}

	// Composite FK rejections across tenants, school years, and stages.
	wantPgError(t, db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO schedule_blocks (tenant_id, school_year_id, event_id, day, start_time, title, participant_mode) VALUES ($1, $2, $3, '2026-09-21', '09:00', 'Evento ajeno', 'all')`, env.tenantA, yearA1, evB)
		return err
	}), "23503")
	wantPgError(t, db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO schedule_blocks (tenant_id, school_year_id, event_id, day, start_time, title, stage_id, discipline_id, participant_mode) VALUES ($1, $2, $3, '2026-09-21', '09:00', 'Disciplina ajena', $4, $5, 'all')`, env.tenantA, yearA1, evA1, stageA, discAOther)
		return err
	}), "23503")
	wantPgError(t, db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO schedule_block_courses (tenant_id, school_year_id, block_id, course_id) VALUES ($1, $2, $3, $4)`, env.tenantA, yearA1, blockID, courseA2)
		return err
	}), "23503")
	wantPgError(t, db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO schedule_block_courses (tenant_id, school_year_id, block_id, course_id) VALUES ($1, $2, $3, $4)`, env.tenantA, yearA1, blockID, courseB)
		return err
	}), "23503")

	// RLS blocks tenantB from seeing tenantA's blocks or participant courses.
	var visBlocks, visCourses int
	if err := db.WithTenant(ctx, env.app, env.tenantB, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM schedule_blocks WHERE id = $1`, blockID).Scan(&visBlocks); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT count(*) FROM schedule_block_courses WHERE block_id = $1`, blockID).Scan(&visCourses)
	}); err != nil || visBlocks != 0 || visCourses != 0 {
		t.Fatalf("RLS leaked schedule rows to tenantB: blocks=%d courses=%d err=%v", visBlocks, visCourses, err)
	}

	// Deleting a schedule_block cascades to schedule_block_courses.
	if err := db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM schedule_blocks WHERE id = $1`, blockID)
		return err
	}); err != nil {
		t.Fatalf("delete block: %v", err)
	}
	var leftover int
	if err := env.super.QueryRow(ctx, `SELECT count(*) FROM schedule_block_courses WHERE block_id = $1`, blockID).Scan(&leftover); err != nil || leftover != 0 {
		t.Fatalf("schedule_block_courses leftover after block delete = %d err=%v, want 0", leftover, err)
	}
}

func TestSchedulesMigrationDownAndUpCleanly(t *testing.T) {
	ctx := integration(t)
	if _, err := migrations.FS.ReadFile("00051_schedules.sql"); err != nil {
		t.Fatalf("missing migration 00051_schedules.sql: %v", err)
	}
	if _, err := env.super.Exec(ctx, `CREATE DATABASE schedules_migration_check`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = env.super.Exec(context.Background(), `DROP DATABASE IF EXISTS schedules_migration_check`)
	})
	cfg, err := pgx.ParseConfig(env.superDSN)
	if err != nil {
		t.Fatal(err)
	}
	dsn := fmt.Sprintf("postgres://%s:%s@%s:%d/schedules_migration_check?sslmode=disable", cfg.User, cfg.Password, cfg.Host, cfg.Port)
	sqlDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()

	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 51); err != nil {
		t.Fatalf("up to 51: %v", err)
	}
	if _, err := p.DownTo(ctx, 50); err != nil {
		t.Fatalf("down to 50: %v", err)
	}
	for _, tbl := range []string{"schedule_blocks", "schedule_block_courses"} {
		var reg *string
		if err := sqlDB.QueryRowContext(ctx, `SELECT to_regclass($1)::text`, tbl).Scan(&reg); err != nil || reg != nil {
			t.Fatalf("table %s still present after down: %v err=%v", tbl, reg, err)
		}
	}
	if _, err := p.UpTo(ctx, 51); err != nil {
		t.Fatalf("re-up to 51: %v", err)
	}
	for _, tbl := range []string{"schedule_blocks", "schedule_block_courses"} {
		var reg *string
		if err := sqlDB.QueryRowContext(ctx, `SELECT to_regclass($1)::text`, tbl).Scan(&reg); err != nil || reg == nil {
			t.Fatalf("table %s missing after re-up: %v err=%v", tbl, reg, err)
		}
	}
}
