package tg

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/gotd/td/bin"
	tgapi "github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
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

func TestParseReaction(t *testing.T) {
	ok := []struct {
		in   string
		want tgapi.ReactionClass
	}{
		{"👍", emoji("👍")},
		{"custom:42", &tgapi.ReactionCustomEmoji{DocumentID: 42}},
		{" 👍 ", emoji("👍")},
		{"\t👍\n", emoji("👍")},
		{" custom:42 ", &tgapi.ReactionCustomEmoji{DocumentID: 42}},
	}
	for _, tt := range ok {
		got, err := parseReaction(tt.in)
		if err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("parseReaction(%q) = %#v, %v; want %#v", tt.in, got, err, tt.want)
		}
	}
	for _, in := range []string{"paid", " paid ", "", "  ", "custom:", "custom:abc"} {
		if _, err := parseReaction(in); err == nil {
			t.Errorf("parseReaction(%q): want error", in)
		}
	}
}

func sendReactionRequest(t *testing.T, b bin.Encoder) *tgapi.MessagesSendReactionRequest {
	t.Helper()
	req, ok := b.(*tgapi.MessagesSendReactionRequest)
	if !ok {
		t.Fatalf("request type %T, want *MessagesSendReactionRequest", b)
	}
	return req
}

func TestSendReaction_Sets(t *testing.T) {
	s, mock, _ := newTestService(t)
	s.peers.Put(ChatSupergroup, 5, 6)
	mock.ExpectFunc(func(b bin.Encoder) {
		req := sendReactionRequest(t, b)
		if req.MsgID != 812 || !req.AddToRecent || req.Big {
			t.Errorf("request = %+v, want MsgID 812, AddToRecent, not Big", req)
		}
		if _, ok := req.Peer.(*tgapi.InputPeerChannel); !ok {
			t.Errorf("Peer = %#v, want InputPeerChannel", req.Peer)
		}
		if !reflect.DeepEqual(req.Reaction, []tgapi.ReactionClass{emoji("👍")}) {
			t.Errorf("Reaction = %#v, want [👍]", req.Reaction)
		}
	}).ThenResult(&tgapi.Updates{Updates: []tgapi.UpdateClass{
		&tgapi.UpdateMessageReactions{Peer: &tgapi.PeerChannel{ChannelID: 5}, MsgID: 812, Reactions: tgapi.MessageReactions{
			Results: []tgapi.ReactionCount{chosenCount(emoji("👍"), 4, 0)},
		}},
	}})

	res, err := s.SendReaction(context.Background(), SendReactionParams{ChatID: 5, ChatType: ChatSupergroup, MessageID: 812, Reactions: []string{"👍"}})
	if err != nil {
		t.Fatal(err)
	}
	want := &SendReactionResult{MessageID: 812, Reactions: []Reaction{{Reaction: "👍", Count: 4, Mine: true}}}
	if !reflect.DeepEqual(res, want) {
		t.Fatalf("result = %+v, want %+v", res, want)
	}
}

func TestSendReaction_RemoveWhenEmpty(t *testing.T) {
	s, mock, _ := newTestService(t)
	s.peers.Put(ChatPrivate, 7, 9)
	mock.ExpectFunc(func(b bin.Encoder) {
		if r, ok := sendReactionRequest(t, b).GetReaction(); ok {
			t.Errorf("Reaction flag set (%#v), want unset", r)
		}
	}).ThenResult(&tgapi.Updates{})

	if _, err := s.SendReaction(context.Background(), SendReactionParams{ChatID: 7, ChatType: ChatPrivate, MessageID: 3}); err != nil {
		t.Fatal(err)
	}
}

func TestSendReaction_NoUpdate(t *testing.T) {
	replies := []tgapi.UpdatesClass{
		&tgapi.Updates{},
		&tgapi.Updates{Updates: []tgapi.UpdateClass{&tgapi.UpdateMessageReactions{Peer: &tgapi.PeerUser{UserID: 7}, MsgID: 1, Reactions: tgapi.MessageReactions{
			Results: []tgapi.ReactionCount{{Reaction: emoji("🔥"), Count: 1}},
		}}}},
	}
	for i, reply := range replies {
		s, mock, _ := newTestService(t)
		s.peers.Put(ChatPrivate, 7, 9)
		mock.Expect().ThenResult(reply)
		res, err := s.SendReaction(context.Background(), SendReactionParams{ChatID: 7, ChatType: ChatPrivate, MessageID: 812, Reactions: []string{"👍"}})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(res, &SendReactionResult{MessageID: 812}) {
			t.Errorf("case %d: result = %+v, want only MessageID 812", i, res)
		}
	}
}

func TestSendReaction_RejectsPaidWithoutCall(t *testing.T) {
	s, _, _ := newTestService(t)
	s.peers.Put(ChatPrivate, 7, 9)
	_, err := s.SendReaction(context.Background(), SendReactionParams{ChatID: 7, ChatType: ChatPrivate, MessageID: 3, Reactions: []string{"👍", "paid"}})
	if err == nil || !strings.Contains(err.Error(), "paid") {
		t.Fatalf("err = %v, want paid error", err)
	}
}

func TestSendReaction_PassesTelegramError(t *testing.T) {
	s, mock, _ := newTestService(t)
	s.peers.Put(ChatPrivate, 7, 9)
	mock.Expect().ThenRPCErr(&tgerr.Error{Code: 400, Type: "REACTION_INVALID"})
	_, err := s.SendReaction(context.Background(), SendReactionParams{ChatID: 7, ChatType: ChatPrivate, MessageID: 3, Reactions: []string{"🦄"}})
	if err == nil || !strings.Contains(err.Error(), "messages.sendReaction") || !strings.Contains(err.Error(), "REACTION_INVALID") {
		t.Fatalf("err = %v, want wrapped REACTION_INVALID", err)
	}
}

func TestSendReaction_LastRemovedGivesEmptyList(t *testing.T) {
	s, mock, _ := newTestService(t)
	s.peers.Put(ChatPrivate, 7, 9)
	mock.Expect().ThenResult(&tgapi.Updates{Updates: []tgapi.UpdateClass{
		&tgapi.UpdateMessageReactions{Peer: &tgapi.PeerUser{UserID: 7}, MsgID: 812, Reactions: tgapi.MessageReactions{}},
	}})
	res, err := s.SendReaction(context.Background(), SendReactionParams{ChatID: 7, ChatType: ChatPrivate, MessageID: 812})
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"message_id":812,"reactions":[]}`; string(b) != want {
		t.Fatalf("JSON = %s, want %s", b, want)
	}
}

func TestSendReaction_NoUpdateOmitsReactionsKey(t *testing.T) {
	b, err := json.Marshal(&SendReactionResult{MessageID: 812})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"message_id":812}`; string(b) != want {
		t.Fatalf("JSON = %s, want %s", b, want)
	}
}

func selfNames() *Names {
	return NewNames([]tgapi.UserClass{
		&tgapi.User{ID: 1, Self: true, FirstName: "Sergey"},
		&tgapi.User{ID: 7, FirstName: "Ann"},
	}, nil)
}

func TestRenderRecentReactions_SelfWithoutMyFlagIsMe(t *testing.T) {
	mr := tgapi.MessageReactions{RecentReactions: []tgapi.MessagePeerReaction{
		{PeerID: &tgapi.PeerUser{UserID: 1}, Reaction: emoji("🙏")},
		{PeerID: &tgapi.PeerUser{UserID: 7}, Reaction: emoji("👍")},
	}}
	got := renderRecentReactions(mr, selfNames())
	want := []RecentReaction{{From: "me", Reaction: "🙏"}, {From: "Ann", Reaction: "👍"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("renderRecentReactions = %+v, want %+v", got, want)
	}
}

func TestRenderMessage_SelfSenderWithoutOutIsMe(t *testing.T) {
	// Saved Messages: Telegram sets from_id to the owner and leaves out unset.
	names := selfNames()
	got, _ := RenderMessage(&tgapi.Message{FromID: &tgapi.PeerUser{UserID: 1}, Message: "x"}, names, "Sergey")
	if got.From != "me" {
		t.Errorf("From = %q, want me", got.From)
	}
	// Chat titles still use the real name.
	if name := names.PeerName(&tgapi.PeerUser{UserID: 1}); name != "Sergey" {
		t.Errorf("PeerName(self) = %q, want Sergey", name)
	}
}

func TestSendReaction_CountsFromEditMessage(t *testing.T) {
	withHeart := &tgapi.Message{ID: 812, PeerID: &tgapi.PeerUser{UserID: 7}}
	withHeart.SetReactions(tgapi.MessageReactions{Results: []tgapi.ReactionCount{chosenCount(emoji("❤"), 1, 0)}})
	noReactions := &tgapi.Message{ID: 812, PeerID: &tgapi.PeerUser{UserID: 7}}
	otherMsg := &tgapi.Message{ID: 5, PeerID: &tgapi.PeerUser{UserID: 7}}
	otherMsg.SetReactions(tgapi.MessageReactions{Results: []tgapi.ReactionCount{{Reaction: emoji("🔥"), Count: 1}}})
	inChannel := &tgapi.Message{ID: 812, PeerID: &tgapi.PeerChannel{ChannelID: 5}}
	inChannel.SetReactions(tgapi.MessageReactions{Results: []tgapi.ReactionCount{{Reaction: emoji("🔥"), Count: 9}}})

	tests := []struct {
		name   string
		update tgapi.UpdateClass
		want   string
	}{
		{"edit with reactions", &tgapi.UpdateEditMessage{Message: withHeart}, `{"message_id":812,"reactions":[{"reaction":"❤","count":1,"mine":true}]}`},
		{"edit without reactions", &tgapi.UpdateEditMessage{Message: noReactions}, `{"message_id":812,"reactions":[]}`},
		{"edit of another message", &tgapi.UpdateEditMessage{Message: otherMsg}, `{"message_id":812}`},
		{"channel edit", &tgapi.UpdateEditChannelMessage{Message: inChannel}, `{"message_id":812,"reactions":[{"reaction":"🔥","count":9}]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, mock, _ := newTestService(t)
			s.peers.Put(ChatPrivate, 7, 9)
			mock.Expect().ThenResult(&tgapi.Updates{Updates: []tgapi.UpdateClass{tt.update}})
			res, err := s.SendReaction(context.Background(), SendReactionParams{ChatID: 7, ChatType: ChatPrivate, MessageID: 812, Reactions: []string{"❤"}})
			if err != nil {
				t.Fatal(err)
			}
			b, _ := json.Marshal(res)
			if string(b) != tt.want {
				t.Errorf("JSON = %s, want %s", b, tt.want)
			}
		})
	}
}

func TestPeerTitle_SavedMessagesIsMe(t *testing.T) {
	// Saved Messages: a message without from_id falls back to the chat,
	// and the chat is the owner.
	names := selfNames()
	if got := names.peerTitle(ChatPrivate, 1); got != "me" {
		t.Errorf("peerTitle(self) = %q, want me", got)
	}
	if got := names.peerTitle(ChatPrivate, 7); got != "Ann" {
		t.Errorf("peerTitle(7) = %q, want Ann", got)
	}
}
