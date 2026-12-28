package store

import (
	"errors"
	"testing"
)

func TestReactionRoleGroupsAndOptions(t *testing.T) {
	s := openTestStore(t)

	g := &ReactionRoleGroup{
		CommunityID: 1, Name: "Roles", ChannelID: 10, MessageID: 1000,
		Title: "Pick a role", Description: "Choose one", Exclusive: true, CreatedAt: 50,
	}
	if err := s.CreateReactionRoleGroup(g); err != nil || g.ID == 0 {
		t.Fatalf("CreateReactionRoleGroup = %+v, %v", g, err)
	}
	found, err := s.GetReactionRoleGroupByName(1, "roles")
	if err != nil || found.ID != g.ID || !found.Exclusive || found.MessageID != 1000 || found.Title != "Pick a role" {
		t.Fatalf("GetReactionRoleGroupByName = %+v, %v", found, err)
	}
	if _, err := s.GetReactionRoleGroupByName(1, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing group err = %v", err)
	}
	if _, err := s.GetReactionRoleGroupByID(2, g.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("group lookup must be scoped to the community: %v", err)
	}
	byMsg, err := s.GetReactionRoleGroupByMessage(1, 1000)
	if err != nil || byMsg.ID != g.ID {
		t.Fatalf("GetReactionRoleGroupByMessage = %+v, %v", byMsg, err)
	}
	if _, err := s.GetReactionRoleGroupByMessage(1, 9999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing message err = %v", err)
	}

	// Names are unique per community, ignoring case.
	dup := &ReactionRoleGroup{CommunityID: 1, Name: "roles", ChannelID: 10, MessageID: 1001, Title: "Dup", CreatedAt: 51}
	if err := s.CreateReactionRoleGroup(dup); err == nil {
		t.Fatal("duplicate group name (different case) was accepted")
	}
	// Another community may use the same name.
	other := &ReactionRoleGroup{CommunityID: 2, Name: "Roles", ChannelID: 20, MessageID: 2000, Title: "Other", CreatedAt: 52}
	if err := s.CreateReactionRoleGroup(other); err != nil || other.ID == 0 {
		t.Fatalf("other community group = %+v, %v", other, err)
	}

	groups, err := s.ListReactionRoleGroups(1)
	if err != nil || len(groups) != 1 || groups[0].ID != g.ID {
		t.Fatalf("ListReactionRoleGroups = %+v, %v", groups, err)
	}

	o1 := &ReactionRoleOption{GroupID: g.ID, Emoji: "👍", RoleID: 7}
	o2 := &ReactionRoleOption{GroupID: g.ID, Emoji: "✅", RoleID: 8}
	if err := s.AddReactionRoleOption(o1); err != nil || o1.ID == 0 {
		t.Fatalf("AddReactionRoleOption = %+v, %v", o1, err)
	}
	if err := s.AddReactionRoleOption(o2); err != nil || o2.ID == 0 {
		t.Fatalf("AddReactionRoleOption second = %+v, %v", o2, err)
	}
	if err := s.AddReactionRoleOption(&ReactionRoleOption{GroupID: g.ID, Emoji: "👍", RoleID: 9}); err == nil {
		t.Fatal("duplicate emoji in one group was accepted")
	}
	oOther := &ReactionRoleOption{GroupID: other.ID, Emoji: "👍", RoleID: 8}
	if err := s.AddReactionRoleOption(oOther); err != nil {
		t.Fatalf("same emoji in another group must be allowed: %v", err)
	}

	opts, err := s.ListReactionRoleOptions(g.ID)
	if err != nil || len(opts) != 2 || opts[0].Emoji != "👍" || opts[1].RoleID != 8 {
		t.Fatalf("ListReactionRoleOptions = %+v, %v", opts, err)
	}
	if removed, err := s.RemoveReactionRoleOption(g.ID, o1.ID); err != nil || !removed {
		t.Fatalf("RemoveReactionRoleOption = %v, %v", removed, err)
	}
	if removed, err := s.RemoveReactionRoleOption(g.ID, o1.ID); err != nil || removed {
		t.Fatalf("second RemoveReactionRoleOption = %v, %v", removed, err)
	}
	if removed, _ := s.RemoveReactionRoleOption(other.ID, o2.ID); removed {
		t.Fatal("RemoveReactionRoleOption must not remove an option of another group")
	}

	// Deleting a group removes its options but leaves other groups alone.
	if removed, err := s.DeleteReactionRoleGroup(2, g.ID); err != nil || removed {
		t.Fatalf("DeleteReactionRoleGroup wrong community = %v, %v", removed, err)
	}
	if removed, err := s.DeleteReactionRoleGroup(1, g.ID); err != nil || !removed {
		t.Fatalf("DeleteReactionRoleGroup = %v, %v", removed, err)
	}
	if _, err := s.GetReactionRoleGroupByID(1, g.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("group still exists: %v", err)
	}
	if opts, _ := s.ListReactionRoleOptions(g.ID); len(opts) != 0 {
		t.Fatalf("options remain after group delete: %+v", opts)
	}
	if opts, _ := s.ListReactionRoleOptions(other.ID); len(opts) != 1 {
		t.Fatalf("other group options changed: %+v", opts)
	}
}
