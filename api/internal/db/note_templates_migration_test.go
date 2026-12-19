package db_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/db"
)

func TestNoteTemplatesMigration00057(t *testing.T) {
	ctx := integration(t)
	conn, _, provider, _ := openMigrationTestDB(t, ctx, "note_templates_migration_check")
	up := func() {
		t.Helper()
		if _, err := provider.UpTo(ctx, 57); err != nil {
			t.Fatal(err)
		}
		if _, err := conn.ExecContext(ctx, `SELECT tenant_id, id, name, created_at, docx, uploaded_at, uploaded_by, withdrawn_at, withdrawn_by FROM note_templates LIMIT 0`); err != nil {
			t.Fatal(err)
		}
	}
	up()
	if _, err := provider.Down(ctx); err != nil {
		t.Fatal(err)
	}
	if version, err := provider.GetDBVersion(ctx); err != nil || version != 56 {
		t.Fatalf("version after Down = %d, want 56, err = %v", version, err)
	}
	var restored bool
	if err := conn.QueryRowContext(ctx, `SELECT to_regclass('note_templates') IS NULL
		AND to_regclass('school_portal_settings') IS NOT NULL
		AND to_regclass('issued_notes') IS NOT NULL
		AND NOT EXISTS (SELECT FROM information_schema.columns WHERE table_name='issued_notes' AND column_name='own_template_id')`).Scan(&restored); err != nil || !restored {
		t.Fatalf("predecessor restored = %v, err = %v", restored, err)
	}
	up()
}

func TestNoteTemplatesStayWithTheirSchool(t *testing.T) {
	ctx := integration(t)
	both, onlyB := seedMemberships(t, ctx)
	t.Cleanup(func() {
		_, _ = env.super.Exec(context.Background(), `DELETE FROM issued_notes WHERE issued_by=$1`, both)
		_, _ = env.super.Exec(context.Background(), `DELETE FROM note_templates WHERE uploaded_by IN ($1,$2)`, both, onlyB)
	})
	var forced bool
	if err := env.super.QueryRow(ctx, `SELECT relrowsecurity AND relforcerowsecurity FROM pg_class
		WHERE oid='note_templates'::regclass`).Scan(&forced); err != nil || !forced {
		t.Fatalf("forced RLS = %v, err = %v", forced, err)
	}
	const insert = `INSERT INTO note_templates(tenant_id, name, docx, uploaded_by)
		VALUES ($1,'Solicitud ' || $3::int,convert_to(repeat('x',$3),'UTF8'),$2) RETURNING id::text`
	add := func(school, tenant, uploader string, size int) (string, error) {
		var id string
		err := db.WithTenant(ctx, env.app, school, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, insert, tenant, uploader, size).Scan(&id)
		})
		return id, err
	}
	_, err := env.app.Exec(ctx, insert, env.tenantB, both, 1)
	wantRLSError(t, err)
	_, err = add(env.tenantA, env.tenantB, both, 1)
	wantRLSError(t, err)
	_, err = add(env.tenantA, env.tenantA, onlyB, 1)
	wantRLSError(t, err)
	for _, size := range []int{0, 10485761} {
		_, err := add(env.tenantB, env.tenantB, both, size)
		wantPgError(t, err, "23514")
	}
	id, err := add(env.tenantB, env.tenantB, both, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := add(env.tenantB, env.tenantB, both, 10485760); err != nil {
		t.Fatal(err)
	}
	const count = `SELECT count(*) FROM note_templates WHERE uploaded_by=$1`
	var n int
	if err := env.app.QueryRow(ctx, count, both).Scan(&n); err != nil || n != 0 {
		t.Fatalf("unscoped rows = %d, err = %v", n, err)
	}
	if err := db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, count, both).Scan(&n)
	}); err != nil || n != 0 {
		t.Fatalf("foreign rows = %d, err = %v", n, err)
	}
	change := func(school, query string, want int64, args ...any) error {
		t.Helper()
		return db.WithTenant(ctx, env.app, school, func(tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, query, args...)
			if err == nil && tag.RowsAffected() != want {
				t.Errorf("changed rows = %d, want %d", tag.RowsAffected(), want)
			}
			return err
		})
	}
	for _, query := range []string{
		`DELETE FROM note_templates WHERE id=$1`,
		`UPDATE note_templates SET tenant_id=tenant_id WHERE id=$1`,
		`UPDATE note_templates SET id=id WHERE id=$1`,
		`UPDATE note_templates SET created_at=now() WHERE id=$1`,
		`UPDATE note_templates SET name='Changed' WHERE id=$1`,
	} {
		wantRLSError(t, change(env.tenantB, query, 0, id))
	}
	const replace = `UPDATE note_templates SET docx='replacement', uploaded_by=$2, uploaded_at=now() WHERE id=$1`
	if err := change(env.tenantA, replace, 0, id, both); err != nil {
		t.Fatal(err)
	}
	if err := change(env.tenantB, replace, 1, id, both); err != nil {
		t.Fatal(err)
	}
	const issue = `INSERT INTO issued_notes(tenant_id, issued_by, template_id, own_template_id, year, number, issued_on, recipient, subject, docx)
		VALUES ($1,$2,$3,$4,2026,1,'2026-03-01','QA','QA','frozen')`
	wantPgError(t, change(env.tenantA, issue, 0, env.tenantA, both, id, id), "23503")
	wantPgError(t, change(env.tenantB, issue, 0, env.tenantB, both, "solicitud", id), "23514")
	if err := change(env.tenantB, issue, 1, env.tenantB, both, id, id); err != nil {
		t.Fatal(err)
	}
	local, err := add(env.tenantA, env.tenantA, both, 1)
	if err != nil {
		t.Fatal(err)
	}
	const reattribute = `UPDATE note_templates SET withdrawn_at=now(), withdrawn_by=$2, uploaded_by=$3 WHERE id=$1`
	wantPgError(t, change(env.tenantA, reattribute, 0, local, both, onlyB), "42501")
	var unchanged bool
	if err := db.WithTenant(ctx, env.app, env.tenantA, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT uploaded_by=$2 AND withdrawn_at IS NULL AND withdrawn_by IS NULL
			FROM note_templates WHERE id=$1`, local, both).Scan(&unchanged)
	}); err != nil || !unchanged {
		t.Fatalf("withdrawal rewrote provenance: %v", err)
	}
	if _, err := env.super.Exec(ctx, `DELETE FROM memberships WHERE tenant_id=$1 AND user_id=$2`, env.tenantB, both); err != nil {
		t.Fatal(err)
	}
	if _, err := env.super.Exec(ctx, `INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1,$2,'officer')`, env.tenantB, onlyB); err != nil {
		t.Fatal(err)
	}
	const withdraw = `UPDATE note_templates SET withdrawn_at=now(), withdrawn_by=$2 WHERE id=$1`
	if err := change(env.tenantB, withdraw, 1, id, onlyB); err != nil {
		t.Fatal(err)
	}
	if err := change(env.tenantB, replace, 0, id, onlyB); err != nil {
		t.Fatal(err)
	}
	var retained bool
	err = db.WithTenant(ctx, env.app, env.tenantB, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT t.uploaded_by=$2 AND t.withdrawn_by=$3 AND t.withdrawn_at IS NOT NULL
			AND t.docx='replacement' AND n.docx='frozen' FROM note_templates t JOIN issued_notes n
			ON n.tenant_id=t.tenant_id AND n.own_template_id=t.id WHERE t.id=$1`, id, both, onlyB).Scan(&retained)
	})
	if err != nil || !retained {
		t.Fatalf("handover preserved provenance and snapshot = %v, err = %v", retained, err)
	}
}
