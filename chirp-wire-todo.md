# Chirp: wire stabilization todo

Goal: reach a stable `wire` (the contract the server and the client library both import), then tag v1.

Scope rule: `wire` owns everything about frames (MSG, replies, error codes, limits). `grammar` is the server's internal command table (name, arity, usage) plus subject validation, and the client library never imports it.

Import direction (keep it one-way):

```
wire      leaf, public     frames, MSG, error codes, limits
grammar   leaf, internal   name, arity, usage, subject validation
trie      leaf
broker    (core)           imports grammar, trie, wire
repl                       imports broker, grammar, wire
node                       imports broker, repl
```

`wire` must never import `grammar`. Bad frame (corrupt connection) is a `wire` concern and kills the connection. Bad usage (wrong arg count, bad subject) is a `repl`/`grammar` concern and gets a normal `-ERR` on a live session.

Suggested order: **B, A, C, D**, with E written as you go, then **F**. The `core` to `broker` rename can happen any time before F.

---

## Already done

- [x] `grammar` trimmed: no `HELP`, no `model` import, no descriptions. Arity and usage derived from argument names. A command declared twice panics at start-up. `GET` usage says `<pattern>`.
- [x] Explicit subjects: `TOPIC`, `DROP`, exact `SUB`, pattern `PUB` and `GET`.

---

## A. MSG frame

Current frame: `MSG <sub_id> <subject> <payload>`.
Target frame (if `reply_to` is taken now): `MSG <sub_id> <subject> <msg_id> <reply_to> <payload>`.

- [ ] Add `msg_id`.
  - [ ] Broker-wide `atomic.Uint64` counter, assigned once per (publish, subject) in `Publish`.
  - [ ] Add `ID uint64` to the broker's `Message`.
- [ ] Decide on `reply_to`.
  - [ ] If yes: add it to `MSG` (empty string when absent).
  - [ ] If yes: `PUB` takes an optional trailing `reply_to`. Grammar edit: `command("PUB", []string{"pattern", "payload"}, "reply_to")`.
- [ ] Replace the positional `WriteMessage(w, a, b, c, d)` with a small struct (name it so it does not clash with the broker's `Message`).
- [ ] Reader returns a typed push, not an `Args` slice.
  - [ ] Strict field-count check. A wrong count is a protocol error.
- [ ] Update `Subscription.deliver()` to map broker `Message` to the wire struct (the single mapping point).
- [ ] Update tests that index `Args[n]` (broker_test, repl_test, node_test).
- [ ] Add a byte-exact test that pins the frame.
- [ ] Rule: no more fields after this. Extensions are new frame kinds (like NATS `HMSG`), never extra positions.

## B. Error codes

Format: `-ERR CODE message`, for example `-ERR NOSUBJECT no such subject: foo`.

- [ ] Fix the set of codes in `wire`:

| Code        | Maps from                                 |
| ----------- | ----------------------------------------- |
| `EXISTS`    | `ErrSubjectExists`                        |
| `NOSUBJECT` | `ErrNoSuchSubject`                        |
| `NOSUB`     | `ErrNoSuchSubscription`                   |
| `IDINUSE`   | `ErrSubIDInUse`                           |
| `FULL`      | group full (needs a sentinel, see below)  |
| `INVALID`   | subject, pattern or id validation failure |
| `USAGE`     | wrong argument count                      |
| `UNKNOWN`   | unknown command                           |
| `PROTOCOL`  | malformed frame                           |

- [ ] Add a sentinel `ErrGroupFull` in the broker (the full-group case is a plain error today, so it has nothing to map).
- [ ] Map errors to codes in `repl`, replacing `s.Err(err.Error())`.
  - [ ] Reply helpers on `Session` take a code.
  - [ ] `ErrSessionClosed` is not a reply (it ends the loop), so it needs no code.
- [ ] Add a reader in `wire` that returns code and message separately, so the client can map codes back to errors.
- [ ] Update tests that match on error strings (repl_test, node_test, broker_test).

## C. Reply shapes and handshake

- [ ] Decide the `PUB` reply: keep `+OK`, or return the delivery count as an integer (`:N`).
  - [ ] If `:N`: add an integer reply type to `wire` (`WriteInt`, plus a `:` case in `ReadReply`).
  - [ ] Argument for `:N`: request/reply can fail fast with "no responders" when the count is 0. `Publish` already returns the count.
- [ ] Add `HELLO <protocol_version>`.
  - [ ] New command in `grammar` (one `command(...)` line) and a handler in `repl`.
  - [ ] Reply carries the server limits (max payload, max args).
  - [ ] This is also where auth lands later.

## D. Limits

- [ ] Cap max args per command in `ReadCommand`.
- [ ] Cap max bulk size, in particular the `size+2` allocation from client input.
- [ ] Cap max line length in `readLine`.
- [ ] Limit violations are protocol errors (connection closed), not usage errors.
- [ ] Advertise the limits in the `HELLO` reply.

## E. Contract and tests

- [ ] Write the forward-compat rules:
  - [ ] Clients ignore push kinds they do not recognise (lets a `DROPPED` push be added later).
  - [ ] Replies come back strictly in request order (the client's pending-request queue depends on it).
- [ ] Write `PROTOCOL.md`: every command, reply, push, error code and limit. This is the contract more than the code is.
- [ ] Byte-exact conformance tests per command ("send these bytes, expect these bytes").
- [ ] One test that every command in `grammar.Commands` appears in the conformance tests, so adding a command without covering it fails.

## F. Freeze

- [ ] Write a first draft of the client library (`client/`) against `wire`.
  - [ ] One reader goroutine demuxes frames: replies go to a FIFO of waiting requests, pushes go to the matching subscription.
  - [ ] Reconnect and re-send `SUB`s automatically.
  - [ ] Decide the client-side slow-consumer policy (block, drop or error).
- [ ] Fix whatever the library forces you to change.
- [ ] Move the CLI onto the library (the CLI imports only `client/`).
- [ ] Tag v1.

---

## Later (not needed for the freeze)

- [ ] Rename `core` to `broker` (and `data_structs` to `trie`).
- [ ] Move server packages under `internal/` so the client and CLI cannot import them.
- [ ] `subject` leaf package if the client wants to pre-validate subjects.
- [ ] `DROPPED <sub_id> <subject>` push frame, so dropped subscribers are told.
- [ ] Ephemeral (session-owned) subjects, so a crashed client's reply inbox is cleaned up.
- [ ] Request/reply helper in the client: `Request(subject, payload, timeout)`.
- [ ] Phase 4: `ACK` / `NACK`, in-flight table with redelivery timeouts, rebuilt dead letters.
- [ ] Phase 5: storage behind a `Storage` interface, durable groups, subscriber offsets.

---

## Decisions to make (open)

- [ ] `reply_to` in `MSG` and `PUB`: yes or no
- [ ] `PUB` reply: `+OK` or `:N`
- [ ] Final error code set
- [ ] `HELLO` reply contents
- [ ] Limit values (max args, max bulk size, max line length)
- [ ] Strict vs lenient field count when reading `MSG` (recommended: strict)
