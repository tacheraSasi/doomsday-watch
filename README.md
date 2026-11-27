# Doomsday Watch

Polls the OTAPP movie catalog every 5 minutes and pings you the second
**Avengers: Doomsday** appears. The push includes a Doctor Doom image, because
subtlety is dead.

## Get the alerts

1. Install the ntfy app:
   - Android: [Google Play](https://play.google.com/store/apps/details?id=io.heckel.ntfy) or [F-Droid](https://f-droid.org/en/packages/io.heckel.ntfy/)
   - iOS: [App Store](https://apps.apple.com/us/app/ntfy/id1625396347) (yes, it exists; try not to faint)
2. Subscribe to the topic `doom-is-cooking-6f4b7326` in the app, or open
   https://ntfy.sh/doom-is-cooking-6f4b7326 and hit Subscribe.

No account. No config file. No "set up an environment variable" nonsense. The
topic is already baked in.

## Run it

Linux, the only OS that does not need an apology:

```bash
sudo ./setup.sh
```

No Go? Ubuntu, one paste (installs the latest Go into `/usr/local`, so `sudo`
can see it):

```bash
cd /tmp
VER=$(curl -fsSL 'https://go.dev/VERSION?m=text' | head -n1)
ARCH=$(dpkg --print-architecture)
curl -fsSLO "https://go.dev/dl/${VER}.linux-${ARCH}.tar.gz"
sudo rm -rf /usr/local/go
sudo tar -C /usr/local -xzf "${VER}.linux-${ARCH}.tar.gz"
sudo ln -sf /usr/local/go/bin/go /usr/local/bin/go
go version
```

Then run `sudo ./setup.sh` again. The apt package on older Ubuntu is too old
for this project, so use the tarball above.

GitHub blocked on the server? Build on your laptop and copy the binary over:

```bash
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o doomsday-watch-linux .
scp doomsday-watch-linux setup.sh root@YOUR_SERVER:/root/
ssh root@YOUR_SERVER 'cd /root && sudo ./setup.sh --prebuilt ./doomsday-watch-linux'
```

It builds the binary, installs it, creates a service user, wires up systemd and
restarts the watcher. Run it again after a pull; it will not duplicate anything.

Follow the logs:

```bash
journalctl -u doomsday-watch -f
```

Dev loop:

```bash
go run .          # watch forever
go run . -once    # one check
go run . -test    # send a test push with the image
```

Windows: no. You have WSL, a VM, or a friend who uses Linux. Pick one. If your
"server" reboots to install Candy Crush updates while Doom is mid-credits, that
is a you problem.

## How it works

- Checks the catalog every 5 minutes.
- Matches "Avengers: Doomsday" without caring about case or punctuation.
- Sends one high-priority ntfy push with the image attached.
- Remembers that it already told you, so restarts do not spam you.

## License

Do whatever you want. Just do not blame me when Windows Update eats your
notification.
