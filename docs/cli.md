# Command line

The same program is a command line for the running FishLine. How to put it in your `PATH`, and the commands most people need, are in the [README](../README.md#command-line); this page has the rest.

## Full screen

`fishline tui` is the same on a whole terminal: pages for the overview, connections, logs, rules, Providers and settings, kept current. The overview has the switches (takeover, system proxy, TUN, gateway mode, allow LAN) and the routes: Enter or Space turns a switch, Enter on a route chooses its node (`t` tests the delays), `m` switches the mode and `a` adds a subscription; on a route, the keys of [route groups](#route-groups) set it up. The settings page changes any setting by key. `/` filters connections and `?` lists the keys. A change asks y/n first. It works over SSH: `ssh server -t fishline tui`.

## In a status bar

`fishline bar` prints a line a second for waybar (Omarchy's top bar, and Hyprland's and Sway's usual one): the speeds now as the text, the state, mode, takeover, each route's node and today's traffic in the tooltip, and the classes `on`, `off`, `paused` or `stopped`, plus `degraded` or `error`, to style it by. It is started once and goes on while FishLine restarts or isn't running. Running the program again without a command brings the window up, so a click can open it:

```jsonc
// ~/.config/waybar/config.jsonc: add "custom/fishline" to a modules list too
"custom/fishline": {
  "exec": "/opt/FFreshFish/FishLine bar",
  "return-type": "json",
  "on-click": "/opt/FFreshFish/FishLine"
}
```

`#custom-fishline.off`, `#custom-fishline.stopped` and the rest style it in `style.css`. For polybar, i3blocks and other bars that read plain text, `fishline bar --format text`; for one that runs a command on an interval, add `--once`. Under `fishline daemon` there is no window to open.

## Route groups

Everything the window's route group list does is here too, so a FishLine under `fishline daemon` or in Docker can be set up without it. `fishline route show` lists the groups in the order they apply, each with its strategy and main test site; `fishline route show <group>` has one whole: its strategy, range, backup order, the node in use, test sites, services and your rules. A group is named by its ID or its name.

```bash
fishline route new Netflix --before media            # a group of your own: the fastest node, no rules yet
fishline rules add netflix.com Netflix               # send traffic to it
fishline route move Netflix --at 1                   # tried from the top; or --before / --after another group
fishline route strategy Netflix fixed --node "🇯🇵 Tokyo 02"
fishline route order Netflix "🇯🇵 Tokyo 02" "🇸🇬 Singapore 01"   # the backup order, first preferred
fishline route strategy Netflix auto                 # back to the fastest; each strategy keeps its settings
fishline route scope Netflix --regions JP,SG --providers a1b2c3 --except   # the fastest's range; all for every one
fishline route strategy Netflix --by download --every 12   # choose by download speed, tested every 6, 12 or 24 hours
fishline route sites Netflix https://www.netflix.com fast.com   # test sites, the main one first; --reset for the defaults
fishline route direct Netflix on                     # out without a node; the strategy is kept for when it's off
fishline route follow Netflix on                     # out the way Other goes now; the strategy is kept for when it's off
fishline route quic Netflix on                       # block its QUIC (UDP 443): sites fall back to TCP through the node; no effect while it goes direct
fishline route rename Netflix Video
fishline route remove Video --to media               # its services and rules go to media (default unless given)
fishline route restore media                         # bring back a deleted built-in group; with no name, list them
```

Fastest applies the region, Provider, and node filters together. Use `--except` to exclude listed Providers. Use `--nodes` to specify individual nodes, add `--except-nodes` to exclude them, or use `--only-nodes` to switch back to including them. `--nodes all` clears the node filter. Lists take commas or a JSON list (`'["a, b","c"]'`) for names with commas. A new main test site is first tried through the node the group uses, and refused if it fails there. Other, Direct and Block always exist and keep their names, and Other stays last; Direct and Block never use a node, so they have no strategy or test sites. `fishline route restore` brings back AI, Streaming or Dev after a delete: its id, name and place, and its built-in services with your rules in them. Rules that were in its My rules stay in the group they went to.

While a Provider's own config routes the traffic, the groups are that config's: these commands refuse, except that `fishline route use` picks a member of one of its select groups and `fishline route sites <group> <url>` gives one group a test URL of its own (`--reset` takes it back; see [a test URL for one imported group](guide/providers.md#a-test-url-for-one-group)), and `fishline routing fishline` goes back to FishLine's own groups, which are kept meanwhile. `fishline routing <provider>` uses that config's routing; with `--merge` your rules come first and its rules take the rest, and the group commands keep working. `fishline routing` says which is in use.

In `fishline tui`, on a route's row of the overview, `s` sets its strategy (a fixed node opens the node list first: the strategy changes with the node chosen there, and Esc leaves it as it was), `J` and `K` move it down and up, `e` edits its test sites (or an imported group's test URL), `Q` turns Block QUIC on or off, `R` renames and `d` deletes it, `n` makes a new group and `u` restores a deleted one; in its node list, `o` puts a node in the backup order or takes it out. Agents have the same as MCP tools (`list_route_groups`, `create_route_group`, `move_route_group`, `set_route_strategy`, `set_route_sites`, `rename_route_group`, `delete_route_group`, `restore_route_group`, `set_routing_source`), under the same policy as their other changes.

## A port per route group

Two programs on this computer can reach the same site by different exits when each is given a proxy port of its own: `fishline settings set extraPorts '[{"port":7901,"route":"ai"},{"port":7902,"route":"media"}]'` opens mixed ports on `127.0.0.1` whose traffic all goes to that route group (the IDs `fishline routes` lists), whatever the rules and the mode say. While an imported config's own routing is in use, `route` is the name of one of that config's groups instead, which `fishline routes` lists below the routes; a port whose group is not there stays closed. One name can be both a fishline route ID and a group of the config: such an entry is open under either routing, and its traffic goes to whichever group has that name there. Each port takes HTTP and SOCKS5, UDP included, as the main port does. With the group's exit locked (`fishline route lock ai`), everything that comes in by its port leaves by a node or is refused, never directly.

A port is this computer's alone unless its entry says `"lan": true`: `fishline settings set extraPorts '[{"port":7901,"route":"ai","lan":true}]'` opens it to the LAN as the main port is, only while `allowLan` is on, to the networks of `lanAllowedIps`, and behind `authentication` when that is set (this computer needs no password). In a container (`FISHLINE_CONTAINER`) every extra port is open that way, since the container's loopback is no one else's, and `FISHLINE_EXTRA_PORTS` sets them from the environment: see [docker.md](docker.md#egress-for-other-containers). Extra ports are not part of an exported configuration and have no place in the window; `'[]'` closes them.

## Skins

| Command | What it does |
| --- | --- |
| `fishline skin list` | The skins FishLine has: built in, downloaded and your own |
| `fishline skin use <id\|folder>` | Put one on. A folder's is checked and kept with your own skins |
| `fishline skin back` | Go back to the skin before the last `use` |
| `fishline skin remove <id>` | Delete a downloaded skin, or one of your own |
| `fishline skin guide [schema]` | How to write one, for people and agents |
| `fishline skin new <id> --from <id>` | Start one from a skin FishLine has |
| `fishline skin check <folder>`, `render <folder> … -o out.png` | Check it, and draw it without putting it on |
| `fishline skin export <id>` | Copy a skin's files out |
| `fishline skin submit <id\|folder>` | Open a pull request to the [gallery](https://fishline.dev/skins/) with your GitHub CLI. It always asks you first |

`list`, `use`, `back` and `remove` work on the running FishLine; the others need none, and none of them needs the source code. [Writing a skin](../skins/AGENTS.md).

## In scripts

Every command has `--help` with examples. Reading commands take `--json`, and `logs -f` and `conns --watch` print one JSON object per line with it. Colors and progress go away when the output is not a terminal or `NO_COLOR` is set. Exit codes are 0 for done, 1 when it failed (for example FishLine isn't running) and 2 for a wrong command line. `fishline completion bash|zsh|fish|powershell` prints a completion script.

## Without a window

`fishline daemon` runs FishLine with no window, menu bar icon or Dock icon: the core, the monitors and the command line's socket only. It stays in the foreground and stops on SIGINT, SIGTERM or `fishline stop`, putting the system proxy back as the app does, so systemd, launchd or a service wrapper can keep it. `FISHLINE_DATA_DIR` (or `--data-dir`) gives it a data folder of its own. The daemon does not update itself. Opening the app while the daemon runs does nothing: stop the daemon first.

`fishline health` exits 0 when the daemon answers, the core runs and its port accepts connections, and 1 otherwise, for a service manager's or Docker's health check. In a container (`FISHLINE_CONTAINER` set), the first start opens the proxy to private addresses and leaves the system proxy alone; the environment variables it reads, and running it in Docker, are in [docker.md](docker.md).

```ini
# /etc/systemd/system/fishline.service
[Service]
ExecStart=/opt/FFreshFish/FishLine daemon
Environment=FISHLINE_DATA_DIR=/var/lib/fishline
Restart=on-failure
```

## Agents

With `FISHLINE_MCP_HTTP` set (`:7900`, say), FishLine also serves MCP over HTTP at `/mcp`, for agents on other machines, behind a bearer token kept in the data folder; `fishline mcp token` prints it and the lines that add FishLine to Claude Code and other clients (`--name fishline-home` names the server, for an agent that drives several fishlines). `FISHLINE_MCP_TOKEN` gives a token of your own. `FISHLINE_MCP_TLS=on` makes it HTTPS with a self-signed certificate, which `fishline mcp cert` prints for clients to trust; [mcp-http.md](mcp-http.md) has the rest.

Commands you type are not asked about. A command run by an agent (Claude Code, Codex, Cursor and others are recognised by their environment) follows the same policy as MCP: ask, allow or deny. The daemon has no window to ask in, so under "ask" it refuses an agent's change; allow them with `fishline settings set mcpPolicy allow`, which only you can run.

That environment stays behind on `docker exec` and `ssh`. In the Docker image, where every command comes through `docker exec`, a command counts as yours only with your terminal behind it (`docker exec -it`); without one it counts as an agent's, and its changes follow the policy. Over `ssh`, an agent's command still looks like yours and is not asked about. What neither can do is let agents do more: loosening the policy (ask to allow, deny to ask) needs you at a terminal. `fishline settings set mcpPolicy allow` asks you to type `allow`, and is refused where there is no terminal to ask at: in a script, in `docker exec` without `-it`, in `ssh` without `-t`. `fishline tui` asks the same way, on its settings page; the app's Settings > MCP needs nothing more. Making the policy stricter is never asked about.
