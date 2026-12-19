package portal

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/db"
)

// Store serves unauthenticated read-only queries scoped to a School resolved by its public slug.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore returns a public portal Store backed by pool (must connect as ce_app).
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// SchoolIdentity holds the resolved organization identity passed to read-only tenant callbacks.
type SchoolIdentity struct {
	ID   string
	Name string
	Slug string
}

// PublicSchoolYear is the sanitized summary of a School year for the public portal (ADR 0008).
type PublicSchoolYear struct {
	ID                string
	Name              string
	Status            string
	ClosedAt          *time.Time
	ChampionCourseIDs []string
}

// PublicSchool is the sanitized DTO returned by the public portal lookup, excluding all personal data (ADR 0008).
type PublicSchool struct {
	Slug                        string
	SchoolName                  string
	PublicAccountabilityEnabled bool
	SchoolYears                 []PublicSchoolYear
}

// WithSchoolReadOnly resolves slug to an active School and executes fn inside a read-only RLS tenant transaction.
func (s *Store) WithSchoolReadOnly(ctx context.Context, slug string, fn func(pgx.Tx, SchoolIdentity) error) error {
	if err := ValidateSlug(slug); err != nil {
		return ErrSchoolNotFound
	}
	var school SchoolIdentity
	err := s.pool.QueryRow(ctx,
		`SELECT id::text, name, slug FROM organizations WHERE kind = 'school' AND slug = $1`,
		slug,
	).Scan(&school.ID, &school.Name, &school.Slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrSchoolNotFound
	}
	if err != nil {
		return fmt.Errorf("portal: resolve school slug: %w", err)
	}
	return db.WithTenantOptions(ctx, s.pool, school.ID, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		return fn(tx, school)
	})
}

// GetPublicSchool returns public, non-PII summary metadata for the School identified by slug.
func (s *Store) GetPublicSchool(ctx context.Context, slug string) (PublicSchool, error) {
	var out PublicSchool
	err := s.WithSchoolReadOnly(ctx, slug, func(tx pgx.Tx, school SchoolIdentity) error {
		years := []PublicSchoolYear{}
		rows, err := tx.Query(ctx, `
			SELECT id::text, name, status, closed_at, champion_course_ids
			FROM school_years
			WHERE tenant_id = $1
			ORDER BY (status = 'active') DESC, created_at DESC, id DESC`, school.ID)
		if err != nil {
			return fmt.Errorf("portal: list school years: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var y PublicSchoolYear
			if err := rows.Scan(&y.ID, &y.Name, &y.Status, &y.ClosedAt, &y.ChampionCourseIDs); err != nil {
				return fmt.Errorf("portal: scan school year: %w", err)
			}
			if y.ChampionCourseIDs == nil {
				y.ChampionCourseIDs = []string{}
			}
			years = append(years, y)
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("portal: school years rows: %w", err)
		}
		var visible bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 `+visibleReportsSQL+`)`, school.ID).Scan(&visible); err != nil {
			return err
		}
		out = PublicSchool{
			Slug:                        school.Slug,
			SchoolName:                  school.Name,
			PublicAccountabilityEnabled: visible,
			SchoolYears:                 years,
		}
		return nil
	})
	return out, err
}
