// Package events manages School Calendar events (Calendario anual) for authenticated and public views.
package events

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/auth"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/db"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal/schoolyears"
)

const (
	StatusDraft     = "draft"
	StatusPublished = "published"
	StatusCancelled = "cancelled"

	CategoryDeportiva     = "deportiva"
	CategoryCultural      = "cultural"
	CategorySolidaria     = "solidaria"
	CategoryInstitucional = "institucional"
	CategoryRecreativa    = "recreativa"

	MaxTitleLen              = 200
	MaxLocationLen           = 200
	MaxDescriptionLen        = 2000
	MaxCancellationReasonLen = 500
)

var (
	ErrForbidden                 = errors.New("events: forbidden")
	ErrNotFound                  = errors.New("events: not found")
	ErrNoActiveSchoolYear        = errors.New("events: no active school year")
	ErrSchoolYearClosed          = errors.New("events: school year closed")
	ErrInvalidTitle              = errors.New("events: invalid title")
	ErrInvalidRange              = errors.New("events: invalid date range")
	ErrInvalidTime               = errors.New("events: invalid time")
	ErrInvalidSport              = errors.New("events: invalid sport")
	ErrInvalidCategory           = errors.New("events: invalid category")
	ErrInvalidLocation           = errors.New("events: invalid location")
	ErrInvalidDescription        = errors.New("events: invalid description")
	ErrInvalidStatus             = errors.New("events: invalid status")
	ErrInvalidCancellationReason = errors.New("events: invalid cancellation reason")
	ErrEventNotDraft             = errors.New("events: event not in draft")
	ErrEventNotPublished         = errors.New("events: event not published")
	ErrEventCancelled            = errors.New("events: event cancelled")
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type Event struct {
	ID                 string
	SchoolYearID       string
	Title              string
	StartsOn           string
	EndsOn             string
	StartTime          *string
	EndTime            *string
	Location           *string
	Description        *string
	Category           string
	AwardsPoints       bool
	Status             string
	CancellationReason *string
	Sport              *string
	Featured           bool
	ScheduleEnabled    bool
	HasBudget          bool
	BudgetID           *string
	StageID            *string
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

type ListFilter struct {
	SchoolYearID *string
	Category     *string
	Status       *string
}

type ListResult struct {
	SchoolYearID *string
	Events       []Event
	CanManage    bool
}

type CreateInput struct {
	SchoolYearID    *string
	Title           string
	StartsOn        string
	EndsOn          string
	StartTime       *string
	EndTime         *string
	Location        *string
	Description     *string
	Category        string
	Sport           *string
	AwardsPoints    bool
	ScheduleEnabled bool
}

type UpdateInput struct {
	Title           *string
	StartsOn        *string
	EndsOn          *string
	StartTime       *string
	HasStartTime    bool
	EndTime         *string
	HasEndTime      bool
	Location        *string
	HasLocation     bool
	Description     *string
	HasDescription  bool
	Category        *string
	Sport           *string
	HasSport        bool
	AwardsPoints    *bool
	ScheduleEnabled *bool
}

type PublicFilter struct {
	SchoolYearID *string
	Category     *string
}

type PublicEvent struct {
	ID                 string
	SchoolYearID       string
	Title              string
	StartsOn           string
	EndsOn             string
	StartTime          *string
	EndTime            *string
	Location           *string
	Description        *string
	Category           string
	AwardsPoints       bool
	Status             string
	CancellationReason *string
	HasSchedule        bool
	StageID            *string
}

type PublicListResult struct {
	SchoolYearID *string
	Events       []PublicEvent
}

type Store struct {
	pool     *pgxpool.Pool
	now      func() time.Time
	officers *auth.OfficerChecker
}

func NewStore(pool *pgxpool.Pool, now func() time.Time) *Store {
	if now == nil {
		panic("events: clock required")
	}
	return &Store{pool: pool, now: now, officers: auth.NewOfficerChecker(nil)}
}

func (s *Store) SetPublisher(publish auth.ElectionPublisher) {
	s.officers = auth.NewOfficerChecker(publish)
}

// AuthorizeWrite enforces Officer/fallback authorization and MFA before decoding mutation bodies.
func (s *Store) AuthorizeWrite(ctx context.Context, sess auth.Session) error {
	return s.asManager(ctx, sess, func(pgx.Tx) error { return nil })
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

func validCategory(c string) bool {
	switch c {
	case CategoryDeportiva, CategoryCultural, CategorySolidaria, CategoryInstitucional, CategoryRecreativa:
		return true
	default:
		return false
	}
}

func validSport(category string, sport *string) bool {
	return sport == nil || category == CategoryDeportiva && *sport == "football"
}

func validStatus(st string) bool {
	switch st {
	case StatusDraft, StatusPublished, StatusCancelled:
		return true
	default:
		return false
	}
}

func parseDate(s string) (time.Time, string, error) {
	trimmed := strings.TrimSpace(s)
	if len(trimmed) != 10 {
		return time.Time{}, "", ErrInvalidRange
	}
	t, err := time.Parse("2006-01-02", trimmed)
	if err != nil || t.Format("2006-01-02") != trimmed {
		return time.Time{}, "", ErrInvalidRange
	}
	return t, trimmed, nil
}

func normalizeTime(in *string) (*string, error) {
	if in == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*in)
	if trimmed == "" {
		return nil, nil
	}
	if len(trimmed) != 5 {
		return nil, ErrInvalidTime
	}
	t, err := time.Parse("15:04", trimmed)
	if err != nil || t.Format("15:04") != trimmed {
		return nil, ErrInvalidTime
	}
	return &trimmed, nil
}

func normalizeOptionalText(in *string, maxRunes int, tooLong error) (*string, error) {
	if in == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*in)
	if trimmed == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(trimmed) > maxRunes {
		return nil, tooLong
	}
	return &trimmed, nil
}

func validateEventFields(title, startsOn, endsOn, category string, startTime, endTime, location, description *string) (
	normTitle, normStarts, normEnds string,
	normStartTime, normEndTime, normLocation, normDescription *string,
	err error,
) {
	normTitle = strings.TrimSpace(title)
	if n := utf8.RuneCountInString(normTitle); n < 1 || n > MaxTitleLen {
		return "", "", "", nil, nil, nil, nil, ErrInvalidTitle
	}
	startDate, normStarts, err := parseDate(startsOn)
	if err != nil {
		return "", "", "", nil, nil, nil, nil, err
	}
	endDate, normEnds, err := parseDate(endsOn)
	if err != nil {
		return "", "", "", nil, nil, nil, nil, err
	}
	if endDate.Before(startDate) {
		return "", "", "", nil, nil, nil, nil, ErrInvalidRange
	}
	normStartTime, err = normalizeTime(startTime)
	if err != nil {
		return "", "", "", nil, nil, nil, nil, err
	}
	normEndTime, err = normalizeTime(endTime)
	if err != nil {
		return "", "", "", nil, nil, nil, nil, err
	}
	if normEndTime != nil && normStartTime == nil {
		return "", "", "", nil, nil, nil, nil, ErrInvalidTime
	}
	if normStarts == normEnds && normStartTime != nil && normEndTime != nil && *normEndTime < *normStartTime {
		return "", "", "", nil, nil, nil, nil, ErrInvalidTime
	}
	if !validCategory(category) {
		return "", "", "", nil, nil, nil, nil, ErrInvalidCategory
	}
	normLocation, err = normalizeOptionalText(location, MaxLocationLen, ErrInvalidLocation)
	if err != nil {
		return "", "", "", nil, nil, nil, nil, err
	}
	normDescription, err = normalizeOptionalText(description, MaxDescriptionLen, ErrInvalidDescription)
	if err != nil {
		return "", "", "", nil, nil, nil, nil, err
	}
	return normTitle, normStarts, normEnds, normStartTime, normEndTime, normLocation, normDescription, nil
}

const eventSelectCols = `
	e.id::text,
	e.school_year_id::text,
	e.title,
	e.starts_on::text,
	e.ends_on::text,
	to_char(e.start_time, 'HH24:MI'),
	to_char(e.end_time, 'HH24:MI'),
	e.location,
	e.description,
	e.category,
	e.awards_points,
	e.status,
	e.cancellation_reason,
	e.schedule_enabled,
	e.sport,
	e.featured,
	eb.id IS NOT NULL,
	eb.id::text,
	(SELECT rs.id::text FROM ranking_stages rs WHERE rs.tenant_id = e.tenant_id AND rs.event_id = e.id ORDER BY rs.sort_order ASC, rs.id ASC LIMIT 1),
	e.created_at,
	e.updated_at`

func scanEvent(row pgx.Row) (Event, error) {
	var ev Event
	err := row.Scan(
		&ev.ID,
		&ev.SchoolYearID,
		&ev.Title,
		&ev.StartsOn,
		&ev.EndsOn,
		&ev.StartTime,
		&ev.EndTime,
		&ev.Location,
		&ev.Description,
		&ev.Category,
		&ev.AwardsPoints,
		&ev.Status,
		&ev.CancellationReason,
		&ev.ScheduleEnabled,
		&ev.Sport,
		&ev.Featured,
		&ev.HasBudget,
		&ev.BudgetID,
		&ev.StageID,
		&ev.CreatedAt,
		&ev.UpdatedAt,
	)
	return ev, err
}

func resolveListSchoolYear(ctx context.Context, tx pgx.Tx, tenantID string, requested *string) (*string, error) {
	if requested != nil {
		id := strings.TrimSpace(*requested)
		if !uuidPattern.MatchString(id) {
			return nil, ErrNotFound
		}
		var exists bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM school_years WHERE tenant_id = $1 AND id = $2)`,
			tenantID, id,
		).Scan(&exists); err != nil {
			return nil, err
		}
		if !exists {
			return nil, ErrNotFound
		}
		return &id, nil
	}
	var id string
	err := tx.QueryRow(ctx, `
		SELECT id::text
		FROM school_years
		WHERE tenant_id = $1
		ORDER BY (status = 'active') DESC, created_at DESC, id DESC
		LIMIT 1`, tenantID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}

func ensureSchoolYearActive(ctx context.Context, tx pgx.Tx, tenantID, schoolYearID string) error {
	err := schoolyears.EnsureActive(ctx, tx, tenantID, schoolYearID)
	switch {
	case errors.Is(err, schoolyears.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, schoolyears.ErrClosed):
		return ErrSchoolYearClosed
	default:
		return err
	}
}

func FetchTx(ctx context.Context, tx pgx.Tx, tenantID, eventID string) (Event, error) {
	if !uuidPattern.MatchString(eventID) {
		return Event{}, ErrNotFound
	}
	ev, err := scanEvent(tx.QueryRow(ctx, `
		SELECT `+eventSelectCols+`
		FROM events e
		LEFT JOIN event_budgets eb ON eb.tenant_id = e.tenant_id AND eb.event_id = e.id
		WHERE e.tenant_id = $1 AND e.id = $2`, tenantID, eventID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Event{}, ErrNotFound
	}
	return ev, err
}

func FetchPublicTx(ctx context.Context, tx pgx.Tx, tenantID, eventID string) (PublicEvent, error) {
	if !uuidPattern.MatchString(eventID) {
		return PublicEvent{}, ErrNotFound
	}
	var ev PublicEvent
	err := tx.QueryRow(ctx, `
		SELECT e.id::text,
		       e.school_year_id::text,
		       e.title,
		       e.starts_on::text,
		       e.ends_on::text,
		       to_char(e.start_time, 'HH24:MI'),
		       to_char(e.end_time, 'HH24:MI'),
		       e.location,
		       e.description,
		       e.category,
		       e.awards_points,
		       e.status,
		       e.cancellation_reason,
		       e.schedule_enabled,
		       (SELECT rs.id::text FROM ranking_stages rs WHERE rs.tenant_id = e.tenant_id AND rs.event_id = e.id ORDER BY rs.sort_order ASC, rs.id ASC LIMIT 1)
		FROM events e
		WHERE e.tenant_id = $1 AND e.id = $2 AND e.status IN ('published', 'cancelled')`,
		tenantID, eventID).Scan(
		&ev.ID, &ev.SchoolYearID, &ev.Title, &ev.StartsOn, &ev.EndsOn,
		&ev.StartTime, &ev.EndTime, &ev.Location, &ev.Description,
		&ev.Category, &ev.AwardsPoints, &ev.Status, &ev.CancellationReason,
		&ev.HasSchedule, &ev.StageID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return PublicEvent{}, ErrNotFound
	}
	return ev, err
}

func (s *Store) fetchEvent(ctx context.Context, tx pgx.Tx, tenantID, eventID string) (Event, error) {
	return FetchTx(ctx, tx, tenantID, eventID)
}

func (s *Store) List(ctx context.Context, sess auth.Session, filter ListFilter) (ListResult, error) {
	out := ListResult{Events: []Event{}}
	if sess.TenantID == "" || sess.UserID == "" {
		return out, ErrForbidden
	}
	err := db.WithTenant(ctx, s.pool, sess.TenantID, func(tx pgx.Tx) error {
		isOfficer, err := s.officers.IsOfficer(ctx, tx, sess.TenantID, sess.UserID)
		if err != nil {
			return err
		}
		var isAdmin, isVeedor bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM memberships WHERE tenant_id = $1 AND user_id = $2 AND role = 'school_admin'),
			       EXISTS (SELECT 1 FROM memberships WHERE tenant_id = $1 AND user_id = $2 AND role = 'veedor')`,
			sess.TenantID, sess.UserID,
		).Scan(&isAdmin, &isVeedor); err != nil {
			return err
		}
		if !isOfficer && !isAdmin && !isVeedor {
			return ErrForbidden
		}
		if err := auth.RequireMFA(sess); err != nil {
			return err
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

		var catFilter, statusFilter string
		if filter.Category != nil && strings.TrimSpace(*filter.Category) != "" {
			catFilter = strings.TrimSpace(*filter.Category)
			if !validCategory(catFilter) {
				return ErrInvalidCategory
			}
		}
		if filter.Status != nil && strings.TrimSpace(*filter.Status) != "" {
			statusFilter = strings.TrimSpace(*filter.Status)
			if !validStatus(statusFilter) {
				return ErrInvalidStatus
			}
		}

		syID, err := resolveListSchoolYear(ctx, tx, sess.TenantID, filter.SchoolYearID)
		if err != nil {
			return err
		}
		out.SchoolYearID = syID
		if syID == nil {
			return nil
		}

		rows, err := tx.Query(ctx, `
			SELECT `+eventSelectCols+`
			FROM events e
			LEFT JOIN event_budgets eb ON eb.tenant_id = e.tenant_id AND eb.event_id = e.id
			WHERE e.tenant_id = $1
			  AND e.school_year_id = $2
			  AND ($3::text = '' OR e.category = $3)
			  AND ($4::text = '' OR e.status = $4)
			ORDER BY e.starts_on ASC, e.start_time ASC NULLS LAST, e.id ASC`,
			sess.TenantID, *syID, catFilter, statusFilter)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			ev, err := scanEvent(rows)
			if err != nil {
				return err
			}
			out.Events = append(out.Events, ev)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Store) Create(ctx context.Context, sess auth.Session, in CreateInput) (Event, error) {
	var out Event
	err := s.asManager(ctx, sess, func(tx pgx.Tx) error {
		var schoolYearID string
		if in.SchoolYearID != nil {
			schoolYearID = strings.TrimSpace(*in.SchoolYearID)
			if err := ensureSchoolYearActive(ctx, tx, sess.TenantID, schoolYearID); err != nil {
				return err
			}
		} else {
			err := tx.QueryRow(ctx,
				`SELECT id::text FROM school_years WHERE tenant_id = $1 AND status = 'active' FOR SHARE`,
				sess.TenantID,
			).Scan(&schoolYearID)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNoActiveSchoolYear
			}
			if err != nil {
				return err
			}
		}

		title, startsOn, endsOn, startTime, endTime, location, description, err := validateEventFields(
			in.Title, in.StartsOn, in.EndsOn, in.Category,
			in.StartTime, in.EndTime, in.Location, in.Description,
		)
		if err != nil {
			return err
		}

		now := s.now().UTC().Truncate(time.Microsecond)
		if !validSport(in.Category, in.Sport) {
			return ErrInvalidSport
		}
		var createdID string
		if err := tx.QueryRow(ctx, `
			INSERT INTO events (
				tenant_id, school_year_id, title, starts_on, ends_on,
				start_time, end_time, location, description, category,
				awards_points, status, schedule_enabled, created_at, updated_at, sport
			)
			VALUES ($1, $2, $3, $4::date, $5::date, $6::time, $7::time, $8, $9, $10, $11, 'draft', $12, $13, $13, $14)
			RETURNING id::text`,
			sess.TenantID, schoolYearID, title, startsOn, endsOn,
			startTime, endTime, location, description, in.Category,
			in.AwardsPoints, in.ScheduleEnabled, now, in.Sport,
		).Scan(&createdID); err != nil {
			return err
		}

		ev, err := s.fetchEvent(ctx, tx, sess.TenantID, createdID)
		if err != nil {
			return err
		}
		out = ev
		return nil
	})
	return out, err
}

func (s *Store) Update(ctx context.Context, sess auth.Session, id string, in UpdateInput) (Event, error) {
	var out Event
	err := s.asManager(ctx, sess, func(tx pgx.Tx) error {
		if !uuidPattern.MatchString(id) {
			return ErrNotFound
		}
		var (
			schoolYearID, curTitle, curStarts, curEnds, curCategory, curStatus string
			curStartTime, curEndTime, curLocation, curDescription, curSport    *string
			curAwardsPoints, curScheduleEnabled                                bool
		)
		err := tx.QueryRow(ctx, `
			SELECT school_year_id::text, title, starts_on::text, ends_on::text,
			       to_char(start_time, 'HH24:MI'), to_char(end_time, 'HH24:MI'),
			       location, description, category, awards_points, status, schedule_enabled, sport
			FROM events
			WHERE tenant_id = $1 AND id = $2
			FOR UPDATE`,
			sess.TenantID, id,
		).Scan(
			&schoolYearID, &curTitle, &curStarts, &curEnds,
			&curStartTime, &curEndTime,
			&curLocation, &curDescription, &curCategory, &curAwardsPoints, &curStatus, &curScheduleEnabled, &curSport,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := ensureSchoolYearActive(ctx, tx, sess.TenantID, schoolYearID); err != nil {
			return err
		}
		if curStatus == StatusCancelled {
			return ErrEventCancelled
		}

		if in.Title != nil {
			curTitle = *in.Title
		}
		if in.StartsOn != nil {
			curStarts = *in.StartsOn
		}
		if in.EndsOn != nil {
			curEnds = *in.EndsOn
		}
		if in.HasStartTime {
			curStartTime = in.StartTime
		}
		if in.HasEndTime {
			curEndTime = in.EndTime
		}
		if in.HasLocation {
			curLocation = in.Location
		}
		if in.HasDescription {
			curDescription = in.Description
		}
		if in.Category != nil {
			curCategory = *in.Category
		}
		if in.HasSport {
			curSport = in.Sport
		} else if curCategory != CategoryDeportiva {
			curSport = nil
		}
		if !validSport(curCategory, curSport) {
			return ErrInvalidSport
		}
		if in.AwardsPoints != nil {
			curAwardsPoints = *in.AwardsPoints
		}
		if in.ScheduleEnabled != nil {
			curScheduleEnabled = *in.ScheduleEnabled
		}

		title, startsOn, endsOn, startTime, endTime, location, description, err := validateEventFields(
			curTitle, curStarts, curEnds, curCategory,
			curStartTime, curEndTime, curLocation, curDescription,
		)
		if err != nil {
			return err
		}

		now := s.now().UTC().Truncate(time.Microsecond)
		if _, err := tx.Exec(ctx, `
			UPDATE events
			SET title = $3,
			    starts_on = $4::date,
			    ends_on = $5::date,
			    start_time = $6::time,
			    end_time = $7::time,
			    location = $8,
			    description = $9,
			    category = $10,
			    awards_points = $11,
			    schedule_enabled = $12,
			    updated_at = $13,
			    sport = $14
			WHERE tenant_id = $1 AND id = $2`,
			sess.TenantID, id, title, startsOn, endsOn,
			startTime, endTime, location, description, curCategory,
			curAwardsPoints, curScheduleEnabled, now, curSport,
		); err != nil {
			return err
		}

		ev, err := s.fetchEvent(ctx, tx, sess.TenantID, id)
		if err != nil {
			return err
		}
		out = ev
		return nil
	})
	return out, err
}

func (s *Store) Publish(ctx context.Context, sess auth.Session, id string) (Event, error) {
	var out Event
	err := s.asManager(ctx, sess, func(tx pgx.Tx) error {
		if !uuidPattern.MatchString(id) {
			return ErrNotFound
		}
		var schoolYearID, status string
		err := tx.QueryRow(ctx,
			`SELECT school_year_id::text, status FROM events WHERE tenant_id = $1 AND id = $2 FOR UPDATE`,
			sess.TenantID, id,
		).Scan(&schoolYearID, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := ensureSchoolYearActive(ctx, tx, sess.TenantID, schoolYearID); err != nil {
			return err
		}
		if status != StatusDraft {
			return ErrEventNotDraft
		}

		now := s.now().UTC().Truncate(time.Microsecond)
		if _, err := tx.Exec(ctx,
			`UPDATE events SET status = 'published', updated_at = $3 WHERE tenant_id = $1 AND id = $2`,
			sess.TenantID, id, now,
		); err != nil {
			return err
		}

		ev, err := s.fetchEvent(ctx, tx, sess.TenantID, id)
		if err != nil {
			return err
		}
		out = ev
		return nil
	})
	return out, err
}

func (s *Store) Cancel(ctx context.Context, sess auth.Session, id string, reason *string) (Event, error) {
	var out Event
	err := s.asManager(ctx, sess, func(tx pgx.Tx) error {
		if !uuidPattern.MatchString(id) {
			return ErrNotFound
		}
		var schoolYearID, status string
		err := tx.QueryRow(ctx,
			`SELECT school_year_id::text, status FROM events WHERE tenant_id = $1 AND id = $2 FOR UPDATE`,
			sess.TenantID, id,
		).Scan(&schoolYearID, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := ensureSchoolYearActive(ctx, tx, sess.TenantID, schoolYearID); err != nil {
			return err
		}
		if status != StatusPublished {
			return ErrEventNotPublished
		}

		normReason, err := normalizeOptionalText(reason, MaxCancellationReasonLen, ErrInvalidCancellationReason)
		if err != nil {
			return err
		}

		now := s.now().UTC().Truncate(time.Microsecond)
		if _, err := tx.Exec(ctx, `
			UPDATE events
			SET status = 'cancelled', featured = false, cancellation_reason = $3, updated_at = $4
			WHERE tenant_id = $1 AND id = $2`,
			sess.TenantID, id, normReason, now,
		); err != nil {
			return err
		}

		ev, err := s.fetchEvent(ctx, tx, sess.TenantID, id)
		if err != nil {
			return err
		}
		out = ev
		return nil
	})
	return out, err
}

func (s *Store) SetScheduleEnabled(ctx context.Context, sess auth.Session, id string, enabled bool) (Event, error) {
	var out Event
	err := s.asManager(ctx, sess, func(tx pgx.Tx) error {
		if !uuidPattern.MatchString(id) {
			return ErrNotFound
		}
		var schoolYearID string
		err := tx.QueryRow(ctx,
			`SELECT school_year_id::text FROM events WHERE tenant_id = $1 AND id = $2 FOR UPDATE`,
			sess.TenantID, id,
		).Scan(&schoolYearID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := ensureSchoolYearActive(ctx, tx, sess.TenantID, schoolYearID); err != nil {
			return err
		}

		now := s.now().UTC().Truncate(time.Microsecond)
		if _, err := tx.Exec(ctx,
			`UPDATE events SET schedule_enabled = $3, updated_at = $4 WHERE tenant_id = $1 AND id = $2`,
			sess.TenantID, id, enabled, now,
		); err != nil {
			return err
		}

		ev, err := s.fetchEvent(ctx, tx, sess.TenantID, id)
		if err != nil {
			return err
		}
		out = ev
		return nil
	})
	return out, err
}

func (s *Store) ListPublic(ctx context.Context, portalStore *portal.Store, slug string, filter PublicFilter) (PublicListResult, error) {
	out := PublicListResult{Events: []PublicEvent{}}
	err := portalStore.WithSchoolReadOnly(ctx, slug, func(tx pgx.Tx, school portal.SchoolIdentity) error {
		var catFilter string
		if filter.Category != nil && strings.TrimSpace(*filter.Category) != "" {
			catFilter = strings.TrimSpace(*filter.Category)
			if !validCategory(catFilter) {
				return ErrInvalidCategory
			}
		}

		syID, err := resolveListSchoolYear(ctx, tx, school.ID, filter.SchoolYearID)
		if err != nil {
			return err
		}
		out.SchoolYearID = syID
		if syID == nil {
			return nil
		}

		rows, err := tx.Query(ctx, `
			SELECT e.id::text,
			       e.school_year_id::text,
			       e.title,
			       e.starts_on::text,
			       e.ends_on::text,
			       to_char(e.start_time, 'HH24:MI'),
			       to_char(e.end_time, 'HH24:MI'),
			       e.location,
			       e.description,
			       e.category,
			       e.awards_points,
			       e.status,
			       e.cancellation_reason,
			       e.schedule_enabled,
			       (SELECT rs.id::text FROM ranking_stages rs WHERE rs.tenant_id = e.tenant_id AND rs.event_id = e.id ORDER BY rs.sort_order ASC, rs.id ASC LIMIT 1)
			FROM events e
			WHERE e.tenant_id = $1
			  AND e.school_year_id = $2
			  AND e.status IN ('published', 'cancelled')
			  AND ($3::text = '' OR e.category = $3)
			ORDER BY e.starts_on ASC, e.start_time ASC NULLS LAST, e.id ASC`,
			school.ID, *syID, catFilter)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var ev PublicEvent
			if err := rows.Scan(
				&ev.ID,
				&ev.SchoolYearID,
				&ev.Title,
				&ev.StartsOn,
				&ev.EndsOn,
				&ev.StartTime,
				&ev.EndTime,
				&ev.Location,
				&ev.Description,
				&ev.Category,
				&ev.AwardsPoints,
				&ev.Status,
				&ev.CancellationReason,
				&ev.HasSchedule,
				&ev.StageID,
			); err != nil {
				return err
			}
			out.Events = append(out.Events, ev)
		}
		return rows.Err()
	})
	return out, err
}
