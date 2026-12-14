---
title: "The playlist survives a restart"
date: "2026-12-14"
tags: [playlist]
summary: "Each station keeps its last 80 songs in playlist.json next to the config. Titles are written as they arrive."
---

A station used to forget every title when you closed Mangoamp. Now each channel
keeps its own list on disk:

```
~/.config/mangoamp/playlist.json
```

- Every new title is written at once, in an atomic write, so a crash does not
  leave a half-written file.
- Each station keeps at most 80 songs, newest first.
- A broken file never stops the player. Mangoamp starts with an empty list and
  says so on the status line.

The playlist window shows the list for the station under the cursor, and `f`
picks a song (★) so you can find it again later.
