# Reactions Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `read_chat` shows each message's reactions, and a new `send_reaction` tool sets or removes the owner's reaction without sending a message.

**Architecture:** A new file `internal/tg/reactions.go` converts between Telegram `ReactionClass` values and one string format, renders `MessageReactions` for `read_chat`, and implements `Service.SendReaction`. `RenderMessage` calls the renderer; no extra API call. `internal/mcpserver` adds the `send_reaction` tool on top of `Service.SendReaction`.

**Tech Stack:** Go, `github.com/gotd/td v0.163.0` (`tgapi "github.com/gotd/td/tg"`, `tgmock` in tests), `github.com/modelcontextprotocol/go-sdk/mcp`.

**Spec:** `docs/process/specs/2026-12-16-reactions-design.md`

## Global Constraints

- Reaction strings: `ReactionEmoji` → the emoji itself; `ReactionCustomEmoji` → `custom:<document_id>`; `ReactionPaid` → `paid` (read only).
- `send_reaction` never sends a message and never calls `messages.sendPaidReaction`. The value `paid` is rejected before any call.
- `read_chat` makes no extra API call because of reactions.
- `send_reaction` does not check allowed emoji or Premium. Telegram errors (`REACTION_INVALID`, `FLOOD_WAIT_X`, `MESSAGE_ID_INVALID`, …) are returned as they are, wrapped as `messages.sendReaction: %w`.
- `AddToRecent` is true. `Big` is never set.
- New JSON fields are omitted when empty.
- `go test ./...` and `go vet ./...` pass before each commit. Work only in `.claude/worktrees/reactions`.

## Review Focus

1. A message with no `Reactions` (flag unset) or with an empty `Results` list: no `reactions` and no `recent_reactions` keys in JSON. Test in Task 1.
2. `reactions` is empty or omitted in `send_reaction`: the request's `Reaction` flag is not set, so Telegram removes the owner's reaction; no error. Test in Task 2.
3. `custom:` followed by a non-numeric or empty id, and an empty string in the list: rejected with an error before any API call. Tests in Task 2 and Task 3.
4. A `sendReaction` response without `updateMessageReactions`, or with one for another message id: the result has `message_id` and no `reactions`; no error. Test in Task 2.
5. A recent reactor whose peer is not in the response's users/chats: `from` falls back the same way `Names.PeerName` does for senders; no panic. Test in Task 1.

---

### Task 1: Read reactions in `read_chat`

**Files:**
- Create: `internal/tg/reactions.go`
- Create: `internal/tg/reactions_test.go`
- Modify: `internal/tg/types.go` (`Message`, new types)
- Modify: `internal/tg/render.go:153-172` (`RenderMessage`)
- Modify: `internal/mcpserver/server.go:88` (`readChatDescription`)
- Modify: `README.md` (`read_chat` message table)

**Interfaces:**
- Produces, in `internal/tg/types.go`:
  ```go
  type Reaction struct {
      Reaction string `json:"reaction"`
      Count    int    `json:"count"`
      Mine     bool   `json:"mine,omitempty"`
  }
  type RecentReaction struct {
      From     string `json:"from"`
      Reaction string `json:"reaction"`
  }
  // added to Message, after ReplyTo:
  Reactions       []Reaction       `json:"reactions,omitempty"`
  RecentReactions []RecentReaction `json:"recent_reactions,omitempty"`
  ```
- Produces, in `internal/tg/reactions.go`:
  - `func reactionString(r tgapi.ReactionClass) string` — `""` for `ReactionEmpty` and unknown types.
  - `func renderReactions(mr tgapi.MessageReactions) []Reaction` — one entry per `Results` item, in Telegram's order; skips items whose string is `""`; `Mine` is true when `GetChosenOrder()` reports set. Returns nil for no results.
  - `func renderRecentReactions(mr tgapi.MessageReactions, names *Names) []RecentReaction` — from `RecentReactions`; `From` is `"me"` when `My` is true, else `names.PeerName(PeerID)`; skips `""` reaction strings. Returns nil for none.

- [ ] **Step 1: Write the failing tests** in `internal/tg/reactions_test.go`

  - `TestReactionString`: table — `&tgapi.ReactionEmoji{Emoticon: "👍"}` → `"👍"`; `&tgapi.ReactionCustomEmoji{DocumentID: 5368324170671202286}` → `"custom:5368324170671202286"`; `&tgapi.ReactionPaid{}` → `"paid"`; `&tgapi.ReactionEmpty{}` → `""`.
  - `TestRenderReactions`: a `MessageReactions` with results 👍 count 12 (`SetChosenOrder(0)`), 🔥 count 3, `ReactionEmpty` count 1 → `[]Reaction{{"👍", 12, true}, {"🔥", 3, false}}`.
  - `TestRenderRecentReactions`: names has user 7 "Ann"; recent = `{PeerID: PeerUser{7}, Reaction: 👍}`, `{My: true, PeerID: PeerUser{1}, Reaction: 👍}`, `{PeerID: PeerUser{99}, Reaction: 🔥}` → From `"Ann"`, `"me"`, and for 99 exactly what `names.PeerName(&tgapi.PeerUser{UserID: 99})` returns.
  - `TestRenderMessage_Reactions` (in `render_test.go` or here): a `tgapi.Message` with `SetReactions(...)` gets both fields filled; a `tgapi.Message` without reactions and one with `SetReactions(tgapi.MessageReactions{})` both give nil `Reactions` and nil `RecentReactions`, and `json.Marshal` of the result contains neither `"reactions"` nor `"recent_reactions"`.

- [ ] **Step 2: Run tests to see them fail**

  Run: `go test ./internal/tg/ -run 'Reaction' -v`
  Expected: FAIL (build error: undefined `reactionString`, `Reaction`, …).

- [ ] **Step 3: Implement** the types, the three functions, and the `RenderMessage` change (only the `*tgapi.Message` case; use `m.GetReactions()`).

- [ ] **Step 4: Update docs.** Append to `readChatDescription`: `" A message may have reactions: a list of {reaction, count, mine}; reaction is an emoji, custom:<id> for a custom emoji, or paid. recent_reactions lists who reacted, when Telegram sends it (small groups and private chats)."` Add `reactions` and `recent_reactions` rows to the README message table, with the string format and the `min` note from the spec (`mine` can be false on some channel posts).

- [ ] **Step 5: Run all checks**

  Run: `go test ./... && go vet ./...`
  Expected: PASS, no vet output.

- [ ] **Step 6: Commit**

  ```bash
  git add internal/tg/reactions.go internal/tg/reactions_test.go internal/tg/types.go internal/tg/render.go internal/tg/render_test.go internal/mcpserver/server.go README.md
  git commit -m "feat(tg): show message reactions in read_chat"
  ```

### Task 2: `Service.SendReaction`

**Files:**
- Modify: `internal/tg/reactions.go`
- Modify: `internal/tg/reactions_test.go`
- Modify: `internal/tg/types.go`

**Interfaces:**
- Consumes: `renderReactions` from Task 1; `s.resolvePeer` (`internal/tg/history.go:132`).
- Produces, in `internal/tg/types.go`:
  ```go
  type SendReactionParams struct {
      ChatID    int64
      ChatType  ChatType
      MessageID int
      Reactions []string // empty removes the owner's reaction
  }
  type SendReactionResult struct {
      MessageID int        `json:"message_id"`
      Reactions []Reaction `json:"reactions,omitempty"`
  }
  ```
- Produces, in `internal/tg/reactions.go`:
  - `func parseReaction(s string) (tgapi.ReactionClass, error)` — `"paid"` → error `paid reactions are not supported`; `""` → error `empty reaction`; prefix `custom:` → `strconv.ParseInt` of the rest (error `invalid custom emoji id "<s>"` on failure); anything else → `&tgapi.ReactionEmoji{Emoticon: s}`.
  - `func (s *Service) SendReaction(ctx context.Context, p SendReactionParams) (*SendReactionResult, error)` — parses all strings first (no API call on error), resolves the peer, sends `MessagesSendReactionRequest{Peer, MsgID, AddToRecent: true}` and calls `SetReaction` only when the list is non-empty. Finds an `*tgapi.UpdateMessageReactions` with `MsgID == p.MessageID` in the response (same `Updates`/`UpdatesCombined`/`UpdateShort` walk as `scheduledMessage` in `send.go:80`; extract a shared `updateList(u tgapi.UpdatesClass) []tgapi.UpdateClass` helper and use it in both) and fills `Reactions` with `renderReactions(upd.Reactions)`.

- [ ] **Step 1: Write the failing tests**

  - `TestParseReaction`: `"👍"` → `ReactionEmoji{"👍"}`; `"custom:42"` → `ReactionCustomEmoji{42}`; `"paid"`, `""`, `"custom:"`, `"custom:abc"` → error.
  - `TestSendReaction_Sets`: peers `Put(ChatSupergroup, 5, 6)`; mock `ExpectFunc` checks request is `*tgapi.MessagesSendReactionRequest`, `MsgID == 812`, `AddToRecent`, `!Big`, `Reaction == []ReactionClass{&ReactionEmoji{"👍"}}`; returns `&tgapi.Updates{Updates: []tgapi.UpdateClass{&tgapi.UpdateMessageReactions{MsgID: 812, Reactions: <👍 count 4 chosen>}}}`. Result: `{MessageID: 812, Reactions: [{"👍", 4, true}]}`.
  - `TestSendReaction_RemoveWhenEmpty`: `Reactions: nil` → request has `_, ok := req.GetReaction(); !ok`; no error.
  - `TestSendReaction_NoUpdate`: response `&tgapi.Updates{}` and, as a second case, an update for `MsgID: 1` → result `{MessageID: 812}` with nil `Reactions`.
  - `TestSendReaction_RejectsPaidWithoutCall`: `Reactions: []string{"👍", "paid"}` → error, and the mock has no expectation (tgmock fails on an unexpected call).
  - `TestSendReaction_PassesTelegramError`: mock `ThenRPCErr(&tgerr.Error{Code: 400, Type: "REACTION_INVALID"})` → error string contains `messages.sendReaction` and `REACTION_INVALID`.
  - Existing `send_test.go` scheduled-message tests must still pass after the `updateList` refactor.

- [ ] **Step 2: Run tests to see them fail**

  Run: `go test ./internal/tg/ -run 'ParseReaction|SendReaction' -v`
  Expected: FAIL (undefined `parseReaction`, `SendReaction`).

- [ ] **Step 3: Implement** `parseReaction`, `updateList`, `SendReaction`; switch `scheduledMessage` to `updateList`.

- [ ] **Step 4: Run all checks**

  Run: `go test ./... && go vet ./...`
  Expected: PASS.

- [ ] **Step 5: Commit**

  ```bash
  git add internal/tg/reactions.go internal/tg/reactions_test.go internal/tg/types.go internal/tg/send.go
  git commit -m "feat(tg): send and remove message reactions"
  ```

### Task 3: `send_reaction` MCP tool

**Files:**
- Modify: `internal/mcpserver/server.go` (interface, input type, description, registration, handler)
- Modify: `internal/mcpserver/server_test.go` (fake, tool list, handler tests)
- Modify: `README.md` (tool intro line at `README.md:84`, new `### send_reaction` section after `send_file`)

**Interfaces:**
- Consumes: `tg.SendReactionParams`, `tg.SendReactionResult`, `(*tg.Service).SendReaction` from Task 2.
- Produces:
  - `Telegram` interface gains `SendReaction(ctx context.Context, p tg.SendReactionParams) (*tg.SendReactionResult, error)`.
  - ```go
    type SendReactionInput struct {
        ChatID    int64    `json:"chat_id"             jsonschema:"id from list_chats"`
        ChatType  string   `json:"chat_type"           jsonschema:"private, group, supergroup or channel"`
        MessageID int      `json:"message_id"          jsonschema:"message id from read_chat"`
        Reactions []string `json:"reactions,omitempty" jsonschema:"emoji such as 👍, or custom:<id> for a custom emoji (Premium); empty removes your reaction; more than one needs Premium"`
    }
    ```
  - Tool `send_reaction`, no `ReadOnlyHint`, handler `sendReactionHandler(t Telegram) mcp.ToolHandlerFor[SendReactionInput, *tg.SendReactionResult]`.
  - `sendReactionDescription = "Set or remove your reaction on one message. Sends no message. Pass chat_id and chat_type from list_chats and message_id from read_chat. reactions is a list of emoji, or custom:<id> for a custom emoji; an empty list removes your reaction. Paid (Stars) reactions are not supported. In channels reactions are anonymous; in groups other members see your name. Telegram errors such as REACTION_INVALID or FLOOD_WAIT are returned as they are."`

- [ ] **Step 1: Write the failing tests** in `server_test.go`

  - Add `send_reaction: false` to `TestListTools` `want`.
  - Add `SendReaction` to `fakeTelegram`, recording params and returning a canned result, following the `SendMessage` fake.
  - `TestSendReaction_Passthrough`: call with `chat_id 5, chat_type "supergroup", message_id 812, reactions ["👍"]` → fake gets `tg.SendReactionParams{5, ChatSupergroup, 812, ["👍"]}`; result JSON equals the canned result.
  - `TestSendReaction_Validation` via `expectToolError`: `chat_id 0` → `chat_id is required`; `message_id 0` → `message_id is required`; `chat_type "x"` → the `parseChatType` error; `reactions [""]` → `empty reaction`; in each case the fake is not called.
  - `TestSendReaction_RemoveNoReactions`: no `reactions` key → fake gets an empty `Reactions` list and no error.

- [ ] **Step 2: Run tests to see them fail**

  Run: `go test ./internal/mcpserver/ -v`
  Expected: FAIL (build error: `SendReaction` not in fake / interface).

- [ ] **Step 3: Implement** the input type, description, registration and handler. The handler checks `chat_id`, `chat_type` (`parseChatType`), `message_id != 0`, and rejects any blank string in `reactions` with `empty reaction`; other format checks stay in `tg.parseReaction`.

- [ ] **Step 4: Update README.** Line 84 becomes: `` `send_message` and `send_file` send messages. `send_reaction` sets your reaction. All other tools are read-only. Each result is JSON. `` Add a `### send_reaction` section: input table (as `SendReactionInput`), output `{ "message_id": int, "reactions": [...] }` (`reactions` omitted if Telegram's reply has no counts), the string format, "paid is rejected", "channel reactions are anonymous", and "you control the rate; FLOOD_WAIT is returned as is".

- [ ] **Step 5: Run all checks and build**

  Run: `go test ./... && go vet ./... && go build -o telegram-mcp ./cmd/telegram-mcp`
  Expected: PASS, binary builds.

- [ ] **Step 6: Commit**

  ```bash
  git add internal/mcpserver/server.go internal/mcpserver/server_test.go README.md
  git commit -m "feat(mcp): add send_reaction tool"
  ```
