# Chirp: design notes

Notes from the design conversation so far. Chirp is an opinionated message broker in Go, somewhere between NATS (simple, fast, subject-based) and RabbitMQ (named queues, acks, durability).

Contents:

1. Current semantics
2. Architecture
3. Decisions log
4. What changed in the last refactor (and bugs fixed)
5. Do subscriptions die with the client? (comparison with real brokers)
6. PUB vs MSG
7. Freezing the protocol
8. Request/reply
9. Open decisions checklist
10. Suggested order of work
11. Verification status and file layout

---

## 1. Current semantics

Subjects are **created explicitly** and **outlive clients**. `SUB` attaches to one exact, existing subject. `PUB` takes a pattern and fans out to every existing subject it covers.

| Command | Behaviour |
|---|---|
| `CHANNEL <subject>` | Creates a subject. Duplicate gives `-ERR subject already exists: x`. |
| `DROP <subject>` | Deletes the subject and every subscription on it. Concrete subjects only, so a pattern can never wipe several at once. |
| `SUB <subject> <sub_id> [group_id]` | Exact subject, must already exist. `sub_id` is scoped per session. |
| `UNSUB <sub_id>` | Detaches one subscription. |
| `PUB <pattern> <payload>` | Delivers to every existing subject the pattern covers. A pattern that matches nothing gives `-ERR no such subject: ...`. A subject with zero subscribers is fine. |
| `GET <pattern>` | Returns a JSON array describing each covered subject (subscribers and groups). |
| `PING` | `+PONG`. |

Pattern rules (one level only):

- `foo.bar` is an exact subject.
- `foo.ba*` matches `foo.bar`, `foo.baz`, and also `foo.ba` itself.
- `foo.*` matches every direct child of `foo`.
- `a.b*` does **not** match `a.bar.baz`.
- The `*` is only honoured at the end of the last token. Anywhere else it is a literal that can never match.

Delivery model:

- Plain subscriptions: **fan-out**, every subscriber gets a copy.
- Group subscriptions (`SUB x id group`): within one group, **one random member** gets each message. Several groups on the same subject each get one copy. Max 32 members per group.
- **At-most-once.** No acks yet.
- A message with no subscribers is dropped (subjects are routing points, not storage).
- Frames delivered to a subscriber carry the **concrete subject**, never the publisher's pattern.
- Slow consumers (outbound buffer of 256 frames full) are disconnected. Publishers never block.

---

## 2. Architecture

```
node        listens, one Session per connection
repl        read loop: parse frame, check grammar + arg counts, call handler
grammar     command table, subject/pattern/id validation
broker        Broker, Session, Subscription, Group, subjectEntry
data_structs  Trie (stored paths are concrete subjects)
model       JSON shapes for GET
wire        RESP-style framing
```

Key points:

- **Single lock.** `Broker.mu` guards the trie, the subject entries, groups and counters. The trie and entries have no locks of their own (`Group.mu` is now redundant and can be removed).
- **Single writer goroutine per connection.** Handlers never touch the socket. Replies and pushes both go through `Session.out`, so frames never interleave.
- **Snapshot under lock, deliver outside it.** `Publish` collects targets while holding the read lock, releases it, then pushes. `Push` may close a slow session, which takes the lock again.
- **Lock order** is always `Broker.mu` then `Session.mu`.
- **The trie is the single source of truth for which subjects exist.** Value type is `*subjectEntry`. Intermediate path nodes have a nil value, so no `isQueue` flag or parallel map is needed.

Trie API:

- `Add(path, value)`: concrete path.
- `FindOne(path)`: exact lookup, no wildcard interpretation. Used by `CHANNEL`, `SUB`, `DROP`.
- `Match(pattern)`: pattern query returning every stored value covered. Used by `PUB` and `GET`. Result order is unspecified.
- `Remove(path)`: deletes and prunes empty branches. A node that has its own value, or children, is kept.

---

## 3. Decisions log

| Decision | Why |
|---|---|
| Subjects are created explicitly (`CHANNEL`) | You can't subscribe to or publish into a typo. Makes the subject set a first-class thing you can list, drop, later give an owner. |
| `SUB` is exact, `PUB` takes a pattern | Subscribing to a pattern would reintroduce the "late binding" problem (a subject created later is missed). With explicit subjects, `PUB` resolves against what exists right now, so the problem disappears. |
| `PUB` matching nothing is an error | Catches typos. Distinct from "subject exists, nobody listening", which is `+OK`. |
| `DROP` takes a concrete subject only | A pattern must never delete several subjects at once. |
| `DROP` is silent for subscribers | v1 simplicity. A `DROPPED <sub_id> <subject>` push frame can be added later without breaking clients that ignore unknown pushes. |
| Subjects outlive their last subscriber | They are explicit objects. Only `DROP` removes them. |
| Subscriptions die with the connection | Standard (see section 5). A subscription is a promise to push to a live socket. |
| Groups die with their last member | Same as NATS queue groups. Revisit when messages become storable (durable groups). |
| One level of wildcard | Simple and fast. Multi-level (`a.>`) is a Phase 3 option and would only change `Trie.Match` (a recursive walk). |
| One lock in the broker, none in the trie | Locks inside the trie would not be finer-grained than the broker's anyway, and the broker needs to lock across several operations. |
| At-most-once for v1 | No acks. Phase 4 adds at-least-once. |
| `UNSUB <sub_id>` takes one argument | Sub ids are session-scoped, so the id alone identifies it. The grammar had two args but the handler, tests and roadmap all assumed one. |

---

## 4. What changed in the last refactor

### New / changed behaviour

- `Broker` now tracks subjects (`AddSubject`, `DropSubject`, `SubjectCount`).
- `Subscribe` fails with `ErrNoSuchSubject` if the subject doesn't exist, and rolls back the session side if the group add fails.
- `Publish(pattern, payload) (int, error)` returns the number of deliveries and `ErrNoSuchSubject` when the pattern covers nothing.
- `DropSubject` removes each subscription from its session's map (under the broker lock), so the ids become free and the sessions stay connected. Nested subjects (`a.b` under `a`) are untouched.
- `GET` returns an array for any pattern.
- `model.Subject.Pattern` is now `Subject` with JSON key `subject`.
- `Group.RemoveSubscription` returns `bool`, and `Group.Len()` was added.
- `pattern_entry.go` was replaced by `subject_entry.go`.

### Bugs fixed on the way

- `broker.go` didn't compile (`undefined: out`) and `handleChannel` had no return.
- `UNSUB` grammar said two args but the handler treated `args[0]` as the id.
- Group subscriptions were never detached on unsub or close, so the subscription count leaked.
- `Publish` dereferenced `GetRandom()` without a nil check (panic on an empty group).
- `Subscribe` ignored `Group.AddSubscription`'s error (full group), which leaked the session-side id.
- A per-delivery `log.Printf` in the publish loop was removed.

### Small things still to do

- `validate.go` doc comments still say `ValidateSubject` is "what PUB takes". It is now what `CHANNEL`, `DROP` and `SUB` take. `ValidatePattern` is for `PUB` and `GET`.
- `main.go`: `node.New` takes one argument now, `Start()` returns an error.
- The server listens on `localhost:8080`, the CLI defaults to `localhost:4222`. Pick one.
- CLI: still one write then one blocking read, which desyncs on the first push. Needs a reader goroutine. `splitLine` is buggy: `PUB P hi` breaks because `P` matches inside `PUB`. Parse by position instead. The banner doesn't list `CHANNEL`, `DROP`, `GET`.
- `wire.ReadCommand` allocates `size+2` straight from client input with no cap (add max args, max bulk size, max line length).
- `node.New` previously ignored `neighbours` (now removed from the signature).

---

## 5. Do subscriptions die with the client? (comparison)

Yes, that is the standard behaviour. A subscription is a promise to push to a live socket. If the socket is gone, keeping the entry leaks memory and makes `Publish` keep trying dead sessions.

| System | Behaviour |
|---|---|
| **NATS broker** | Same as Chirp. Subscriptions belong to the connection and die with it. The client library re-sends its `SUB`s after reconnecting, so apps rarely notice. |
| **Redis pub/sub** | Same. Messages published while nobody is connected are lost. |
| **RabbitMQ** | Split in two: queues are durable declared objects (like `CHANNEL`), consumers die with their connection, but the queue keeps its messages. |
| **MQTT** | Opt-in persistent sessions: the broker keeps your subscriptions and queues messages while you're offline. |

Chirp today is the RabbitMQ *shape* (explicit subjects outlive clients, subscriptions don't) minus the part where messages wait. That missing part is what Phase 4 (acks) and Phase 5 (append-only log with subscriber offsets) address. Offsets are what would let a subscription's position survive a disconnect.

Groups die with their last member today. Once messages can be stored, they probably should become durable so a restarting worker doesn't lose its place.

---

## 6. PUB vs MSG

`PUB` is a **command** (client to server). `MSG` is a **push** (server to client). Opposite directions, different roles.

| | `PUB` | `MSG` |
|---|---|---|
| Direction | client to server | server to client |
| Role | A request: exactly one reply (`+OK` or `-ERR`), in order | Unsolicited. No reply expected. |
| Subject field | A pattern (`foo.ba*`) | Always the concrete subject it was delivered for |
| Cardinality | One `PUB` | Produces 0..N `MSG` frames: one per matching subscriber, across every matching subject |

```
-> *3  PUB  foo.ba*  hello
<- +OK
<- *4  MSG  s1  foo.bar  hello      (to subscriber A)
<- *4  MSG  s7  foo.baz  hello      (to subscriber B)
```

They share the array framing on purpose. The client reader loop distinguishes them by frame type: `+` / `-` / `$` is a reply (goes to the oldest pending request), a `*` whose first element is `MSG` is a push (goes to the matching subscription). That demux is the broker of the client library, so the two kinds must stay distinguishable.

### Proposed MSG frame

```
*5  MSG  <sub_id>  <subject>  <msg_id>  <payload>
```

- `sub_id`: which subscription (a session may have several, even on the same subject).
- `subject`: concrete subject.
- `msg_id`: new. Phase 4's `ACK <sub_id> <msg_id>` needs something to point at. Broker-wide `atomic.Uint64`, assigned once per (publish, subject) in `Publish`. Clients can ignore it until acks exist, but it must be in the frame now, because adding a field later breaks clients that parse by position.
- `payload`: always last, the only variable-length part.

With request/reply (section 8) the frame gains `reply_to`, giving the final shape:

```
*6  MSG  <sub_id>  <subject>  <msg_id>  <reply_to>  <payload>
```

Resist adding timestamps, headers or other fields. With fixed positions, any later extension should be a **new frame kind** rather than extra fields (NATS does this with `MSG` vs `HMSG`). Clients ignore push kinds they don't know.

Code changes for `msg_id`:

- `Message` gets `ID uint64`.
- `Broker` gets a `nextMsgID`, assigned in `Publish` when it builds the per-subject `Message`.
- `wire.WriteMessage` grows arguments (`msgID`, later `replyTo`).
- `Subscription.deliver` passes them through.
- Tests that index `Args[0..3]` shift.

---

## 7. Freezing the protocol

Agreed direction: stabilize a first version so the client library can be written against it, with the CLI moved out of the server repo. Freeze **after a first draft of the library**, because writing the client is the best test of the protocol and will expose a few things to change. Tag v1 once the library has pushed back.

### Settle before calling it v1

Adding commands later is cheap. Changing the shape of existing frames breaks every client.

1. **Machine-readable error codes.** Free text can't be mapped to errors reliably. Redis style: `-ERR NOSUBJECT no such subject: foo`, with a small fixed set (`EXISTS`, `NOSUBJECT`, `NOSUB`, `IDINUSE`, `INVALID`, `FULL`, ...).
2. **The `MSG` frame** (section 6), including `msg_id`.
3. **`HELLO <protocol_version>`.** Costs almost nothing now. The only way a future server can tell old clients from new ones, and where auth lands later. The reply can carry the server's limits (max payload, max args).
4. **The `PUB` reply.** Stay `+OK`, or return the delivery count as an integer reply (`:N`). New reply type, so cheaper to decide now. Request/reply is the strongest argument for the integer (section 8).
5. **Forward-compat rules, written down.** Clients ignore push kinds they don't recognise. Replies come back strictly in request order (the library's pending-request queue depends on this).

### PROTOCOL.md and conformance tests

- `PROTOCOL.md` is the contract, more than the code is.
- Add byte-exact "send these bytes, expect these bytes" tests for every command. They stay valid for any implementation (the library, a future server) and are what makes "stable" enforceable.

### Layout

Keep one repo and one Go module for now:

```
cmd/chirpd        the server
cmd/chirp-cli     the CLI
client/           the library
wire/             public, both sides import it
broker/ node/ repl/ grammar/ data_structs/ model/
```

The real separation is that the CLI imports only `client/`, never `broker/` or `node/`. Splitting into repos is a mechanical move once the protocol settles. Separate repos now would turn every protocol tweak into a cross-repo version dance.

### Library shape

- One reader goroutine demuxes frames: replies go to a FIFO of waiting requests, pushes go to the matching subscription's channel or callback.
- Reconnect and re-send the `SUB`s automatically (NATS client behaviour).
- Decide what a slow consumer does on the client side (block, drop, or error).
- CLI is built on top of the library.

---

## 8. Request/reply

Worth preparing for, but almost all of it is client-library work. The server needs two small protocol decisions and no "exchange" concept.

### How it works on today's primitives

1. The requester subscribes to a reply subject.
2. It publishes the request and tells the responder where to answer.
3. The responder (a plain subscriber, or a group member so only one worker answers) publishes the answer to that reply subject.
4. The requester's library matches the answer to the waiting call and enforces the timeout. The server never knows a "request" happened.

### Two protocol decisions to make before freezing

1. **A first-class `reply_to` field.** Otherwise every app stuffs it into the payload with its own convention.
   - `PUB <pattern> <payload> [reply_to]` (the grammar already allows optional trailing args)
   - `MSG <sub_id> <subject> <msg_id> <reply_to> <payload>`, with an empty string when absent.
   - This is the one exception to "don't add fields to MSG", because request/reply can't be bolted on later without breaking positional parsing.
   - Note the asymmetry: in `PUB` the optional arg trails the payload (grammar min/max args), in `MSG` the payload stays last.
2. **`PUB` returns the delivery count** (`:N`). If a request reaches zero subscribers the library can fail instantly with "no responders" instead of waiting out the whole timeout (NATS added exactly this because timeouts-as-error-detection was miserable). `Publish` already returns the count, so only the wire needs it.

### Wrinkle caused by explicit subjects

Reply subjects must exist (`SUB` requires an existing subject). A fresh subject per request would be heavy, so use one **inbox per client** (like `_INBOX.<client-id>`) and correlate with a request id (in the reply payload or the library's own framing). The catch: subjects outlive clients, so a crashed client leaves its inbox behind. Two fixes:

- **Cheap (v1):** the library derives a stable inbox name from a client-supplied id and reuses it on reconnect. Crashes leak at most one subject per client identity.
- **Proper (later):** server-side ephemeral subjects. `CHANNEL` takes an optional flag; the subject is owned by the creating session and auto-dropped in `Session.Close()`. This is what the unused `owner` field in the original plan was pointing at, and it's a small addition to `detachAll`.

### What stays out of the server

Correlation ids, timeouts, matching responses to callers, retry. All of that lives in the library's pending-request map. Eventually a `client.Request(subject, payload, timeout)` method on top.

---

## 9. Open decisions checklist

- [ ] Error code set and format (`-ERR CODE message`)
- [ ] `MSG` frame: `msg_id` position, `reply_to` yes/no, final field order
- [ ] `PUB` optional `reply_to` argument
- [ ] `PUB` reply: `+OK` or `:N`
- [ ] `HELLO <version>` and what its reply carries (limits)
- [ ] Wire limits: max args, max bulk size, max line length
- [ ] Forward-compat rules written in `PROTOCOL.md`
- [ ] `DROP` notification push frame (`DROPPED`) or stay silent
- [ ] Ephemeral (session-owned) subjects, now or later
- [ ] Multi-level wildcard (`a.>`), Phase 3
- [ ] Durable groups, once messages are stored (Phase 5)
- [ ] Slow-consumer policy exposed as config (`Drop` vs `Disconnect`)

---

## 10. Suggested order of work

1. **Stabilizing pass.** Update `main.go`, fix the port mismatch, make the CLI reader-goroutine based (pushes print as they arrive), fix `splitLine`, update the banner. Then drive it by hand with two terminals: `CHANNEL`, `SUB`, `PUB foo.ba*`, `DROP` while subscribed, `Ctrl-C` a subscriber.
2. **Cap the wire.** Max args, bulk size and line length (about 20 lines).
3. **Write `DESIGN.md`** recording the decisions in section 3 so Phase 4 doesn't quietly contradict them.
4. **Benchmark baseline.** One publisher, N subscribers, small payloads, messages per second. Acks will slow things down; you want the number from before.
5. **Settle the protocol items** in section 7, write `PROTOCOL.md` and the byte-exact conformance tests.
6. **Write the client library**, then move the CLI onto it, then tag v1.
7. **Phase 4: acks and in-flight tracking.** Each delivery gets a message id; each subscription keeps an in-flight table with a redelivery timeout; `ACK` / `NACK` clear or requeue; dead letters are rebuilt around the message, a reason and an attempt count. Groups make it pay off: a message in flight to a dead worker can go to another member. Works without storage because the in-flight table holds the message until acked.
8. **Phase 5: storage.** In-memory per-subject buffer behind a `Storage` interface first, disk log (segments, offset index, crash recovery) as a second implementation. Subscribers track offsets, giving replay and "messages published while nobody was listening".

Later phases (from the roadmap): multi-node with a static peer list, then polish (config, graceful shutdown, structured logging, metrics, auth, TLS, docs).

---

## 11. Verification status and file layout

- The refactor compiled, passed `go vet`, and passed the full suite under `-race`, including 30 repeated runs of `broker`, `node` and `repl`.
- It was tested against a **stub** `wire` package (the real `wire.go` was not available). The stub implemented `PushMessage`, `Reply.Args`, `IsProtocolError` and `WriteMessage`. Run `go vet ./... && go test -race ./...` against the real `wire` before trusting it.
- Tests added or rewritten: trie `Match` table, `DROP` behaviour (including nested subjects and freed sub ids), group fan-out to exactly one member, full-group rollback, `GET`, slow consumer, and a concurrent churn test (50 sessions subscribing and publishing while a goroutine repeatedly drops and re-creates the subject).

Files changed (mirroring the repo layout):

```
broker/broker.go           rewritten around explicit subjects
broker/subject_entry.go    new, replaces pattern_entry.go (delete the old file)
broker/subscription.go     Subject + Group fields
broker/group.go            RemoveSubscription returns bool, Len()
broker/session.go          dropSub
broker/broker_test.go      rewritten
data_structs/trie.go     Match(pattern) over concrete stored paths
data_structs/trie_test.go
grammar/grammar.go       UNSUB <sub_id>, SUB <subject>, GET <pattern>
model/model.go           Pattern -> Subject
repl/repl.go             CHANNEL, DROP, GET, PUB, SUB, UNSUB handlers
repl/repl_test.go
node/node_test.go
```
