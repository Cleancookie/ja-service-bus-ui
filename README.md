# ja-service-bus-ui

A fast desktop browser for Azure Service Bus queues, topics and subscriptions.
Built with [Wails](https://wails.io) (Go + Svelte 5).

## Why not the REST API

The original plan was to drive everything through the Service Bus HTTP API. It
is too weak for the job: over HTTP you can only peek-lock from the *head* of an
entity, there is no browse by sequence number, and no way to look at a message
without taking a lock on it.

This app uses the **AMQP data plane** (`azservicebus`) for messages and the
**management REST API** (`azservicebus/admin`, wrapped by the same SDK) for
listing entities and reading counts. That buys true non-destructive browsing,
dead-letter access, scheduled-message visibility and the full settlement set.

## What it does

**Browsing** — peek messages without locking or removing them, paged by
sequence number. Safe against a live subscription. Client-side filter across
the loaded page (body, properties, IDs, dead-letter reason).

**Inspecting** — every message shows four views:

| Tab | Contents |
| --- | --- |
| Body | Payload, with JSON pretty-printed server-side; base64 for non-UTF-8 |
| Properties | Application properties — the publisher's custom key/values, with JSON types shown |
| Broker | Sequence number, delivery count, session/partition key, lock expiry, TTL, dead-letter provenance |
| Raw | The whole message as JSON |

**Mutating** — delete, dead-letter, abandon, defer, renew lock, resubmit
(replay), and purge. Destructive actions require confirmation; purge requires
typing the entity name.

**Sending** — compose a message with a typed application-property editor,
content type, subject, session and partition key, optional scheduled enqueue
time, and a batch count. Built-in templates cover a well-formed JSON event, a
deliberately malformed poison message, one carrying filter-matchable routing
properties, and plain text. Save your own templates for reuse.

**Filters** — view the SQL and correlation rules on a subscription, which is
usually the answer to "why didn't my message arrive".

## Two things worth understanding

**Peeked messages cannot be settled.** AMQP lock tokens are only valid on the
link that issued them, and a peek issues none. To delete or dead-letter a
specific message the app receives it under PeekLock on a receiver it keeps
open. This is a protocol constraint, not a design choice.

**Reaching a message costs delivery counts.** Service Bus has no "delete
message N" call. Finding a specific message means receiving the ones ahead of
it and abandoning them, which increments *their* delivery count — and a message
that hits the entity's max delivery count gets dead-lettered by the broker. The
app reports how many messages it had to abandon after every targeted operation,
and the scan limit bounds how deep it will dig.

## Requirements

- A Service Bus **connection string**. A `Manage` policy is needed to list
  entities; `Listen` alone browses messages but cannot enumerate the namespace.

```bash
az servicebus namespace authorization-rule keys list \
  --resource-group <rg> --namespace-name <namespace> \
  --name RootManageSharedAccessKey --query primaryConnectionString -o tsv
```

Connection strings are stored in the OS keyring (Windows Credential Manager,
macOS Keychain, Linux Secret Service). Where no keyring exists — headless Linux,
WSL — the app says so and will only fall back to a plaintext file with explicit
consent.

## Install / update

1. Download `ja-service-bus-ui.exe` from the [latest GitHub release](https://github.com/Cleancookie/ja-service-bus-ui/releases/latest).
2. Run it from a user-writable folder such as `%LOCALAPPDATA%\Programs\ja-service-bus-ui`,
   not Program Files: the app replaces its own exe when it updates.
3. The exe is unsigned, so SmartScreen warns on first run: **More info -> Run anyway**.

Updates are in-app. The app checks for a newer release on launch, offers a
Download, then Restart. The download is verified against the release's `SHA256SUMS`.

Releasing: from a clean `main`, run `make release` (or `V=v1.2.3 make release`).
It tags, pushes, and the `release` workflow builds and publishes the exe.

## Building

```bash
# Windows executable (cross-compiles cleanly from Linux/macOS)
wails build -platform windows/amd64      # -> build/bin/ja-service-bus-ui.exe

# Native build / hot-reload dev server
wails dev
```

Linux builds additionally need:

```bash
sudo apt install libgtk-3-dev libwebkit2gtk-4.0-dev
```

## Testing

```bash
go test ./...          # unit tests, no credentials needed
npm --prefix frontend run check
```

Against a real namespace — copy `.env.example` to `.env` and fill in the
connection string:

```bash
cp .env.example .env
$EDITOR .env

# read-only: connect, list, peek twice, check peek is non-destructive
go run ./cmd/smoke -topic <topic>

# adds: send a message, find it, delete it, confirm it is gone
go run ./cmd/smoke -topic <topic> -write
```

`.env` is gitignored. The connection string is read from the environment or
that file, never from a flag, so it stays out of shell history and process
listings. An exported `ASB_CONNECTION_STRING` takes precedence over the file.

## Layout

```
main.go                 Wails bootstrap and window options
app.go                  Bound methods — thin adapter over internal/
internal/sb/            Service Bus: connection, entities, messages, operations
internal/config/        Connection profiles and message templates
cmd/smoke/              Integration check against a real namespace
frontend/src/           Svelte 5 UI
```
