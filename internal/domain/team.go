package domain

import "time"

type Role string

const (
	RoleMember Role = "member"
	RoleAdmin  Role = "admin"
	RoleOwner  Role = "owner"
)

type Team struct {
	ID        uint64
	Name      string
	CreatedBy uint64
	Role      Role
	CreatedAt time.Time
}

type TeamMember struct {
	TeamID uint64
	UserID uint64
	Role   Role
}

type InvitationResult struct {
	Member           TeamMember
	NotificationSent bool
}
