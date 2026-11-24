package workspace

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRegisterLoginIsolationReset(t *testing.T) {
	repo := NewMemoryRepository()
	svc := &Service{Repo: repo, Now: func() time.Time { return time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC) }}
	ctx := context.Background()

	a, err := svc.Register(ctx, RegisterInput{Email: "a@example.com", Password: "password1", Name: "A"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := svc.Register(ctx, RegisterInput{Email: "b@example.com", Password: "password2", Name: "B"})
	if err != nil {
		t.Fatal(err)
	}
	if a.Workspace.ID == b.Workspace.ID {
		t.Fatal("workspaces must be isolated")
	}
	if err := EnsureSameWorkspace(a.Member, b.Workspace.ID); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("expected unauthorized, got %v", err)
	}
	if err := EnsureSameWorkspace(a.Member, a.Workspace.ID); err != nil {
		t.Fatal(err)
	}

	login, err := svc.Login(ctx, "a@example.com", "password1")
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.Authenticate(ctx, login.Token)
	if err != nil {
		t.Fatal(err)
	}
	if got.Email != "a@example.com" {
		t.Fatalf("email = %s", got.Email)
	}

	token, err := svc.RequestPasswordReset(ctx, "a@example.com")
	if err != nil || token == "" {
		t.Fatalf("reset token err=%v token=%q", err, token)
	}
	if err := svc.ResetPassword(ctx, token, "password9"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Login(ctx, "a@example.com", "password1"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old password should fail, got %v", err)
	}
	if _, err := svc.Login(ctx, "a@example.com", "password9"); err != nil {
		t.Fatal(err)
	}

	ent, err := repo.GetEntitlement(ctx, a.Workspace.ID)
	if err != nil {
		t.Fatal(err)
	}
	if ent.TierCode != DefaultTrialTier || ent.Status != "trial" {
		t.Fatalf("entitlement = %+v", ent)
	}
}

func TestDuplicateEmail(t *testing.T) {
	svc := &Service{Repo: NewMemoryRepository()}
	ctx := context.Background()
	if _, err := svc.Register(ctx, RegisterInput{Email: "x@example.com", Password: "password1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Register(ctx, RegisterInput{Email: "x@example.com", Password: "password1"}); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("got %v", err)
	}
}
