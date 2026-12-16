package tg

import (
	"strconv"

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
		if !pr.My {
			from = names.PeerName(pr.PeerID)
		}
		out = append(out, RecentReaction{From: from, Reaction: s})
	}
	return out
}
