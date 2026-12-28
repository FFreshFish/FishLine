---
name: fish-skin
description: Make, change, preview and put on a skin (theme) for the Fish proxy app, and submit it to Fish's public gallery. Use when the user wants Fish to look different - its colors, fonts, corners, textures or decorations - or asks for a Fish skin or theme (Fish 皮肤、主题、外观、換皮膚、スキン).
---

# Fish skins

A skin is one JSON file, drawn by the installed app. Never clone or build Fish's source for this.

## 1. Find the program and read its guide

`fish` may not be on the `PATH`. Then use the app's own program: `/Applications/fish.app/Contents/MacOS/fish` on macOS, `/opt/fish/fish` from a Linux package, the installed `fish.exe` on Windows.

```sh
fish skin guide            # how to write a skin, for the version installed; read all of it
fish skin guide schema     # every field of skin.json
fish skin list             # the skins there are, and the one in use
```

If `guide` is an unknown command, this Fish is too old (0.5.10 or before): ask the user to update it, and stop.

With no shell, use Fish's MCP tools: `get_skin_guide`, `list_skins`, `read_skin`, `preview_skin`, `use_skin`.

## 2. Write it

Ask about the look only if the user gave you nothing to go on. Start from the nearest skin, in a folder of your own choosing outside any repository:

```sh
fish skin new <id> --from <a skin's id>
fish skin check ./<id>
```

Give it real names and notes in Chinese and English, not just its id.

## 3. Look at it, and show it

```sh
fish skin render ./<id> --surface app --appearance light -o light.png
fish skin render ./<id> --surface app --appearance dark -o dark.png
```

Open both images and look: is text easy to read, do decorations stay off the controls? Fix what is wrong, then show the images to the user and take their changes.

## 4. Put it on

Once the user likes it:

```sh
fish skin use ./<id>       # kept with their own skins; run it again after an edit
fish skin back             # the skin before it
```

Fish may ask the user to allow the change. If they refuse, don't try again.

## 5. Submit it, only when the user asks

```sh
fish skin submit <id>
```

This opens a public pull request from the user's GitHub account. Ask them for the author name and the license to publish under; don't choose for them. Fish shows them what is published and asks. Never answer that question for them.
