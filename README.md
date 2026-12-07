# WhatsApp Reminder

![WhatsApp Reminder Preview](https://github.com/user-attachments/assets/023f9dc4-6014-4dc7-99fa-8aa38c740fd9)

Self-hosted WhatsApp message scheduler and recurring reminder app with a clean web dashboard.

## Features

### WhatsApp Session & Pairing

- Connect an account with a QR code or phone pairing code
- Persistent session storage with automatic reconnect
- View the active phone number and disconnect anytime

### Scheduled & Recurring Reminders

- Create cron-based recurring reminders with optional repeat limits
- Built-in toolbar for bold, italic, strikethrough, and monospace WhatsApp text formatting
- Send messages to contacts, groups, or yourself
- Toggle active status, edit schedules, reset with confirmation, or bulk clear

### Contact & Group Picker

- Browse and search synced WhatsApp contacts and groups from a modal picker
- Add or remove target phone numbers with format checks

### Interface & Localization

- Instant Light and Dark theme toggle
- English and Indonesian (`EN` / `ID`) language switch
- Responsive desktop and mobile views with search and sorting

### Account Security

- Admin login with bcrypt-hashed password
- Protected cookie sessions with login rate limiting

## Tech Stack

| Layer | Technology |
|---|---|
| Backend | Go, Chi |
| Database | SQLite |
| WhatsApp Integration | whatsmeow |
| Frontend | HTML, CSS, JavaScript |
| Testing | Go Test, Node.js, Playwright, Biome |

## Project Structure

```text
.
├── cmd/api/            # Application entrypoint & scheduler
├── internal/           # API handlers, SQLite store, and WhatsApp manager
├── scripts/genhash/    # Password hash generator CLI
├── web/                # Embedded web UI & frontend tests
├── Dockerfile
├── docker-compose.yml
└── Makefile
```

## Environment Variables

| Variable | Description |
|---|---|
| `ADMIN_USERNAME` | Admin login username |
| `ADMIN_PASSWORD_HASH` | Bcrypt hash from `go run ./scripts/genhash <password>` |
| `JWT_SECRET` | Session signing secret (32+ characters recommended) |
| `PORT` | HTTP server port (default `8080`) |
| `DB_PATH` | SQLite database file path (default `data/whatsapp-reminder.db`) |
| `TZ` | Scheduler timezone (`Asia/Jakarta` in Docker) |
| `WA_LOAD_ALL_CLIENTS` | Reconnect stored sessions on startup (`true`/`false`) |
| `WA_SEND_DELAY_MS` | Delay in ms between queued messages (default `2000`) |
| `LOG_LEVEL` | App log level (`DEBUG`, `INFO`, `WARN`, `ERROR`) |

See [`.env.example`](.env.example) for additional rate-limit, proxy, and timeout options.

## Getting Started

### Prerequisites

- [Docker Engine & Compose](https://docs.docker.com/) (recommended)
- Or [Go](https://go.dev/) (1.26+) with `gcc`, and [Node.js](https://nodejs.org/) (22+) for running from source and tests

### Docker Compose

1. Copy the environment file and generate a password hash:

```bash
cp .env.example .env
go run ./scripts/genhash "your-strong-password"
```

2. Set `ADMIN_USERNAME`, `ADMIN_PASSWORD_HASH`, and `JWT_SECRET` in `.env`.

3. Start the app:

```bash
docker compose up -d
```

4. Open `http://localhost:8080` and sign in.

### From Source

```bash
cp .env.example .env
go run ./cmd/api
```

Build a standalone binary:

```bash
make build
```

## Testing

```bash
make test-go
npm run test:unit
npm run test:e2e
npm run lint
make test
```
