package tg

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	tgapi "github.com/gotd/td/tg"
)

func emoji(e string) *tgapi.ReactionEmoji { return &tgapi.ReactionEmoji{Emoticon: e} }

func chosenCount(r tgapi.ReactionClass, n, order int) tgapi.ReactionCount {
	c := tgapi.ReactionCount{Reaction: r, Count: n}
	c.SetChosenOrder(order)
	return c
}

func TestReactionString(t *testing.T) {
	tests := []struct {
		r    tgapi.ReactionClass
		want string
	}{
		{emoji("👍"), "👍"},
		{&tgapi.ReactionCustomEmoji{DocumentID: 5368324170671202286}, "custom:5368324170671202286"},
		{&tgapi.ReactionPaid{}, "paid"},
		{&tgapi.ReactionEmpty{}, ""},
	}
	for _, tt := range tests {
		if got := reactionString(tt.r); got != tt.want {
			t.Errorf("reactionString(%#v) = %q, want %q", tt.r, got, tt.want)
		}
	}
}

func TestRenderReactions(t *testing.T) {
	mr := tgapi.MessageReactions{Results: []tgapi.ReactionCount{
		chosenCount(emoji("👍"), 12, 0),
		{Reaction: emoji("🔥"), Count: 3},
		{Reaction: &tgapi.ReactionEmpty{}, Count: 1},
	}}
	got := renderReactions(mr)
	want := []Reaction{{Reaction: "👍", Count: 12, Mine: true}, {Reaction: "🔥", Count: 3}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("renderReactions = %+v, want %+v", got, want)
	}
}

func TestRenderRecentReactions(t *testing.T) {
	names := NewNames([]tgapi.UserClass{&tgapi.User{ID: 7, FirstName: "Ann"}}, nil)
	mr := tgapi.MessageReactions{RecentReactions: []tgapi.MessagePeerReaction{
		{PeerID: &tgapi.PeerUser{UserID: 7}, Reaction: emoji("👍")},
		{My: true, PeerID: &tgapi.PeerUser{UserID: 1}, Reaction: emoji("👍")},
		{PeerID: &tgapi.PeerUser{UserID: 99}, Reaction: emoji("🔥")},
	}}
	got := renderRecentReactions(mr, names)
	want := []RecentReaction{
		{From: "Ann", Reaction: "👍"},
		{From: "me", Reaction: "👍"},
		{From: names.PeerName(&tgapi.PeerUser{UserID: 99}), Reaction: "🔥"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("renderRecentReactions = %+v, want %+v", got, want)
	}
}

func TestRenderMessage_Reactions(t *testing.T) {
	names := NewNames([]tgapi.UserClass{&tgapi.User{ID: 7, FirstName: "Ann"}}, nil)

	m := &tgapi.Message{ID: 1, Message: "x"}
	m.SetReactions(tgapi.MessageReactions{
		Results:         []tgapi.ReactionCount{{Reaction: emoji("🔥"), Count: 2}},
		RecentReactions: []tgapi.MessagePeerReaction{{PeerID: &tgapi.PeerUser{UserID: 7}, Reaction: emoji("🔥")}},
	})
	got, _ := RenderMessage(m, names, "Chan")
	if !reflect.DeepEqual(got.Reactions, []Reaction{{Reaction: "🔥", Count: 2}}) {
		t.Errorf("Reactions = %+v", got.Reactions)
	}
	if !reflect.DeepEqual(got.RecentReactions, []RecentReaction{{From: "Ann", Reaction: "🔥"}}) {
		t.Errorf("RecentReactions = %+v", got.RecentReactions)
	}

	empty := &tgapi.Message{ID: 2, Message: "x"}
	empty.SetReactions(tgapi.MessageReactions{})
	for _, mc := range []*tgapi.Message{{ID: 3, Message: "x"}, empty} {
		got, _ := RenderMessage(mc, names, "Chan")
		if got.Reactions != nil || got.RecentReactions != nil {
			t.Errorf("message %d: want no reactions, got %+v %+v", mc.ID, got.Reactions, got.RecentReactions)
		}
		b, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "reactions") {
			t.Errorf("message %d JSON has reactions: %s", mc.ID, b)
		}
	}
}
