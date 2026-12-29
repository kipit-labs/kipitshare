package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/client"

	"github.com/kipit-labs/kipitshare/internal/domain"
)

// accountstest.RunKipitid is the contract of Leave, Left and Rejoin (cmd/kipitshare); these are kipitshare's own.

// Once the app left kipitid, no write of its sync gets in.
func TestSyncAfterLeaving(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := s.People(idp)
	ana := linked(t, s, "ana@b.c", "Ana", "sub-ana")
	linked(t, s, "bo@b.c", "Bo", "sub-bo")
	if err := s.Leave(ctx, idp, ana.ID); err != nil {
		t.Fatal(err)
	}
	for what, err := range map[string]error{
		"UpsertUser":     p.UpsertUser(ctx, client.User{Subject: "sub-cy", Name: "Cy"}),
		"DeleteUser":     p.DeleteUser(ctx, "sub-bo"),
		"RevokeSessions": p.RevokeSessions(ctx, "sub-bo", "", time.Now()),
		"SetCursor":      p.SetCursor(ctx, client.Cursor{Epoch: "e", Seq: 1}),
	} {
		if !errors.Is(err, accounts.ErrLeftKipitid) {
			t.Errorf("%s = %v", what, err)
		}
	}
}

// Leaving disconnects the AI agents of those kipitid signed in, as it signs them out; the app's own accounts keep theirs.
func TestLeaveDisconnectsAgents(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana := linked(t, s, "ana@b.c", "Ana", "sub-ana")
	own, err := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "own@b.c", Name: "Own", PasswordHash: "h"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range []domain.User{ana, own} {
		if err := s.CreateAgent(ctx, accounts.Agent{ID: "agent-" + u.ID, UserID: u.ID, CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Leave(ctx, idp, ana.ID); err != nil {
		t.Fatal(err)
	}
	for u, want := range map[string]int{ana.ID: 0, own.ID: 1} {
		if list, err := s.ListAgents(ctx, u); err != nil || len(list) != want {
			t.Errorf("agents %+v, %v; want %d", list, err, want)
		}
	}
}

// Back at kipitid, an account with a password of its own keeps who it was there until it links again: that signs no
// one in, and isn't kipitid's. Deleting the account deletes it, where a linked one leaves kipitid's person.
func TestKeptIdentityIsNoLink(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	boss := linked(t, s, "boss@b.c", "Boss", "sub-boss")
	bo := linked(t, s, "bo@b.c", "Bo", "sub-bo")
	for _, err := range []error{s.Leave(ctx, idp, boss.ID), s.UpdatePassword(ctx, bo.ID, "h"), s.Rejoin(ctx, idp)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	// Bo links another provider and loses the password: the kept identity is no other way in.
	other, err := s.LinkIdentity(ctx, accounts.ExternalIdentity{UserID: bo.ID, Issuer: "https://other.example", Subject: "bo"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdatePassword(ctx, bo.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UnlinkIdentity(ctx, bo.ID, other.ID); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("unlinking the last way in: %v", err)
	}
	if err := s.UpdatePassword(ctx, bo.ID, "h"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UnlinkIdentity(ctx, bo.ID, other.ID); err != nil {
		t.Fatal(err)
	}

	owner, err := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "owner@b.c", Groups: []string{accounts.GroupAdmin}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.LeaveUser(ctx, boss.ID); err != nil { // linked: kipitid's person stays
		t.Fatal(err)
	}
	if u, err := s.GetUser(ctx, boss.ID); err != nil || u.Email != "" {
		t.Errorf("boss = %+v, %v", u, err)
	}
	if err := s.LeaveUser(ctx, bo.ID); err != nil { // not linked: deleted
		t.Fatal(err)
	}
	if _, err := s.GetUser(ctx, bo.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("bo after deleting his account: %v", err)
	}
	if u, err := s.GetUser(ctx, owner.ID); err != nil || !u.IsAdmin() {
		t.Errorf("owner = %+v, %v", u, err)
	}
}

// Someone new whose sign-in the leave overtook holds their subject at the issuer: coming back leaves the one kept for
// it alone, rather than fail every start.
func TestRejoinBesideARacedSignIn(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana := linked(t, s, "ana@b.c", "Ana", "sub-ana")
	if err := s.Leave(ctx, idp, ana.ID); err != nil {
		t.Fatal(err)
	}
	late := linked(t, s, "late@b.c", "Late", "sub-ana")
	if err := s.Rejoin(ctx, idp); err != nil {
		t.Fatal(err)
	}
	for issuer, id := range map[string]string{idp: late.ID, accounts.LeftIssuer(idp): ana.ID} {
		if i, err := s.GetIdentity(ctx, issuer, "sub-ana"); err != nil || i.UserID != id {
			t.Errorf("sub-ana at %s = %+v, %v", issuer, i, err)
		}
	}
}
