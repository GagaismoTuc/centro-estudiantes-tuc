package db_test

import (
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/db"
)

func TestFeaturedEventMigration(t *testing.T) {
	ctx := integration(t)
	owner, app, provider, _ := openMigrationTestDB(t, ctx, "featured_event_check")
	if _, err := provider.UpTo(ctx, 57); err != nil {
		t.Fatal(err)
	}

	var schoolA, schoolB string
	for _, dst := range []*string{&schoolA, &schoolB} {
		if err := owner.QueryRowContext(ctx, `INSERT INTO organizations (kind, name)
			VALUES ('school', 'Calendar fixture') RETURNING id::text`).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}
	insertID := func(tenant, query string, args ...any) string {
		t.Helper()
		var id string
		if err := db.WithTenant(ctx, app, tenant, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, query+` RETURNING id::text`, args...).Scan(&id)
		}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	const addYear = `INSERT INTO school_years (tenant_id, name) VALUES ($1, $2)`
	const addEvent = `INSERT INTO events (tenant_id, school_year_id, title, starts_on, ends_on, category, status)
		VALUES ($1, $2, $3, '2026-09-21', '2026-09-21', $4, 'published')`
	yearA := insertID(schoolA, addYear, schoolA, "2026")
	yearB := insertID(schoolB, addYear, schoolB, "2026")
	cup := insertID(schoolA, addEvent, schoolA, yearA, "Cup", "deportiva")
	fair := insertID(schoolA, addEvent, schoolA, yearA, "Fair", "cultural")
	foreign := insertID(schoolB, addEvent, schoolB, yearB, "Concert", "cultural")

	legacyRows := func() string {
		t.Helper()
		var rows string
		if err := owner.QueryRowContext(ctx, `SELECT jsonb_agg(to_jsonb(e) - 'featured' - 'sport' ORDER BY id)::text
			FROM events e`).Scan(&rows); err != nil {
			t.Fatal(err)
		}
		return rows
	}
	before := legacyRows()
	if _, err := provider.UpTo(ctx, 58); err != nil {
		t.Fatal(err)
	}
	if legacyRows() != before {
		t.Fatal("upgrade changed existing events")
	}
	checkDefaults := func(t *testing.T) {
		t.Helper()
		var count int
		if err := owner.QueryRowContext(ctx, `SELECT count(*) FROM events WHERE featured IS NOT FALSE OR sport IS NOT NULL`).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("%d events unexpectedly assigned a sport or manual selection", count)
		}
	}
	t.Run("automatic and generic by default", checkDefaults)
	update := func(tenant, query string, args ...any) error {
		return db.WithTenant(ctx, app, tenant, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, query, args...)
			return err
		})
	}
	t.Run("optional football marker", func(t *testing.T) {
		const setSport = `UPDATE events SET sport = $2 WHERE id = $1`
		if err := update(schoolA, setSport, cup, "football"); err != nil {
			t.Fatal(err)
		}
		wantPgError(t, update(schoolA, setSport, fair, "football"), "23514")
		wantPgError(t, update(schoolA, setSport, cup, "other"), "23514")
		wantPgError(t, update(schoolA, `UPDATE events SET category = 'cultural' WHERE id = $1`, cup), "23514")
		var valid bool
		if err := owner.QueryRowContext(ctx, `SELECT count(*) = 1 AND bool_and(id = $1 AND sport = 'football' AND category = 'deportiva')
			FROM events WHERE sport IS NOT NULL`, cup).Scan(&valid); err != nil || !valid {
			t.Fatalf("unexpected sport assignments: valid=%t err=%v", valid, err)
		}
	})
	t.Run("one selection per school and year", func(t *testing.T) {
		const selectEvent = `UPDATE events SET featured = true WHERE id = $1`
		if err := update(schoolA, selectEvent, cup); err != nil {
			t.Fatal(err)
		}
		wantPgError(t, update(schoolA, selectEvent, fair), "23505")
		wantPgError(t, update(schoolA, `UPDATE events SET featured = NULL WHERE id = $1`, cup), "23502")
		if err := update(schoolB, selectEvent, foreign); err != nil {
			t.Fatal(err)
		}
		if err := db.WithTenant(ctx, app, schoolA, func(tx pgx.Tx) error {
			var selected []string
			if err := tx.QueryRow(ctx, `SELECT array_agg(id::text) FROM events WHERE featured`).Scan(&selected); err != nil {
				return err
			}
			if len(selected) != 1 || selected[0] != cup {
				t.Errorf("unexpected selection: %v", selected)
			}
			tag, err := tx.Exec(ctx, `UPDATE events SET featured = false WHERE featured`)
			if err == nil && tag.RowsAffected() != 1 {
				t.Errorf("cleared %d events, want 1", tag.RowsAffected())
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		var onlyForeign bool
		if err := owner.QueryRowContext(ctx, `SELECT count(*) = 1 AND bool_and(id = $1) FROM events WHERE featured`, foreign).Scan(&onlyForeign); err != nil || !onlyForeign {
			t.Fatalf("clear did not preserve just the other school: err=%v", err)
		}
		if err := update(schoolA, selectEvent, fair); err != nil {
			t.Fatal(err)
		}
		if err := update(schoolA, `UPDATE school_years SET status = 'closed', closed_at = now() WHERE id = $1`, yearA); err != nil {
			t.Fatal(err)
		}
		next := insertID(schoolA, addYear, schoolA, "2027")
		insertID(schoolA, `INSERT INTO events (tenant_id, school_year_id, title, starts_on, ends_on, category, status, featured)
			VALUES ($1, $2, 'Show', '2027-04-02', '2027-04-02', 'cultural', 'published', true)`, schoolA, next)
		var count int
		if err := owner.QueryRowContext(ctx, `SELECT count(*) FROM events WHERE featured`).Scan(&count); err != nil || count != 3 {
			t.Fatalf("featured count=%d want 3 err=%v", count, err)
		}
	})

	beforeDown := legacyRows()
	if _, err := provider.DownTo(ctx, 57); err != nil {
		t.Fatal(err)
	}
	if legacyRows() != beforeDown {
		t.Fatal("rollback changed existing events")
	}
	var columns int
	if err := owner.QueryRowContext(ctx, `SELECT count(*) FROM information_schema.columns
		WHERE table_name = 'events' AND column_name IN ('featured', 'sport')`).Scan(&columns); err != nil || columns != 0 {
		t.Fatalf("new columns after rollback=%d err=%v", columns, err)
	}
	if _, err := provider.UpTo(ctx, 58); err != nil {
		t.Fatal(err)
	}
	checkDefaults(t)
}
