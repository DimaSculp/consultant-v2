package workspace

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrEmailTaken         = errors.New("email already registered")
	ErrUnauthorized       = errors.New("unauthorized")
	ErrResetInvalid       = errors.New("reset token invalid or expired")
)

const (
	DefaultTrialTier = "business"
	TrialDays        = 7
	SessionTTL       = 30 * 24 * time.Hour
	ResetTTL         = 2 * time.Hour
)

type Service struct {
	Repo Repository
	Now  func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now().UTC()
}

type RegisterInput struct {
	Email    string
	Password string
	Name     string
	Locale   string
}

type AuthResult struct {
	Token     string
	Member    Member
	Workspace Workspace
	ExpiresAt time.Time
}

func (s *Service) Register(ctx context.Context, in RegisterInput) (AuthResult, error) {
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if email == "" || len(in.Password) < 8 {
		return AuthResult{}, fmt.Errorf("%w: email/password", ErrInvalidCredentials)
	}
	if _, err := s.Repo.FindMemberByEmail(ctx, email); err == nil {
		return AuthResult{}, ErrEmailTaken
	} else if err != nil && !errors.Is(err, errNotFound) {
		return AuthResult{}, err
	}

	locale := in.Locale
	if locale == "" {
		locale = "ru"
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = email
	}
	ws, err := s.Repo.CreateWorkspace(ctx, name, locale)
	if err != nil {
		return AuthResult{}, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return AuthResult{}, fmt.Errorf("hash password: %w", err)
	}
	member, err := s.Repo.CreateMember(ctx, Member{
		WorkspaceID:  ws.ID,
		Email:        email,
		PasswordHash: string(hash),
		Role:         "owner",
	})
	if err != nil {
		return AuthResult{}, err
	}
	trialEnd := s.now().Add(TrialDays * 24 * time.Hour)
	if _, err := s.Repo.CreateEntitlement(ctx, Entitlement{
		WorkspaceID:      ws.ID,
		TierCode:         DefaultTrialTier,
		Status:           "trial",
		TrialEndsAt:      trialEnd,
		CurrentPeriodEnd: trialEnd,
	}); err != nil {
		return AuthResult{}, err
	}
	return s.issueSession(ctx, member, ws)
}

func (s *Service) Login(ctx context.Context, email, password string) (AuthResult, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	member, err := s.Repo.FindMemberByEmail(ctx, email)
	if err != nil {
		return AuthResult{}, ErrInvalidCredentials
	}
	if bcrypt.CompareHashAndPassword([]byte(member.PasswordHash), []byte(password)) != nil {
		return AuthResult{}, ErrInvalidCredentials
	}
	ws := Workspace{ID: member.WorkspaceID}
	return s.issueSession(ctx, member, ws)
}

func (s *Service) Logout(ctx context.Context, token string) error {
	return s.Repo.DeleteSessionByTokenHash(ctx, hashToken(token))
}

func (s *Service) Authenticate(ctx context.Context, token string) (Member, error) {
	if token == "" {
		return Member{}, ErrUnauthorized
	}
	sess, err := s.Repo.FindSessionByTokenHash(ctx, hashToken(token))
	if err != nil {
		return Member{}, ErrUnauthorized
	}
	if sess.ExpiresAt.Before(s.now()) {
		_ = s.Repo.DeleteSessionByTokenHash(ctx, sess.TokenHash)
		return Member{}, ErrUnauthorized
	}
	return s.Repo.FindMemberByID(ctx, sess.MemberID)
}

func (s *Service) RequestPasswordReset(ctx context.Context, email string) (string, error) {
	member, err := s.Repo.FindMemberByEmail(ctx, strings.ToLower(strings.TrimSpace(email)))
	if err != nil {
		// Do not leak whether email exists.
		return "", nil
	}
	token, err := randomToken(32)
	if err != nil {
		return "", err
	}
	if err := s.Repo.CreateResetToken(ctx, ResetToken{
		Token:     token,
		MemberID:  member.ID,
		ExpiresAt: s.now().Add(ResetTTL),
	}); err != nil {
		return "", err
	}
	return token, nil
}

func (s *Service) ResetPassword(ctx context.Context, token, newPassword string) error {
	if len(newPassword) < 8 {
		return fmt.Errorf("%w: password too short", ErrInvalidCredentials)
	}
	rt, err := s.Repo.ConsumeResetToken(ctx, token)
	if err != nil {
		return ErrResetInvalid
	}
	if rt.ExpiresAt.Before(s.now()) {
		return ErrResetInvalid
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.Repo.UpdatePasswordHash(ctx, rt.MemberID, string(hash))
}

func (s *Service) issueSession(ctx context.Context, member Member, ws Workspace) (AuthResult, error) {
	token, err := randomToken(32)
	if err != nil {
		return AuthResult{}, err
	}
	exp := s.now().Add(SessionTTL)
	if _, err := s.Repo.CreateSession(ctx, Session{
		MemberID:    member.ID,
		WorkspaceID: member.WorkspaceID,
		TokenHash:   hashToken(token),
		ExpiresAt:   exp,
	}); err != nil {
		return AuthResult{}, err
	}
	ws.ID = member.WorkspaceID
	return AuthResult{Token: token, Member: member, Workspace: ws, ExpiresAt: exp}, nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("random token: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// EnsureSameWorkspace returns ErrUnauthorized when resource workspace differs.
func EnsureSameWorkspace(member Member, resourceWorkspaceID string) error {
	if member.WorkspaceID == "" || member.WorkspaceID != resourceWorkspaceID {
		return ErrUnauthorized
	}
	return nil
}
