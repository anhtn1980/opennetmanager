package authn

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/google/uuid"
)

const CookieName = "__Host-onm_session"

var ErrUnauthenticated = errors.New("invalid or missing authentication")

type Principal struct {
	UserID    uuid.UUID
	Roles     []string
	Scopes    []string
	IsToken   bool
	TokenID   uuid.UUID
	SessionID string
	StepUpAt  *time.Time
}

type principalKey struct{}

func FromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}

type Authenticate func(context.Context, string, netip.Addr) (Principal, error)

// Options supplies route metadata, credential services and problem responses.
type Options struct {
	Permission func(*http.Request) (string, bool)
	Cookie     Authenticate
	Bearer     Authenticate
	MarkBearer func(context.Context) context.Context
	Reject     func(http.ResponseWriter, *http.Request, error)
}

func (o Options) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		permission, known := o.Permission(r)
		if !known || permission == "" {
			http.NotFound(w, r)
			return
		}
		if permission == "public" {
			next.ServeHTTP(w, r)
			return
		}

		authenticate := o.Cookie
		var secret string
		headers := r.Header.Values("Authorization")
		bearer := len(headers) > 0
		switch {
		case bearer:
			if len(headers) != 1 {
				o.Reject(w, r, ErrUnauthenticated)
				return
			}
			scheme, value, _ := strings.Cut(headers[0], " ")
			if !strings.EqualFold(scheme, "Bearer") || value == "" || strings.ContainsAny(value, " \t,") {
				o.Reject(w, r, ErrUnauthenticated)
				return
			}
			authenticate, secret = o.Bearer, value
		default:
			cookies := r.CookiesNamed(CookieName)
			if len(cookies) != 1 || cookies[0].Value == "" {
				o.Reject(w, r, ErrUnauthenticated)
				return
			}
			secret = cookies[0].Value
		}
		peer, _ := netip.ParseAddrPort(r.RemoteAddr)
		p, err := authenticate(r.Context(), secret, peer.Addr())
		if err != nil {
			o.Reject(w, r, err)
			return
		}
		if p.UserID == uuid.Nil || p.IsToken != bearer {
			o.Reject(w, r, ErrUnauthenticated)
			return
		}
		ctx := context.WithValue(r.Context(), principalKey{}, p)
		if bearer {
			ctx = o.MarkBearer(ctx)
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
