package server

import (
	"crypto/subtle"
	"fmt"
	"net/http"
	"strings"
)

// Role is one of the three project roles from the brief.
type Role string

const (
	Manager Role = "manager" // project manager: everything
	Analyst Role = "analyst" // business analyst: requirements and test design
	QA      Role = "qa"      // QA analyst: test execution
)

type user struct {
	Name  string
	Role  Role
	Token string
}

// Auth holds the configured users. A nil *Auth means open mode (no login),
// which is only meant for local development and tests.
type Auth struct{ users []user }

const minTokenLen = 16

// ParseUsers reads "name:role:token" entries separated by ';' or ','.
// Tokens come from an environment variable, never from the repository.
func ParseUsers(spec string) (*Auth, error) {
	a := &Auth{}
	seen := map[string]bool{}
	for _, part := range strings.FieldsFunc(spec, func(r rune) bool { return r == ';' || r == ',' }) {
		f := strings.SplitN(strings.TrimSpace(part), ":", 3)
		if len(f) != 3 {
			return nil, fmt.Errorf("auth: entry must look like name:role:token")
		}
		role := Role(strings.ToLower(f[1]))
		if role != Manager && role != Analyst && role != QA {
			return nil, fmt.Errorf("auth: unknown role %q for user %q", f[1], f[0])
		}
		if len(f[2]) < minTokenLen {
			return nil, fmt.Errorf("auth: token for user %q is shorter than %d characters", f[0], minTokenLen)
		}
		if f[0] == "" || seen[f[0]] || seen[f[2]] {
			return nil, fmt.Errorf("auth: empty or duplicate user name or token")
		}
		seen[f[0]], seen[f[2]] = true, true
		a.users = append(a.users, user{Name: f[0], Role: role, Token: f[2]})
	}
	if len(a.users) == 0 {
		return nil, fmt.Errorf("auth: no users configured")
	}
	return a, nil
}

// identify returns the caller for a request. ok is false when a login is
// required and the bearer token is missing or wrong.
func (a *Auth) identify(r *http.Request) (name string, role Role, ok bool) {
	if a == nil {
		return "local", Manager, true
	}
	h := r.Header.Get("Authorization")
	tok, found := strings.CutPrefix(h, "Bearer ")
	if !found || tok == "" {
		return "", "", false
	}
	var match *user
	for i := range a.users { // compare against every user so timing does not leak which one matched
		if subtle.ConstantTimeCompare([]byte(tok), []byte(a.users[i].Token)) == 1 {
			match = &a.users[i]
		}
	}
	if match == nil {
		return "", "", false
	}
	return match.Name, match.Role, true
}

// guard wraps h so only the listed roles may call it: 401 without a valid
// token, 403 for a valid user whose role is not allowed.
func (a *Auth) guard(roles []Role, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, role, ok := a.identify(r)
		if !ok {
			w.Header().Set("WWW-Authenticate", `Bearer realm="tracker"`)
			write(w, http.StatusUnauthorized, map[string]string{"error": "login required"})
			return
		}
		for _, allowed := range roles {
			if role == allowed {
				h(w, r)
				return
			}
		}
		write(w, http.StatusForbidden, map[string]string{"error": "your role (" + string(role) + ") may not do this"})
	}
}
