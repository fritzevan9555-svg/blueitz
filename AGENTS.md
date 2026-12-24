# Blueitz

- For phone work read [the compact command guide](skills/blueitz/SKILL.md). Prefer one precise query or a batch. Never run phone-changing tests against a saved personal device.
- Run `make test` for offline checks. The CLI is Go. The macOS window is AppKit and uses the nested Go module in `macos/bridge`. Keep generated protocol files in sync with their source.
- Never commit emulator images, screenshots, credentials, keys, logs, device configuration, generated APKs or personal app data. Only build releases from the stated sources.
