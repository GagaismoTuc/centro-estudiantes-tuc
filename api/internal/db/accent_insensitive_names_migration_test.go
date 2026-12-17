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
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pressly/goose/v3"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/db"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/migrations"
)

func openMigrationTestDB(t *testing.T, ctx context.Context, name string) (*sql.DB, *pgxpool.Pool, *goose.Provider, int64) {
	t.Helper()
	if _, err := env.super.Exec(ctx, `CREATE DATABASE `+name); err != nil {
		t.Fatal(err)
	}
	cfg, err := pgx.ParseConfig(env.superDSN)
	if err != nil {
		t.Fatal(err)
	}
	superDSN := fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=disable", cfg.User, cfg.Password, cfg.Host, cfg.Port, name)
	appDSN := fmt.Sprintf("postgres://ce_app_test:ce_app_test@%s:%d/%s?sslmode=disable", cfg.Host, cfg.Port, name)

	sqlDB, err := sql.Open("pgx", superDSN)
	if err != nil {
		t.Fatal(err)
	}
	appPool, err := pgxpool.New(ctx, appDSN)
	if err != nil {
		sqlDB.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		appPool.Close()
		sqlDB.Close()
		_, _ = env.super.Exec(context.Background(), `DROP DATABASE IF EXISTS `+name)
	})

	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	var prevVersion int64
	for _, src := range p.ListSources() {
		if src.Version < 52 && src.Version > prevVersion {
			prevVersion = src.Version
		}
	}
	if prevVersion == 0 {
		t.Fatal("no migration found before 00052")
	}
	return sqlDB, appPool, p, prevVersion
}

func TestAccentInsensitiveNamesMigrationRejectsDuplicatesWithoutMerging(t *testing.T) {
	if _, err := migrations.FS.ReadFile("00052_accent_insensitive_names.sql"); err != nil {
		t.Fatalf("migration 00052 is missing: %v", err)
	}
	ctx := integration(t)
	sqlDB, appPool, p, prevVersion := openMigrationTestDB(t, ctx, "accent_names_dup_check")

	if _, err := p.UpTo(ctx, prevVersion); err != nil {
		t.Fatalf("up to %d: %v", prevVersion, err)
	}

	var schoolA, schoolB string
	for _, dst := range []*string{&schoolA, &schoolB} {
		if err := sqlDB.QueryRowContext(ctx, `INSERT INTO organizations (kind, name) VALUES ('school', 'Fixture') RETURNING id::text`).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}

	var hKeep, hDup, cKeep, cDup string
	if err := sqlDB.QueryRowContext(ctx, `INSERT INTO contact_headings (tenant_id, name) VALUES ($1, 'Fotografía') RETURNING id::text`, schoolA).Scan(&hKeep); err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.QueryRowContext(ctx, `INSERT INTO contact_headings (tenant_id, name) VALUES ($1, 'fotografia') RETURNING id::text`, schoolA).Scan(&hDup); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.ExecContext(ctx, `INSERT INTO contact_headings (tenant_id, name) VALUES ($1, 'Fotografía')`, schoolB); err != nil {
		t.Fatal(err)
	}

	if err := sqlDB.QueryRowContext(ctx, `INSERT INTO finance_categories (tenant_id, direction, name) VALUES ($1, 'expense', 'Útiles') RETURNING id::text`, schoolA).Scan(&cKeep); err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.QueryRowContext(ctx, `INSERT INTO finance_categories (tenant_id, direction, name) VALUES ($1, 'expense', 'utiles') RETURNING id::text`, schoolA).Scan(&cDup); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.ExecContext(ctx, `INSERT INTO finance_categories (tenant_id, direction, name) VALUES ($1, 'income', 'utiles')`, schoolA); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.ExecContext(ctx, `INSERT INTO finance_categories (tenant_id, direction, name) VALUES ($1, 'expense', 'Útiles')`, schoolB); err != nil {
		t.Fatal(err)
	}

	_, err := p.UpTo(ctx, 52)
	if err == nil {
		t.Fatal("UpTo(52) succeeded despite colliding heading and category rows")
	}
	msg := err.Error()
	for _, name := range []string{"Fotografía", "fotografia", "Útiles", "utiles"} {
		if strings.Contains(msg, name) {
			t.Fatal("migration error exposes a user-provided name")
		}
	}
	for _, want := range []string{"contact_headings", "finance_categories", "no rows were merged"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("migration error %q missing %q", msg, want)
		}
	}

	var hCount, cCount int
	if err := sqlDB.QueryRowContext(ctx, `SELECT count(*) FROM contact_headings WHERE tenant_id = $1 AND id IN ($2, $3)`, schoolA, hKeep, hDup).Scan(&hCount); err != nil || hCount != 2 {
		t.Fatalf("heading rows after failed migration = %d (err=%v), want 2", hCount, err)
	}
	if err := sqlDB.QueryRowContext(ctx, `SELECT count(*) FROM finance_categories WHERE tenant_id = $1 AND id IN ($2, $3)`, schoolA, cKeep, cDup).Scan(&cCount); err != nil || cCount != 2 {
		t.Fatalf("category rows after failed migration = %d (err=%v), want 2", cCount, err)
	}
	for _, table := range []string{"contact_headings", "finance_categories"} {
		var forced bool
		if err := sqlDB.QueryRowContext(ctx, `SELECT relrowsecurity AND relforcerowsecurity FROM pg_class WHERE relname = $1`, table).Scan(&forced); err != nil || !forced {
			t.Fatalf("%s forced RLS after failed migration = %v (err=%v), want true", table, forced, err)
		}
	}

	if _, err := sqlDB.ExecContext(ctx, `DELETE FROM contact_headings WHERE id = $1`, hDup); err != nil {
		t.Fatal(err)
	}
	_, err = p.UpTo(ctx, 52)
	if err == nil || !strings.Contains(err.Error(), "finance_categories") {
		t.Fatalf("UpTo(52) after clearing only headings = %v, want finance_categories error", err)
	}
	if err := sqlDB.QueryRowContext(ctx, `SELECT count(*) FROM finance_categories WHERE tenant_id = $1 AND id IN ($2, $3)`, schoolA, cKeep, cDup).Scan(&cCount); err != nil || cCount != 2 {
		t.Fatalf("category rows after second failed migration = %d (err=%v), want 2", cCount, err)
	}

	if _, err := sqlDB.ExecContext(ctx, `DELETE FROM finance_categories WHERE id = $1`, cDup); err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 52); err != nil {
		t.Fatalf("UpTo(52) after clearing collisions: %v", err)
	}

	for _, table := range []string{"contact_headings", "finance_categories"} {
		var forced bool
		if err := sqlDB.QueryRowContext(ctx, `SELECT relrowsecurity AND relforcerowsecurity FROM pg_class WHERE relname = $1`, table).Scan(&forced); err != nil || !forced {
			t.Fatalf("%s forced RLS after migration = %v (err=%v), want true", table, forced, err)
		}
	}

	var pe *pgconn.PgError
	err = db.WithTenant(ctx, appPool, schoolA, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO contact_headings (tenant_id, name) VALUES ($1, 'fotografia')`, schoolA)
		return err
	})
	if !errors.As(err, &pe) || pe.Code != "23505" {
		t.Fatalf("accent-colliding heading insert after 00052 = %v, want 23505", err)
	}
	err = db.WithTenant(ctx, appPool, schoolA, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO finance_categories (tenant_id, direction, name) VALUES ($1, 'expense', 'utiles')`, schoolA)
		return err
	})
	if !errors.As(err, &pe) || pe.Code != "23505" {
		t.Fatalf("accent-colliding expense category insert after 00052 = %v, want 23505", err)
	}
}

func TestAccentInsensitiveNamesMigrationDownRestoresPreviousIndexes(t *testing.T) {
	if _, err := migrations.FS.ReadFile("00052_accent_insensitive_names.sql"); err != nil {
		t.Fatalf("migration 00052 is missing: %v", err)
	}
	ctx := integration(t)
	sqlDB, appPool, p, prevVersion := openMigrationTestDB(t, ctx, "accent_names_down_check")

	if _, err := p.UpTo(ctx, 52); err != nil {
		t.Fatalf("up to 52: %v", err)
	}

	var schoolA string
	if err := sqlDB.QueryRowContext(ctx, `INSERT INTO organizations (kind, name) VALUES ('school', 'Fixture') RETURNING id::text`).Scan(&schoolA); err != nil {
		t.Fatal(err)
	}
	insertHeading := func(name string) error {
		return db.WithTenant(ctx, appPool, schoolA, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO contact_headings (tenant_id, name) VALUES ($1, $2)`, schoolA, name)
			return err
		})
	}
	insertCategory := func(dir, name string) error {
		return db.WithTenant(ctx, appPool, schoolA, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO finance_categories (tenant_id, direction, name) VALUES ($1, $2, $3)`, schoolA, dir, name)
			return err
		})
	}

	if err := insertHeading("Fotografía"); err != nil {
		t.Fatal(err)
	}
	if err := insertCategory("expense", "Útiles"); err != nil {
		t.Fatal(err)
	}

	var pe *pgconn.PgError
	if err := insertHeading("fotografia"); !errors.As(err, &pe) || pe.Code != "23505" {
		t.Fatalf("at 52 heading collision = %v, want 23505", err)
	}
	if err := insertCategory("expense", "utiles"); !errors.As(err, &pe) || pe.Code != "23505" {
		t.Fatalf("at 52 category collision = %v, want 23505", err)
	}

	if _, err := p.DownTo(ctx, prevVersion); err != nil {
		t.Fatalf("down to %d: %v", prevVersion, err)
	}

	if err := insertHeading("FOTOGRAFÍA"); !errors.As(err, &pe) || pe.Code != "23505" {
		t.Fatalf("after down case-only heading collision = %v, want 23505", err)
	}
	if err := insertCategory("expense", "  ÚTILES  "); !errors.As(err, &pe) || pe.Code != "23505" {
		t.Fatalf("after down case/space category collision = %v, want 23505", err)
	}

	if err := insertHeading("fotografia"); err != nil {
		t.Fatalf("after down accent-only heading insert = %v, want nil", err)
	}
	if err := insertCategory("expense", "utiles"); err != nil {
		t.Fatalf("after down accent-only category insert = %v, want nil", err)
	}

	if _, err := sqlDB.ExecContext(ctx, `DELETE FROM contact_headings WHERE tenant_id = $1 AND name = 'fotografia'`, schoolA); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.ExecContext(ctx, `DELETE FROM finance_categories WHERE tenant_id = $1 AND name = 'utiles'`, schoolA); err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 52); err != nil {
		t.Fatalf("re-up to 52: %v", err)
	}
}
