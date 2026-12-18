package finance

import (
	"context"
	"errors"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/auth"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/db"
	"github.com/jackc/pgx/v5"
)

func (s *Store) PublicAccountabilityEnabled(ctx context.Context, sess auth.Session) (bool, error) {
	var enabled bool
	err := s.withVisibilityAccess(ctx, sess, s.officers.RequireStudentLifeManager, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT EXISTS (
			SELECT FROM school_portal_settings WHERE tenant_id=$1 AND public_accountability_enabled
		)`, sess.TenantID).Scan(&enabled)
	})
	return enabled, err
}

func (s *Store) withVisibilityOfficer(ctx context.Context, sess auth.Session, fn func(pgx.Tx) error) error {
	return s.withVisibilityAccess(ctx, sess, s.officers.RequireOfficer, fn)
}

func (s *Store) withVisibilityAccess(ctx context.Context, sess auth.Session, authorize func(context.Context, pgx.Tx, auth.Session) error, fn func(pgx.Tx) error) error {
	if sess.TenantID == "" || sess.UserID == "" {
		return ErrForbidden
	}
	return db.WithTenant(ctx, s.pool, sess.TenantID, func(tx pgx.Tx) error {
		err := authorize(ctx, tx, sess)
		if errors.Is(err, auth.ErrForbidden) {
			return ErrForbidden
		}
		if err != nil {
			return err
		}
		return fn(tx)
	})
}

func (s *Store) AuthorizeVisibility(ctx context.Context, sess auth.Session) error {
	return s.withVisibilityOfficer(ctx, sess, func(pgx.Tx) error { return nil })
}

func (s *Store) SetPublicAccountability(ctx context.Context, sess auth.Session, enabled bool) error {
	return s.withVisibilityOfficer(ctx, sess, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO school_portal_settings(tenant_id, public_accountability_enabled)
			VALUES ($1,$2) ON CONFLICT (tenant_id) DO UPDATE
			SET public_accountability_enabled=EXCLUDED.public_accountability_enabled`, sess.TenantID, enabled)
		return err
	})
}

func (s *Store) SetReportVisibility(ctx context.Context, sess auth.Session, id string, visible bool) error {
	return s.withVisibilityOfficer(ctx, sess, func(tx pgx.Tx) error {
		if !uuidPattern.MatchString(id) {
			return ErrNotFound
		}
		tag, err := tx.Exec(ctx, `UPDATE finance_accountability_reports SET public_visible=$3
			WHERE tenant_id=$1 AND id=$2`, sess.TenantID, id, visible)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}
