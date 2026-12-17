package notes

import (
	"context"
	"errors"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/auth"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/db"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/elections"
)

var (
	ErrRecipientRequired = errors.New("recipient_required")
	ErrRecipientTooLong  = errors.New("recipient_too_long")
	ErrSubjectRequired   = errors.New("subject_required")
	ErrSubjectTooLong    = errors.New("subject_too_long")
	ErrNotFound          = errors.New("notes: not found")
)

type Store struct {
	pool    *pgxpool.Pool
	now     func() time.Time
	checker *auth.OfficerChecker
}

func NewStore(pool *pgxpool.Pool, now func() time.Time, publish auth.ElectionPublisher) *Store {
	return &Store{pool: pool, now: now, checker: auth.NewOfficerChecker(publish)}
}

func boardFields(ctx context.Context, tx pgx.Tx, tenant string) (Fields, error) {
	var school string
	if err := tx.QueryRow(ctx, `SELECT name FROM organizations WHERE id = $1`, tenant).Scan(&school); err != nil {
		return nil, err
	}
	positions := make(map[string]string)
	rows, err := tx.Query(ctx, `
		WITH board AS (
			SELECT id FROM elections
			WHERE tenant_id = $1 AND winner_list_id IS NOT NULL AND published_at IS NOT NULL AND annulled_at IS NULL
			ORDER BY published_at DESC, ends_at DESC LIMIT 1
		), seats AS (
			SELECT name FROM election_positions WHERE tenant_id = $1 AND election_id IN (SELECT id FROM board)
			UNION
			SELECT position FROM officer_positions WHERE tenant_id = $1
		)
		SELECT s.name, coalesce(r.full_name, '')
		FROM seats s
		LEFT JOIN officer_positions p ON p.tenant_id = $1 AND p.position = s.name
		LEFT JOIN roster_members r ON r.tenant_id = p.tenant_id AND r.id = p.roster_member_id`, tenant)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name, holder string
		if err := rows.Scan(&name, &holder); err != nil {
			return nil, err
		}
		positions[name] = holder
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	fields := SystemFields(school, positions)
	for _, name := range elections.DefaultPositions {
		key := strings.ToLower(name)
		if _, present := fields[key]; !present {
			fields[key] = ""
		}
	}
	return fields, nil
}

func (s *Store) ListTemplates(ctx context.Context, sess auth.Session) ([]Template, error) {
	var out []Template
	err := db.WithTenant(ctx, s.pool, sess.TenantID, func(tx pgx.Tx) error {
		if err := s.checker.RequireOfficer(ctx, tx, sess); err != nil {
			return err
		}
		fields, err := boardFields(ctx, tx, sess.TenantID)
		if err != nil {
			return err
		}
		out, err = Templates(fields)
		return err
	})
	return out, err
}

type IssuedNote struct {
	ID, TemplateID, IssuedBy string
	Recipient, Subject       string
	Number                   int
	IssuedOn                 time.Time
}

func (s *Store) Issue(ctx context.Context, sess auth.Session, templateID, recipient, subject string) (IssuedNote, error) {
	var note IssuedNote
	err := db.WithTenant(ctx, s.pool, sess.TenantID, func(tx pgx.Tx) error {
		if err := s.checker.RequireOfficer(ctx, tx, sess); err != nil {
			return err
		}
		switch {
		case strings.TrimSpace(recipient) == "":
			return ErrRecipientRequired
		case utf8.RuneCountInString(recipient) > 200:
			return ErrRecipientTooLong
		case strings.TrimSpace(subject) == "":
			return ErrSubjectRequired
		case utf8.RuneCountInString(subject) > 200:
			return ErrSubjectTooLong
		}
		recipient, subject = strings.TrimSpace(recipient), strings.TrimSpace(subject)
		zone, err := time.LoadLocation("America/Argentina/Tucuman")
		if err != nil {
			return err
		}
		date := s.now().In(zone)
		note = IssuedNote{TemplateID: templateID, IssuedBy: sess.UserID, IssuedOn: date, Recipient: recipient, Subject: subject}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('notes:' || $1::text, $2::bigint))`,
			sess.TenantID, date.Year()); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `
			SELECT coalesce(max(number), 0) + 1 FROM issued_notes WHERE tenant_id = $1 AND year = $2`,
			sess.TenantID, date.Year()).Scan(&note.Number); err != nil {
			return err
		}
		fields, err := boardFields(ctx, tx, sess.TenantID)
		if err != nil {
			return err
		}
		fields.SetIssue(date, note.Number, recipient, subject)
		data, err := Render(templateID, fields)
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx, `
			INSERT INTO issued_notes (tenant_id, template_id, number, year, issued_on, recipient, subject, issued_by, docx)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			RETURNING id::text`, sess.TenantID, templateID, note.Number, date.Year(), date, recipient, subject, sess.UserID, data).Scan(&note.ID)
	})
	if err != nil {
		return IssuedNote{}, err
	}
	return note, nil
}

type Document struct {
	Number, Year int
	Data         []byte
}

func (s *Store) Download(ctx context.Context, sess auth.Session, id string) (Document, error) {
	var out Document
	err := db.WithTenant(ctx, s.pool, sess.TenantID, func(tx pgx.Tx) error {
		allowed, err := s.checker.IsOfficer(ctx, tx, sess.TenantID, sess.UserID)
		if err != nil {
			return err
		}
		if !allowed {
			if err := tx.QueryRow(ctx, `
				SELECT EXISTS (SELECT FROM memberships WHERE tenant_id = $1 AND user_id = $2 AND role IN ('school_admin','veedor'))`,
				sess.TenantID, sess.UserID).Scan(&allowed); err != nil {
				return err
			}
			if !allowed {
				return auth.ErrForbidden
			}
		}
		if err := auth.RequireMFA(sess); err != nil {
			return err
		}
		var noteID pgtype.UUID
		if err := noteID.Scan(id); err != nil || !strings.EqualFold(id, noteID.String()) {
			return ErrNotFound
		}
		err = tx.QueryRow(ctx, `
			SELECT number, year, docx FROM issued_notes WHERE tenant_id = $1 AND id = $2`,
			sess.TenantID, noteID).Scan(&out.Number, &out.Year, &out.Data)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	})
	return out, err
}
