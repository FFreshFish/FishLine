---
name: fishline-skin
description: Make, change, preview and put on a skin (theme) for the FishLine proxy app, and submit it to FishLine's public gallery. Use when the user wants FishLine to look different - its colors, fonts, corners, textures or decorations - or asks for a FishLine skin or theme (FishLine 皮肤、主题、外观、換皮膚、スキン).
---

# FishLine skins

A skin is one JSON file, drawn by the installed app. Never clone or build FishLine's source for this.

## 1. Find the program and read its guide

`fishline` may not be on the `PATH`. Then use the app's own program: `/Applications/fishline.app/Contents/MacOS/fishline` on macOS, `/opt/FFreshFish/FishLine` from a Linux package, the installed `fishline.exe` on Windows.

```sh
fishline skin guide            # how to write a skin, for the version installed; read all of it
fishline skin guide schema     # every field of skin.json
fishline skin list             # the skins there are, and the one in use
```

If `guide` is an unknown command, this FishLine is too old (0.5.10 or before): ask the user to update it, and stop.

With no shell, use FishLine's MCP tools: `get_skin_guide`, `list_skins`, `read_skin`, `preview_skin`, `use_skin`.

## 2. Write it

Ask about the look only if the user gave you nothing to go on. Start from the nearest skin, in a folder of your own choosing outside any repository:

```sh
fishline skin new <id> --from <a skin's id>
fishline skin check ./<id>
```

Give it real names and notes in Chinese and English, not just its id.

## 3. Look at it, and show it

```sh
fishline skin render ./<id> --surface app --appearance light -o light.png
fishline skin render ./<id> --surface app --appearance dark -o dark.png
```

Open both images and look: is text easy to read, do decorations stay off the controls? Fix what is wrong, then show the images to the user and take their changes.

## 4. Put it on

Once the user likes it:

```sh
fishline skin use ./<id>       # kept with their own skins; run it again after an edit
fishline skin back             # the skin before it
```

FishLine may ask the user to allow the change. If they refuse, don't try again.

## 5. Submit it, only when the user asks

```sh
fishline skin submit <id>
```

This opens a public pull request from the user's GitHub account. Ask them for the author name and the license to publish under; don't choose for them. FishLine shows them what is published and asks. Never answer that question for them.
