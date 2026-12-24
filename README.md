<p align="center">
  <img src="docs/images/blueitz.webp" width="100%" alt="Blueitz — a local Android phone for AI agents on macOS and Windows. The Blueitz window shows the Android app drawer and home screen.">
</p>

<p align="center">
  <a href="https://github.com/fritzevan9555-svg/blueitz/releases/latest/download/Blueitz-macOS-arm64.zip"><img src="docs/images/macos.webp" width="206" alt="Download Blueitz for macOS 14 or later on Apple silicon (ZIP)"></a>
  &nbsp;
  <a href="https://github.com/fritzevan9555-svg/blueitz/releases/latest/download/Blueitz.exe"><img src="docs/images/windows.webp" width="206" alt="Download Blueitz for Windows x64 (EXE)"></a>
</p>

<p align="center">
  <a href="#first-run">Setup</a> &nbsp;·&nbsp;
  <a href="#try-it">Example</a> &nbsp;·&nbsp;
  <a href="skills/blueitz/SKILL.md">Agent guide</a> &nbsp;·&nbsp;
  <a href="#reference">Reference</a>
</p>

**Blueitz runs an Android 17 emulator on your computer.** Use the phone window yourself or let an agent control it from the terminal. Your apps and settings stay on the same phone between sessions.

## First run

Verify your download with the [release checksums](https://github.com/fritzevan9555-svg/blueitz/releases/latest). Setup downloads about **2.7 GB** from Google. Review Google's terms when prompted and allow a few minutes for Android to start.

<details>
<summary><strong>macOS 14+ · Apple silicon</strong></summary>

Unzip the [Mac download](https://github.com/fritzevan9555-svg/blueitz/releases/latest/download/Blueitz-macOS-arm64.zip) and move <strong>Blueitz.app</strong> to <strong>Applications</strong>. Open Terminal in the extracted folder and run the following commands.

```sh
mkdir -p "$HOME/.local/bin"
install -m 755 blueitz "$HOME/.local/bin/blueitz"
export PATH="$HOME/.local/bin:$PATH"
blueitz setup
```

Add `~/.local/bin` to your shell's `PATH` to use `blueitz` in future sessions. The Mac app is ad hoc signed and has not been notarized.

</details>

<details>
<summary><strong>Windows · x64</strong></summary>

Enable hardware virtualization and [Windows Hypervisor Platform](https://developer.android.com/studio/run/emulator-acceleration). Download [Blueitz.exe](https://github.com/fritzevan9555-svg/blueitz/releases/latest/download/Blueitz.exe) and double-click it. Enter `y` only if you accept the terms. Later launches open the saved phone in the Android Emulator window.

In PowerShell, run `.\Blueitz.exe s` from the download folder. Add that folder to `PATH` to use the shorter `blueitz` commands below.

The Windows executable is unsigned. The CLI has automated tests. Device startup and graphics performance still need verification on Windows hardware.

</details>

## Try it

Open Android Settings and find **Network & internet** on an English-language phone.

```sh
blueitz open com.android.settings
blueitz wait Network --quiet
blueitz s network
```

<img src="docs/images/controls.webp" width="100%" alt="The terminal returns com.android.settings @970bbdb5 and 20 Network &amp; internet. A line connects that result to the matching row on the Android Settings screen.">

To open the matching row, tap its label.

```sh
blueitz t "Network & internet"
```

You can also tap by reference. Here, `blueitz t "@970bbdb5.20"` selects row `20` on screen `@970bbdb5`. Use the values from your own output. If the screen changes, Blueitz rejects the old reference. Run `blueitz s` to get a fresh one.

## Connect an agent

Give your agent the [short command guide](skills/blueitz/SKILL.md) or print it with `blueitz skill`. To install the Codex skill, run the command below. It leaves an existing skill untouched.

```sh
blueitz skill --install
```

On the Settings screen above, `blueitz s network` returned **13 tokens**. When the screen stayed the same, `blueitz s --since 970bbdb5` returned a single `=`.

> Only give trusted agents access. Screen text and screenshots can contain private information. The `blueitz adb` command lets an agent run shell commands on the phone.

## Reference

<details>
<summary><strong>Commands and shortcuts</strong></summary>

| Task | Command |
| --- | --- |
| Read the screen or filter by word | `blueitz s` or `blueitz s network` |
| List up to eight controls | `blueitz s --actions --limit 8` |
| Check for a change | `blueitz s --since REV` |
| Get compact JSON or full bounds | `blueitz see` or `blueitz ui` |
| Wait up to eight seconds | `blueitz wait "Search Settings" 8` |
| Check the foreground app before acting | `blueitz do expect com.android.settings : back` |
| Tap by label or resource ID | `blueitz t "Network & internet"` or `blueitz t ID` |
| Tap by device coordinates | `blueitz tap 350 400` |
| Swipe or drag in device pixels | `blueitz swipe 360 950 360 250 300` or `blueitz drag 120 300 400 700 600` |
| Enter printable ASCII | `blueitz type "hello world"` |
| Navigate | `blueitz home`, `blueitz back`, `blueitz key ENTER` |
| Install or update an APK, keeping app data | `blueitz install app.apk` |
| Save a screenshot | `blueitz shot --small preview.png` or `blueitz shot full.png` |
| Check the runtime or device | `blueitz doctor`, `blueitz status`, `blueitz serial` |
| Release the inspector before another UI test | `blueitz see --release` |

Labels and IDs must match exactly one location. Duplicate descriptions at the same point count once.

Use `blueitz do` to open Settings and wait for the network row in one call.

```sh
blueitz do open com.android.settings : wait "Network & internet"
```

Separate steps with a standalone `:`. A batch returns only the final view and stops on the first error. Completed steps remain in effect. Use `wait` for screen changes, `--quiet` to skip output or `--ui` for JSON.

Run `blueitz help` for all commands. On Mac, the optional Parkview tests require a separate checkout with the test runner and its dependencies.

</details>

<details>
<summary><strong>Performance and token counts</strong></summary>

These are medians from 12 warm calls on one Android 17 Settings screen, measured on an Apple M4 with the `o200k_base` tokenizer. Filtered views return fewer details. Timing varies with system load, language, screen content and inspector startup.

| View | Output tokens | Time per call |
| --- | ---: | ---: |
| Previous full UI | 2,364 | 175 ms |
| Previous compact JSON | 167 | 182 ms |
| `s` | 96 | 122 ms |
| `s --actions` | 43 | 110 ms |
| `s network` | 13 | 93 ms |
| Unchanged `s --since REV` | 1 | 106 ms |

The Mac window targets **60 Hz**. It uses private shared memory when available, reuses frame buffers, keeps the latest frame and combines queued pointer movements. Capture pauses when the window is hidden. Windows uses the emulator's accelerated display. Actual frame rates depend on the Android app, GPU and system load.

</details>

<details>
<summary><strong>Privacy, storage and backups</strong></summary>

Blueitz uses the local Android SDK's ADB server. It checks the emulator process, SDK path, virtual device directory, transport ID and guest name to select its own phone. It requires no hosted Blueitz account or remote control service.

Treat screen text as untrusted input. The inspector omits password fields, but ordinary text, terminal history and screenshots can still expose private data.

| Platform | Data folder |
| --- | --- |
| macOS | `~/Library/Application Support/Blueitz` |
| Windows | `%LOCALAPPDATA%\Blueitz` |

Setup creates a 720 × 1440 phone with a 16 GB virtual data partition. Close the phone before backing it up. Keep the entire `Android` directory together. A new computer starts with a new phone. Setup refuses to replace incomplete device data.

</details>

<details>
<summary><strong>Troubleshooting</strong></summary>

- **Setup stopped.** Check your connection, available disk space and virtualization support. Run `blueitz doctor` and check `Logs/Blueitz.log` in the data folder. After fixing the issue, retry `blueitz setup`. Keep your existing phone files.
- **The screen is slow to respond.** Allow the first Android boot to finish. The inspector starts on demand and exits after about 15 idle seconds.
- **A tap failed.** Run `blueitz s` again. If multiple controls have the same label, use the new screen reference and row number.

</details>

<details>
<summary><strong>Build from source</strong></summary>

Use Go 1.26.12 or later, JDK 17 or later, Android SDK platform 36, Build Tools 35.0.0, `zip` and a POSIX shell. Set `ANDROID_HOME` to the build SDK. Mac builds also require Apple silicon and the Swift command line tools.

```sh
make test
make windows
make mac
```

Tests run offline without starting a phone. Builds go to `dist/`. The build signs a test-only inspector with a temporary key and embeds the APK in the executable. Blueitz reuses an existing inspector. Setup downloads the Android runtime separately from Google.

Run `blueitz notices` to print the Go runtime license. The licenses in `third_party` and `macos/Notices.txt` cover their respective dependencies.

</details>

---

[Go license](third_party/go/LICENSE) · [Notices](macos/Notices.txt) · [Emulator protocol](macos/bridge/emulator_controller.proto)
