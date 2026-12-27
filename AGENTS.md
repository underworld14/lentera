# Lentera

Lentera is a private coding-course platform for one admin (the owner) and the students that the admin adds. It is a full-stack Laravel for Go application with an Inertia + Svelte 5 + TypeScript + shadcn-svelte + Tailwind CSS v4 frontend. `go build` makes one binary that holds the backend and the built frontend.

## Tickets (source of truth)

All work is tracked on the **Lentera tickets** artifact: https://claude.ai/artifact/99Sjy6DqXBuQDZTCUyU8c7 (slug `41f6ec3b-38e2-4a3a-abe6-b7db4c825348`). Read and write it with the artifact database tools (`db_query`, `db_list`, `db_write`). Collections: `tickets/<KEY>` (for example `tickets/LEN-010`) and `epics/<KEY>`.

1. Before you start, read the ticket. Do only work that has a ticket. If there is none, create one with status `backlog` and ask the owner.
2. When you start, set `status` to `in_progress` and `assignee` to your session name.
3. Work only to the `acceptance` list. Do not change `points`.
4. When the acceptance list is met and the tests pass, set `status` to `review`. Add to `notes`: what changed, the commit hash, and the test command with its result.
5. Only the owner sets `done`.
6. If you cannot continue, set `status` to `blocked` and write the reason in `notes`.
7. Every write needs `ifVersion` from your latest read of that ticket.

Progress is the points of `done` tickets divided by the points of all tickets. Points use 1, 2, 3, 5, 8, 13.

Each ticket has `runsIn`: `cloud` (the repo is enough), `local` (needs Docker, `materials/` or API keys on the owner's machine) or `owner` (an owner decision).

## Cloud agents

A cloud session has only this repo. It has no `materials/`, no Docker sandbox and no API keys.

1. Take only tickets with `runsIn: cloud` whose `depends` are `done` or `review`.
2. If the artifact database tools are not available, work only on the ticket text that the owner gives you.
3. Without the database tools, put the ticket change in the PR body under `## Ticket update` (key, new status, notes). The owner applies it to the board.
4. Use one branch and one PR per ticket. Name the branch `len-<number>-<short-slug>`. Put the ticket key in the PR title.
5. Set `CONTENT_DIR=tests/fixtures/content` in `.env`. Never add real course text to the repo.
6. Code that needs the sandbox gets an interface and a fake in tests. The real sandbox check is a separate `local` ticket.
7. Before you open the PR, run `go vet ./...`, `go test ./...` and `npm run check`. Write the results in the PR body.
8. If a ticket needs a decision that the docs do not answer, stop and ask in the PR. Do not guess.

Read `docs/architecture.md` for the parts, flows and edge cases, `docs/content-schema.md` for the content format, and `docs/design/README.md` before you build any page.

## Course materials

`materials/` holds the private course content (`lms-data`, videos, toolchains). Git, Go (`ignore ./materials` in `go.mod`), Air and Vite ignore it. Never commit or publish anything from it. The app reads it through `CONTENT_DIR` and `MEDIA_DIR` in `.env`. Tests use the original sample course in `tests/fixtures/content`. The build blueprint is https://claude.ai/artifact/NdrR1XWSKdX9Aon9tnDpYU.

**This repo is public. The course content is private.** Never put lesson text, exercises, solutions, tickets or design screens with lesson text in git, in an image or in a CI log. The private docs are in `materials/internal-docs/`: `content-origin.md` (how to name the courses), `tickets.md` (an old ticket snapshot) and `design/` (the screens). The HTTP clients lessons call our mock API at `api.lentera.test` (LEN-084).

## Project Layout

- `main.go` — Embeds `public/` (with the Vite build in `public/build`) and passes it to `bootstrap.Options`.
- `bootstrap/app.go` — Application options (`bootstrap.Options(public)`), routes, middleware, database drivers (SQLite and PostgreSQL), migrations, seeders, commands, schedule, listeners, jobs, and services.
- `bootstrap/assets.go` — Serves the embedded `public/` files when they are not on disk.
- `routes/` — Route definitions (`web.go`, `api.go`, `channels.go`).
- `handlers/` — Request handler packages organized by resource.
- `models/` — Database models (and `CurrentUser`).
- `services/` — Application services built in `services.New` and accessed via `services.From(ctx)`.
- `commands/` — Console commands and scheduled tasks.
- `jobs/` — Queued jobs.
- `events/` & `listeners/` — Application events and listeners.
- `database/` — Migrations, seeders, and factories.
- `gocomplete/` — Names for the Go editor. `go generate ./gocomplete` makes its type data again after a new Go or module version in `runner-image/`.
- `resources/js/pages/` — Inertia Svelte page components (`.svelte`).
- `resources/js/components/ui/` — shadcn-svelte components.
- `usecases/` and `repositories/sql/` — Business logic and SQL queries used by the handlers.
- `tests/feature/` — Feature and direct component tests using `tests.New(t)`.

## Commands

- Run tests: `go test ./...` (filter by name, e.g. `go test ./tests/feature -run Posts`). Tests use `DATABASE_URL` from `.env`.
- Run app commands: `laravel <command>` (e.g. `laravel route:list`, `laravel list`, `laravel migrate`), or `go run . <command>` if the `laravel` CLI is not installed
- Vet Go: `go vet ./...`
- Format Go: `gofmt -w .`
- Typecheck frontend: `npm run types:check` (svelte-check)
- Check/format frontend: `npm run check` / `npm run check:fix` (svelte-check + Prettier)
- Build frontend assets: `npm run build`
- Build the single binary: `npm run build && CGO_ENABLED=0 go build -o app .`
- Build the sandbox image: `npm run image` (needs `materials/`)
- Run the Docker sandbox tests: `npm run test:docker`
- Build the VM bundle: `npm run bundle` (`GOARCH=arm64` for an ARM server)

## Conventions

- Check the installed framework docs first. Never guess Laravel for Go APIs from Laravel PHP or other Go frameworks—use the `writing-laravel-go-apps` skill to locate and read the exact Markdown docs for the installed `go.laravel.com` version.
- Check sibling files before adding new code and match the application's existing patterns. Be disciplined about creating new folders—organize cleanly by domain, keep a model's authorization policy alongside the model (or in `policies/` if the project uses one), and group small sets of events or listeners together rather than splitting every type into its own file.
- Keep handlers lean and resource-oriented, using standard CRUD actions (`Index`, `Show`, `Create`, `Store`, `Edit`, `Update`, `Destroy`). When an operation doesn't fit those verbs, create a focused sub-resource handler package rather than adding custom verb functions to an existing resource.
- Write expressive, direct, idiomatic Go. Favor clear domain names, short cohesive functions, and shallow structure over layers of indirection (no speculative repositories or abstract wrappers). Use comments sparingly—only for a non-obvious *why*, never to narrate what the code does.
- Every query, job and command that reads or writes user data filters by one user: `models.CurrentUser(r).ID` in handlers, the run's or attempt's `UserID` in jobs, and `--user` (default: the first admin) in commands. `practice_problems` is the only shared bank. Add an isolation test to `tests/feature/isolation_test.go` for each new user table or route.
- Keep tests straightforward and focused on app behavior. Write HTTP feature tests (`client.Get`, `client.Post`, etc.) with subsystem fakes (`queuetest.New`, `mailtest.New`, etc.), and test jobs, listeners, and scheduled logic directly in their own test files. Verify changes with real tests rather than throwaway scripts, and do not test framework behavior itself.

## Skills

Load the relevant skill under `.agents/skills/` when working on these areas:

- `writing-laravel-go-apps` — Locating version-matched framework docs, application structure, resource handlers, action functions, and Go style.
- `database-and-models` — Models, queries, relationships, forward-only migrations, schema builder, and factories.
- `validation-and-input` — Typed request bodies (`r.Validate`), query structs (`r.Query`), `validation.For` rules, and custom rules.
- `ai-sdk` — AI agents, tools, structured output, streaming, conversations, embeddings, and AI fakes.
- `auth-and-authorization` — Session/request authentication, `models.CurrentUser`, `auth.Ability` policies, and permission checks.
- `queues-and-workflows` — Queued jobs, durable workflows, events, listeners, and scheduled tasks.
- `testing-laravel-go-apps` — Writing feature tests, database/factory/seeder setup, faking subsystems, and testing jobs and scheduled code directly.
- `inertia-frontend` — Building Inertia v3 + Svelte 5 + TypeScript pages, forms, page titles, shared props, shadcn-svelte components, and Vite assets.
- `upgrading-laravel-go` — Upgrading `go.laravel.com` to a newer release, migrating breaking changes, and verifying the app.
- `svelte-core-bestpractices` — Svelte 5 reactivity, runes, events, and styling rules. Load it before you write or change a `.svelte` file.
- `svelte-code-writer` — Svelte 5 docs lookup and the autofixer through `npx @sveltejs/mcp`. Run the autofixer on each `.svelte` file that you change.
- `shadcn-svelte` — Adding, composing, and styling shadcn-svelte components. Use the aliases in `components.json` (`@/components/ui/...`), not `$lib`.
