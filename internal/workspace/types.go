package workspace

import (
	"context"
	"time"
)

type Workspace struct {
	ID        string
	Name      string
	Locale    string
	CreatedAt time.Time
}

type Member struct {
	ID            string
	WorkspaceID   string
	Email         string
	PasswordHash  string
	Role          string
	IsStudioAdmin bool
	CreatedAt     time.Time
}

type Session struct {
	ID          string
	MemberID    string
	WorkspaceID string
	TokenHash   string
	ExpiresAt   time.Time
	CreatedAt   time.Time
}

type ResetToken struct {
	Token     string
	MemberID  string
	ExpiresAt time.Time
}

type Entitlement struct {
	ID               string
	WorkspaceID      string
	TierCode         string
	Status           string
	TrialEndsAt      time.Time
	CurrentPeriodEnd time.Time
}

type Repository interface {
	CreateWorkspace(ctx context.Context, name, locale string) (Workspace, error)
	CreateMember(ctx context.Context, m Member) (Member, error)
	FindMemberByEmail(ctx context.Context, email string) (Member, error)
	FindMemberByID(ctx context.Context, id string) (Member, error)
	CreateSession(ctx context.Context, s Session) (Session, error)
	FindSessionByTokenHash(ctx context.Context, tokenHash string) (Session, error)
	DeleteSessionByTokenHash(ctx context.Context, tokenHash string) error
	CreateResetToken(ctx context.Context, t ResetToken) error
	ConsumeResetToken(ctx context.Context, token string) (ResetToken, error)
	UpdatePasswordHash(ctx context.Context, memberID, passwordHash string) error
	CreateEntitlement(ctx context.Context, e Entitlement) (Entitlement, error)
	GetEntitlement(ctx context.Context, workspaceID string) (Entitlement, error)
}
