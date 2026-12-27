# Runner image

The image of the one always-on code sandbox (LEN-020). It has:

- Python 3.14 with pytest and pytest-asyncio
- a small Pyodide stand-in: `pyodide.http` (`pyfetch`) and `lentera-python`
- Go 1.27 with a ready build cache
- the modules of the Laravel for Go and Eino lessons, compiled (`gomod/`, LEN-075)
- Node 24 with tsx and tsc
- gcc with munit (`/usr/local/include/munit.h` and `munit.c`, MIT)
- sqlite3
- the course helper files in `/opt/lentera/helpers/`
- `lentera-proxy`, the allowlist proxy of the network sandbox (LEN-071), with
  the mock API of the HTTP clients lessons (LEN-084)
- the Lentera sandbox CA, which all runs trust
- the user `runner` (uid 10001). All runs use this user.

## Build

```sh
npm run image    # runner-image/build.sh materials/offline/assets/test_helpers
```

The argument is a folder with the course helper files (`unit_test.js`,
`unit_test.ts` and others) and `learn-http-seed.json`, the seed data of the
mock API. They come from `materials/`, so git does not have them. A run
copies a helper by the base name of `run.helpers[].path`. Without the
argument, the image has no course helpers and no mock API.

Behind a TLS proxy, give the CA file: `CA_BUNDLE=/path/ca.crt`. The build
uses it as a secret, so the image does not keep it.

## Check

```sh
LENTERA_DOCKER_TESTS=1 go test ./runner
```

The tests start the container `lentera-sandbox-test` (set
`SANDBOX_CONTAINER` for another name) and check the fixture
challenges, an infinite loop, a fork bomb, a memory blow-up, huge output,
leftover files and processes, no network, and a restart of a dead
container. The network sandbox test needs an image with the seed data:
Go, Python, Node and curl reach the mock API at `api.lentera.test` over
HTTPS through the proxy, another host is refused, and there is no direct
way out.

```sh
npm run test:docker    # LENTERA_DOCKER_TESTS=1 go test -count=1 -p 1 ./runner ./practice
go test ./runner-image/proxy
```

## Files

- `sandbox-init` prepares the tmpfs folders when the container starts.
- `lentera-run DIR SECONDS` runs `DIR/.lentera/run.sh` in a new session
  with `timeout -s KILL` and `prlimit`. The app calls it with `docker exec`.
  A failed run that raised the `oom_kill` count of the container ends with 137.
- `lentera-python FILE` runs a Python file like Pyodide does: an `await` at
  the top level works. The Python HTTP clients lessons run in the browser
  with Pyodide, and their `main.py` ends with `await main()`.
- `python/pyodide/http.py` is `pyfetch` and `FetchResponse` on top of
  `urllib`. It sends a browser-like User-Agent, as Pyodide in a browser does.
- `gomod/` is the module `lesson` of the authored Go lessons: `go.laravel.com`
  and `github.com/cloudwego/eino`. The build downloads its modules to
  `/opt/gomod` (`GOMODCACHE`), and compiles the packages in `warm.go` into the
  build cache. A lesson setup copies `/opt/lentera/gomod/go.mod` and `go.sum`,
  so a run resolves the modules with no network. To add a package, import it
  in `warm.go`; to add a module, add it to `go.mod`, then run
  `GOWORK=off go mod tidy` in `gomod/`. After a new module or Go version, run
  `go generate ./gocomplete` in the repo root: the autocomplete reads its types.
- The build cache (`/opt/gocache`, about 560 MB) does not fit in the 192 MB
  tmpfs. `sandbox-init` makes `/tmp/gocache` a tree of links to its files.
  Runs read the links and add their own files, which the runner deletes after
  each run. `trim.txt` holds a time far ahead, so Go never trims the links.
- `proxy/main.go` is `lentera-proxy`. The build compiles it in its own
  stage. It tunnels CONNECT and forwards plain HTTP only to the hosts of
  `-allow` and the ports of `-ports` (default 443 and 80), and logs each
  request to stdout.
- `proxy/learnhttp.go` is the mock API of the HTTP clients lessons. The proxy
  answers the host of `-mock` itself and does not go to the internet. It
  copies the API that the lessons were written for: the paths
  `/v1/courses_rest_api/learn-http/{users,issues,projects}`, `limit` and
  `sort`, GET, POST, PUT and DELETE, the error texts, a copy of the seed data
  for each `X-API-Key`, and the ids of new items. The capture it copies is in
  `materials/learn-http-api/`.
- `lentera-proxy -gen-tls DIR -mock HOST` makes a CA and a certificate for
  the mock host. The build runs it once, adds the CA to the trusted CAs
  (`update-ca-certificates`, and `NODE_EXTRA_CA_CERTS` for Node), and drops
  the CA key. Only the proxy user can read the key of the certificate.

## Network sandbox

The HTTP clients lessons call our mock API at `api.lentera.test`, and three
of them call `1.1.1.1` for DNS over HTTPS. A lesson with `run.network` in
the content runs in a second container, `<SANDBOX_CONTAINER>-net`. It is on
the internal Docker network `<SANDBOX_CONTAINER>-internal`. Its only way out
is the proxy container `<SANDBOX_CONTAINER>-proxy`, which runs
`lentera-proxy` from this image with the hosts of `SANDBOX_ALLOW`
(default `api.lentera.test,1.1.1.1`) and `-mock api.lentera.test`. The
proxy answers the mock host itself. The network sandbox sets `HTTPS_PROXY`,
`HTTP_PROXY` and `NODE_USE_ENV_PROXY=1`. All other runs keep
`--network none`. See `deploy/README.md`.

## Offline dependencies

Before you go offline, run this from the repo root while you are online:

```sh
scripts/offline-deps.sh
```

It builds this image (so Docker keeps every layer), checks that `munit.h`
is in it, and puts `exercism/problem-specifications` at a pinned commit in
`materials/problem-specifications` for the practice bank. Set
`MATERIALS_DIR` for another folder and `SKIP_IMAGE=1` to skip the image.
Run it again at any time: it changes nothing when all parts are there.
