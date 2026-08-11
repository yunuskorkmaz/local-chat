package auth

import "context"

type Context struct {
	UserID   int64
	Username string
	Role     string
}

func Guest() Context {
	return Context{UserID: 0, Role: "guest"}
}

type contextKey struct{}

func WithContext(ctx context.Context, a Context) context.Context {
	return context.WithValue(ctx, contextKey{}, a)
}

func FromContext(ctx context.Context) Context {
	if a, ok := ctx.Value(contextKey{}).(Context); ok {
		return a
	}
	return Guest()
}
