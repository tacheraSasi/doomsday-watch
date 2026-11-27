# Doomsday Watch

A tiny Go service that polls the OTAPP movie catalog every 5 minutes and sends a
high-priority ntfy push when **Avengers: Doomsday** appears. The push includes a
Doctor Doom image served straight from this repository.

- API: `POST https://otapp.co.tz/api/movie/getMovies`
- Push: ntfy, priority `high`, with image attachment and tap-through
- Topic: `doom-is-cooking-6f4b7326`
- Image: `https://raw.githubusercontent.com/tacheraSasi/doomsday-watch/main/assets/doomsday.jpg`
- State: notifies once, then records `state.json` so restarts do not spam

## Subscribe to the alerts

Everything is hardcoded, so there is nothing to configure. Subscribe to the
topic once in the ntfy app or on the web:

```
https://ntfy.sh/doom-is-cooking-6f4b7326
```

The name is random enough to be effectively private, but ntfy topics are public
by design, so do not put secrets in the message.

## Run it

```bash
cd ~/tach/go/avengers-doomsday-watch
go run .          # poll immediately, then every 5 minutes
```

Useful modes:

```bash
go run . -once    # one check and exit
go run . -test    # send a test push with the image
go test ./...     # unit tests
go vet ./...
```

Build a binary:

```bash
go build -o avengers-doomsday-watch .
```

## What is hardcoded

| Setting | Value |
|---|---|
| Catalog endpoint | `https://otapp.co.tz/api/movie/getMovies` |
| Poll interval | `5m` |
| ntfy server | `https://ntfy.sh` |
| ntfy topic | `doom-is-cooking-6f4b7326` |
| Image | `https://raw.githubusercontent.com/tacheraSasi/doomsday-watch/main/assets/doomsday.jpg` |
| Tap target | `https://otapp.co.tz/movie` |
| Match phrase | `avengers doomsday` |
| State file | `state.json` |

## Notification behavior

1. The catalog is fetched immediately, then every 5 minutes.
2. Movie names are normalized (lowercase, punctuation removed, spaces
   collapsed), so `Avengers: Doomsday` matches `avengers doomsday`.
3. On the first match it sends one push with priority `high` and the image
   attached, then writes `state.json`.
4. Later polls keep checking but do not notify again. Delete `state.json` to
   allow another notification.
5. If the push fails, the state is not marked notified, so the next poll
   retries automatically.

## Run it in the background

macOS (launchd), after building the binary, save as
`~/Library/LaunchAgents/tz.ekilie.doomsday-watch.plist`:

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>tz.ekilie.doomsday-watch</string>
  <key>WorkingDirectory</key><string>/Users/mac/tach/go/avengers-doomsday-watch</string>
  <key>ProgramArguments</key>
  <array><string>/Users/mac/tach/go/avengers-doomsday-watch/avengers-doomsday-watch</string></array>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
  <key>StandardOutPath</key><string>/Users/mac/tach/go/avengers-doomsday-watch/watcher.log</string>
  <key>StandardErrorPath</key><string>/Users/mac/tach/go/avengers-doomsday-watch/watcher.log</string>
</dict>
</plist>
```

```bash
launchctl load -w ~/Library/LaunchAgents/tz.ekilie.doomsday-watch.plist
```

Linux (systemd), one command from the repository:

```bash
sudo ./setup.sh
```

The installer is idempotent. It builds a static binary, installs it to
`/usr/local/bin/doomsday-watch`, creates the `doomsday` system user, writes the
systemd unit, enables the service and restarts it. State lives in
`/var/lib/doomsday-watch/state.json`.

```bash
systemctl status doomsday-watch
journalctl -u doomsday-watch -f
```

Re-running `sudo ./setup.sh` after a `git pull` rebuilds and restarts the
service without duplicating users, units or enable links.

## Notes

- The API is public and needs no credentials.
- The image is public because ntfy fetches it server-side.
- A sleeping laptop delays polls; use a VPS for always-on coverage.
