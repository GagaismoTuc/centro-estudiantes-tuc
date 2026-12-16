// Package portal provides unauthenticated, read-only queries for a School's public portal (ADR 0008).
package portal

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// MaxSlugLen is the maximum length accepted for a School's public portal URL slug.
const MaxSlugLen = 64

var (
	slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

	ErrInvalidSlug    = errors.New("portal: slug_invalid")
	ErrSlugTaken      = errors.New("portal: slug already in use")
	ErrSchoolNotFound = errors.New("portal: school not found")
)

// ValidateSlug verifies that slug is 1 to 64 characters of lowercase ASCII letters, digits, or single hyphens.
func ValidateSlug(slug string) error {
	if len(slug) == 0 || len(slug) > MaxSlugLen || !slugPattern.MatchString(slug) {
		return ErrInvalidSlug
	}
	return nil
}

// SetSchoolSlug assigns or replaces the public portal slug of the School identified by orgID.
// The caller must pass a table-owner pool (MIGRATE_DATABASE_URL), never the runtime ce_app role (ADR 0008).
func SetSchoolSlug(ctx context.Context, pool *pgxpool.Pool, orgID, slug string) error {
	if err := ValidateSlug(slug); err != nil {
		return err
	}
	if !uuidPattern.MatchString(orgID) {
		return ErrSchoolNotFound
	}
	tag, err := pool.Exec(ctx,
		`UPDATE organizations SET slug = $2 WHERE id = $1 AND kind = 'school'`,
		orgID, slug)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrSlugTaken
	}
	if err != nil {
		return fmt.Errorf("portal: set school slug: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrSchoolNotFound
	}
	return nil
}
