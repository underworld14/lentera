# Laptop mode (offline)

Use this procedure to run Lentera on a laptop with no internet connection. One binary holds the backend and the frontend. The database is one SQLite file.

## 1. Prepare while you are online

Do these steps on the laptop while it has a connection.

1. Get the dependencies. This builds the runner image, so that Docker keeps all its layers, and gets the practice bank source.

   ```sh
   scripts/offline-deps.sh
   ```

2. Build the binary.

   ```sh
   npm ci
   npm run build
   CGO_ENABLED=0 go build -o lentera .
   ```

3. Import the practice bank. This needs `materials/problem-specifications` from step 1.

   ```sh
   ./lentera practice:import
   ```

4. Put the videos in `MEDIA_DIR`. The app serves only `MEDIA_DIR/offline/` through `/media`. For example, put lesson videos in `MEDIA_DIR/offline/videos/`.

   Videos that play from Google Drive (`video-map.json` entries) need the internet. Copy them into `MEDIA_DIR/offline/` if you need them offline.

5. Set `.env`:

   ```sh
   DATABASE_URL=sqlite:storage/database.sqlite
   CONTENT_DIR=materials/lms-data
   MEDIA_DIR=materials
   ```

6. Run the migrations.

   ```sh
   ./lentera migrate --force
   ```

## 2. Start offline

Start each process in its own terminal, or under a process manager. Do not stop a process while it writes.

1. Start Docker. Make sure that the image from step 1 is there:

   ```sh
   docker image inspect lentera-runner:latest > /dev/null && echo ok
   ```

2. Start the worker. The worker starts the code sandbox container (`SANDBOX_CONTAINER`) and starts it again if it stops.

   ```sh
   ./lentera queue:work --sleep 1
   ```

   To start a new sandbox by hand, run `./lentera sandbox:restart`.

3. Start the scheduler. It runs the scheduled tasks, for example the daily sandbox restart.

   ```sh
   while true; do ./lentera schedule:run; sleep 60; done
   ```

4. Start the app.

   ```sh
   ./lentera serve --host 127.0.0.1 --port 8000
   ```

5. Open http://127.0.0.1:8000 and log in.

## 3. What works offline

| Part | Offline |
| --- | --- |
| Log in, register, dashboard, course map | Yes |
| Lesson text, images, quizzes | Yes |
| Videos in `MEDIA_DIR/offline/` | Yes |
| Videos from Google Drive | No |
| Challenges (run and submit) | Yes, if Docker and the sandbox run |
| Practice problems that you imported | Yes, if Docker and the sandbox run |
| Search | Yes |
| Tutor | No. The panel shows "Offline". |
| Practice problem generator | No. It shows "The problem generator is offline". |

The pages load no fonts, scripts or analytics from the internet. The fonts are in the binary.

When the LLM host cannot be reached, the tutor shows "Offline" on the reader and on the challenge page. The app counts no tokens for that question.

## 4. Copy the database

Use `db:snapshot` to make a consistent copy of the database. The command uses `VACUUM INTO`, so it is safe to run while the app and the worker run.

```sh
# Write one file:
./lentera db:snapshot /path/to/lentera-copy.sqlite

# Write a dated file into a folder and keep the 14 newest copies:
./lentera db:snapshot /path/to/backups/ --keep 14
```

With no path, the command writes into `storage/backups/`. The command does not write over a file that exists. The copy has file mode 0600.

To move your progress to another machine, make a snapshot, then copy the file to the other machine and restore it there.

## 5. Restore a copy

1. Stop the app, the worker and the scheduler.
2. Keep the current database, in case you need it again:

   ```sh
   mv storage/database.sqlite storage/database.sqlite.old
   ```

3. Copy the snapshot to the database path. Remove the old WAL files, because they belong to the old database:

   ```sh
   cp /path/to/lentera-copy.sqlite storage/database.sqlite
   rm -f storage/database.sqlite-wal storage/database.sqlite-shm
   ```

4. Run the migrations. A snapshot from an older binary can need new tables.

   ```sh
   ./lentera migrate --force
   ```

5. Start the app, the worker and the scheduler again.
