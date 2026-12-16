# Reactions: read and send

**Status:** approved approach, design under review.

## Intent

The owner wants two things:

1. Ask an agent whether a post has reactions. The answer must use only the
   reaction data that Telegram already sends with each message. No extra
   API calls.
2. Ask an agent to react to a message on the owner's behalf. The agent must
   never send a reply when it only reacts.

Use case: the owner reacts to messages in public chats on a regular basis,
to make the account more visible. The owner decides how often. Rate limits
and `FLOOD_WAIT` are the owner's responsibility, not the server's.

Note for the owner: reactions in broadcast channels are anonymous. Nobody
sees who reacted there. The owner's name is visible in groups, supergroups
and channel discussion groups.

## Goals

- `read_chat` shows the reactions of each message.
- A new tool `send_reaction` sets or removes the owner's reaction on one
  message, in any chat `read_chat` can open.

## Non-goals

- Full reactor lists (`messages.getMessageReactionsList`).
- Unread reactions to the owner's messages (`messages.getUnreadReactions`).
- Fresh counts (`messages.getMessagesReactions`).
- Comment threads opened from a channel post (`messages.getReplies`). A
  discussion group the owner joined is a normal supergroup and works.
- Rate limiting, scheduling or random choice of messages. The agent does
  that.

## Anti-goals

- Never spend Stars. Paid reactions (`messages.sendPaidReaction`) are not
  sent, and `send_reaction` rejects the value `paid`.
- Never send a message from `send_reaction`.
- No extra API call in `read_chat` because of reactions.

## Approaches

1. **`reactions` field in `read_chat` plus a new `send_reaction` tool.**
   Picked. Reading is free because `RenderMessage` already holds
   `m.Reactions`. A separate tool name makes clear that no text is sent.
2. A `reaction` parameter on `send_message`. Rejected: one tool would do
   two things, and an agent could send text when it meant only to react.
3. A separate `get_reactions` tool. Rejected: it needs an API call per
   message, against goal 1.
4. Check the chat's allowed emoji before reacting. Rejected: an extra call.
   Telegram returns `REACTION_INVALID`, and the tool passes it back.

## Design

### Reaction string format

One string names one reaction, in both directions:

| Telegram type | String |
|---|---|
| `ReactionEmoji` | the emoji itself, e.g. `👍` |
| `ReactionCustomEmoji` | `custom:<document_id>`, e.g. `custom:5368324170671202286` |
| `ReactionPaid` | `paid` (read only) |

### Reading (`read_chat`)

`Message` gets two optional fields, both omitted when empty:

```json
{
  "id": 812,
  "text": "...",
  "reactions": [
    {"reaction": "👍", "count": 12, "mine": true},
    {"reaction": "🔥", "count": 3}
  ],
  "recent_reactions": [
    {"from": "Alice", "reaction": "👍"},
    {"from": "me", "reaction": "👍"}
  ]
}
```

- `reactions` comes from `Message.Reactions.Results`, in Telegram's order.
- `mine` is true when `ChosenOrder` is set. When Telegram sends a `min`
  reaction set (some channel posts), the chosen flag can be missing, so
  `mine` may be false even if the owner reacted.
- `recent_reactions` comes from `Message.Reactions.RecentReactions`.
  Telegram fills it only in small groups and private chats. `from` uses the
  same naming as the message sender (`Names.PeerName`); the owner's entry
  is `me`. Telegram often leaves out the `My` flag, so the owner is also
  found by the `self` flag in the response's users array. The same check
  makes the sender `me` in Saved Messages, where messages have no `out`
  flag and often no `from_id`.
- Service messages have no reactions.
- The `read_chat` tool description mentions both fields.

### Reacting (`send_reaction`)

Input:

| Field | Type | Meaning |
|---|---|---|
| `chat_id` | int | as in `read_chat` |
| `chat_type` | string | as in `read_chat` |
| `message_id` | int | the message to react to |
| `reactions` | []string | reaction strings; empty or omitted removes the owner's reaction |

- Calls `messages.sendReaction` with `Peer`, `MsgID` and `Reaction`.
- More than one reaction needs Premium. The server does not check this;
  Telegram returns an error.
- `paid` is rejected before any call, with a clear error.
- A string that is not `custom:<id>` is sent as `ReactionEmoji`. Telegram
  decides if it is valid.
- Telegram errors (`REACTION_INVALID`, `FLOOD_WAIT_X`, `MESSAGE_ID_INVALID`
  and others) are returned as they are.
- Result: `{"message_id": 812, "reactions": [...]}`. `reactions` comes from
  the response, in the same format as in `read_chat`. Telegram answers
  with an edit of the whole message (`updateEditMessage`, or
  `updateEditChannelMessage` in channels; checked live on 2026-12-16);
  `updateMessageReactions` is also read. It is `[]` when that message has
  no reactions left. It is omitted if the response has no such update.
  No extra call.
- Tool description says: sends no message; channel reactions are
  anonymous; groups show the owner's name.

## Left to the builder

- `AddToRecent`: set it to true, so the reaction shows in the owner's
  recent reactions, as in the official apps. (Designer's call.)
- `Big` animation flag: not exposed. (Designer's call.)
- Where the conversion code lives in `internal/tg` and the test layout,
  following existing files (`render.go`, `send.go` and their tests).
- README: add `send_reaction` to the tool list and the new fields to the
  `read_chat` section.
