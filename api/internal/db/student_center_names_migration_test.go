package db_test

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/db"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/migrations"
)

func TestStudentCenterNamesAreTenantIsolated(t *testing.T) {
	ctx := integration(t)
	officer, other := seedMemberships(t, ctx)
	t.Cleanup(func() {
		_, _ = env.super.Exec(context.Background(), "DELETE FROM student_center_names WHERE updated_by IN ($1, $2)", officer, other)
	})

	const insert = `INSERT INTO student_center_names (tenant_id, name, updated_by)
		VALUES ($1, 'Centro Sur', $2)`
	inSchool := func(tenant string, f func(pgx.Tx) error) error {
		return db.WithTenant(ctx, env.app, tenant, f)
	}
	add := func(school, target string) error {
		return inSchool(school, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, insert, target, officer)
			return err
		})
	}
	if err := add(env.tenantB, env.tenantB); err != nil {
		t.Fatal(err)
	}
	wantPgError(t, add(env.tenantB, env.tenantB), "23505")
	wantRLSError(t, add(env.tenantB, env.tenantA))
	wantRLSError(t, inSchool(env.tenantA, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, insert, env.tenantA, other)
		return err
	}))
	_, err := env.app.Exec(ctx, insert, env.tenantA, officer)
	wantRLSError(t, err)

	const count = "SELECT count(*) FROM student_center_names"
	var visible int
	if err := env.app.QueryRow(ctx, count).Scan(&visible); err != nil || visible != 0 {
		t.Fatalf("unscoped rows = %d, err = %v", visible, err)
	}
	if err := inSchool(env.tenantA, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, count).Scan(&visible)
	}); err != nil || visible != 0 {
		t.Fatalf("foreign rows = %d, err = %v", visible, err)
	}
	const update = `UPDATE student_center_names SET name = 'Centro Norte', updated_by = $1, updated_at = now()`
	for _, school := range []struct {
		id   string
		want int64
	}{{env.tenantA, 0}, {env.tenantB, 1}} {
		var changed int64
		err := inSchool(school.id, func(tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, update, other)
			changed = tag.RowsAffected()
			return err
		})
		if err != nil || changed != school.want {
			t.Fatalf("changed rows = %d, want %d, err = %v", changed, school.want, err)
		}
	}
	wantRLSError(t, inSchool(env.tenantB, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE student_center_names SET tenant_id = $1", env.tenantA)
		return err
	}))
	if _, err := env.super.Exec(ctx, "DELETE FROM memberships WHERE tenant_id = $1 AND user_id = $2", env.tenantB, other); err != nil {
		t.Fatal(err)
	}
	var intact bool
	err = inSchool(env.tenantB, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT name = 'Centro Norte' AND updated_by = $1 AND updated_at IS NOT NULL
			FROM student_center_names`, other).Scan(&intact)
	})
	if err != nil || !intact {
		t.Fatalf("name preserved across handover = %v, err = %v", intact, err)
	}
}

func TestStudentCenterNameConstraintCountsTrimmedCodePoints(t *testing.T) {
	ctx := integration(t)
	officer, _ := seedMemberships(t, ctx)
	t.Cleanup(func() {
		_, _ = env.super.Exec(context.Background(), "DELETE FROM student_center_names WHERE updated_by = $1", officer)
	})
	limit := strings.Repeat("🌱", 120)
	original := "\u3000" + limit + "\u00a0"
	if err := db.WithTenant(ctx, env.app, env.tenantB, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO student_center_names (tenant_id, name, updated_by)
			VALUES ($1, $2, $3)`, env.tenantB, original, officer)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"\u00a0\u3000", limit + "ñ"} {
		wantPgError(t, db.WithTenant(ctx, env.app, env.tenantB, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "UPDATE student_center_names SET name = $1", invalid)
			return err
		}), "23514")
		var unchanged bool
		err := db.WithTenant(ctx, env.app, env.tenantB, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, "SELECT name = $1 FROM student_center_names", original).Scan(&unchanged)
		})
		if err != nil || !unchanged {
			t.Fatalf("name preserved after rejected update = %v, err = %v", unchanged, err)
		}
	}
}

func TestStudentCenterNameGrantsAndPolicy(t *testing.T) {
	ctx := integration(t)
	var forced bool
	if err := env.super.QueryRow(ctx, `SELECT relrowsecurity AND relforcerowsecurity
		FROM pg_class WHERE oid = 'student_center_names'::regclass`).Scan(&forced); err != nil || !forced {
		t.Fatalf("forced RLS = %v, err = %v", forced, err)
	}
	var grants string
	err := env.super.QueryRow(ctx, `SELECT string_agg(privilege_type, ',' ORDER BY privilege_type)
		FROM information_schema.role_table_grants
		WHERE grantee = 'ce_app' AND table_name = 'student_center_names'`).Scan(&grants)
	if err != nil || grants != "INSERT,SELECT,UPDATE" {
		t.Fatalf("student_center_names grants = %q, err = %v", grants, err)
	}
}

func TestStudentCenterNameMigrationReverses(t *testing.T) {
	ctx := integration(t)
	if _, err := env.super.Exec(ctx, "CREATE DATABASE center_name_migration_check"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = env.super.Exec(context.Background(), "DROP DATABASE center_name_migration_check")
	})
	cfg, err := pgx.ParseConfig(env.superDSN)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database = "center_name_migration_check"
	conn := stdlib.OpenDB(*cfg)
	defer conn.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, conn, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	up := func() {
		t.Helper()
		if _, err := provider.UpTo(ctx, 55); err != nil {
			t.Fatal(err)
		}
		if _, err := conn.ExecContext(ctx, "SELECT tenant_id, name, updated_by, updated_at FROM student_center_names LIMIT 0"); err != nil {
			t.Fatal(err)
		}
	}
	up()
	if _, err := provider.Down(ctx); err != nil {
		t.Fatal(err)
	}
	var dropped bool
	if err := conn.QueryRowContext(ctx, "SELECT to_regclass('student_center_names') IS NULL").Scan(&dropped); err != nil || !dropped {
		t.Fatalf("student_center_names dropped = %v, err = %v", dropped, err)
	}
	up()
}
