<div align="center">

# Lentera

**A private coding school for one learner.**
Lessons, quizzes and code challenges that run in a real sandbox, with an AI tutor and adaptive practice. All in one Go binary.

[![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![Laravel for Go](https://img.shields.io/badge/Laravel%20for%20Go-v0.7.0-FF2D20?logo=laravel&logoColor=white)](https://go.laravel.com)
[![Svelte](https://img.shields.io/badge/Svelte-5-FF3E00?logo=svelte&logoColor=white)](https://svelte.dev)
[![Tailwind CSS](https://img.shields.io/badge/Tailwind%20CSS-v4-06B6D4?logo=tailwindcss&logoColor=white)](https://tailwindcss.com)
[![SQLite](https://img.shields.io/badge/SQLite-003B57?logo=sqlite&logoColor=white)](docs/database.md)
[![Docker](https://img.shields.io/badge/Sandbox-Docker-2496ED?logo=docker&logoColor=white)](runner-image/README.md)

[Quick start](#quick-start) · [Commands](#commands) · [Deploy](deploy/README.md) · [Architecture](docs/architecture.md)

</div>

> [!IMPORTANT]
> **Source code only.** The course content is private and is not in git. It lives in the ignored `materials/` folder on the owner's computer. Tests use an original sample course in `tests/fixtures/content`.

## What it does

| Feature | What you get |
| :--- | :--- |
| **Courses and paths** | Reading lessons, videos, quizzes and code challenges, grouped in learning paths. |
| **Real code checks** | Python, Go, TypeScript, JavaScript, C, SQL and CLI lessons run in a Docker sandbox with no network. |
| **AI tutor** | It knows the course, the chapter and the lesson you are on. It gives hints first and the solution only after you try. |
| **Adaptive practice** | An Elo rating for each concept picks the next problem. FSRS schedules the reviews. A new problem must pass a sandbox check before you see it. |
| **Progress** | XP, a daily goal, a streak and a skills map. |
| **Learner CLI** | It runs the checks of a project lesson on your computer and sends the result to the app. |
| **One binary** | `go build` embeds the backend and the frontend. It also runs offline on a laptop. |

## How it works

```mermaid
flowchart LR
    browser([Browser<br/>Svelte 5 + Inertia]) --> app[Lentera binary<br/>Laravel for Go]
    app --> db[(SQLite)]
    app --> content[/"materials/lms-data"/]
    app -->|jobs| worker[Queue worker]
    worker -->|docker exec| sandbox[[Code sandbox<br/>no network]]
    app -->|stream| llm((LLM API))
```

Read [docs/architecture.md](docs/architecture.md) for the parts, the flows and the edge cases.

## Quick start

You need **Go 1.27+**, **Node.js 22.18+ or 24.11+** and **Docker** (for the code checks).

```bash
git clone https://github.com/underworld14/lentera.git
cd lentera
npm install
cp .env.example .env
go run . key:generate
go run . migrate --seed
npm run image
npm run dev
```

Open http://localhost:8000 and log in as `test@example.com` with the password `password`.

- **No `materials/` folder?** Set `CONTENT_DIR=tests/fixtures/content` in `.env` to use the sample course. Then build the image with `runner-image/build.sh`, without the helpers folder.
- **Tutor and practice generator:** set `LLM_API_KEY` and `LLM_MODEL` in `.env`. The default `LLM_BASE_URL` is OpenRouter.

The full steps are in the [installation guide](docs/installation.md).

## Commands

| Command | What it does |
| :--- | :--- |
| `npm run dev` | Starts the Go server (with reload), the queue worker and the Vite dev server |
| `npm run build` | Builds the frontend into `public/build` |
| `npm run check` | Runs `svelte-check` and the Prettier check |
| `npm run check:fix` | Formats the frontend with Prettier |
| `npm run image` | Builds the sandbox image with the course helpers from `materials/` |
| `npm run test:docker` | Runs the Docker sandbox tests of `runner` and `practice` |
| `npm run bundle` | Builds `dist/lentera-bundle.tar.gz` for the VM (`GOARCH=arm64` for ARM) |
| `go test ./...` | Runs the Go tests |
| `go vet ./...` | Vets the Go code |
| `go run . <command>` | Runs an app command, such as `migrate`, `content:check` or `content:verify` |

<details>
<summary>More commands</summary>

| Command | What it does |
| :--- | :--- |
| `npm run build:ssr` | Builds the frontend and the SSR bundle in `bootstrap/ssr` |
| `npm run types:check` | Runs `svelte-check` only |
| `go run . route:list` | Lists the routes |
| `go run . sandbox:restart` | Starts a new sandbox container, for example after `npm run image` |
| `go run . content:verify --course <slug>` | Runs the reference solutions of a course in the sandbox |
| `go run . content:verify --starters` | Reports starter code that passes the tests (a weak test) |

</details>

## Testing

```bash
go vet ./...
go test ./...
npm run check
npm run test:docker    # needs Docker and the sandbox image
```

The feature tests use the database in `DATABASE_URL`. They make a separate test database and do not touch your data.

## Deploy

| Where | Guide |
| :--- | :--- |
| A Linux VM with HTTPS | [deploy/README.md](deploy/README.md): one bundle, systemd, Caddy and daily backups |
| A laptop with no internet | [docs/laptop-mode.md](docs/laptop-mode.md) |

<details>
<summary>Build the binary by hand</summary>

`main.go` embeds `public/`, so build the frontend first:

```bash
npm run build
CGO_ENABLED=0 go build -ldflags="-s -w" -o lentera .
```

For a Linux server, add `GOOS=linux GOARCH=amd64` (or `arm64`) before `go build`.

</details>

## Project structure

<details>
<summary>Show the folders</summary>

```text
├── main.go                 # Embeds public/ and starts the app
├── bootstrap/              # Options: routes, middleware, drivers, shared props, assets
├── checkspec/              # Check types of the CLI lessons (shared with the CLI)
├── cli/                    # The learner CLI (go install ./cli/cmd/lentera)
├── commands/               # Console commands and scheduled tasks
├── content/                # Loads and checks the course content
├── database/               # Migrations, schema, factories and seeders
├── deploy/                 # systemd units, Caddyfile and the VM guide
├── docs/                   # Architecture, content schema, design and guides
├── handlers/               # HTTP and Inertia handlers
├── jobs/  events/  listeners/
├── models/                 # Models
├── practice/               # Adaptive practice: Elo, FSRS, problem bank, generator
├── render/                 # Lesson Markdown to safe HTML
├── resources/js/           # Svelte pages, layouts and shadcn-svelte components
├── routes/                 # Web, API and channel routes
├── runner/                 # The code sandbox: docker exec, limits, verify
├── runner-image/           # The sandbox image (Dockerfile and build.sh)
├── scripts/                # bundle.sh and offline-deps.sh
├── services/               # Application services
├── tests/                  # Feature tests and the sample course
├── tutor/                  # The AI tutor client
└── usecases/               # Business logic
```

</details>

## Docs

| Read this | For |
| :--- | :--- |
| [AGENTS.md](AGENTS.md) | Rules for coding agents, the ticket workflow and cloud sessions |
| [docs/architecture.md](docs/architecture.md) | Parts, stack, flows and edge cases |
| [docs/content-schema.md](docs/content-schema.md) | The content format (`lms-data`) and authored courses |
| [docs/practice.md](docs/practice.md) | The adaptive practice |
| [docs/design/README.md](docs/design/README.md) | UI design: screens, tokens and the screen-to-page map |
| [runner-image/README.md](runner-image/README.md) | The sandbox image |
## Credits

- Starts from the [Laravel Go Svelte starter](https://github.com/underworld14/laravel-go-svelte), based on [laravel-go-react-starter-kit](https://github.com/rahmatrdn/laravel-go-react-starter-kit) by [rahmatrdn](https://github.com/rahmatrdn).
- Built on [Laravel for Go](https://go.laravel.com) and [shadcn-svelte](https://shadcn-svelte.com).
- The code is under the [MIT license](LICENSE.md). The course content is not part of this repo.
