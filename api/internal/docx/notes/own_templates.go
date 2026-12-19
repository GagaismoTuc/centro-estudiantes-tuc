package notes

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/auth"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/db"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/docx"
)

var ErrInvalidTemplate = errors.New("invalid_template")

func (s *Store) withOfficer(ctx context.Context, sess auth.Session, action func(pgx.Tx) error) error {
	return db.WithTenant(ctx, s.pool, sess.TenantID, func(tx pgx.Tx) error {
		if err := s.checker.RequireOfficer(ctx, tx, sess); err != nil {
			return err
		}
		return action(tx)
	})
}

func (s *Store) AuthorizeTemplate(ctx context.Context, sess auth.Session) error {
	return s.withOfficer(ctx, sess, func(pgx.Tx) error { return nil })
}

func canonicalTemplateID(id string) bool {
	var uuid pgtype.UUID
	return uuid.Scan(id) == nil && id == uuid.String()
}

func ownedTemplate(id, name string, fields Fields, data []byte) (Template, error) {
	names, err := docx.FieldNames(data)
	if err != nil {
		return Template{}, ErrInvalidTemplate
	}
	system, free := fields.Classify(names)
	return Template{ID: id, Name: name, Own: true, SystemFields: system, FreeFields: free}, nil
}

func (s *Store) ListTemplates(ctx context.Context, sess auth.Session) ([]Template, error) {
	var out []Template
	err := s.withOfficer(ctx, sess, func(tx pgx.Tx) error {
		fields, err := boardFields(ctx, tx, sess.TenantID)
		if err != nil {
			return err
		}
		out, err = s.catalog.List(fields)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			SELECT id::text, name, docx FROM note_templates
			WHERE tenant_id=$1 AND withdrawn_at IS NULL ORDER BY created_at, id`, sess.TenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id, name string
			var data []byte
			if err := rows.Scan(&id, &name, &data); err != nil {
				return err
			}
			item, err := ownedTemplate(id, name, fields, data)
			if err != nil {
				return err
			}
			out = append(out, item)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Store) SaveTemplate(ctx context.Context, sess auth.Session, id, name string, data []byte) (Template, error) {
	if err := docx.ValidateNoteTemplate(data); err != nil {
		switch {
		case errors.Is(err, docx.ErrArchiveLimit), errors.Is(err, docx.ErrUnsafeTemplate), errors.Is(err, docx.ErrNoteRepeats), errors.Is(err, docx.ErrUnsupportedDocument):
			return Template{}, err
		default:
			return Template{}, ErrInvalidTemplate
		}
	}
	var item Template
	err := s.withOfficer(ctx, sess, func(tx pgx.Tx) error {
		if id == "" {
			name = strings.TrimSpace(name)
			if name == "" {
				return ErrNameRequired
			}
			if err := tx.QueryRow(ctx, `
				INSERT INTO note_templates (tenant_id,name,docx,uploaded_by)
				VALUES ($1,$2,$3,$4) RETURNING id::text`, sess.TenantID, name, data, sess.UserID).Scan(&id); err != nil {
				return err
			}
		} else {
			if !canonicalTemplateID(id) {
				return ErrTemplateNotFound
			}
			err := tx.QueryRow(ctx, `
				UPDATE note_templates SET docx=$3, uploaded_at=now(), uploaded_by=$4
				WHERE tenant_id=$1 AND id=$2 AND withdrawn_at IS NULL RETURNING name`, sess.TenantID, id, data, sess.UserID).Scan(&name)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrTemplateNotFound
			}
			if err != nil {
				return err
			}
		}
		fields, err := boardFields(ctx, tx, sess.TenantID)
		if err != nil {
			return err
		}
		item, err = ownedTemplate(id, name, fields, data)
		return err
	})
	return item, err
}

func (s *Store) WithdrawTemplate(ctx context.Context, sess auth.Session, id string) error {
	return s.withOfficer(ctx, sess, func(tx pgx.Tx) error {
		if !canonicalTemplateID(id) {
			return ErrTemplateNotFound
		}
		tag, err := tx.Exec(ctx, `
			UPDATE note_templates SET withdrawn_at=now(), withdrawn_by=$3
			WHERE tenant_id=$1 AND id=$2 AND withdrawn_at IS NULL`, sess.TenantID, id, sess.UserID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrTemplateNotFound
		}
		return nil
	})
}

func (s *Store) TemplateDocument(ctx context.Context, sess auth.Session, id string) ([]byte, error) {
	var data []byte
	err := s.withOfficer(ctx, sess, func(tx pgx.Tx) error {
		for _, item := range s.catalog {
			if item.ID == id {
				data = []byte(item.Document)
				return nil
			}
		}
		var err error
		data, err = loadOwnTemplate(ctx, tx, sess.TenantID, id)
		return err
	})
	return data, err
}

// #173: Hold a shared row lock through issuance so withdrawal or replacement cannot pass the snapshot.
func loadOwnTemplate(ctx context.Context, tx pgx.Tx, tenant, id string) ([]byte, error) {
	if !canonicalTemplateID(id) {
		return nil, ErrTemplateNotFound
	}
	var data []byte
	err := tx.QueryRow(ctx, `
		SELECT docx FROM note_templates WHERE tenant_id=$1 AND id=$2 AND withdrawn_at IS NULL FOR SHARE`, tenant, id).Scan(&data)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrTemplateNotFound
	}
	return data, err
}
