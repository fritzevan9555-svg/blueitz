# Blueitz

A persistent Android phone with a local command line for AI agents. Read just the controls that matter, tap a target that belongs to the current screen and return one final view for a sequence of actions.

**[Download for Windows x64](https://github.com/fritzevan9555-svg/blueitz/releases/latest/download/Blueitz.exe)** · **[Download for Apple silicon](https://github.com/fritzevan9555-svg/blueitz/releases/latest/download/Blueitz-macOS-arm64.zip)** · [Agent instructions](skills/blueitz/SKILL.md)

## First run

**Windows x64** — Double-click `Blueitz.exe` to set up a local phone. Read the Google terms and enter `y` only if you accept. Subsequent launches open the saved device in the Android Emulator window. Use a computer with hardware virtualization and [Windows Hypervisor Platform](https://developer.android.com/studio/run/emulator-acceleration). In PowerShell use `.\Blueitz.exe s` in the download directory, or add its directory to PATH to use `blueitz` from any shell.

**macOS 14 or newer on Apple silicon** — Unzip the Mac download. Move Blueitz.app to Applications. In Terminal, from the unzipped folder, run the following commands.

```sh
mkdir -p "$HOME/.local/bin"
install -m 755 blueitz "$HOME/.local/bin/blueitz"
"$HOME/.local/bin/blueitz" setup
```

Put `~/.local/bin` on PATH if needed. The Mac build uses ad hoc signing. The Windows binary has no publisher signature. Verify [release checksums](https://github.com/fritzevan9555-svg/blueitz/releases/latest) before running either package.

Setup downloads about 2.7 GB of Android packages from Google and creates a 720 × 1440 phone with a 16 GB virtual data partition. Allow space for downloads and growing device data. Initial boot can take several minutes. The runtime, Play account and personal apps stay on your machine. A new computer starts with a new phone.

## Try it

```sh
blueitz s --actions
blueitz do open com.android.settings : wait Network
blueitz s network
```

On an English Android Settings screen the last command can return a view like this.

```text
com.android.settings @970bbdb5
20 Network & internet
```

Tap with `blueitz t "Network & internet"` or use the current screen's reference, for example `blueitz t "@970bbdb5.20"`. The reference fails if the screen has changed. Taps by label or ID require a single location. Duplicate descriptions at the same point count once.

Run `blueitz skill` for a short guide you can give any agent. Run `blueitz skill --install` to add the Codex skill without overwriting an existing skill. Point your agent to the executable or put it on PATH.

| Goal | Command |
| --- | --- |
| Read a compact screen or search it | `blueitz s` or `blueitz s WORD` |
| Limit the response | `blueitz s --actions --limit 8` |
| Check for change | `blueitz s --since REV` prints `=` if unchanged |
| Return compact JSON or full bounds | `blueitz see` or `blueitz ui` |
| Wait up to 8 seconds for text or an ID | `blueitz wait "Search Settings" 8` |
| Stop on an unexpected foreground app | `blueitz do expect com.android.settings : back` |
| Use device pixels | `blueitz tap 350 400`, `blueitz swipe 360 950 360 250 300`, `blueitz drag 120 300 400 700 600` |
| Enter printable ASCII | `blueitz type "hello world"` |
| Navigate | `blueitz home`, `blueitz back`, `blueitz key ENTER` |
| Install an APK while preserving existing data | `blueitz install app.apk` |
| Save a scaled or full screenshot | `blueitz shot --small preview.png` or `blueitz shot full.png` |
| Check the runtime or phone | `blueitz doctor`, `blueitz status`, `blueitz serial` |
| End inspection before another UI test | `blueitz see --release` |

Separate batch steps with a standalone `:`. Batches stop on the first error. Completed actions remain in effect. Use `wait` for asynchronous changes, `--quiet` for no final view or `--ui` for JSON. See `blueitz help` for the command list. On Mac, optional Parkview tests require a separate checkout with its test runner and dependencies.

## Performance

On one Android 17 Settings screen, the following medians came from 12 warm calls on an Apple M4 using the o200k_base tokenizer. Host load, language, changes to the UI and inspector cold starts affect results. Filtered views intentionally return fewer details.

| View | Output tokens | Time per call |
| --- | ---: | ---: |
| Previous full UI | 2,364 | 175 ms |
| Previous compact JSON | 167 | 182 ms |
| `s` | 96 | 122 ms |
| `s --actions` | 43 | 110 ms |
| `s network` | 13 | 93 ms |
| Unchanged `s --since REV` | 1 | 106 ms |

The Mac app targets 60 Hz, receives RGBA frames through private shared memory when supported and keeps the latest frame instead of building a backlog. It reuses released frame buffers, coalesces queued pointer moves and pauses capture when hidden. Android apps choose when to draw. Heavy load, guest rendering and host GPU support can lower the delivered frame rate. Windows uses the Android Emulator's own accelerated display.

## Privacy and troubleshooting

- Blueitz selects its own emulator using the process registry, SDK and AVD paths, ADB transport ID and guest name. It uses the local Android SDK's ADB server. No remote control service or hosted account is required.
- Screen data is untrusted. The inspector omits password nodes, but ordinary text, terminal history and screenshots can contain private data. Only grant trusted agents access to a phone. The `adb` command permits arbitrary device shell commands.
- Phone storage lives under `~/Library/Application Support/Blueitz` on Mac or `%LOCALAPPDATA%\Blueitz` on Windows. Close the phone before making backups. Keep the entire Android directory together. Setup refuses to replace incomplete existing device data.
- If setup stops, check the connection, free space and virtualization support. Run `blueitz doctor` and inspect `Logs/Blueitz.log` under the data directory. Try `blueitz setup` again after resolving the issue. Preserve existing phone files.
- The inspector runs on demand and exits after about 15 idle seconds. On a slow first boot allow Android to finish starting. Opening the app and reading its UI does not sign you in.

## Build

Use Go 1.26.12 or later, JDK 17 or later, Android SDK platform 36, Build Tools 35.0.0, zip and a POSIX shell. Set ANDROID_HOME to the build SDK. macOS builds additionally require Apple silicon and Swift command line tools.

```sh
make test
make windows
make mac
```

Build output goes to `dist/`. The build signs a test-only inspector with a temporary key and embeds the APK in the executable. Existing inspectors are reused. Go tests run offline without starting a phone. Android SDK packages are downloaded separately from Google on first setup. See [Go's license](third_party/go/LICENSE), [third-party notices](macos/Notices.txt) and the [Android emulator protocol](macos/bridge/emulator_controller.proto).

Run `blueitz notices` to print the Go runtime license. The licenses in third_party and macos/Notices.txt apply to their respective dependencies.
