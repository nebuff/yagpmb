package store

import (
	"errors"
	"testing"
)

func TestGiveawayStore(t *testing.T) {
	s := openTestStore(t)

	g := &Giveaway{
		CommunityID: 1, ChannelID: 10, Prize: "Nitro", Description: "Good luck",
		WinnerCount: 2, RequiredRoleID: 7, HostID: 100, HostName: "Mod",
		EndsAt: 200, CreatedAt: 100,
	}
	if err := s.CreateGiveaway(g); err != nil || g.ID == 0 {
		t.Fatalf("CreateGiveaway = %+v, %v", g, err)
	}
	if err := s.SetGiveawayMessage(1, g.ID, 555); err != nil {
		t.Fatalf("SetGiveawayMessage: %v", err)
	}
	got, err := s.GetGiveaway(1, g.ID)
	if err != nil {
		t.Fatalf("GetGiveaway: %v", err)
	}
	if got.MessageID != 555 || got.Prize != "Nitro" || got.Description != "Good luck" || got.WinnerCount != 2 || got.RequiredRoleID != 7 || got.HostID != 100 || got.HostName != "Mod" || got.EndsAt != 200 || got.CreatedAt != 100 || got.EndedAt != 0 || len(got.Winners) != 0 {
		t.Fatalf("stored giveaway = %+v", got)
	}
	if _, err := s.GetGiveaway(2, g.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetGiveaway in another community err = %v", err)
	}

	g2 := &Giveaway{CommunityID: 1, ChannelID: 11, Prize: "Second", WinnerCount: 1, EndsAt: 300, CreatedAt: 110}
	if err := s.CreateGiveaway(g2); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListGiveaways(1)
	if err != nil || len(list) != 2 || list[0].ID != g2.ID || list[1].ID != g.ID {
		t.Fatalf("ListGiveaways = %+v, %v", list, err)
	}
	if list, _ := s.ListGiveaways(2); len(list) != 0 {
		t.Fatalf("ListGiveaways(2) = %+v, want none", list)
	}

	if added, err := s.AddGiveawayEntry(g.ID, 2, "sam", 101); err != nil || !added {
		t.Fatalf("AddGiveawayEntry first = %v, %v", added, err)
	}
	if added, err := s.AddGiveawayEntry(g.ID, 2, "sam", 102); err != nil || added {
		t.Fatalf("AddGiveawayEntry duplicate = %v, %v", added, err)
	}
	if added, err := s.AddGiveawayEntry(g.ID, 3, "alex", 103); err != nil || !added {
		t.Fatalf("AddGiveawayEntry second = %v, %v", added, err)
	}
	if n, err := s.CountGiveawayEntries(g.ID); err != nil || n != 2 {
		t.Fatalf("CountGiveawayEntries = %d, %v", n, err)
	}
	entries, err := s.ListGiveawayEntries(g.ID)
	if err != nil || len(entries) != 2 || entries[0].UserID != 2 || entries[0].Username != "sam" || entries[1].UserID != 3 {
		t.Fatalf("ListGiveawayEntries = %+v, %v", entries, err)
	}

	if due, _ := s.DueGiveaways(199); len(due) != 0 {
		t.Fatalf("DueGiveaways(199) = %+v, want none", due)
	}
	due, err := s.DueGiveaways(200)
	if err != nil || len(due) != 1 || due[0].ID != g.ID {
		t.Fatalf("DueGiveaways(200) = %+v, %v", due, err)
	}

	// A giveaway that has not ended cannot take winners.
	if ok, err := s.SetGiveawayWinners(1, g.ID, []int64{2}); err != nil || ok {
		t.Fatalf("SetGiveawayWinners on active giveaway = %v, %v", ok, err)
	}
	if ok, err := s.EndGiveaway(1, g.ID, []int64{2, 3}, 250); err != nil || !ok {
		t.Fatalf("EndGiveaway = %v, %v", ok, err)
	}
	if ok, err := s.EndGiveaway(1, g.ID, []int64{3}, 251); err != nil || ok {
		t.Fatalf("second EndGiveaway = %v, %v", ok, err)
	}
	got, _ = s.GetGiveaway(1, g.ID)
	if got.EndedAt != 250 || len(got.Winners) != 2 || got.Winners[0] != 2 || got.Winners[1] != 3 {
		t.Fatalf("ended giveaway = %+v", got)
	}
	if due, _ := s.DueGiveaways(200); len(due) != 0 {
		t.Fatalf("DueGiveaways after end = %+v, want none", due)
	}
	if ok, err := s.SetGiveawayWinners(1, g.ID, []int64{9}); err != nil || !ok {
		t.Fatalf("SetGiveawayWinners on ended giveaway = %v, %v", ok, err)
	}
	got, _ = s.GetGiveaway(1, g.ID)
	if len(got.Winners) != 1 || got.Winners[0] != 9 {
		t.Fatalf("winners after SetGiveawayWinners = %v", got.Winners)
	}

	if ok, err := s.DeleteGiveaway(2, g.ID); err != nil || ok {
		t.Fatalf("DeleteGiveaway in wrong community = %v, %v", ok, err)
	}
	// Deleting the entry rows is part of DeleteGiveaway; check after deleting g2 too.
	if ok, err := s.DeleteGiveaway(1, g.ID); err != nil || !ok {
		t.Fatalf("DeleteGiveaway = %v, %v", ok, err)
	}
	if _, err := s.GetGiveaway(1, g.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetGiveaway after delete err = %v", err)
	}
	if entries, _ := s.ListGiveawayEntries(g.ID); len(entries) != 0 {
		t.Fatalf("entries remain after delete: %+v", entries)
	}
	if ok, _ := s.DeleteGiveaway(1, g.ID); ok {
		t.Fatal("deleting a missing giveaway must report false")
	}
}
