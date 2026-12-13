# Auction System

A Go learning project for auction state, concurrent bids, JWT authentication, WebSockets, Redis, and PostgreSQL.

## Features

- Create timed auctions and place bids.
- Show the remaining time in the auction list and bid dialog.
- Send accepted bid updates to connected WebSocket clients.
- Store accounts and completed auction history in PostgreSQL; keep live auction state in Redis.
- Exercise bid-state rules and request handling with tests that do not require running Redis or PostgreSQL.

## Run with Docker

```sh
cp .env.docker.example .env.docker
```

Edit `.env.docker` before starting:

- Set `POSTGRES_PASSWORD` to a private database password and keep the password in `POSTGRES_URL` in sync. URL-encode reserved characters there (`@` becomes `%40`).
- Generate a signing key with `openssl rand -hex 32` and paste it into `JWT_KEY`.

Then run:

```sh
make up
```

Compose starts PostgreSQL and Redis, applies migrations, then starts the API. Open [http://localhost:8080](http://localhost:8080). Stop the services with `make down`.

`POSTGRES_USER`, `POSTGRES_PASSWORD`, and `POSTGRES_DB` initialize the database only when its volume is empty. Changing them later does not change the credentials in an existing database. `make reset` recreates the database by deleting its volume and all stored data.

The PostgreSQL settings are service credentials for the app and migration job. They are separate from the username and password used to create an application account.

## Run locally

Start PostgreSQL and Redis separately, then configure `.env`:

```sh
cp .env.example .env
openssl rand -hex 32
```

Set `POSTGRES_URL` and `REDIS_URL` to your local services, and paste the generated value into `JWT_KEY`. Apply migrations with Goose, then start the API:

```sh
go install github.com/pressly/goose/v3/cmd/goose@v3.24.1
set -a
. ./.env
set +a
goose -dir migrations postgres "$POSTGRES_URL" up
go run .
```

## Tests and checks

The unit tests run without external services:

```sh
make test
make test-race
make build
```

GitHub Actions runs the race-enabled Go tests, `go vet`, a build, and a JavaScript syntax check on pushes and pull requests.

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
| `GET /mybid` | Yes | Read the signed-in user’s total winning bid amount |

## Current scope

Auction deadlines are stored in Redis and used by the UI and bid handler. The expiry timer itself runs in the API process and is not restored after an API restart. Auction locks are also process-local, so this project is intended to run as one API instance while learning these concepts.
