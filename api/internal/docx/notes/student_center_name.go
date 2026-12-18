package notes

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/auth"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/db"
)

var (
	ErrNameRequired = errors.New("name_required")
	ErrNameTooLong  = errors.New("name_too_long")
)

func (s *Store) StudentCenterName(ctx context.Context, sess auth.Session) (*string, error) {
	var name *string
	err := s.withReader(ctx, sess, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT (SELECT name FROM student_center_names WHERE tenant_id = $1)`,
			sess.TenantID).Scan(&name)
	})
	return name, err
}

func (s *Store) SetStudentCenterName(ctx context.Context, sess auth.Session, name string) (string, error) {
	err := db.WithTenant(ctx, s.pool, sess.TenantID, func(tx pgx.Tx) error {
		if err := s.checker.RequireOfficer(ctx, tx, sess); err != nil {
			return err
		}
		name = strings.TrimSpace(name)
		if name == "" {
			return ErrNameRequired
		}
		if utf8.RuneCountInString(name) > 120 {
			return ErrNameTooLong
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO student_center_names (tenant_id, name, updated_by, updated_at)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (tenant_id) DO UPDATE SET
				name = EXCLUDED.name, updated_by = EXCLUDED.updated_by, updated_at = EXCLUDED.updated_at`,
			sess.TenantID, name, sess.UserID, s.now())
		return err
	})
	return name, err
}
