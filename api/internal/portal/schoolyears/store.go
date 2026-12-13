// Package schoolyears manages annual School years (Ciclos lectivos) for a School.
package schoolyears

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/auth"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/db"
)

const (
	StatusActive = "active"
	StatusClosed = "closed"
	MaxNameLen   = 80
)

var (
	ErrForbidden    = errors.New("schoolyears: forbidden")
	ErrNotFound     = errors.New("schoolyears: not found")
	ErrInvalidName  = errors.New("schoolyears: invalid name")
	ErrActiveExists = errors.New("schoolyears: active school year already exists")
	ErrNameExists   = errors.New("schoolyears: school year name already exists")
	ErrClosed       = errors.New("schoolyears: school year closed")
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type SchoolYear struct {
	ID                string
	Name              string
	Status            string
	ClosedAt          *time.Time
	ChampionCourseIDs []string
	CreatedAt         time.Time
}

type ListResult struct {
	SchoolYears []SchoolYear
	CanManage   bool
}

type Store struct {
	pool     *pgxpool.Pool
	now      func() time.Time
	officers *auth.OfficerChecker
}

func NewStore(pool *pgxpool.Pool, now func() time.Time) *Store {
	if now == nil {
		panic("schoolyears: clock required")
	}
	return &Store{pool: pool, now: now, officers: auth.NewOfficerChecker(nil)}
}

func (s *Store) SetPublisher(publish auth.ElectionPublisher) {
	s.officers = auth.NewOfficerChecker(publish)
}

// EnsureActive verifies inside a tenant transaction that schoolYearID exists and is active (#185 R3).
func EnsureActive(ctx context.Context, tx pgx.Tx, tenant, schoolYearID string) error {
	if !uuidPattern.MatchString(schoolYearID) {
		return ErrNotFound
	}
	var status string
	err := tx.QueryRow(ctx,
		`SELECT status FROM school_years WHERE tenant_id = $1 AND id = $2 FOR SHARE`,
		tenant, schoolYearID,
	).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if status != StatusActive {
		return ErrClosed
	}
	return nil
}

func (s *Store) asManager(ctx context.Context, sess auth.Session, fn func(pgx.Tx) error) error {
	if sess.TenantID == "" || sess.UserID == "" {
		return ErrForbidden
	}
	return db.WithTenant(ctx, s.pool, sess.TenantID, func(tx pgx.Tx) error {
		if err := s.officers.RequireStudentLifeManager(ctx, tx, sess); err != nil {
			if errors.Is(err, auth.ErrForbidden) {
				return ErrForbidden
			}
			return err
		}
		return fn(tx)
	})
}

func scanSchoolYear(row pgx.Row) (SchoolYear, error) {
	var y SchoolYear
	err := row.Scan(&y.ID, &y.Name, &y.Status, &y.ClosedAt, &y.ChampionCourseIDs, &y.CreatedAt)
	if y.ChampionCourseIDs == nil {
		y.ChampionCourseIDs = []string{}
	}
	return y, err
}

func (s *Store) List(ctx context.Context, sess auth.Session) (ListResult, error) {
	out := ListResult{SchoolYears: []SchoolYear{}}
	if sess.TenantID == "" || sess.UserID == "" {
		return out, ErrForbidden
	}
	err := db.WithTenant(ctx, s.pool, sess.TenantID, func(tx pgx.Tx) error {
		isOfficer, err := s.officers.IsOfficer(ctx, tx, sess.TenantID, sess.UserID)
		if err != nil {
			return err
		}
		var isMember, isAdmin, isVeedor bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM memberships WHERE tenant_id = $1 AND user_id = $2),
			       EXISTS (SELECT 1 FROM memberships WHERE tenant_id = $1 AND user_id = $2 AND role = 'school_admin'),
			       EXISTS (SELECT 1 FROM memberships WHERE tenant_id = $1 AND user_id = $2 AND role = 'veedor')`,
			sess.TenantID, sess.UserID,
		).Scan(&isMember, &isAdmin, &isVeedor); err != nil {
			return err
		}
		if !isMember {
			return ErrForbidden
		}
		if isOfficer || isAdmin || isVeedor {
			if err := auth.RequireMFA(sess); err != nil {
				return err
			}
		}
		if isOfficer {
			out.CanManage = true
		} else if isAdmin {
			hasOfficers, err := auth.HasOfficers(ctx, tx, sess.TenantID)
			if err != nil {
				return err
			}
			out.CanManage = !hasOfficers
		}
		rows, err := tx.Query(ctx, `
			SELECT id::text, name, status, closed_at, champion_course_ids, created_at
			FROM school_years
			WHERE tenant_id = $1
			ORDER BY (status = 'active') DESC, created_at DESC, id DESC`, sess.TenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			y, err := scanSchoolYear(rows)
			if err != nil {
				return err
			}
			out.SchoolYears = append(out.SchoolYears, y)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Store) Create(ctx context.Context, sess auth.Session, name string) (SchoolYear, error) {
	var out SchoolYear
	err := s.asManager(ctx, sess, func(tx pgx.Tx) error {
		name = strings.TrimSpace(name)
		if n := utf8.RuneCountInString(name); n < 1 || n > MaxNameLen {
			return ErrInvalidName
		}
		var hasActive bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM school_years WHERE tenant_id = $1 AND status = 'active')`,
			sess.TenantID,
		).Scan(&hasActive); err != nil {
			return err
		}
		if hasActive {
			return ErrActiveExists
		}
		now := s.now().UTC().Truncate(time.Microsecond)
		y, err := scanSchoolYear(tx.QueryRow(ctx, `
			INSERT INTO school_years (tenant_id, name, status, created_at)
			VALUES ($1, $2, 'active', $3)
			RETURNING id::text, name, status, closed_at, champion_course_ids, created_at`,
			sess.TenantID, name, now))
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				switch pgErr.ConstraintName {
				case "school_years_one_active_per_tenant_idx":
					return ErrActiveExists
				case "school_years_tenant_name_ci_idx":
					return ErrNameExists
				}
			}
			return err
		}
		out = y
		return nil
	})
	return out, err
}

func (s *Store) Close(ctx context.Context, sess auth.Session, id string) (SchoolYear, error) {
	var out SchoolYear
	err := s.asManager(ctx, sess, func(tx pgx.Tx) error {
		if !uuidPattern.MatchString(id) {
			return ErrNotFound
		}
		var status string
		err := tx.QueryRow(ctx,
			`SELECT status FROM school_years WHERE tenant_id = $1 AND id = $2 FOR UPDATE`,
			sess.TenantID, id,
		).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if status != StatusActive {
			return ErrClosed
		}
		var champions []string
		if err := tx.QueryRow(ctx, `
			WITH totals AS (
				SELECT c.id,
				       COALESCE(SUM(pe.points), 0)::bigint AS total_points
				FROM courses c
				LEFT JOIN point_entries pe
				  ON pe.tenant_id = c.tenant_id
				 AND pe.school_year_id = c.school_year_id
				 AND pe.course_id = c.id
				WHERE c.tenant_id = $1
				  AND c.school_year_id = $2
				  AND c.archived_at IS NULL
				GROUP BY c.id
			)
			SELECT COALESCE(array_agg(id::text ORDER BY id), '{}'::text[])
			FROM totals
			WHERE total_points = (SELECT max(total_points) FROM totals)`,
			sess.TenantID, id,
		).Scan(&champions); err != nil {
			return err
		}
		if champions == nil {
			champions = []string{}
		}
		championsJSON, err := json.Marshal(champions)
		if err != nil {
			return err
		}
		now := s.now().UTC().Truncate(time.Microsecond)
		y, err := scanSchoolYear(tx.QueryRow(ctx, `
			UPDATE school_years
			SET status = 'closed', closed_at = $3, champion_course_ids = $4::jsonb
			WHERE tenant_id = $1 AND id = $2
			RETURNING id::text, name, status, closed_at, champion_course_ids, created_at`,
			sess.TenantID, id, now, string(championsJSON)))
		if err != nil {
			return err
		}
		out = y
		return nil
	})
	return out, err
}
