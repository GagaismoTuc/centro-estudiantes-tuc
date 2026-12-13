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

func TestFinanceEventTaggingMigrationUpDownAndBackfill(t *testing.T) {
	if _, err := migrations.FS.ReadFile("00049_finance_event_tagging.sql"); err != nil {
		t.Fatalf("migration 00049 missing: %v", err)
	}
	ctx := context.Background()
	env, stop, err := testdb.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	conn, err := sql.Open("pgx", env.SuperDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	p, err := goose.NewProvider(goose.DialectPostgres, conn, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.DownTo(ctx, 48); err != nil {
		t.Fatalf("down to 48: %v", err)
	}

	var tA, tB, userID, catA, syA, syB, evA, evAUnbudgeted, evB, budgetA, budgetB, headingA string
	for _, dst := range []*string{&tA, &tB} {
		if err := conn.QueryRowContext(ctx, `INSERT INTO organizations(kind, name) VALUES ('school', 'Escuela') RETURNING id::text`).Scan(dst); err != nil {
			t.Fatal(err)
		}
		if _, err := conn.ExecContext(ctx, `SELECT seed_finance_categories($1)`, *dst); err != nil {
			t.Fatal(err)
		}
	}
	if err := conn.QueryRowContext(ctx, `INSERT INTO users(email, password_hash) VALUES ('tag-mig@example.invalid', 'x') RETURNING id::text`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRowContext(ctx, `SELECT id::text FROM finance_categories WHERE tenant_id = $1 AND name = 'Alquileres' AND direction = 'expense'`, tA).Scan(&catA); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRowContext(ctx, `INSERT INTO contact_headings(tenant_id, name) VALUES ($1, 'Sonido') RETURNING id::text`, tA).Scan(&headingA); err != nil {
		t.Fatal(err)
	}
	for tenant, syDst := range map[string]*string{tA: &syA, tB: &syB} {
		if err := conn.QueryRowContext(ctx, `INSERT INTO school_years(tenant_id, name) VALUES ($1, '2026') RETURNING id::text`, tenant).Scan(syDst); err != nil {
			t.Fatal(err)
		}
	}
	if err := conn.QueryRowContext(ctx, `INSERT INTO events(tenant_id, school_year_id, title, starts_on, ends_on, category) VALUES ($1, $2, 'Peña', '2026-09-10', '2026-09-10', 'cultural') RETURNING id::text`, tA, syA).Scan(&evA); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRowContext(ctx, `INSERT INTO events(tenant_id, school_year_id, title, starts_on, ends_on, category) VALUES ($1, $2, 'Torneo Sin Presupuesto', '2026-10-01', '2026-10-02', 'deportiva') RETURNING id::text`, tA, syA).Scan(&evAUnbudgeted); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRowContext(ctx, `INSERT INTO events(tenant_id, school_year_id, title, starts_on, ends_on, category) VALUES ($1, $2, 'Evento Ajeno', '2026-09-10', '2026-09-10', 'cultural') RETURNING id::text`, tB, syB).Scan(&evB); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRowContext(ctx, `INSERT INTO event_budgets(tenant_id, event_id, name, starts_on, ends_on) VALUES ($1, $2, 'Peña', '2026-09-10', '2026-09-10') RETURNING id::text`, tA, evA).Scan(&budgetA); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRowContext(ctx, `INSERT INTO event_budgets(tenant_id, event_id, name, starts_on, ends_on) VALUES ($1, $2, 'Evento Ajeno', '2026-09-10', '2026-09-10') RETURNING id::text`, tB, evB).Scan(&budgetB); err != nil {
		t.Fatal(err)
	}

	var legacyLinkedID, legacyPlainID string
	if err := conn.QueryRowContext(ctx, `
		INSERT INTO finance_entries(tenant_id, category_id, direction, entry_date, amount_cents, description, recorded_by, recorded_by_name, event_budget_id, heading_id)
		VALUES ($1, $2, 'expense', '2026-09-10', 10000, 'Consola', $3, 'Delegado', $4, $5)
		RETURNING id::text`, tA, catA, userID, budgetA, headingA).Scan(&legacyLinkedID); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRowContext(ctx, `
		INSERT INTO finance_entries(tenant_id, category_id, direction, entry_date, amount_cents, description, recorded_by, recorded_by_name)
		VALUES ($1, $2, 'expense', '2026-09-11', 5000, 'Librería', $3, 'Delegado')
		RETURNING id::text`, tA, catA, userID).Scan(&legacyPlainID); err != nil {
		t.Fatal(err)
	}

	if _, err := p.UpTo(ctx, 49); err != nil {
		t.Fatalf("up to 49: %v", err)
	}

	// Verify backfill populated event_id on pre-existing budgeted entry and left unlinked entry NULL.
	var gotEvent *string
	if err := conn.QueryRowContext(ctx, `SELECT event_id::text FROM finance_entries WHERE tenant_id = $1 AND id = $2`, tA, legacyLinkedID).Scan(&gotEvent); err != nil {
		t.Fatal(err)
	}
	if gotEvent == nil || *gotEvent != evA {
		t.Fatalf("backfilled event_id = %v, want %s", gotEvent, evA)
	}
	if err := conn.QueryRowContext(ctx, `SELECT event_id::text FROM finance_entries WHERE tenant_id = $1 AND id = $2`, tA, legacyPlainID).Scan(&gotEvent); err != nil {
		t.Fatal(err)
	}
	if gotEvent != nil {
		t.Fatalf("unlinked entry got unexpected event_id = %s", *gotEvent)
	}

	wantCode := func(t *testing.T, err error, code, constraint string) {
		t.Helper()
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != code {
			t.Fatalf("want SQLSTATE %s, got %v", code, err)
		}
		if constraint != "" && pgErr.ConstraintName != constraint {
			t.Fatalf("want constraint %s, got %s", constraint, pgErr.ConstraintName)
		}
	}

	insertApp := func(eventID, budgetID, headingID string) (string, error) {
		var id string
		err := db.WithTenant(ctx, env.App, tA, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `
				INSERT INTO finance_entries(tenant_id, category_id, direction, entry_date, amount_cents, description, recorded_by, recorded_by_name, event_id, event_budget_id, heading_id)
				VALUES ($1, $2, 'expense', '2026-10-01', 2500, 'Gasto', $3, 'Delegado', NULLIF($4,'')::uuid, NULLIF($5,'')::uuid, NULLIF($6,'')::uuid)
				RETURNING id::text`, tA, catA, userID, eventID, budgetID, headingID).Scan(&id)
		})
		return id, err
	}

	unbudgetedEntryID, err := insertApp(evAUnbudgeted, "", "")
	if err != nil {
		t.Fatalf("unbudgeted event insert: %v", err)
	}
	budgetedNoHeadingID, err := insertApp(evA, budgetA, "")
	if err != nil {
		t.Fatalf("budgeted event without heading insert: %v", err)
	}
	if _, err := insertApp(evAUnbudgeted, "", headingA); err == nil {
		t.Fatal("expected check violation for heading without budget")
	} else {
		wantCode(t, err, "23514", "finance_entries_event_link_pair_check")
	}
	if _, err := insertApp(evAUnbudgeted, budgetA, ""); err == nil {
		t.Fatal("expected FK violation for mismatched event_id and event_budget_id")
	} else {
		wantCode(t, err, "23503", "finance_entries_event_budget_fkey")
	}
	if _, err := insertApp(evB, "", ""); err == nil {
		t.Fatal("expected FK violation for cross-tenant event_id")
	} else {
		wantCode(t, err, "23503", "finance_entries_event_fkey")
	}

	// RESTRICT blocks deleting referenced Event, and ce_app cannot update/delete finance_entries.
	if _, err = conn.ExecContext(ctx, `DELETE FROM events WHERE tenant_id = $1 AND id = $2`, tA, evAUnbudgeted); err == nil {
		t.Fatal("expected RESTRICT error deleting event with linked entries")
	} else {
		wantCode(t, err, "23001", "finance_entries_event_fkey")
	}

	for _, stmt := range []string{
		`UPDATE finance_entries SET event_id = NULL`,
		`DELETE FROM finance_entries`,
	} {
		err = db.WithTenant(ctx, env.App, tA, func(tx pgx.Tx) error {
			_, e := tx.Exec(ctx, stmt)
			return e
		})
		wantCode(t, err, "42501", "")
	}

	// Remove only the 00049-shape rows before verifying DownTo(48) preserves legacy entries.
	if _, err := conn.ExecContext(ctx, `DELETE FROM finance_entries WHERE id IN ($1::uuid, $2::uuid)`, unbudgetedEntryID, budgetedNoHeadingID); err != nil {
		t.Fatal(err)
	}
	if _, err := p.DownTo(ctx, 48); err != nil {
		t.Fatalf("down to 48: %v", err)
	}
	var colCount int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM information_schema.columns WHERE table_name = 'finance_entries' AND column_name = 'event_id'`).Scan(&colCount); err != nil || colCount != 0 {
		t.Fatalf("event_id column after down: count=%d err=%v", colCount, err)
	}
	var survived int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM finance_entries WHERE tenant_id = $1`, tA).Scan(&survived); err != nil || survived != 2 {
		t.Fatalf("legacy entries survived down = %d, err = %v", survived, err)
	}
	if _, err := p.UpTo(ctx, 49); err != nil {
		t.Fatalf("re-up to 49: %v", err)
	}
	if err := conn.QueryRowContext(ctx, `SELECT event_id::text FROM finance_entries WHERE tenant_id = $1 AND id = $2`, tA, legacyLinkedID).Scan(&gotEvent); err != nil {
		t.Fatal(err)
	}
	if gotEvent == nil || *gotEvent != evA {
		t.Fatalf("re-up backfilled event_id = %v, want %s", gotEvent, evA)
	}
}
