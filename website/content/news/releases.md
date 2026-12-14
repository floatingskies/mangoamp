---
title: "A new release every Saturday, and on every push"
date: "2026-12-13"
tags: [release]
summary: "A tag publishes a stable release. Pushes to main and a weekend run publish a development pre-release."
---

The release workflow now runs in three cases:

- **A tag** such as `v0.3.1` publishes a stable release and marks it *latest*.
  The one-line installer follows that marker.
- **A push to `main`** and **a scheduled run every Saturday at 06:00 UTC**
  rebuild a single development pre-release with a moving tag, so there is
  always a fresh build to try.
- **A manual run** does the same, from the Actions tab.

Every build produces six packages — Linux, macOS, and Windows on `amd64` and
`arm64` — plus a `checksums.txt` that the installer verifies.
