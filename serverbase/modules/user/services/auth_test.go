package services

import (
	"context"
	"testing"

	"github.com/AgileExecutives/ae-framework/serverbase/internal/models"
	"github.com/AgileExecutives/ae-framework/serverbase/pkg/core"
	"github.com/AgileExecutives/ae-framework/serverbase/pkg/testutils"
)

// FakeUserRepo implements the minimal interfaces.UserRepository for tests.
type FakeUserRepo struct {
	byEmail map[string]*models.User
}

func NewFakeUserRepo() *FakeUserRepo { return &FakeUserRepo{byEmail: map[string]*models.User{}} }

func (r *FakeUserRepo) FindByID(ctx context.Context, id uint) (*models.User, error) {
	// simple fake: search in map
	for _, u := range r.byEmail {
		if u.ID == id {
			return u, nil
		}
	}
	return nil, nil
}

func (r *FakeUserRepo) FindByEmail(ctx context.Context, email string) (*models.User, error) {
	if u, ok := r.byEmail[email]; ok {
		return u, nil
	}
	return nil, nil
}

func (r *FakeUserRepo) FindByUsernameOrEmail(ctx context.Context, identifier string) (*models.User, error) {
	if u, ok := r.byEmail[identifier]; ok {
		return u, nil
	}
	for _, u := range r.byEmail {
		if u != nil && u.Username == identifier {
			return u, nil
		}
	}
	return nil, nil
}

func (r *FakeUserRepo) Save(ctx context.Context, u *models.User) error {
	if u == nil {
		return nil
	}
	if u.ID == 0 {
		u.ID = 1
	}
	r.byEmail[u.Email] = u
	return nil
}

func (r *FakeUserRepo) SaveNewsletter(ctx context.Context, n *models.Newsletter) error {
	return nil
}

func (r *FakeUserRepo) SaveTokenBlacklist(ctx context.Context, tb *models.TokenBlacklist) error {
	return nil
}

func TestAuthService_SaveUserPublishesUserCreated(t *testing.T) {
	logger := testutils.NewMockLogger()
	repo := NewFakeUserRepo()
	svc := NewAuthServiceWithRepo(repo, nil, repo, repo, logger)
	bus := core.NewEventBus()
	var received interface{}
	if err := bus.Subscribe("user.created", func(event interface{}) error {
		received = event
		return nil
	}, 100); err != nil {
		t.Fatalf("subscribe failed: %v", err)
	}
	svc.SetEventBus(bus)

	user := &models.User{
		Email:    "new@example.com",
		TenantID: 42,
	}
	if err := svc.SaveUser(context.Background(), user); err != nil {
		t.Fatalf("save failed: %v", err)
	}

	payload, ok := received.(map[string]interface{})
	if !ok {
		t.Fatalf("expected user.created payload, got %#v", received)
	}
	if payload["user_id"] != "1" {
		t.Fatalf("unexpected user_id: %#v", payload["user_id"])
	}
	if payload["tenant_id"] != "42" {
		t.Fatalf("unexpected tenant_id: %#v", payload["tenant_id"])
	}
	if payload["email"] != "new@example.com" {
		t.Fatalf("unexpected email: %#v", payload["email"])
	}
}

func TestAuthService_FindByEmailAndSave(t *testing.T) {
	logger := testutils.NewMockLogger()
	repo := NewFakeUserRepo()
	svc := NewAuthServiceWithRepo(repo, nil, repo, repo, logger)
	ctx := context.Background()

	// missing user returns nil
	u, err := svc.FindByEmail(ctx, "nope@example.com")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if u != nil {
		t.Fatalf("expected nil for missing user, got %+v", u)
	}

	// save and then find
	user := &models.User{ID: 1, Email: "a@b.com", FirstName: "A", LastName: "B"}
	if err := svc.SaveUser(ctx, user); err != nil {
		t.Fatalf("save failed: %v", err)
	}

	got, err := svc.FindByEmail(ctx, "a@b.com")
	if err != nil {
		t.Fatalf("find failed: %v", err)
	}
	if got == nil {
		t.Fatalf("expected user, got nil")
	}
	if got.Email != "a@b.com" {
		t.Fatalf("unexpected email: %s", got.Email)
	}
}
