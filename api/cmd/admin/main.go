// Command admin runs operator tasks against the database.
//
//	admin bootstrap --org-name NAME --email EMAIL [--slug SLUG]
//
// creates a school organization (with an optional public portal slug), its first user and a
// school_admin membership. The password is read from the first line of stdin, never from a flag, so
// it stays out of shell history and the process list; on a terminal it is not echoed. It must have
// 10 to 128 characters.
//
//	admin school slug --org-id UUID --slug SLUG
//
// assigns or replaces the public portal URL slug of a school using MIGRATE_DATABASE_URL (ADR 0008).
//
//	admin reset-mfa --email EMAIL
//
// deletes the user's TOTP, recovery codes and every session (support path for a lost phone). The user
// signs in again with the password and, if their role requires it, enrolls a new authenticator.
// Verify the person's identity out of band before running it.
//
//	admin shared-contacts pending|approve|reject|remove
//
// moderates the platform-level shared contact directory using MIGRATE_DATABASE_URL (the table
// owner connection; ce_app has no access to pending rows or status updates).
//
// DATABASE_URL must connect as a member of ce_app (the application role) for bootstrap and
// reset-mfa; both commands refuse to run otherwise (db.CheckAppRole).
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/term"

	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/auth"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/contacts"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/db"
	"github.com/GagaismoTuc/centro-estudiantes-tuc/api/internal/portal"
)

const usage = "usage: admin bootstrap --org-name NAME --email EMAIL (password on stdin)\n" +
	"       admin bootstrap --org-name NAME --email EMAIL --slug SLUG (password on stdin)\n" +
	"       admin school slug --org-id UUID --slug SLUG\n" +
	"       admin reset-mfa --email EMAIL\n" +
	"       admin shared-contacts pending\n" +
	"       admin shared-contacts approve|reject|remove ID\n"

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr, os.Getenv))
}

// run returns the exit code: 0 success, 1 runtime failure, 2 usage error.
func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, getenv func(string) string) int {
	if len(args) > 0 && args[0] == "reset-mfa" {
		return resetMFA(ctx, args[1:], stdout, stderr, getenv)
	}
	if len(args) > 0 && args[0] == "shared-contacts" {
		return sharedContacts(ctx, args[1:], stdout, stderr, getenv)
	}
	if len(args) > 0 && args[0] == "school" {
		return schoolCmd(ctx, args[1:], stdout, stderr, getenv)
	}
	if len(args) == 0 || args[0] != "bootstrap" {
		fmt.Fprint(stderr, usage)
		return 2
	}
	fs := flag.NewFlagSet("bootstrap", flag.ContinueOnError)
	fs.SetOutput(stderr)
	orgName := fs.String("org-name", "", "name of the school")
	email := fs.String("email", "", "email of the school admin")
	slug := fs.String("slug", "", "public portal slug for the school")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	hasSlug := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "slug" {
			hasSlug = true
		}
	})
	if strings.TrimSpace(*orgName) == "" || !strings.Contains(*email, "@") || fs.NArg() != 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	if hasSlug && portal.ValidateSlug(*slug) != nil {
		fmt.Fprintln(stderr, "admin: slug_invalid: slug must be 1 to 64 lowercase ASCII letters, digits, or single hyphens")
		return 2
	}

	fmt.Fprint(stderr, "Password: ")
	password, err := readPassword(stdin, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "admin: read password: %v\n", err)
		return 1
	}
	if auth.ValidatePassword(password) != nil {
		fmt.Fprintf(stderr, "admin: password must have %d to %d characters\n", auth.MinPasswordLen, auth.MaxPasswordLen)
		return 2
	}

	pool, code := connect(ctx, stderr, getenv)
	if pool == nil {
		return code
	}
	defer pool.Close()

	orgID, err := auth.NewStore(pool, time.Now).BootstrapWithSlug(ctx, strings.TrimSpace(*orgName), *email, password, *slug)
	if errors.Is(err, auth.ErrEmailTaken) {
		fmt.Fprintln(stderr, "admin: email already registered")
		return 1
	}
	if errors.Is(err, auth.ErrSlugTaken) {
		fmt.Fprintln(stderr, "admin: slug already in use")
		return 1
	}
	if errors.Is(err, auth.ErrInvalidSlug) {
		fmt.Fprintln(stderr, "admin: slug_invalid")
		return 2
	}
	if err != nil {
		fmt.Fprintf(stderr, "admin: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "created organization %s with school admin %s\n", orgID, auth.NormalizeEmail(*email))
	return 0
}

// resetMFA runs `admin reset-mfa --email EMAIL`.
func resetMFA(ctx context.Context, args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	fs := flag.NewFlagSet("reset-mfa", flag.ContinueOnError)
	fs.SetOutput(stderr)
	email := fs.String("email", "", "email of the account")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if !strings.Contains(*email, "@") || fs.NArg() != 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	pool, code := connect(ctx, stderr, getenv)
	if pool == nil {
		return code
	}
	defer pool.Close()
	normalized, err := auth.NewStore(pool, time.Now).ResetMFA(ctx, *email)
	if errors.Is(err, auth.ErrNoAccount) {
		fmt.Fprintln(stderr, "admin: no account with that email")
		return 1
	}
	if err != nil {
		fmt.Fprintf(stderr, "admin: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "reset two-factor authentication of %s and signed out its sessions\n", normalized)
	return 0
}

// connect opens DATABASE_URL and checks, before anything else, that its role is subject to
// Row-Level Security (db.CheckAppRole). On failure it reports to stderr and returns a nil pool and
// the exit code.
func connect(ctx context.Context, stderr io.Writer, getenv func(string) string) (*pgxpool.Pool, int) {
	dsn := getenv("DATABASE_URL")
	if dsn == "" {
		fmt.Fprintln(stderr, "admin: DATABASE_URL is not set")
		return nil, 1
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		fmt.Fprintf(stderr, "admin: connect: %v\n", err)
		return nil, 1
	}
	if err := db.CheckAppRole(ctx, pool); err != nil {
		pool.Close()
		fmt.Fprintf(stderr, "admin: %v\n", err)
		return nil, 1
	}
	return pool, 0
}

// connectTableOwner opens MIGRATE_DATABASE_URL and verifies that the connected role owns
// tableName (or is superuser), refusing ce_app for platform-level schema/slug/moderation tasks.
func connectTableOwner(ctx context.Context, stderr io.Writer, getenv func(string) string, tableName string) (*pgxpool.Pool, int) {
	dsn := getenv("MIGRATE_DATABASE_URL")
	if dsn == "" {
		fmt.Fprintln(stderr, "admin: MIGRATE_DATABASE_URL is not set")
		return nil, 1
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		fmt.Fprintf(stderr, "admin: connect: %v\n", err)
		return nil, 1
	}
	var isOwner bool
	err = pool.QueryRow(ctx, `
		SELECT rolsuper OR EXISTS (
			SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = 'public' AND c.relname = $1
			  AND pg_has_role(current_user, c.relowner, 'MEMBER')
		)
		FROM pg_roles WHERE rolname = current_user`, tableName).Scan(&isOwner)
	if err != nil || !isOwner {
		pool.Close()
		if err != nil {
			fmt.Fprintf(stderr, "admin: MIGRATE_DATABASE_URL check failed: %v\n", err)
		} else {
			fmt.Fprintln(stderr, "admin: MIGRATE_DATABASE_URL must connect as the table owner")
		}
		return nil, 1
	}
	return pool, 0
}

func schoolCmd(ctx context.Context, args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	if len(args) == 0 || args[0] != "slug" {
		fmt.Fprint(stderr, usage)
		return 2
	}
	fs := flag.NewFlagSet("school slug", flag.ContinueOnError)
	fs.SetOutput(stderr)
	orgID := fs.String("org-id", "", "UUID of the school organization")
	slug := fs.String("slug", "", "public portal slug")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	hasSlug := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "slug" {
			hasSlug = true
		}
	})
	if strings.TrimSpace(*orgID) == "" || !hasSlug || fs.NArg() != 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	if portal.ValidateSlug(*slug) != nil {
		fmt.Fprintln(stderr, "admin: slug_invalid: slug must be 1 to 64 lowercase ASCII letters, digits, or single hyphens")
		return 2
	}
	pool, code := connectTableOwner(ctx, stderr, getenv, "organizations")
	if pool == nil {
		return code
	}
	defer pool.Close()

	id := strings.TrimSpace(*orgID)
	err := portal.SetSchoolSlug(ctx, pool, id, *slug)
	switch {
	case errors.Is(err, portal.ErrSchoolNotFound):
		fmt.Fprintln(stderr, "admin: school not found")
		return 1
	case errors.Is(err, portal.ErrSlugTaken):
		fmt.Fprintln(stderr, "admin: slug already in use")
		return 1
	case errors.Is(err, portal.ErrInvalidSlug):
		fmt.Fprintln(stderr, "admin: slug_invalid")
		return 2
	case err != nil:
		fmt.Fprintf(stderr, "admin: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "set school %s slug to %s\n", id, *slug)
	return 0
}

func sharedContacts(ctx context.Context, args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "pending":
		if len(args) != 1 {
			fmt.Fprint(stderr, usage)
			return 2
		}
		pool, code := connectTableOwner(ctx, stderr, getenv, "shared_contacts")
		if pool == nil {
			return code
		}
		defer pool.Close()
		items, err := contacts.ListPendingShared(ctx, pool)
		if err != nil {
			fmt.Fprintf(stderr, "admin: %v\n", err)
			return 1
		}
		if len(items) == 0 {
			fmt.Fprintln(stdout, "no pending shared contacts")
			return 0
		}
		for _, item := range items {
			fmt.Fprintf(stdout, "%s\t%s\t%s\t%s\t%s\n",
				item.ID, sanitizeCLI(item.Name), sanitizeCLI(item.HeadingName), sanitizeCLI(item.Zone), item.CreatedAt.UTC().Format("2006-01-02"))
		}
		return 0
	case "approve", "reject", "remove":
		if len(args) != 2 || strings.TrimSpace(args[1]) == "" {
			fmt.Fprint(stderr, usage)
			return 2
		}
		pool, code := connectTableOwner(ctx, stderr, getenv, "shared_contacts")
		if pool == nil {
			return code
		}
		defer pool.Close()
		id := strings.TrimSpace(args[1])
		now := time.Now()
		var err error
		var verb string
		switch args[0] {
		case "approve":
			verb = "approved"
			err = contacts.ApproveShared(ctx, pool, id, now)
		case "reject":
			verb = "rejected"
			err = contacts.RejectShared(ctx, pool, id, now)
		case "remove":
			verb = "removed"
			err = contacts.RemoveShared(ctx, pool, id, now)
		}
		if err != nil {
			fmt.Fprintf(stderr, "admin: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "%s shared contact %s\n", verb, id)
		return 0
	default:
		fmt.Fprint(stderr, usage)
		return 2
	}
}

func sanitizeCLI(s string) string {
	return strings.NewReplacer("\r", " ", "\n", " ", "\t", " ").Replace(s)
}

// readPassword reads one line from stdin without echo when stdin is a terminal, and as plain text
// otherwise (a pipe or a test).
func readPassword(stdin io.Reader, stderr io.Writer) (string, error) {
	if f, ok := stdin.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		b, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(stderr) // the Enter key was not echoed
		return string(b), err
	}
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}
