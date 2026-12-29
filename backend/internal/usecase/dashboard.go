package usecase

import (
	"context"

	"mahasigma/backend/internal/entity"
)

func (s *Payments) UserDashboard(ctx context.Context, userID int64) (entity.UserDashboard, error) {
	return s.repository.UserDashboard(ctx, userID)
}

func (s *Payments) AdminDashboard(ctx context.Context) (entity.AdminDashboard, error) {
	if err := s.repository.ExpirePendingOrders(ctx); err != nil {
		return entity.AdminDashboard{}, err
	}
	return s.repository.AdminDashboard(ctx)
}
