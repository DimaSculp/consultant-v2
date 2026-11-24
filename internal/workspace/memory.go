package workspace

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
)

var errNotFound = errors.New("not found")

// MemoryRepository is an in-memory Repository for tests.
type MemoryRepository struct {
	mu           sync.Mutex
	workspaces   map[string]Workspace
	members      map[string]Member
	byEmail      map[string]string
	sessions     map[string]Session
	resets       map[string]ResetToken
	entitlements map[string]Entitlement
}

func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{
		workspaces:   map[string]Workspace{},
		members:      map[string]Member{},
		byEmail:      map[string]string{},
		sessions:     map[string]Session{},
		resets:       map[string]ResetToken{},
		entitlements: map[string]Entitlement{},
	}
}

func (r *MemoryRepository) CreateWorkspace(_ context.Context, name, locale string) (Workspace, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ws := Workspace{ID: uuid.NewString(), Name: name, Locale: locale, CreatedAt: time.Now().UTC()}
	r.workspaces[ws.ID] = ws
	return ws, nil
}

func (r *MemoryRepository) CreateMember(_ context.Context, m Member) (Member, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	m.ID = uuid.NewString()
	m.CreatedAt = time.Now().UTC()
	r.members[m.ID] = m
	r.byEmail[m.Email] = m.ID
	return m, nil
}

func (r *MemoryRepository) FindMemberByEmail(_ context.Context, email string) (Member, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	id, ok := r.byEmail[email]
	if !ok {
		return Member{}, errNotFound
	}
	return r.members[id], nil
}

func (r *MemoryRepository) FindMemberByID(_ context.Context, id string) (Member, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	m, ok := r.members[id]
	if !ok {
		return Member{}, errNotFound
	}
	return m, nil
}

func (r *MemoryRepository) CreateSession(_ context.Context, s Session) (Session, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s.ID = uuid.NewString()
	s.CreatedAt = time.Now().UTC()
	r.sessions[s.TokenHash] = s
	return s, nil
}

func (r *MemoryRepository) FindSessionByTokenHash(_ context.Context, tokenHash string) (Session, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.sessions[tokenHash]
	if !ok {
		return Session{}, errNotFound
	}
	return s, nil
}

func (r *MemoryRepository) DeleteSessionByTokenHash(_ context.Context, tokenHash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.sessions, tokenHash)
	return nil
}

func (r *MemoryRepository) CreateResetToken(_ context.Context, t ResetToken) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.resets[t.Token] = t
	return nil
}

func (r *MemoryRepository) ConsumeResetToken(_ context.Context, token string) (ResetToken, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.resets[token]
	if !ok {
		return ResetToken{}, errNotFound
	}
	delete(r.resets, token)
	return t, nil
}

func (r *MemoryRepository) UpdatePasswordHash(_ context.Context, memberID, passwordHash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	m, ok := r.members[memberID]
	if !ok {
		return errNotFound
	}
	m.PasswordHash = passwordHash
	r.members[memberID] = m
	return nil
}

func (r *MemoryRepository) CreateEntitlement(_ context.Context, e Entitlement) (Entitlement, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e.ID = uuid.NewString()
	r.entitlements[e.WorkspaceID] = e
	return e, nil
}

func (r *MemoryRepository) GetEntitlement(_ context.Context, workspaceID string) (Entitlement, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.entitlements[workspaceID]
	if !ok {
		return Entitlement{}, errNotFound
	}
	return e, nil
}
