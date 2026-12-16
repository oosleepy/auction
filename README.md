# Auction System

This is a Go learning project about auction state, concurrent bids, JWT authentication, WebSockets, Redis, and PostgreSQL. If you're reviewing it, the useful place to start is the API and the rules around an auction's lifetime.

The deployed site is available at [auction.shaarav.dev](https://auction.shaarav.dev).

## What it does

- Creates timed auctions and accepts bids.
- Shows the time remaining in the auction list and bid dialog.
- Sends accepted bid updates to connected WebSocket clients.
- Stores accounts and completed auction history in PostgreSQL, while Redis holds live auction state.
- Tests bid-state rules and request handling without requiring Redis or PostgreSQL to be running.

## Run with Docker

Copy the Docker environment template:

```sh
cp .env.docker.example .env.docker
```

Before you start, edit `.env.docker`:

- Set `POSTGRES_PASSWORD` to a private database password. Keep the password in `POSTGRES_URL` in sync, and URL-encode reserved characters there (`@` becomes `%40`).
- Generate a signing key with `openssl rand -hex 32` and paste it into `JWT_KEY`.

Start the services:

```sh
make up
```

Compose starts PostgreSQL and Redis, applies migrations, then starts the API. Open [http://localhost:8080](http://localhost:8080) to use it; run `make down` to stop the services.

PostgreSQL initializes `POSTGRES_USER`, `POSTGRES_PASSWORD`, and `POSTGRES_DB` only when its volume is empty. Changing those values later won't update credentials in an existing database. `make reset` recreates the database by deleting its volume and all stored data.

These PostgreSQL settings are service credentials for the app and migration job. An application account has its own username and password.

## Run locally

Start PostgreSQL and Redis separately, then create `.env`:

```sh
cp .env.example .env
openssl rand -hex 32
```

Set `POSTGRES_URL` and `REDIS_URL` to point to your local services, then put the generated value in `JWT_KEY`. Install Goose, load the environment, apply migrations, and start the API:

```sh
go install github.com/pressly/goose/v3/cmd/goose@v3.24.1
set -a
. ./.env
set +a
goose -dir migrations postgres "$POSTGRES_URL" up
go run .
```

## Tests and checks

The unit tests need no external services:

```sh
make test
make test-race
make build
```

On pushes and pull requests, GitHub Actions runs the race-enabled Go tests, `go vet`, a build, and a JavaScript syntax check.

## API

| Route | Auth | Description |
|---|---|---|
| `POST /register` | No | Create an application account |
| `POST /login` | No | Sign in and receive a JWT |
| `POST /setbid` | Yes | Create or replace a named auction |
| `POST /bid` | Yes | Place a higher bid |
| `GET /getbid?name=...` | No | Read the current bid and `ends_at` deadline (Unix milliseconds) |
| `GET /ws?name=...` | No | Receive live bid updates |
| `GET /listactive` | No | List active auction names |
| `GET /listhistory` | No | List completed auctions |
| `GET /mybid` | Yes | Read the signed-in user's total winning bid amount |

## Current scope

Redis stores auction deadlines, and the UI and bid handler use them. The expiry timer runs in the API process and doesn't resume after an API restart. Auction locks also live in the process, so this project is intended to run as one API instance while learning these concepts.
