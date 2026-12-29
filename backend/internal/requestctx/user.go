package requestctx

import (
	"context"

	"mahasigma/backend/internal/entity"
)

type userKey struct{}

func WithUser(ctx context.Context, user entity.User) context.Context {
	return context.WithValue(ctx, userKey{}, user)
}

func User(ctx context.Context) (entity.User, bool) {
	user, ok := ctx.Value(userKey{}).(entity.User)
	return user, ok
}
