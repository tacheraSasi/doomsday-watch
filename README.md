# Doomsday Watch

Polls the OTAPP movie catalog every 5 minutes and pings you the second
**Avengers: Doomsday** appears. The push includes a Doctor Doom image, because
subtlety is dead.

## Get the alerts

1. Install the ntfy app: https://ntfy.sh/app
2. Subscribe to the topic `doom-is-cooking-6f4b7326`, or open
   https://ntfy.sh/doom-is-cooking-6f4b7326 and hit Subscribe.

No account. No config file. No "set up an environment variable" nonsense. The
topic is already baked in.

## Run it

Linux, the only OS that does not need an apology:

```bash
sudo ./setup.sh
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
