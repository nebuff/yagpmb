package store

import (
	"errors"
	"path/filepath"
	"testing"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "nested", "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestMetaAndSettings(t *testing.T) {
	s := openTestStore(t)

	if _, ok, err := s.GetMeta("missing"); err != nil || ok {
		t.Fatalf("GetMeta(missing) = ok:%v err:%v", ok, err)
	}
	if err := s.SetMeta("cursor", "42"); err != nil {
		t.Fatal(err)
	}
	if v, ok, err := s.GetMeta("cursor"); err != nil || !ok || v != "42" {
		t.Fatalf("GetMeta(cursor) = %q, %v, %v", v, ok, err)
	}
	if err := s.SetMeta("cursor", "43"); err != nil {
		t.Fatal(err)
	}
	if v, _, _ := s.GetMeta("cursor"); v != "43" {
		t.Fatalf("cursor = %q, want 43", v)
	}

	g, err := s.GetSettings(1)
	if err != nil || g.ModLogChannel != 0 || g.LogJoinChannel != 0 {
		t.Fatalf("default settings = %+v, %v", g, err)
	}
	if err := s.SetLogChannel(1, "mod", 11, 100); err != nil {
		t.Fatal(err)
	}
	if err := s.SetLogChannel(1, "join", 12, 100); err != nil {
		t.Fatal(err)
	}
	if err := s.SetLogChannel(1, "messages", 13, 101); err != nil {
		t.Fatal(err)
	}
	g, err = s.GetSettings(1)
	if err != nil {
		t.Fatal(err)
	}
	if g.ModLogChannel != 11 || g.LogJoinChannel != 12 || g.LogMessagesChannel != 13 || g.LogLeaveChannel != 0 || g.LogNamesChannel != 0 {
		t.Fatalf("settings = %+v", g)
	}
	if g.ChannelFor("mod") != 11 || g.ChannelFor("join") != 12 || g.ChannelFor("messages") != 13 || g.ChannelFor("bogus") != 0 {
		t.Fatalf("ChannelFor wrong: %+v", g)
	}
	if err := s.SetLogChannel(1, "mod", 0, 102); err != nil {
		t.Fatal(err)
	}
	g, _ = s.GetSettings(1)
	if g.ModLogChannel != 0 || g.LogJoinChannel != 12 {
		t.Fatalf("after clearing mod channel: %+v", g)
	}
	if err := s.SetLogChannel(1, "bogus", 5, 1); err == nil {
		t.Fatal("expected error for unknown log kind")
	}
}

func TestAutoroles(t *testing.T) {
	s := openTestStore(t)
	if added, err := s.AddAutorole(1, 7, 10); err != nil || !added {
		t.Fatalf("AddAutorole first = %v, %v", added, err)
	}
	if added, err := s.AddAutorole(1, 7, 11); err != nil || added {
		t.Fatalf("AddAutorole duplicate = %v, %v", added, err)
	}
	_, _ = s.AddAutorole(1, 8, 12)
	_, _ = s.AddAutorole(2, 9, 12)
	ids, err := s.ListAutoroles(1)
	if err != nil || len(ids) != 2 || ids[0] != 7 || ids[1] != 8 {
		t.Fatalf("ListAutoroles = %v, %v", ids, err)
	}
	if removed, err := s.RemoveAutorole(1, 7); err != nil || !removed {
		t.Fatalf("RemoveAutorole = %v, %v", removed, err)
	}
	if removed, _ := s.RemoveAutorole(1, 7); removed {
		t.Fatal("removing a missing autorole must report false")
	}
	if n, err := s.ClearAutoroles(1); err != nil || n != 1 {
		t.Fatalf("ClearAutoroles = %d, %v", n, err)
	}
	if ids, _ := s.ListAutoroles(2); len(ids) != 1 {
		t.Fatalf("other community autoroles changed: %v", ids)
	}
}

func TestWarningsAndNotes(t *testing.T) {
	s := openTestStore(t)

	wid, err := s.AddWarning(&Warning{CommunityID: 1, UserID: 2, ModeratorID: 3, ModeratorName: "Mod", Reason: "spam", CreatedAt: 100})
	if err != nil || wid == 0 {
		t.Fatalf("AddWarning = %d, %v", wid, err)
	}
	_, _ = s.AddWarning(&Warning{CommunityID: 1, UserID: 2, ModeratorID: 3, ModeratorName: "Mod", Reason: "rude", CreatedAt: 200})
	_, _ = s.AddWarning(&Warning{CommunityID: 2, UserID: 2, ModeratorID: 3, ModeratorName: "Mod", Reason: "other community", CreatedAt: 300})
	list, err := s.ListWarnings(1, 2)
	if err != nil || len(list) != 2 || list[0].Reason != "rude" {
		t.Fatalf("ListWarnings = %+v, %v", list, err)
	}
	if _, err := s.GetWarning(1, 9999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetWarning missing err = %v", err)
	}
	if _, err := s.DeleteWarning(1, 9999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("DeleteWarning missing err = %v", err)
	}
	deleted, err := s.DeleteWarning(1, wid)
	if err != nil || deleted.Reason != "spam" {
		t.Fatalf("DeleteWarning = %+v, %v", deleted, err)
	}
	if _, err := s.DeleteWarning(2, wid); !errors.Is(err, ErrNotFound) {
		t.Fatal("DeleteWarning must be scoped to the community")
	}
	if n, err := s.ClearWarnings(1, 2); err != nil || n != 1 {
		t.Fatalf("ClearWarnings = %d, %v", n, err)
	}
	if list, _ := s.ListWarnings(2, 2); len(list) != 1 {
		t.Fatal("ClearWarnings touched another community")
	}

	nid, err := s.AddNote(&Note{CommunityID: 1, UserID: 2, ModeratorID: 3, ModeratorName: "Mod", Text: "watch this user", CreatedAt: 100})
	if err != nil || nid == 0 {
		t.Fatalf("AddNote = %d, %v", nid, err)
	}
	notes, err := s.ListNotes(1, 2)
	if err != nil || len(notes) != 1 || notes[0].Text != "watch this user" {
		t.Fatalf("ListNotes = %+v, %v", notes, err)
	}
	deletedNote, err := s.DeleteNote(1, nid)
	if err != nil || deletedNote.UserID != 2 {
		t.Fatalf("DeleteNote = %+v, %v", deletedNote, err)
	}
	if _, err := s.DeleteNote(1, nid); !errors.Is(err, ErrNotFound) {
		t.Fatal("second DeleteNote should return ErrNotFound")
	}
}

func TestModLogAndTimedBans(t *testing.T) {
	s := openTestStore(t)
	e := &ModLogEntry{CommunityID: 1, Action: "ban", UserID: 2, UserName: "Sam", ModeratorID: 3, ModeratorName: "Mod", Reason: "spam", DurationSeconds: 3600, ExpiresAt: 500, CreatedAt: 100}
	if err := s.AddModLog(e); err != nil || e.ID == 0 {
		t.Fatalf("AddModLog = %+v, %v", e, err)
	}
	_ = s.AddModLog(&ModLogEntry{CommunityID: 1, Action: "warn", UserID: 4, ModeratorID: 3, Reason: "rude", CreatedAt: 200})
	_ = s.AddModLog(&ModLogEntry{CommunityID: 2, Action: "kick", UserID: 2, CreatedAt: 300})

	all, err := s.ListModLog(1, 0, 10)
	if err != nil || len(all) != 2 || all[0].Action != "warn" {
		t.Fatalf("ListModLog all = %+v, %v", all, err)
	}
	user, err := s.ListModLog(1, 2, 10)
	if err != nil || len(user) != 1 || user[0].Action != "ban" || user[0].DurationSeconds != 3600 {
		t.Fatalf("ListModLog user = %+v, %v", user, err)
	}

	b := &TimedBan{CommunityID: 1, UserID: 2, UserName: "Sam", Reason: "spam", ExpiresAt: 200, CreatedAt: 100}
	if err := s.AddTimedBan(b); err != nil || b.ID == 0 {
		t.Fatalf("AddTimedBan = %+v, %v", b, err)
	}
	if due, _ := s.DueTimedBans(150); len(due) != 0 {
		t.Fatalf("DueTimedBans(150) = %+v", due)
	}
	due, err := s.DueTimedBans(200)
	if err != nil || len(due) != 1 || due[0].UserID != 2 {
		t.Fatalf("DueTimedBans(200) = %+v, %v", due, err)
	}
	if err := s.SetTimedBanError(b.ID, "boom"); err != nil {
		t.Fatal(err)
	}
	due, _ = s.DueTimedBans(200)
	if due[0].LastError != "boom" {
		t.Fatalf("LastError = %q", due[0].LastError)
	}
	if err := s.DeleteTimedBan(b.ID); err != nil {
		t.Fatal(err)
	}
	if due, _ := s.DueTimedBans(200); len(due) != 0 {
		t.Fatal("timed ban not deleted")
	}
	_ = s.AddTimedBan(&TimedBan{CommunityID: 1, UserID: 5, ExpiresAt: 9999999999, CreatedAt: 1})
	if err := s.DeleteTimedBansForUser(1, 5); err != nil {
		t.Fatal(err)
	}
	if due, _ := s.DueTimedBans(9999999999); len(due) != 0 {
		t.Fatal("DeleteTimedBansForUser failed")
	}
}

func TestAutomodAndCustomCommandsAndNames(t *testing.T) {
	s := openTestStore(t)
	rule := &AutomodRule{CommunityID: 1, Name: "BadWords", Enabled: true, TriggerType: "words", Config: `{"words":["foo"]}`, Threshold: 2, WindowSeconds: 600, Action: "mute", DurationSeconds: 300, DeleteMessage: true, CreatedAt: 1}
	if err := s.CreateAutomodRule(rule); err != nil || rule.ID == 0 {
		t.Fatalf("CreateAutomodRule = %+v, %v", rule, err)
	}
	found, err := s.GetAutomodRuleByName(1, "badwords")
	if err != nil || found.ID != rule.ID || found.Threshold != 2 || !found.Enabled || !found.DeleteMessage || found.Action != "mute" {
		t.Fatalf("GetAutomodRuleByName = %+v, %v", found, err)
	}
	if _, err := s.GetAutomodRuleByName(1, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing rule err = %v", err)
	}
	if ok, err := s.SetAutomodRuleEnabled(1, "badwords", false); err != nil || !ok {
		t.Fatalf("SetAutomodRuleEnabled = %v, %v", ok, err)
	}
	rules, _ := s.ListAutomodRules(1)
	if len(rules) != 1 || rules[0].Enabled {
		t.Fatalf("rules after disable = %+v", rules)
	}
	_ = s.AddAutomodViolation(1, rule.ID, 2, 100)
	_ = s.AddAutomodViolation(1, rule.ID, 2, 200)
	_ = s.AddAutomodViolation(1, rule.ID, 2, 50)
	if n, _ := s.CountAutomodViolations(1, rule.ID, 2, 100); n != 2 {
		t.Fatalf("CountAutomodViolations since 100 = %d, want 2", n)
	}
	_ = s.ClearAutomodViolations(1, rule.ID, 2)
	if n, _ := s.CountAutomodViolations(1, rule.ID, 2, 0); n != 0 {
		t.Fatalf("violations not cleared: %d", n)
	}
	_ = s.AddAutomodViolation(1, rule.ID, 2, 100)
	if ok, err := s.DeleteAutomodRule(1, "badwords"); err != nil || !ok {
		t.Fatalf("DeleteAutomodRule = %v, %v", ok, err)
	}
	if n, _ := s.CountAutomodViolations(1, rule.ID, 2, 0); n != 0 {
		t.Fatalf("violations remain after rule delete: %d", n)
	}
	if ok, _ := s.DeleteAutomodRule(1, "badwords"); ok {
		t.Fatal("deleting a missing rule must report false")
	}

	cc := &CustomCommand{CommunityID: 1, TriggerType: "startswith", TriggerText: "hello", Response: "hi", CaseSensitive: false, Enabled: true, CreatedAt: 1}
	if err := s.AddCustomCommand(cc); err != nil || cc.ID == 0 {
		t.Fatalf("AddCustomCommand = %+v, %v", cc, err)
	}
	cmds, _ := s.ListCustomCommands(1)
	if len(cmds) != 1 || cmds[0].TriggerText != "hello" || !cmds[0].Enabled {
		t.Fatalf("ListCustomCommands = %+v", cmds)
	}
	if ok, _ := s.DeleteCustomCommand(2, cc.ID); ok {
		t.Fatal("DeleteCustomCommand must be scoped to the community")
	}
	if ok, _ := s.DeleteCustomCommand(1, cc.ID); !ok {
		t.Fatal("DeleteCustomCommand failed")
	}

	if err := s.RememberUser(1, 5, "sam", "Sam", 10); err != nil {
		t.Fatal(err)
	}
	if err := s.RememberNickname(1, 5, "Sammy", 11); err != nil {
		t.Fatal(err)
	}
	if err := s.RememberUser(1, 5, "sam_new", "Sam New", 12); err != nil {
		t.Fatal(err)
	}
	mn, err := s.GetMemberName(1, 5)
	if err != nil || mn.Nickname != "Sammy" || !mn.HasNickname || mn.Username != "sam_new" || mn.DisplayName != "Sam New" {
		t.Fatalf("GetMemberName = %+v, %v", mn, err)
	}
	if _, err := s.GetMemberName(1, 6); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetMemberName missing err = %v", err)
	}
}
