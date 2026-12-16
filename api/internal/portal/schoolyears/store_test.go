package schoolyears_test

import (
	"context"
	"errors"
	"flag"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/db"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal/schoolyears"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/testdb"
)

var (
	tdb      *testdb.Env
	setupErr error
)

func TestMain(m *testing.M) {
	flag.Parse()
	if testing.Short() {
		os.Exit(m.Run())
	}
	var stop func()
	tdb, stop, setupErr = testdb.Start(context.Background())
	code := m.Run()
	stop()
	os.Exit(code)
}

func integration(t *testing.T) context.Context {
	t.Helper()
	if testing.Short() {
		t.Skip("integration test: needs Docker; skipped with -short")
	}
	if setupErr != nil {
		t.Fatalf("setup: %v", setupErr)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func TestEnsureActiveSchoolYear(t *testing.T) {
	ctx := integration(t)
	var schoolA, schoolB string
	if err := tdb.Super.QueryRow(ctx, `INSERT INTO organizations (kind, name) VALUES ('school', 'SY A') RETURNING id::text`).Scan(&schoolA); err != nil {
		t.Fatal(err)
	}
	if err := tdb.Super.QueryRow(ctx, `INSERT INTO organizations (kind, name) VALUES ('school', 'SY B') RETURNING id::text`).Scan(&schoolB); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = tdb.Super.Exec(context.Background(), `DELETE FROM school_years WHERE tenant_id IN ($1, $2)`, schoolA, schoolB)
		_, _ = tdb.Super.Exec(context.Background(), `DELETE FROM organizations WHERE id IN ($1, $2)`, schoolA, schoolB)
	})

	var activeA, closedA, activeB string
	if err := tdb.Super.QueryRow(ctx,
		`INSERT INTO school_years (tenant_id, name, status) VALUES ($1, '2026', 'active') RETURNING id::text`,
		schoolA).Scan(&activeA); err != nil {
		t.Fatal(err)
	}
	if err := tdb.Super.QueryRow(ctx,
		`INSERT INTO school_years (tenant_id, name, status, closed_at) VALUES ($1, '2025', 'closed', now()) RETURNING id::text`,
		schoolA).Scan(&closedA); err != nil {
		t.Fatal(err)
	}
	if err := tdb.Super.QueryRow(ctx,
		`INSERT INTO school_years (tenant_id, name, status) VALUES ($1, '2026', 'active') RETURNING id::text`,
		schoolB).Scan(&activeB); err != nil {
		t.Fatal(err)
	}

	err := db.WithTenant(ctx, tdb.App, schoolA, func(tx pgx.Tx) error {
		if err := schoolyears.EnsureActive(ctx, tx, schoolA, activeA); err != nil {
			t.Fatalf("EnsureActive(activeA) = %v, want nil", err)
		}
		if err := schoolyears.EnsureActive(ctx, tx, schoolA, closedA); !errors.Is(err, schoolyears.ErrClosed) {
			t.Fatalf("EnsureActive(closedA) = %v, want ErrClosed", err)
		}
		if err := schoolyears.EnsureActive(ctx, tx, schoolA, "00000000-0000-0000-0000-000000000000"); !errors.Is(err, schoolyears.ErrNotFound) {
			t.Fatalf("EnsureActive(missing) = %v, want ErrNotFound", err)
		}
		if err := schoolyears.EnsureActive(ctx, tx, schoolA, "not-a-uuid"); !errors.Is(err, schoolyears.ErrNotFound) {
			t.Fatalf("EnsureActive(malformed) = %v, want ErrNotFound", err)
		}
		if err := schoolyears.EnsureActive(ctx, tx, schoolA, activeB); !errors.Is(err, schoolyears.ErrNotFound) {
			t.Fatalf("EnsureActive(cross-tenant) = %v, want ErrNotFound", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
