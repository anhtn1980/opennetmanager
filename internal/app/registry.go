package app

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

type Order int

const (
	Authenticate Order = 100
	CSRF         Order = 200
	Authorize    Order = 300
	Validate     Order = 400
	Idempotency  Order = 500
	ETag         Order = 600
	Audit        Order = 700
)

// Middleware wraps one stage of the application request chain.
type Middleware func(http.Handler) http.Handler

// MiddlewareFactory builds a stage from this application's dependencies.
type MiddlewareFactory func(Deps) (Middleware, error)

type middleware struct {
	order Order
	name  string
	build MiddlewareFactory
}

type startupCheck func(context.Context, StartupDeps) error

type background struct {
	start func(context.Context, BackgroundDeps) error
	stop  func(context.Context, BackgroundDeps) error
}

// Mux accepts method-and-path patterns from the registered OpenAPI group.
type Mux interface {
	http.Handler
	Handle(string, http.Handler)
	HandleFunc(string, func(http.ResponseWriter, *http.Request))
}

// Registry holds wiring registrations. Register during init or before building
// an app. Tests can create an isolated registry.
type Registry struct {
	middleware  []middleware
	mounts      map[string]func(Mux, Deps)
	checks      map[string]startupCheck
	backgrounds map[string]background
}

var defaults Registry

func RegisterMiddleware(order Order, name string, build MiddlewareFactory) {
	defaults.RegisterMiddleware(order, name, build)
}

func (r *Registry) RegisterMiddleware(order Order, name string, build MiddlewareFactory) {
	if name == "" || build == nil || order < Authenticate || order > Audit || order == CSRF || order == Validate {
		panic(fmt.Sprintf("app: invalid middleware registration %q", name))
	}
	for _, m := range r.middleware {
		if m.name == name || ((order == Authenticate || order == Authorize) && m.order == order) {
			panic(fmt.Sprintf("app: duplicate middleware registration %q", name))
		}
	}
	r.middleware = append(r.middleware, middleware{order, name, build})
}

func RegisterHandlers(group string, mount func(Mux, Deps)) {
	defaults.RegisterHandlers(group, mount)
}

func (r *Registry) RegisterHandlers(group string, mount func(Mux, Deps)) {
	register(&r.mounts, group, mount, mount != nil)
}

func RegisterStartupCheck(name string, check func(context.Context, StartupDeps) error) {
	defaults.RegisterStartupCheck(name, check)
}

func (r *Registry) RegisterStartupCheck(name string, check func(context.Context, StartupDeps) error) {
	register(&r.checks, name, startupCheck(check), check != nil)
}

func RegisterBackground(name string, start, stop func(context.Context, BackgroundDeps) error) {
	defaults.RegisterBackground(name, start, stop)
}

func (r *Registry) RegisterBackground(name string, start, stop func(context.Context, BackgroundDeps) error) {
	register(&r.backgrounds, name, background{start, stop}, start != nil && stop != nil)
}

func register[T any](entries *map[string]T, name string, entry T, valid bool) {
	if !valid || name == "" {
		panic(fmt.Sprintf("app: invalid registration %q", name))
	}
	if _, exists := (*entries)[name]; exists {
		panic(fmt.Sprintf("app: duplicate registration %q", name))
	}
	if *entries == nil {
		*entries = make(map[string]T)
	}
	(*entries)[name] = entry
}

func (r *Registry) checkSecurity() error {
	for _, order := range []Order{Authenticate, Authorize} {
		if !slices.ContainsFunc(r.middleware, func(m middleware) bool { return m.order == order }) {
			return fmt.Errorf("app: required authentication or authorization middleware missing at order %d", order)
		}
	}
	return nil
}

func (r *Registry) chain(d Deps, next http.Handler, builtin ...middleware) (http.Handler, error) {
	all := append(slices.Clone(r.middleware), builtin...)
	slices.SortFunc(all, func(a, b middleware) int {
		if a.order != b.order {
			return int(a.order) - int(b.order)
		}
		return strings.Compare(a.name, b.name)
	})
	for i := len(all) - 1; i >= 0; i-- {
		wrap, err := all[i].build(d)
		if err != nil {
			return nil, fmt.Errorf("build middleware %s: %w", all[i].name, err)
		}
		if wrap == nil {
			return nil, fmt.Errorf("middleware %s returned a nil wrapper", all[i].name)
		}
		next = wrap(next)
		if next == nil {
			return nil, fmt.Errorf("middleware %s returned a nil handler", all[i].name)
		}
	}
	return next, nil
}

func fixedMiddleware(wrap Middleware) MiddlewareFactory {
	return func(Deps) (Middleware, error) { return wrap, nil }
}
