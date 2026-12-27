# Deploy Lentera to a VM

Run Lentera on one Linux server with systemd, SQLite, Docker and Caddy. You build one bundle on your computer, copy it to the server and install it there.

```mermaid
flowchart LR
    you([Browser]) -->|HTTPS| caddy[Caddy]
    caddy -->|127.0.0.1:8000| web[lentera.service]
    web --> db[(SQLite)]
    web -->|jobs| worker[lentera-worker.service]
    worker -->|docker exec| sandbox[[lentera-sandbox<br/>no network]]
    worker -->|network lessons| netbox[[lentera-sandbox-net]]
    netbox --> proxy[lentera-sandbox-proxy] -->|allowlist| internet((Internet))
    web -->|tutor| llm((LLM API))
```

Each page and each API route needs a login, except the auth pages, `/up` and the CLI downloads in `/cli/`.

## At a glance

| Item | Value |
| :--- | :--- |
| Server | Linux with systemd, amd64 or arm64 |
| Memory | 2 GB or more. The sandbox alone can use 512 MB |
| Disk | About 10 GB free. The sandbox image is about 3.6 GB |
| Network | Ports 80 and 443 open. Internet access to build the image |
| Domain | A DNS record that points to the server |
| On your computer | Go, Node.js, `materials/` and this repo |

<details>
<summary>Files in this folder</summary>

| File | Purpose |
| :--- | :--- |
| `lentera.service` | The web server, on 127.0.0.1:8000 |
| `lentera-worker.service` | `queue:work`: challenge checks and the code sandbox |
| `lentera-scheduler.service`, `.timer` | `schedule:run` every minute |
| `lentera-backup.service`, `.timer` | `db:snapshot` every day; keeps 14 copies |
| `Caddyfile` | HTTPS for your domain |
| `env.example` | The settings for `/etc/lentera/env` |

</details>

<details>
<summary>Paths on the server</summary>

| Path | Contents |
| :--- | :--- |
| `/opt/lentera/lentera` | The binary (it holds the frontend) |
| `/opt/lentera/cli/` | The lentera CLI builds that students download from `/cli/` |
| `/etc/lentera/env` | Settings and keys. Mode 0640, owner root, group lentera |
| `/var/lib/lentera/storage/database.sqlite` | The database |
| `/var/lib/lentera/backups/` | The daily snapshots |
| `/srv/lentera/materials/` | The course content and `video-map.json` (read-only for the app) |
| `/root/lentera-bundle/` | The unpacked bundle. You can delete it after the install |

The units use `ProtectSystem=strict`. The app can write only in `/var/lib/lentera`.

</details>

## Install

Do the server steps as root. Replace `SERVER` with the address of the server and `lentera.example.com` with your domain.

### 1. Prepare the server

Install Docker and Caddy from your distribution or from their official packages. Then make the user and the folders:

```sh
useradd --system --home-dir /var/lib/lentera --shell /usr/sbin/nologin lentera
install -d -o lentera -g lentera -m 0700 /var/lib/lentera /var/lib/lentera/storage
install -d -o root -g root -m 0755 /opt/lentera /srv/lentera
```

Do not add `lentera` to the `docker` group. Only the worker and the scheduler units get that group, so the web server has no Docker access.

### 2. Build the bundle (on your computer)

```sh
npm ci
npm run bundle                      # GOARCH=arm64 npm run bundle for an ARM server
scp dist/lentera-bundle.tar.gz root@SERVER:/root/
```

`npm run bundle` stops if the content still has paths of your computer.

> [!WARNING]
> The bundle holds private course content. Do not put it in a public place.

### 3. Unpack the bundle and build the sandbox image

```sh
rm -rf /root/lentera-bundle
tar -xzf /root/lentera-bundle.tar.gz -C /root
cd /root/lentera-bundle
install -m 0755 lentera /opt/lentera/lentera
rsync -a --delete cli/ /opt/lentera/cli/
rsync -a --delete materials/ /srv/lentera/materials/
runner-image/build.sh /srv/lentera/materials/offline/assets/test_helpers
```

The image build takes the longest. It downloads the base images and the Go modules.

### 4. Write the settings

Stay in `/root/lentera-bundle`:

```sh
install -d -m 0750 -g lentera /etc/lentera
install -m 0640 -g lentera deploy/env.example /etc/lentera/env
/opt/lentera/lentera key:generate --show
```

Edit `/etc/lentera/env`:

| Key | Value |
| :--- | :--- |
| `APP_URL` | `https://lentera.example.com` |
| `APP_KEY` | The output of `key:generate --show` |
| `LLM_API_KEY`, `LLM_MODEL` | The key and model for the tutor and the practice generator |

### 5. Install the units and migrate

```sh
cp deploy/*.service deploy/*.timer /etc/systemd/system/
systemctl daemon-reload
cd /var/lib/lentera
sudo -u lentera env $(grep -v '^#' /etc/lentera/env | xargs) APP_BASE_PATH=/var/lib/lentera \
  /opt/lentera/lentera migrate --force
```

### 6. Make your account

Registration is open only while the database has no user. The first person who registers is the admin (the owner). Then registration closes. So register before Caddy makes the app public. If you upgrade a server that already has users, the LEN-085 migration makes those users admins.

In production, the app answers only requests for the host in `APP_URL`. Other hosts get `400`. So for this step, run the server in the foreground with `APP_URL` set to the tunnel address:

```sh
# on the server
cd /var/lib/lentera
sudo -u lentera env $(grep -v '^#' /etc/lentera/env | xargs) APP_BASE_PATH=/var/lib/lentera HOME=/var/lib/lentera \
  APP_URL=http://127.0.0.1:8000 SERVER_HOST=127.0.0.1 SERVER_PORT=8000 /opt/lentera/lentera serve

# on your computer
ssh -N -L 8000:127.0.0.1:8000 root@SERVER
```

Open http://127.0.0.1:8000/register on your computer and make your account. Then stop the server with Ctrl+C and start the service:

```sh
systemctl enable --now lentera
```

To add a student later, sign in and open **Students** (`/admin/students`), then **Add student**. Give the student the email and the temporary password that the dialog shows. The student sets a new password at the first sign-in. To stop access, disable the student. Delete removes the account and all of its data.

### 7. Start everything

```sh
cp /root/lentera-bundle/deploy/Caddyfile /etc/caddy/Caddyfile   # change the domain first
systemctl enable --now lentera-worker lentera-scheduler.timer lentera-backup.timer
systemctl reload caddy
```

### 8. Check

```sh
curl -fsS https://lentera.example.com/up
curl -fsS https://lentera.example.com/cli/install.sh | head -2
systemctl status lentera lentera-worker
systemctl list-timers 'lentera-*'
```

> [!NOTE]
> The bundle has no videos. The reader plays them from Google Drive with the ids in `materials/video-map.json`. Sign in to the Google account that owns the files in the browser where you use Lentera.

### 9. Measure the sandbox queue (optional)

All students share one sandbox queue. Run this while no student is active, because their runs and problem generations wait in the same queue. With the worker running, this queues 3 runs (then 5) at the same time, prints how long each one waited, and deletes the runs:

```sh
cd /var/lib/lentera
for n in 3 5; do
  sudo -u lentera env $(grep -v '^#' /etc/lentera/env | xargs) APP_BASE_PATH=/var/lib/lentera \
    /opt/lentera/lentera sandbox:load --students $n
done
```

If a run waits more than 10 s, the command says so. Decide on a change before you change the worker concurrency.

## Automatic updates

The code and the content have separate paths (LEN-119).

```mermaid
flowchart LR
    push([Push to main]) --> ci[GitHub Actions<br/>tests] --> release[GitHub release]
    ci --> image[Base sandbox image<br/>ghcr.io]
    release -->|SSH, one command| deploy[lentera-deploy]
    image --> deploy
    owner([scripts/content.sh push]) --> drive[(Private Google Drive)]
    drive -->|every 10 minutes| sync[lentera-content-sync]
```

| Script on the server | What it does |
| :--- | :--- |
| `lentera-deploy TAG` | Makes a backup, installs a release, migrates, then calls `/up`. If `/up` fails, the old binary comes back. A migration does not go back: use the backup for that |
| `lentera-content-sync` | Installs the content from Drive if it is new and `content:check` passes. The version before stays in `/srv/lentera/materials.old` |
| `lentera-sandbox-image` | Adds the private course helpers to the public base image |

To send new content to the server, run `scripts/content.sh push` on your computer.

<details>
<summary>Set up the server and GitHub one time</summary>

As root, in the `deploy/` folder:

```sh
install -m 0755 lentera-deploy lentera-sandbox-image lentera-content-sync /usr/local/sbin/
cp lentera-content-sync.service lentera-content-sync.timer /etc/systemd/system/
useradd --create-home --shell /bin/sh deploy
echo 'deploy ALL=(root) NOPASSWD: /usr/local/sbin/lentera-deploy' > /etc/sudoers.d/lentera-deploy
chmod 0440 /etc/sudoers.d/lentera-deploy
```

Put the public key of the deploy key in `/home/deploy/.ssh/authorized_keys`. The key can run only one command:

```
restrict,command="sudo /usr/local/sbin/lentera-deploy \"$SSH_ORIGINAL_COMMAND\"" ssh-ed25519 ...
```

In GitHub, make the environment `production`, allow only the branch `main`, and add the secrets `DEPLOY_SSH_KEY`, `DEPLOY_KNOWN_HOSTS` and `DEPLOY_HOST`.

For the content, write `/etc/lentera/rclone.conf` (mode 0600) with a remote `content` that can read only the content folder. Then run `systemctl enable --now lentera-content-sync.timer`.

A release does not change the units and the scripts in this folder. Copy them again when they change.

</details>

## Update by hand

Use the same bundle for each update. It replaces the binary, the course content and the sandbox image.

On your computer:

```sh
npm run bundle                      # GOARCH=arm64 npm run bundle for an ARM server
scp dist/lentera-bundle.tar.gz root@SERVER:/root/
```

On the server:

```sh
systemctl start lentera-backup
systemctl stop lentera-worker lentera-scheduler.timer

rm -rf /root/lentera-bundle
tar -xzf /root/lentera-bundle.tar.gz -C /root
cd /root/lentera-bundle
install -m 0755 lentera /opt/lentera/lentera
rsync -a --delete cli/ /opt/lentera/cli/
rsync -a --delete materials/ /srv/lentera/materials/
runner-image/build.sh /srv/lentera/materials/offline/assets/test_helpers

sqlite3 /var/lib/lentera/storage/database.sqlite "PRAGMA foreign_key_check;"   # must print nothing

cd /var/lib/lentera
sudo -u lentera env $(grep -v '^#' /etc/lentera/env | xargs) APP_BASE_PATH=/var/lib/lentera \
  /opt/lentera/lentera migrate --force
systemctl restart lentera

docker rm -f lentera-sandbox lentera-sandbox-net lentera-sandbox-proxy 2>/dev/null || true
systemctl start lentera-worker lentera-scheduler.timer
```

- `systemctl stop lentera-worker` lets the worker stop before the image changes.
- `PRAGMA foreign_key_check` lists rows that point to a deleted row, for example a `tutor_usage` row of a user who is gone. A migration that changes a table fails on such rows and rolls back. If the check prints rows (`table|rowid|parent|key`), delete each one with `sqlite3 /var/lib/lentera/storage/database.sqlite "DELETE FROM <table> WHERE rowid = <rowid>;"` and run the check again. Install `sqlite3` if the server has none.
- `docker rm -f` removes the old sandboxes. The worker starts new ones from the new image at the next run.
- If a unit file in `deploy/` changed, copy it to `/etc/systemd/system/` and run `systemctl daemon-reload` before you start the units.
- If `/etc/lentera/env` has no `CLI_DIR`, add `CLI_DIR=/opt/lentera/cli`. Without it, `/cli/` answers 404 (LEN-094).

## Network sandbox

Most checks run in a sandbox with no network. The HTTP clients lessons call public APIs, so their checks run in a second sandbox (LEN-071).

| Container or network | Name | Purpose |
| :--- | :--- | :--- |
| Sandbox | `lentera-sandbox` | All other checks. `--network none` |
| Network sandbox | `lentera-sandbox-net` | Lessons with `run.network` in the content. Same limits as the sandbox |
| Internal network | `lentera-sandbox-internal` | `docker network create --internal`. It has no way out |
| Proxy | `lentera-sandbox-proxy` | `lentera-proxy` from the runner image. It is on the internal network and on `bridge` |

The names come from `SANDBOX_CONTAINER`. The worker makes all of them when the first network lesson runs. The daily `sandbox:restart` stops the network sandbox, so it uses no memory until the next network lesson.

The proxy is the only way out of the internal network. It answers `api.lentera.test`, the mock API of the HTTP clients lessons, itself. It tunnels only to the other hosts in `SANDBOX_ALLOW` (default `api.lentera.test,1.1.1.1`), on port 443 or 80, and refuses all other hosts. The network sandbox sets `HTTPS_PROXY`, `HTTP_PROXY` and `NODE_USE_ENV_PROXY=1`, so Go, Python, Node and curl use the proxy.

- The server must reach `1.1.1.1` on port 443 from the Docker `bridge` network, for the three DNS over HTTPS lessons. The mock API needs no internet.
- The mock API needs `learn-http-seed.json` in the helpers folder of the image build. `npm run image` and the bundle copy it from `materials/`.
- If you change `SANDBOX_ALLOW`, the worker starts a new proxy at the next network lesson. Also change `NETWORK_HOSTS` in `materials/capture/export_lms.py`, then export the content again.
- To see what the proxy allowed and refused: `docker logs lentera-sandbox-proxy`.

## Backups

`lentera-backup.timer` runs every day at 03:30 (server time). It writes `/var/lib/lentera/backups/lentera-YYYYMMDD-HHMMSS.sqlite` and removes the oldest copies, so that 14 stay. The snapshot uses `VACUUM INTO`, so the app can run at the same time.

Make a copy now:

```sh
systemctl start lentera-backup
ls -l /var/lib/lentera/backups/
```

> [!IMPORTANT]
> Copy the backups to a different machine as well. A backup on the same disk does not help if the disk fails.

<details>
<summary>Restore a backup</summary>

```sh
systemctl stop lentera lentera-worker lentera-scheduler.timer
cd /var/lib/lentera/storage
mv database.sqlite database.sqlite.old
cp /var/lib/lentera/backups/lentera-YYYYMMDD-HHMMSS.sqlite database.sqlite
rm -f database.sqlite-wal database.sqlite-shm
chown lentera:lentera database.sqlite && chmod 0600 database.sqlite
systemctl start lentera lentera-worker lentera-scheduler.timer
```

Run `migrate --force` after the restore if the backup is from an older binary.

</details>

<details>
<summary>Checks done in the repo</summary>

- `systemd-analyze verify` on all units: no errors.
- `caddy validate --adapter caddyfile`: valid.
- The backup command against a test database: it writes a new file with mode 0600, refuses to write over a file, and keeps the 14 newest `lentera-*.sqlite` files.
- `tests/feature/auth_test.go` walks the route list. Each route, except the auth pages, `/up` and the public storage paths, sends a guest to `/login` or gives 401.
- Not done yet: an install on a real VM (LEN-069).

</details>
