package db_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/db"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/testdb"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pressly/goose/v3"
)

func TestPublicAccountabilityMigration00056(t *testing.T) {
	ctx := context.Background()
	env, stop, err := testdb.Start(ctx)
	defer stop()
	if err != nil {
		t.Fatal(err)
	}
	conn, err := sql.Open("pgx", env.SuperDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, conn, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 55); err != nil {
		t.Fatal(err)
	}
	var school, other, report string
	for _, dst := range []*string{&school, &other} {
		if err := env.Super.QueryRow(ctx, `INSERT INTO organizations(kind,name)
			VALUES ('school',gen_random_uuid()::text) RETURNING id::text`).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}
	if err := env.Super.QueryRow(ctx, `WITH publisher AS (
		INSERT INTO users(email,password_hash,email_verified_at) VALUES ('qa@example.invalid','hash',now()) RETURNING id
	) INSERT INTO finance_accountability_reports
		(tenant_id,period_from,period_to,term,published_by,published_by_name,report)
		SELECT $1,'2026-01-01','2026-01-31','QA',id,'QA','{"openingCents":42}' FROM publisher
		RETURNING id::text`, school).Scan(&report); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 56); err != nil {
		t.Fatal(err)
	}

	var forced bool
	if err := env.Super.QueryRow(ctx, `SELECT relrowsecurity AND relforcerowsecurity
		FROM pg_class WHERE oid='school_portal_settings'::regclass`).Scan(&forced); err != nil || !forced {
		t.Fatalf("settings RLS forced=%v err=%v", forced, err)
	}
	if err := db.WithTenant(ctx, env.App, school, func(tx pgx.Tx) error {
		var enabled, visible bool
		if err := tx.QueryRow(ctx, `INSERT INTO school_portal_settings(tenant_id)
			VALUES ($1) RETURNING public_accountability_enabled`, school).Scan(&enabled); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT public_visible FROM finance_accountability_reports
			WHERE id=$1`, report).Scan(&visible); err != nil {
			return err
		}
		if enabled || visible {
			t.Errorf("expected private defaults, enabled=%v visible=%v", enabled, visible)
		}
		if err := tx.QueryRow(ctx, `UPDATE school_portal_settings SET public_accountability_enabled=true
			WHERE tenant_id=$1 RETURNING public_accountability_enabled`, school).Scan(&enabled); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `UPDATE finance_accountability_reports SET public_visible=true
			WHERE id=$1 RETURNING public_visible`, report).Scan(&visible); err != nil {
			return err
		}
		if !enabled || !visible {
			t.Error("visibility updates did not persist")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	for _, column := range []string{"id", "tenant_id", "report", "term", "period_from", "period_to", "published_by", "published_by_name", "published_at"} {
		err := db.WithTenant(ctx, env.App, school, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "UPDATE finance_accountability_reports SET "+column+"="+column+" WHERE id=$1", report)
			return err
		})
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Fatalf("UPDATE %s: got %v, want insufficient privilege", column, err)
		}
	}
	if err := db.WithTenant(ctx, env.App, other, func(tx pgx.Tx) error {
		for _, query := range []string{
			"SELECT tenant_id FROM school_portal_settings",
			"UPDATE school_portal_settings SET public_accountability_enabled=false RETURNING tenant_id",
			"UPDATE finance_accountability_reports SET public_visible=false RETURNING tenant_id",
		} {
			var id string
			if err := tx.QueryRow(ctx, query).Scan(&id); !errors.Is(err, pgx.ErrNoRows) {
				t.Errorf("foreign access: got %v, want no rows", err)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 55); err != nil {
		t.Fatal(err)
	}
	var restored bool
	if err := env.Super.QueryRow(ctx, `SELECT to_regclass('school_portal_settings') IS NULL
		AND to_regclass('student_center_names') IS NOT NULL
		AND NOT EXISTS (SELECT FROM information_schema.columns
			WHERE table_name='finance_accountability_reports' AND column_name='public_visible')
		AND report='{"openingCents":42}'::jsonb AND term='QA'
		FROM finance_accountability_reports WHERE id=$1`, report).Scan(&restored); err != nil || !restored {
		t.Fatalf("prior schema and frozen report restored=%v err=%v", restored, err)
	}
}
