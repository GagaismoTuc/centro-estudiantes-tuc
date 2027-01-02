package events

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/auth"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/db"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal"
)

type Highlight struct {
	ID, Title, Category string
	StartsOn, EndsOn    string
	StartTime, EndTime  *string
	Location, Sport     *string
	HasSchedule         bool
}

type FeaturedResult struct {
	PrivateCalendar bool
	PublicSlug      *string
	Event           *Highlight
}

const eligible = `e.status = 'published'
	AND COALESCE(e.ends_on + e.end_time, (e.ends_on + 1)::timestamp)
	    > ($2::timestamptz AT TIME ZONE 'America/Argentina/Tucuman')`

func (s *Store) Featured(ctx context.Context, sess auth.Session) (FeaturedResult, error) {
	var out FeaturedResult
	if sess.TenantID == "" || sess.UserID == "" {
		return out, ErrForbidden
	}
	err := db.WithTenant(ctx, s.pool, sess.TenantID, func(tx pgx.Tx) error {
		reader, err := s.officers.CanReadBoardRecords(ctx, tx, sess.TenantID, sess.UserID)
		if err != nil {
			return err
		}
		out.PrivateCalendar = reader && auth.RequireMFA(sess) == nil
		if !out.PrivateCalendar {
			var slug *string
			err := tx.QueryRow(ctx, `SELECT slug FROM organizations o
				WHERE o.id = $1 AND o.kind = 'school' AND EXISTS (
					SELECT FROM memberships WHERE tenant_id = o.id AND user_id = $2
				)`, sess.TenantID, sess.UserID).Scan(&slug)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrForbidden
			}
			if err != nil {
				return err
			}
			if slug == nil || portal.ValidateSlug(*slug) != nil {
				return nil
			}
			out.PublicSlug = slug
		}

		var ev Highlight
		err = tx.QueryRow(ctx, `
			SELECT e.id::text, e.title, e.category, e.sport, e.location,
			       e.starts_on::text, e.ends_on::text,
			       to_char(e.start_time, 'HH24:MI'), to_char(e.end_time, 'HH24:MI'),
			       e.schedule_enabled AND EXISTS (
			           SELECT FROM schedule_blocks b WHERE b.tenant_id = e.tenant_id AND b.event_id = e.id
			       )
			FROM events e
			JOIN school_years y ON y.tenant_id = e.tenant_id AND y.id = e.school_year_id
			CROSS JOIN LATERAL (SELECT e.starts_on + COALESCE(e.start_time, time '00:00') AS starts) t
			WHERE e.tenant_id = $1 AND y.status = 'active' AND `+eligible+`
			ORDER BY e.featured DESC,
			         CASE WHEN t.starts <= ($2::timestamptz AT TIME ZONE 'America/Argentina/Tucuman')
			              THEN t.starts END DESC NULLS LAST,
			         t.starts, e.title COLLATE "C", e.id
			LIMIT 1`, sess.TenantID, s.now()).Scan(
			&ev.ID, &ev.Title, &ev.Category, &ev.Sport, &ev.Location,
			&ev.StartsOn, &ev.EndsOn, &ev.StartTime, &ev.EndTime, &ev.HasSchedule)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err == nil {
			out.Event = &ev
		}
		return err
	})
	return out, err
}

func (s *Store) SetFeatured(ctx context.Context, sess auth.Session, year string, id *string) error {
	return s.asManager(ctx, sess, func(tx pgx.Tx) error {
		if err := ensureSchoolYearActive(ctx, tx, sess.TenantID, year); err != nil {
			return err
		}
		if id != nil && !uuidPattern.MatchString(*id) {
			return ErrNotFound
		}
		// #216: Serialize replacements even when no previous selection exists, without upgrading the shared year lock.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('featured:' || $1::text, 0))`, sess.TenantID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE events SET featured = false
			WHERE tenant_id = $1 AND school_year_id = $2 AND featured`, sess.TenantID, year); err != nil || id == nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE events e SET featured = true
			WHERE e.tenant_id = $1 AND `+eligible+` AND e.school_year_id = $3 AND e.id = $4`,
			sess.TenantID, s.now(), year, *id)
		if err == nil && tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return err
	})
}
