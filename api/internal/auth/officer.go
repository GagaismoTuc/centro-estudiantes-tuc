package auth

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// ElectionPublisher publishes any closed, unpublished Election of tenant whose voting window ended
// in tx before authority is decided (ADR 0007). Effective handover happens once both the
// application clock and the database clock (enforced by election_ballots_flush) reach ends_at.
type ElectionPublisher func(ctx context.Context, tx pgx.Tx, tenant string) error

// ErrForbidden means the session user lacks the Officer role in the active tenant.
var ErrForbidden = errors.New("auth: forbidden")

// OfficerChecker publishes due Elections and evaluates the tenant Officer role through a single
// SQL derivation (ADR 0007, #160).
type OfficerChecker struct {
	publish ElectionPublisher
}

// NewOfficerChecker builds an OfficerChecker that invokes publish before reading Officer state.
func NewOfficerChecker(publish ElectionPublisher) *OfficerChecker {
	return &OfficerChecker{publish: publish}
}

// Publish runs the configured due-Election publisher inside tx when set.
func (c *OfficerChecker) Publish(ctx context.Context, tx pgx.Tx, tenant string) error {
	if c == nil || c.publish == nil {
		return nil
	}
	return c.publish(ctx, tx, tenant)
}

const officerPositionExistsSQL = `EXISTS (
	SELECT 1 FROM officer_positions p
	WHERE p.tenant_id = m.tenant_id AND p.roster_member_id = m.roster_member_id
)`

// IsOfficer publishes any due closed Election of tenant in tx and reports whether userID holds an
// Officer role or an elected/assigned Officer position in tenant (ADR 0007).
func (c *OfficerChecker) IsOfficer(ctx context.Context, tx pgx.Tx, tenant, userID string) (bool, error) {
	if err := c.Publish(ctx, tx, tenant); err != nil {
		return false, err
	}
	var ok bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM memberships m
			WHERE m.tenant_id = $1 AND m.user_id = $2
			  AND (m.role = 'officer' OR `+officerPositionExistsSQL+`)
		)`, tenant, userID).Scan(&ok)
	return ok, err
}

// RequireOfficer publishes any due closed Election in tx, requires sess to hold the Officer role in
// its active tenant (ErrForbidden), and then requires a verified second factor (ErrMFARequired).
func (c *OfficerChecker) RequireOfficer(ctx context.Context, tx pgx.Tx, sess Session) error {
	if sess.TenantID == "" || sess.UserID == "" {
		return ErrForbidden
	}
	ok, err := c.IsOfficer(ctx, tx, sess.TenantID, sess.UserID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrForbidden
	}
	return RequireMFA(sess)
}

// HasOfficers reports whether tenant currently has any Officer membership or Officer position in tx.
func HasOfficers(ctx context.Context, tx pgx.Tx, tenant string) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT FROM officer_positions WHERE tenant_id = $1)
		    OR EXISTS (SELECT FROM memberships WHERE tenant_id = $1 AND role = 'officer')`, tenant).Scan(&ok)
	return ok, err
}
