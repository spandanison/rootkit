# RootKit

RootKit is a self-hosted, multi-agent offensive security platform. A planner explores a target, workers run real tools, and every finding stays bound to the assets and HTTP traffic that prove it.

## Quick start

```bash
git clone https://github.com/spandanison/rootkit.git
cd rootkit
cp .env.example .env
docker compose build rootkit rootkit-runner
docker compose --profile build-only build rootkit-worker rootkit-egress-proxy
docker compose up -d
```

Open the panel at http://localhost:8787. The first boot prints a setup token. Get it with:

```bash
docker compose logs rootkit | grep "Setup token"
```

## Installation

See INSTALL.md for the full install guide, including native (non-Docker) setup and external PostgreSQL.

## Configuration

Copy .env.example to .env and set at least:

- POSTGRES_PASSWORD
- ROOTKIT_RUNNER_TOKEN

Optional LLM keys and other settings are documented in .env.example.

## Build from source

```bash
cd rootkit
CGO_ENABLED=0 go build -tags embedui -o rootkit ./cmd/rootkit
cd web && npm ci && npm run build:static && cd ..
```

## License

See LICENSE.