package tg

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	tgapi "github.com/gotd/td/tg"
)

const customEmojiPrefix = "custom:"

// reactionString names a reaction: the emoji, "custom:<document_id>" or
// "paid". It returns "" for an empty or unknown reaction.
func reactionString(r tgapi.ReactionClass) string {
	switch v := r.(type) {
	case *tgapi.ReactionEmoji:
		return v.Emoticon
	case *tgapi.ReactionCustomEmoji:
		return customEmojiPrefix + strconv.FormatInt(v.DocumentID, 10)
	case *tgapi.ReactionPaid:
		return "paid"
	}
	return ""
}

// renderReactions lists the reaction counts in Telegram's order. In a "min"
// reaction set the chosen flag can be missing, so Mine may be false.
func renderReactions(mr tgapi.MessageReactions) []Reaction {
	var out []Reaction
	for _, rc := range mr.Results {
		s := reactionString(rc.Reaction)
		if s == "" {
			continue
		}
		_, mine := rc.GetChosenOrder()
		out = append(out, Reaction{Reaction: s, Count: rc.Count, Mine: mine})
	}
	return out
}

// renderRecentReactions lists who reacted with what, when Telegram sends it.
func renderRecentReactions(mr tgapi.MessageReactions, names *Names) []RecentReaction {
	var out []RecentReaction
	for _, pr := range mr.RecentReactions {
		s := reactionString(pr.Reaction)
		if s == "" {
			continue
		}
		from := "me"
		if !pr.My && !names.isSelf(pr.PeerID) { // Telegram often leaves out My
			from = names.PeerName(pr.PeerID)
		}
		out = append(out, RecentReaction{From: from, Reaction: s})
	}
	return out
}

// parseReaction turns a reaction string into a Telegram reaction. Spaces
// around it are trimmed. Paid reactions are refused, so this server never
// spends Stars.
func parseReaction(s string) (tgapi.ReactionClass, error) {
	s = strings.TrimSpace(s)
	switch {
	case s == "":
		return nil, errors.New("empty reaction")
	case s == "paid":
		return nil, errors.New("paid reactions are not supported")
	case strings.HasPrefix(s, customEmojiPrefix):
		id, err := strconv.ParseInt(strings.TrimPrefix(s, customEmojiPrefix), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid custom emoji id %q", s)
		}
		return &tgapi.ReactionCustomEmoji{DocumentID: id}, nil
	}
	return &tgapi.ReactionEmoji{Emoticon: s}, nil
}

// SendReaction sets the owner's reactions on one message, or removes them
// when p.Reactions is empty. It sends no message.
func (s *Service) SendReaction(ctx context.Context, p SendReactionParams) (*SendReactionResult, error) {
	reactions := make([]tgapi.ReactionClass, 0, len(p.Reactions))
	for _, r := range p.Reactions {
		rc, err := parseReaction(r)
		if err != nil {
			return nil, err
		}
		reactions = append(reactions, rc)
	}

	peer, err := s.resolvePeer(ctx, p.ChatType, p.ChatID)
	if err != nil {
		return nil, err
	}

	req := &tgapi.MessagesSendReactionRequest{Peer: peer, MsgID: p.MessageID, AddToRecent: true}
	if len(reactions) > 0 {
		req.SetReaction(reactions)
	}
	upd, err := s.api.MessagesSendReaction(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("messages.sendReaction: %w", err)
	}

	res := &SendReactionResult{MessageID: p.MessageID}
	for _, u := range updateList(upd) {
		if mr, ok := reactionsInUpdate(u, p.MessageID); ok {
			// The update holds the full state, so no results means zero
			// reactions: keep it as an empty list, not as "unknown".
			res.Reactions = append([]Reaction{}, renderReactions(mr)...)
		}
	}
	return res, nil
}

// reactionsInUpdate returns the reactions of message msgID from one update.
// Telegram answers sendReaction with an edit of the whole message
// (updateEditMessage, or updateEditChannelMessage in channels); some
// replies use updateMessageReactions. A message without reactions gives an
// empty set.
func reactionsInUpdate(u tgapi.UpdateClass, msgID int) (tgapi.MessageReactions, bool) {
	var mc tgapi.MessageClass
	switch v := u.(type) {
	case *tgapi.UpdateMessageReactions:
		return v.Reactions, v.MsgID == msgID
	case *tgapi.UpdateEditMessage:
		mc = v.Message
	case *tgapi.UpdateEditChannelMessage:
		mc = v.Message
	default:
		return tgapi.MessageReactions{}, false
	}
	m, ok := mc.(*tgapi.Message)
	if !ok || m.ID != msgID {
		return tgapi.MessageReactions{}, false
	}
	mr, _ := m.GetReactions()
	return mr, true
}
