package entity

import "time"

type Entitlement struct {
	ID        int64
	UserID    int64
	PackageID int64
	OrderID   *int64
	GrantedAt time.Time
	ExpiresAt *time.Time
	RevokedAt *time.Time
}

type EntitlementFilter struct {
	UserID     *int64
	PackageID  *int64
	ActiveOnly bool
}

type EntitlementPage struct {
	Items      []Entitlement
	Page       int
	PerPage    int
	Total      int
	TotalPages int
}
