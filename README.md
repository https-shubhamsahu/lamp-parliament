# Lamp Parliament

A light switch that needs a majority.

You press the switch. The lamp stays off, because all you've done is table a motion, and every device in the fleet is a Member of the House with an opinion about it. They argue for 16 seconds. Then they vote and write the result in the minutes, and if the ayes have it, you get light.

![The chamber during a debate](docs/chamber.png)

It runs on 3 or 5 devices with [Admiral](https://admrl.co), all from the same compose file. Unplug more than half of them and there's no quorum. Nobody can switch the lamp on or off after that, including me.

## The Members

| Seat | Member | Votes |
|---|---|---|
| 1 | Moths | For light, always. |
| 2 | Electricity Bill | Against light, until 3 people sign the petition. |
| 3 | Procedure | Against anything raised within a minute of the last vote. 5 signatures make it a proper petition. |
| 4 | Sleep | Asleep by day, so it abstains. From 22:00 to 06:00 it is awake and furious. |
| 5 | Leader of the Opposition | The opposite of whatever won last time. |

Pressing the switch again during a debate signs the petition. A tie changes nothing, which is how Speaker Denison settled it in 1867.

## Try it on one computer

This runs five Members in one container, with an Unplug button under each:

```sh
docker run --rm -p 8080:8080 ghcr.io/https-shubhamsahu/lamp-parliament:1.0.0 preview
```

Open http://localhost:8080 and pull the cord three times. Once isn't enough with five Members: the Electricity Bill wants three signatures before it'll pay for light. When the lamp is on, unplug three Members and try to turn it off.

From a clone, without my image: `docker build -t lamp . && docker run --rm -p 8080:8080 lamp preview`

## Run it on Admiral

You need 3 devices on one network: Raspberry Pi 3, 4 or 5, or 64-bit PCs that boot with UEFI.

**From the dashboard:** add the devices to one fleet, make a new configuration, import [`docker-compose.yml`](docker-compose.yml) and deploy it.

**Without an account:** you need Docker and the [`admrl`](https://github.com/AdmrlOS/admrl-cli) command.

```sh
git clone https://github.com/https-shubhamsahu/lamp-parliament
cd lamp-parliament
admrl build --board rpi     # or x86
```

Write the same image to every card or disk and power them on. That's all the setup there is. The devices find each other, take seats and elect a Speaker, who gets the wig; my three (virtual PCs, see Limits) had done all of it 17 seconds after power-on.

Then open any device in a browser, on port 8080:

- `/` is the chamber.
- `/switch` is the light switch, for your phone.
- `/lamp` turns a spare phone or tablet into the lamp.

A monitor plugged into a device shows that device's Member.

![Three device monitors, during the debate and after the vote](docs/monitors.png)

For five seats, set `SEATS: "5"` before the first start. `DEBATE` changes how long they argue and `TZ` decides when Sleep wakes up.

## Things to try

**Pull a plug.** With 2 of 3 Members the House still sits. With 1 it can't: the mace leaves the table and the switch tells you why. Plug one back in and it'll read the minutes it missed.

**Update during a debate.** Members restart one at a time, the chair passes to somebody else, and the motion survives. I moved three devices to a new version in 8 seconds with a motion open, and the vote went ahead.

**Abolish the House.** Add `AMENDMENT: abolish-the-house` to `environment` and apply it to one device. That version refuses to run:

```
the House may not abolish itself: this amendment is unconstitutional
```

Admiral then puts the last version it trusts back, without being asked, while the other two Members keep sitting. It took 3 seconds on my first try and 6 on my second. A new version has to stay up for 3 minutes before Admiral trusts it, so if you abolish the House right after an update, you land on the version before that.

## How it works

The House is a [Raft](https://raft.github.io) group. The leader is the Speaker, the replicated log is the minutes, and nothing counts until a majority has it on disk. The lamp isn't stored anywhere. It's worked out from the minutes, and so are the open motion and the last result, which means two Members who have read the same minutes can't disagree.

| Path | What it does |
|---|---|
| `internal/raft` | Elections and the log |
| `internal/house` | Members, speeches, voting rules |
| `internal/node` | Finding each other, seats, disk, network |
| `web` | The three pages |
| `screen.go` | Pixel art for the Linux console |

It's one Go program with no dependencies. The image is 10.6 MB.

```sh
go test ./...
```

The consensus test runs 300 sessions with lost, repeated and reordered messages, network splits and power cuts, and checks that no final entry ever changes.

## Limits

- Anyone on your network can press the switch, and Members believe whatever the network tells them. Don't put it on a network you share with strangers.
- Seats are for life. A device that loses its `papers` volume loses its seat, and there are no by-elections. To start again, delete the volume on every device.
- I've tested it on three virtual x86 PCs running Admiral, using the `admrl` command. `admrl build --board rpi` makes a Raspberry Pi image from this repo, but I haven't started one on a real Pi. I haven't tried the dashboard route either.

## Credits

Built with help from Claude Code. Fonts: Hammersmith One and Cabin, both under the SIL Open Font License (texts in `web/fonts`). Code: MIT.
