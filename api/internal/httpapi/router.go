// Package httpapi implements the server interface generated from openapi/openapi.yaml.
package httpapi

import (
	"encoding/json"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/auth"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/budgets"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/contacts"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/docx/notes"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/elections"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/finance"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/gotenberg"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/mail"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/oapi"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal/events"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal/ranking"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal/schedules"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal/schoolyears"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/roster"
)

// Deps are the router's dependencies. Pool must connect as a member of ce_app.
type Deps struct {
	Pool *pgxpool.Pool
	Now  func() time.Time // defaults to time.Now
	// AccessCodeKey is the HMAC key for access codes (ACCESS_CODE_KEY, at least 32 bytes).
	AccessCodeKey []byte
	// TOTPKey encrypts TOTP secrets (TOTP_ENC_KEY, exactly 32 bytes).
	TOTPKey []byte
	// Mail delivers verification, sign-in and reset links; nil makes every send fail (logged).
	Mail mail.Sender
	// BaseURL is the public origin of the web app (APP_BASE_URL) used in emailed links, without a
	// trailing slash.
	BaseURL string
	// Background runs mail delivery after the response is decided, so response time does not reveal
	// whether an account exists. cmd/server passes a bounded mail.Queue it drains on shutdown; the
	// default is a queue of its own (4 workers, 256 messages). Tests pass a synchronous runner.
	Background func(func())
	// TrustedProxies are the reverse proxies (TRUSTED_PROXIES) whose X-Forwarded-For is believed when
	// they are the TCP peer. Empty: the peer address is always the client.
	TrustedProxies []netip.Prefix
	// GotenbergURL is the internal PDF converter origin.
	GotenbergURL string
	// NoteTemplates defaults to the embedded generic templates.
	NoteTemplates notes.Catalog
}

// server implements oapi.ServerInterface.
type server struct {
	now     func() time.Time
	trusted []netip.Prefix
	store   *auth.Store
	limiter *auth.Limiter
	// claimLimiter counts invalid access codes per client IP (claim and redeem).
	claimLimiter *auth.Limiter
	roster       *roster.Store
	finance      *finance.Store
	pdf          *gotenberg.Client
	contacts     *contacts.Store
	budgets      *budgets.Store
	notes        *notes.Store
	elections    *elections.Store
	portal       *portal.Store
	schoolYears  *schoolyears.Store
	events       *events.Store
	ranking      *ranking.Store
	schedules    *schedules.Store
	// mailLimiter counts emailed-link requests per client IP and per email.
	mailLimiter *auth.Limiter
	// tokenLimiter counts invalid emailed tokens per client IP.
	tokenLimiter *auth.Limiter
	mfa          *auth.MFA
	// mfaLimiter counts invalid two-factor codes per user (verify and enrollment confirmation).
	mfaLimiter *auth.Limiter
	mail       mail.Sender
	baseURL    string
	background func(func())
}

var _ oapi.ServerInterface = (*server)(nil)

// Limits per 15-minute window. Per-IP limits are sized for a whole school behind one NAT address;
// per-email and per-user limits stay tight.
const (
	perIPMax         = 50
	loginMaxFailures = 5 // per email
	loginWindow      = 15 * time.Minute
	claimWindow      = 15 * time.Minute
	mailMaxRequests  = 5 // per email
	mailWindow       = 15 * time.Minute
	tokenWindow      = 15 * time.Minute
	mfaMaxFailures   = 5
	mfaWindow        = 15 * time.Minute
)

// NewRouter returns the HTTP handler for the whole API, mounted under /api. Cross-origin
// state-changing requests are rejected before routing, and the session cookie, when present,
// is resolved into the request context.
func NewRouter(d Deps) http.Handler {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Mail == nil {
		d.Mail = noSender{}
	}
	if d.Background == nil {
		d.Background = mail.NewQueue(4, 256).Go
	}
	if d.GotenbergURL == "" {
		d.GotenbergURL = "http://gotenberg:3000"
	}
	s := &server{
		now:      d.Now,
		trusted:  d.TrustedProxies,
		store:    auth.NewStore(d.Pool, d.Now),
		limiter:  auth.NewLimiter(loginMaxFailures, loginWindow, d.Now).WithMax("ip:", perIPMax),
		roster:   roster.NewStore(d.Pool, d.AccessCodeKey, d.Now),
		contacts: contacts.NewStore(d.Pool, d.Now),
		budgets:  budgets.NewStore(d.Pool),
		finance:  finance.NewStore(d.Pool, d.Now),
		pdf:      gotenberg.New(d.GotenbergURL),
		// The same clock decides election states, so tests move time by moving Deps.Now.
		elections:   elections.NewStore(d.Pool, d.Now),
		portal:      portal.NewStore(d.Pool),
		schoolYears: schoolyears.NewStore(d.Pool, d.Now),
		events:      events.NewStore(d.Pool, d.Now),
		ranking:     ranking.NewStore(d.Pool, d.Now),
		schedules:   schedules.NewStore(d.Pool, d.Now),

		claimLimiter: auth.NewLimiter(perIPMax, claimWindow, d.Now),
		mailLimiter:  auth.NewLimiter(mailMaxRequests, mailWindow, d.Now).WithMax("ip:", perIPMax),
		tokenLimiter: auth.NewLimiter(perIPMax, tokenWindow, d.Now),
		mfa:          auth.NewMFA(d.Pool, d.TOTPKey, d.Now),
		mfaLimiter:   auth.NewLimiter(mfaMaxFailures, mfaWindow, d.Now),
		mail:         d.Mail,
		baseURL:      strings.TrimSuffix(d.BaseURL, "/"),
		background:   d.Background,
	}
	// Manual Board changes, Membership reads, and Finance writes publish a closed election first (#58 S7, S10; ADR 0007).
	s.roster.SetPublisher(s.elections.PublishClosed)
	s.store.SetPublisher(s.elections.PublishClosed)
	s.finance.SetPublisher(s.elections.PublishClosed)
	s.contacts.SetPublisher(s.elections.PublishClosed)
	s.budgets.SetPublisher(s.elections.PublishClosed)
	s.schoolYears.SetPublisher(s.elections.PublishClosed)
	s.events.SetPublisher(s.elections.PublishClosed)
	s.ranking.SetPublisher(s.elections.PublishClosed)
	s.schedules.SetPublisher(s.elections.PublishClosed)
	s.notes = notes.NewStore(d.Pool, d.Now, s.elections.PublishClosed, d.NoteTemplates)
	// Go 1.22 ServeMux rejects registering both DELETE /api/contacts/headings/{id} and
	// DELETE /api/contacts/{id}/share on the same mux because both match /api/contacts/headings/share.
	mux := &conflictBypassMux{primary: http.NewServeMux(), secondary: http.NewServeMux()}
	h := oapi.HandlerWithOptions(s, oapi.StdHTTPServerOptions{
		BaseURL:    "/api",
		BaseRouter: mux,
	})
	return http.NewCrossOriginProtection().Handler(s.withSession(h))
}

type conflictBypassMux struct {
	primary   *http.ServeMux
	secondary *http.ServeMux
}

func (m *conflictBypassMux) HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request)) {
	if pattern == http.MethodDelete+" /api/contacts/{id}/share" {
		m.secondary.HandleFunc(pattern, handler)
		return
	}
	m.primary.HandleFunc(pattern, handler)
}

func (m *conflictBypassMux) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodDelete {
		if _, pat := m.secondary.Handler(r); pat != "" {
			m.secondary.ServeHTTP(w, r)
			return
		}
	}
	m.primary.ServeHTTP(w, r)
}

func (*server) GetHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, oapi.Health{Status: oapi.Ok})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, oapi.Error{Error: code})
}
