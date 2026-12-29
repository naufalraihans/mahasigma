package usecase

import (
	"context"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/repository"
)

func (s *Payments) ListAdminEntitlements(ctx context.Context, filter entity.EntitlementFilter, page, perPage int) (entity.EntitlementPage, error) {
	limit, offset, err := paymentsPagination(page, perPage)
	if err != nil {
		return entity.EntitlementPage{}, err
	}
	if (filter.UserID != nil && *filter.UserID <= 0) || (filter.PackageID != nil && *filter.PackageID <= 0) {
		return entity.EntitlementPage{}, ErrInvalidEntitlementInput
	}
	total, err := s.repository.CountEntitlements(ctx, filter)
	if err != nil {
		return entity.EntitlementPage{}, err
	}
	items, err := s.repository.ListEntitlements(ctx, filter, limit, offset)
	if err != nil {
		return entity.EntitlementPage{}, err
	}
	return entity.EntitlementPage{Items: items, Page: page, PerPage: perPage, Total: total, TotalPages: paymentsTotalPages(total, perPage)}, nil
}

func (s *Payments) GrantAdminEntitlement(ctx context.Context, userID, packageID int64) (entity.Entitlement, error) {
	if userID <= 0 || packageID <= 0 {
		return entity.Entitlement{}, ErrInvalidEntitlementInput
	}
	return s.repository.GrantEntitlement(ctx, userID, packageID)
}

func (s *Payments) RevokeAdminEntitlement(ctx context.Context, id int64) error {
	if id <= 0 {
		return repository.ErrEntitlementNotFound
	}
	return s.repository.RevokeEntitlement(ctx, id)
}
