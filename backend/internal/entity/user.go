package entity

import "time"

type User struct {
	ID              int64
	Email           string
	PasswordHash    string
	Name            string
	Role            string
	IsActive        bool
	EmailVerifiedAt *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}
