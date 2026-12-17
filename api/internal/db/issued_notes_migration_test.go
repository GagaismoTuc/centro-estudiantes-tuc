package db_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/db"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/migrations"
)

const insertIssuedNote = `INSERT INTO issued_notes
	(tenant_id, issued_by, template_id, year, number, issued_on, recipient, subject, docx)
	VALUES ($1, $2, 'solicitud', $3, $4, make_date($3, 1, 1), 'Dirección', 'Solicitud', 'document')`

func noteIssuer(t *testing.T, ctx context.Context) (string, string) {
	t.Helper()
	both, onlyB := seedMemberships(t, ctx)
	t.Cleanup(func() {
		_, _ = env.super.Exec(context.Background(), "DELETE FROM issued_notes WHERE issued_by IN ($1, $2)", both, onlyB)
	})
	return both, onlyB
}

func TestIssuedNoteNumbersAreUniquePerSchoolAndYear(t *testing.T) {
	ctx := integration(t)
	both, _ := noteIssuer(t, ctx)
	insert := func(tenant string, year int) error {
		return db.WithTenant(ctx, env.app, tenant, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, insertIssuedNote, tenant, both, year, 1)
			return err
		})
	}
	if err := insert(env.tenantB, 2026); err != nil {
		t.Fatal(err)
	}
	wantPgError(t, insert(env.tenantB, 2026), "23505")
	if err := insert(env.tenantA, 2026); err != nil {
		t.Fatal(err)
	}
	if err := insert(env.tenantB, 2027); err != nil {
		t.Fatal(err)
	}
}

func TestIssuedNotesAreTenantIsolated(t *testing.T) {
	ctx := integration(t)
	both, onlyB := noteIssuer(t, ctx)
	var forced bool
	if err := env.super.QueryRow(ctx, `
		SELECT relrowsecurity AND relforcerowsecurity FROM pg_class WHERE oid = 'issued_notes'::regclass
	`).Scan(&forced); err != nil || !forced {
		t.Fatalf("forced RLS = %v, err = %v", forced, err)
	}
	if err := db.WithTenant(ctx, env.app, env.tenantB, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, insertIssuedNote, env.tenantB, both, 2026, 1)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	const count = "SELECT count(*) FROM issued_notes WHERE issued_by = $1"
	var visible int
	if err := env.app.QueryRow(ctx, count, both).Scan(&visible); err != nil || visible != 0 {
		t.Fatalf("unscoped rows = %d, err = %v", visible, err)
	}
	if err := db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, count, both).Scan(&visible)
	}); err != nil || visible != 0 {
		t.Fatalf("foreign rows = %d, err = %v", visible, err)
	}
	_, err := env.app.Exec(ctx, insertIssuedNote, env.tenantB, both, 2026, 2)
	wantRLSError(t, err)
	for _, target := range []struct{ school, issuer string }{{env.tenantB, both}, {env.tenantA, onlyB}} {
		wantRLSError(t, db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, insertIssuedNote, target.school, target.issuer, 2026, 2)
			return err
		}))
	}
}

func TestIssuedNotesStayImmutableAfterHandover(t *testing.T) {
	ctx := integration(t)
	both, _ := noteIssuer(t, ctx)
	var grants string
	if err := env.super.QueryRow(ctx, `
		SELECT string_agg(privilege_type, ',' ORDER BY privilege_type)
		FROM information_schema.role_table_grants
		WHERE grantee = 'ce_app' AND table_name = 'issued_notes'
	`).Scan(&grants); err != nil || grants != "INSERT,SELECT" {
		t.Fatalf("issued_notes grants = %q, err = %v", grants, err)
	}
	if err := db.WithTenant(ctx, env.app, env.tenantB, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, insertIssuedNote, env.tenantB, both, 2026, 1)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := env.super.Exec(ctx, "DELETE FROM memberships WHERE tenant_id = $1 AND user_id = $2", env.tenantB, both); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{"UPDATE issued_notes SET subject = 'Cambio' WHERE issued_by = $1", "DELETE FROM issued_notes WHERE issued_by = $1"} {
		wantRLSError(t, db.WithTenant(ctx, env.app, env.tenantB, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, stmt, both)
			return err
		}))
	}
	var intact bool
	if err := db.WithTenant(ctx, env.app, env.tenantB, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT subject = 'Solicitud' AND docx = 'document' FROM issued_notes WHERE issued_by = $1
		`, both).Scan(&intact)
	}); err != nil || !intact {
		t.Fatalf("issued Note preserved = %v, err = %v", intact, err)
	}
}

func TestIssuedNotesMigrationReverses(t *testing.T) {
	ctx := integration(t)
	if _, err := env.super.Exec(ctx, "CREATE DATABASE notes_migration_check"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = env.super.Exec(context.Background(), "DROP DATABASE notes_migration_check")
	})
	cfg, err := pgx.ParseConfig(env.superDSN)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database = "notes_migration_check"
	conn := stdlib.OpenDB(*cfg)
	defer conn.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, conn, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 53); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Down(ctx); err != nil {
		t.Fatal(err)
	}
	var dropped bool
	if err := conn.QueryRowContext(ctx, "SELECT to_regclass('issued_notes') IS NULL").Scan(&dropped); err != nil || !dropped {
		t.Fatalf("issued_notes dropped = %v, err = %v", dropped, err)
	}
	if _, err := provider.UpTo(ctx, 53); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, "SELECT 1 FROM issued_notes LIMIT 0"); err != nil {
		t.Fatal(err)
	}
}
