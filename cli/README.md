# lentera CLI

The CLI runs the checks of a project lesson on your machine and sends the result to the app.

## Install

On a server install, students download the CLI from the app (LEN-094). It works on macOS and Linux; on Windows, use WSL:

```sh
curl -fsSL https://lentera.example.com/cli/install.sh | sh
lentera --version
```

The script puts `lentera` in `~/.local/bin` (`LENTERA_INSTALL_DIR` sets another folder). Settings in the app shows the command with the right address. `scripts/bundle.sh` builds the binaries, and the app serves them from `CLI_DIR`.

From this repo:

```sh
go install ./cli/cmd/lentera
```

## Use

1. In the app, open Settings and make a CLI token.
2. Sign in. The command reads the token from stdin and saves it in the user config folder with mode 0600.

   ```sh
   lentera login --url http://localhost:8000
   ```

3. Open the project lesson in the app and copy its command. Run it in the project folder:

   ```sh
   lentera check sample-go-basics/006-local-project
   ```

   When a check sends a request to a relative URL, start the project and add `--base-url`, for example `--base-url http://localhost:8080`.

4. `lentera status` shows the app URL and the signed-in user.

`LENTERA_CONFIG` sets another config file.

## Checks

- A `cli` step runs its command with `sh -c` in the project folder (`--dir`, default `.`).
- An `http` step sends `method`, `url`, `headers`, `auth` and `body` to the project. It does not follow redirects. It checks the status, the headers, the body and the JSON of the response.
- A step can save a value (`captures`) for the steps after it. Those steps use it as `${name}`. `${baseURL}` is the base URL.
- A `jq` condition runs on the JSON output of the step (`gojq`). Many JSON lines count as one array.
- The CLI does not run the other kinds (`confirm`, `repo`, `interview` and so on). It prints them. Tick them on the lesson page.
- Each step stops after `--timeout` (default 1 minute).
- The format of the steps is in `docs/content-schema.md`.
