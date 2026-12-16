package elections

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/db"
)

type tenantFailure struct {
	tenantID string
	err      error
}

func (s *Store) PublishDue(ctx context.Context) error {
	_, failures, err := s.publishDue(ctx)
	if err != nil {
		return err
	}
	if len(failures) == 0 {
		return nil
	}
	errs := make([]error, len(failures))
	for i, f := range failures {
		errs[i] = f.err
	}
	return errors.Join(errs...)
}

func (s *Store) PublishDueEvery(ctx context.Context, every time.Duration) {
	if every <= 0 {
		panic("elections: PublishDueEvery needs a positive interval")
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			checked, failures, err := s.publishDue(ctx)
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				slog.Error("publish due elections", "sqlstate", sqlState(err), "checked", checked)
				continue
			}
			for _, f := range failures {
				slog.Error("publish due election", "tenant_id", f.tenantID, "sqlstate", sqlState(f.err))
			}
			if len(failures) > 0 {
				slog.Error("publish due elections", "checked", checked, "failed", len(failures))
			}
		}
	}
}

func (s *Store) publishDue(ctx context.Context) (int, []tenantFailure, error) {
	rows, err := s.pool.Query(ctx, `SELECT id::text FROM organizations WHERE kind = 'school' ORDER BY id`)
	if err != nil {
		return 0, nil, err
	}
	tenants, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, nil, err
	}
	var checked int
	var failures []tenantFailure
	for _, tenant := range tenants {
		if err := ctx.Err(); err != nil {
			return checked, failures, err
		}
		if err := db.WithTenant(ctx, s.pool, tenant, func(tx pgx.Tx) error {
			return s.publishClosed(ctx, tx, tenant)
		}); err != nil {
			if ctx.Err() != nil {
				return checked, failures, ctx.Err()
			}
			failures = append(failures, tenantFailure{tenantID: tenant, err: err})
		}
		checked++
	}
	return checked, failures, nil
}

func sqlState(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return "none"
}
