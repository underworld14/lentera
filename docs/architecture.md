# Architecture

Lentera is one Laravel for Go binary with Svelte pages, SQLite and one always-on Docker sandbox. It has one admin (the owner) and the students that the admin adds.

The full blueprint with diagrams is https://claude.ai/artifact/NdrR1XWSKdX9Aon9tnDpYU. The UI design source is the canvas at https://claude.ai/artifact/Wnx3a943Gt7vDA7o3JvzP8 (light and dark; a copy is in `docs/design/`). There is no Figma file.

## Parts

| Part | Job |
|---|---|
| Svelte UI | Inertia pages. Run results and tutor answers come back as server-sent events (`web.StreamEvents`). |
| App server | The Go binary. Routes, login, progress, job dispatch. It embeds the built assets. |
| Runner worker | The same binary with `queue:work --sleep 1`, concurrency 1. The worker checks for a new job every second (the default of 3 s added up to 3 s to every run). Each job runs in the sandbox with `docker exec`. All students share this one queue: measure the wait with `sandbox:load` (see Users and roles). |
| Code sandbox | One always-on container for all languages. No network. A fresh folder and a kill timeout for each run. The HTTP clients lessons (`run.network`) use a second sandbox whose only way out is an allowlist proxy (LEN-071). |
| Practice engine | Picks the next problem from the Elo rating of each concept. FSRS schedules reviews. |
| AI tutor | Agents of Laravel AI (`go.laravel.com/ai`) on an OpenAI-compatible provider (OpenRouter). Hints, explanations and problem drafts. No tool calling. |
| Learner CLI | Runs the checks of a project lesson on the laptop and posts the result with a token. |

## Stack

| Frontend | Version | Job |
|---|---|---|
| `svelte` | 5.60 | Page components |
| `@inertiajs/svelte` | 3.11 | Server-driven pages, no client router |
| `shadcn-svelte` + `bits-ui` | 1.8 + 2.24 | Components copied into the repo |
| `tailwindcss` | 4.3 | Tokens and styles |
| `vite` | 8.4 | Build, embedded into the binary |
| `@codemirror/view` + `lang-*` | 6.44 | Editor for Python, Go, JS/TS, SQL, C |
| `marked` + `dompurify` | 18.4 + 3.5 | Render tutor Markdown safely |
| `layerchart` | 2.16 | Study activity chart |
| `@fontsource-variable/geist` + `geist-mono` | 5.3 | Self-hosted fonts |

| Backend and CLI | Version | Job |
|---|---|---|
| `go.laravel.com` | v0.7.0 | Routes, ORM, queue, auth, SSE, rate limits, AI agents. Pre-1.0: upgrade only with tests. |
| `modernc.org/sqlite` | v1.62 | Pure-Go SQLite, no CGO |
| `github.com/yuin/goldmark` | v1.8.7 | Lesson Markdown to HTML on the server |
| `github.com/alecthomas/chroma/v2` | v2.27 | Code highlighting |
| `github.com/open-spaced-repetition/go-fsrs/v4` | v4.0 | Review schedule |
| `os/exec` + `docker` CLI | stdlib | `docker exec` into the sandbox |
| `github.com/spf13/cobra` | v1.10 | Learner CLI commands |

Do not add: a client router, a Docker SDK, or another LLM client or agent framework. Ask the owner first if a ticket seems to need one.

## Code layout

The repo root is the Laravel for Go app (see `AGENTS.md` for the framework folders). New domain packages go at the root, next to `handlers/`:

```
content/       lms-data loader (CONTENT_DIR)            LEN-010
render/        goldmark + chroma                        LEN-011
runner/        sandbox container and docker exec        LEN-021, LEN-022
tutor/         LLM_* settings as Laravel AI agents      LEN-030, LEN-122
practice/      Elo, FSRS, problem bank, generator       LEN-053 to LEN-059
gocomplete/    names for the Go editor, from go/types   LEN-131
checkspec/     shared check types (own Go module)       LEN-040
cli/           learner CLI (own Go module)              LEN-042
runner-image/  Dockerfile for the sandbox               LEN-020
deploy/        systemd units, backup script            LEN-061
tests/fixtures/content/   sample course for tests
```

`go.work` joins the root module, `checkspec` and `cli`, so the app and the CLI use the same check types.

## Submit flow

1. The UI sends `POST /runs` with the code and the lesson id.
2. The app saves a run with status `queued` and dispatches `RunChallenge`. It returns 202 and the run id.
3. The UI opens the SSE stream for the run.
4. The worker runs `docker exec` in `/work/<run-id>`. It saves the result and gives XP on the first pass only.
5. The stream sends `passed` or `failed`.

Sandbox limits: `--network none` (the network sandbox: an internal network and the allowlist proxy), `--memory 1024m`, `--pids-limit 256`, `--read-only` with tmpfs. Each run: non-root user, `timeout -s KILL 10s`, `prlimit`, 64 KB output cap (head and tail), setup output only on a setup error, kill the process group, delete the folder. Job options: 2 tries, 90 s timeout.

## Go autocomplete

1. The editor sends `POST /code-names` with the open file, the other Go files and the cursor.
2. `gocomplete` type-checks the files in the web server and returns the names at the cursor. The code can have errors. It does not run the code.
3. For a package that the file does not import, the answer has the import. The editor adds it with the name.

`gocomplete/types.zip` holds the exported API of the standard library, Laravel for Go and Eino (about 4 MB, in the binary). After a new Go version or module version in `runner-image/`, run `go generate ./gocomplete`.

The colors of the code are the same in the editor and in the lesson text: `code-colors.ts` colors the lesson blocks again with the editor's languages. A language that the editor does not know keeps the server colors.

## Users and roles

| Role | Can |
|---|---|
| Admin | Everything a student can, plus `/admin/students`: add a student, reset a password, disable, enable, delete, and see one student's progress. The first user who signs up is the admin. The migration of LEN-085 made the users that existed then admins. |
| Student | Study, practice, the tutor and the CLI. Sees only their own data. |

- `users` has `is_admin`, `must_change_password`, `disabled_at` and `last_active_at`.
- The admin types a temporary password for a new student, or lets the page make one. The page shows it once; the server does not keep it in plain text or flash it. At the first sign-in the student must set a new password at `/password/new` before any other page (`access.PasswordChanged`). JSON routes answer 403 until then.
- A disabled student cannot sign in. `access.Active` signs out an open session at the next request (JSON routes get 401), and the CLI API answers 401 for their tokens.
- `access.Active` also writes `last_active_at`, at most once every 5 minutes.
- The admin cannot disable, reset or delete their own account or another admin on the Students page (403).
- Every user table has `user_id` with `ON DELETE CASCADE`. `practice_problems` is a shared bank: a problem that one student generates is there for all. A student's flag (`practice_flags`) hides the problem from that student only; an admin's flag sets `flagged_at` and takes it out for everyone. Ratings, attempts, reviews, runs, progress, XP, CLI tokens, generations and tutor usage are per user. `tests/feature/isolation_test.go` checks this.
- The tutor keeps one chat per student and lesson. `tutor_chats` links the user and the lesson to a conversation of Laravel AI (`agent_conversations`, `agent_conversation_messages`). Those two tables have no foreign key to `users`, so `models.DeleteTutorChats` deletes them with the student. The model gets the last 10 messages. The lesson text, code and test output go in the instructions and are not saved.
- The tutor rate limits and the monthly token cap (`LLM_MONTHLY_TOKEN_CAP`) are per user. With N students the provider bill can be up to N times the cap.
- All students share one queue and one worker (concurrency 1): runs, formats and problem generation (an LLM call of up to 5 minutes) wait behind each other. `laravel sandbox:load --students 3` (and `--students 5`) queues that many runs at the same time, with a running worker and Docker and no active student, prints the queue wait of each run and deletes the runs. If a run waits more than 10 s, the owner decides on a change (more worker concurrency, a second sandbox, or a separate queue for generation). Measured on 2026-12-14 with `--sleep 3`: the longest wait was 3.9 s (Python) and 4.3 s (Go) with 5 students. Most of it was the worker poll interval; each extra student added about 0.3 s.

## Adaptive practice

1. The LLM drafts one JSON answer: statement, reference solution, tests.
2. The server validates the JSON against a schema. It asks again one time if the JSON is broken.
3. The sandbox checks the draft: the reference passes, and at least 3 mutants fail. Only this check marks a problem as verified. The model's own claim does not count.
4. Verified problems go to the bank. The bank starts with Exercism problem specifications (MIT). See `docs/practice.md`.
5. The picker targets about 70% expected success from the Elo rating of the concept.
6. The first attempt of the day changes the rating. FSRS sets the next review. Max 20 reviews per day.

## Edge cases

| Case | Handling |
|---|---|
| Infinite loop | Kill at the timeout. Show "Time limit". The Stop button marks the run as stopped. The worker cancels it in 250 ms or less and keeps no result. |
| Fork bomb or memory blow-up | `--pids-limit` and `--memory`. Exit 137 shows "Memory limit". `lentera-run` also gives 137 when a failed run raised the `oom_kill` count of the container (a child such as the `go test` binary). Node stops at its own V8 heap limit; its "JavaScript heap out of memory" message also shows "Memory limit". |
| Go code that makes the type check of the autocomplete explode | One check at a time. `MemoryMax` in `lentera.service` ends the web server and systemd starts it again. The editor falls back to the names in the file. |
| Huge output | Keep the first 32 KB and the last 32 KB, with a cut mark between them. The error at the end stays. |
| Sandbox container dies | The worker restarts it and retries the job one time. Restart it daily. |
| Web and worker write SQLite at once | WAL and `busy_timeout` in the connection `Init` list. |
| Lesson needs internet | Mark it "needs internet". Send it to the CLI path. |
| Percent-encoded asset paths | Decode before the file read. |
| Same course in many paths | Key progress on the lesson id. |
| No internet (offline study) | Tutor shows "Offline". Practice uses the pre-generated stock. |
| Student closes the page during an answer | The server finishes the answer, saves it and counts its tokens. |
| Two tabs ask in the same lesson | `tutor_chats.answering_since` lets one answer through. The other tab gets "The tutor is still answering." After 2 minutes the mark does not count, so a restart cannot block a chat. |
| LLM key | Server env only. Never in Inertia props. |
| Cost | `rate.Attempt` per user and a monthly token cap. |
| Script in a model answer | `marked`, then `dompurify`. |
| Streak at midnight | Count days in `Asia/Jakarta`. |
| Strangers find the site | Sign-up closes after the first user, who becomes the admin. Only the admin adds students. Login on every route. |
| A student leaves | The admin disables the account (sessions end, CLI tokens stop) or deletes it (the student's rows go by cascade, the tutor chats by `models.DeleteTutorChats`). |
| Stolen CLI token | Store a SHA-256 hash. Revoke in Settings. |

## Private material

`materials/` holds the private course capture and 9 GB of videos. It is never committed or published. Videos also live in a private Google Drive folder. `video-map.json` (not committed) maps a video file name to its Drive file id.
