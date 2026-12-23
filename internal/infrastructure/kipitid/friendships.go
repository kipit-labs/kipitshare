package kipitid

import (
	"context"
	"time"

	"github.com/kipit-labs/kipitid/social"
)

// NoFriendships is the social.Repo the client's puller writes kipitid's friendships and blocks to: none are kept. Linking pushes
// no friendship, and the first sync none either.
// shortcut: kipitshare keeps no friendships yet; friendship and block events are dropped, add a real store when DMs need friends.
type NoFriendships struct{}

var _ social.Repo = NoFriendships{}

func (NoFriendships) GetPerson(context.Context, string) (social.Person, social.Visibility, error) {
	return social.Person{}, "", social.ErrNotFound
}

func (NoFriendships) GetFriendship(context.Context, string, string) (social.Friendship, error) {
	return social.Friendship{}, social.ErrNotFound
}

func (NoFriendships) CreateFriendship(context.Context, social.Friendship) error { return nil }

func (NoFriendships) AcceptFriendship(context.Context, string, string, time.Time) error { return nil }

func (NoFriendships) DeleteFriendship(context.Context, string, string) error { return nil }

func (NoFriendships) ListConnections(context.Context, string) ([]social.Connection, error) {
	return nil, nil
}

// Nothing here is between two people: the files, the shares and the activity are everyone's, so a block changes nothing.
func (NoFriendships) CreateBlock(context.Context, social.Block) error   { return nil }
func (NoFriendships) DeleteBlock(context.Context, string, string) error { return nil }
func (NoFriendships) BlocksBetween(context.Context, string, string) (bool, bool, error) {
	return false, false, nil
}
func (NoFriendships) ListBlocks(context.Context, string) ([]social.Person, error) { return nil, nil }
