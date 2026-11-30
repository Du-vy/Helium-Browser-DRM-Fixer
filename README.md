# Helium Browser DRM Fixer

A cross-platform CLI tool that fixes DRM issues in the [Helium browser](https://helium.computer/) by providing the Widevine CDM (Content Decryption Module).

Helium is a lightweight Chromium-based browser that does not bundle Google Widevine CDM, so DRM-protected content (YouTube, Crunchyroll, Spotify, etc.) won't play out of the box. This tool automates getting WidevineCdm and placing it where Helium expects it.

## How It Works

1. **Downloads WidevineCdm** directly from Google's official Component Updater API (default).
2. Extracts the official `.crx3` package using pure Go (no external tools like 7-Zip required).
3. If the download fails, **falls back** to copying WidevineCdm from a local Chrome installation.
4. Copies the CDM files into Helium's directory structure.
5. On **macOS**, re-signs the app bundle after modification.
6. On **Linux**, writes a component updater hint file so Chromium discovers the CDM.

> **Note:** This enables basic Widevine loading. Stricter services like Netflix or Amazon Prime Video may still fail due to additional requirements (browser identity, HDCP, Verified Media Path, etc.).

## Installation

### Download Pre-built Binary

Go to [Releases](https://github.com/Du-vy/helium-browser-drm-fixer/releases) and download the binary for your platform.

On macOS/Linux, mark the downloaded file as executable:

```bash
chmod +x helium-drm-fixer-<os>-<arch>
```

### Build from Source

```bash
git clone https://github.com/Du-vy/helium-browser-drm-fixer.git
cd helium-browser-drm-fixer
go build -o helium-drm-fixer .
```

**Requirements:** Go 1.22+. Pure Go (no CGO or external tools required).

## Usage

```bash
# Fix DRM (auto-download WidevineCdm, no Chrome needed)
./helium-drm-fixer

# Check if fix is needed without applying changes
./helium-drm-fixer --check

# Show what would be done without making changes
./helium-drm-fixer --dry-run

# Enable verbose logging
./helium-drm-fixer --verbose

# Force re-download even if cached
./helium-drm-fixer --force-download

# Use custom paths
./helium-drm-fixer --chrome-path "C:\path\to\WidevineCdm" --helium-path "C:\path\to\Helium"
```

### Options

| Flag | Description |
|---|---|
| `--check` | Check if fix is needed without applying changes |
| `--dry-run` | Show what would be done without making changes |
| `--verbose` | Enable verbose logging |
| `--debug` | Alias for `--verbose` |
| `--chrome-path <path>` | Custom path to WidevineCdm directory |
| `--helium-path <path>` | Custom path to Helium target directory |
| `--force-download` | Force re-download even if a cached version exists |

## Background Service (Optional)

Helium updates automatically and creates new version folders that lack Widevine CDM, which breaks DRM playback until the fixer is re-run.

To solve this, you can install the fixer as an **optional, lightweight background service** that automatically detects updates and repairs DRM without manual intervention:

```bash
# Install service with a 15-minute check interval (default)
./helium-drm-fixer service install

# Install with custom interval and options
./helium-drm-fixer service install --interval 30m

# Choose a permanent installation directory (optional)
./helium-drm-fixer service install --install-dir "$HOME/.helium"

# Start or stop the service
./helium-drm-fixer service start
./helium-drm-fixer service stop

# Check current service status
./helium-drm-fixer service status

# Uninstall the service
./helium-drm-fixer service uninstall
```

`service install` copies the executable to a permanent directory and registers
**that copy**, so you can delete the original download afterwards. It prints the
installed path and commands to start and update it. Default locations:

| Platform | Installed executable |
|---|---|
| macOS | `~/Library/Application Support/helium-drm-fixer/bin/helium-drm-fixer` |
| Linux | `${XDG_DATA_HOME:-$HOME/.local/share}/helium-drm-fixer/bin/helium-drm-fixer` |
| Windows | `%ProgramFiles%\Helium DRM Fixer\helium-drm-fixer.exe` |

Use `--install-dir <directory>` to choose another location. On Windows, use an
Administrator terminal and a directory only administrators can modify, since the
service runs as LocalSystem. On macOS/Linux, install as your normal user, **not
with `sudo`**. No interactive setup prompt is needed.

> **macOS 13+ (Ventura or later):** modifying `Helium.app` requires the
> **App Management** permission. On first use, macOS may notify you that the
> fixer was prevented from modifying apps; opening that notification only takes
> you to *System Settings → Privacy & Security → App Management*. Add and enable
> the installed executable (and/or the terminal app you launch the CLI from),
> then restart the process. For the background service, run
> `"$HOME/Library/Application Support/helium-drm-fixer/bin/helium-drm-fixer" service restart`.
>
> macOS applies a newly granted permission only to newly launched processes, so
> an already-running service keeps failing until it is restarted. `sudo` does
> not grant App Management permission.

**Existing service (including one pointing to Downloads)?** Run `service uninstall`
first, then `service install` from the new download and `service start`. Existing
files are never overwritten: if the target executable already exists, run
`service install` from that installed copy instead, and use its `update` command
to upgrade it (or choose another installation directory). Repeat `--install-dir`
when reinstalling if you previously chose a custom directory.

Uninstalling stops and unregisters the service but keeps the installed executable
for reuse. You can delete that executable and its `.old` update backups manually
afterwards; do not delete the installation directory if it contains other files.

### Service Memory Optimization
- **Windows**: The service uses native Win32 working-set trimming (`SetProcessWorkingSetSize`) combined with Go runtime memory limits, dropping idle memory usage to **under 1 MB** (~0.4 - 0.6 MB in real-world testing) at **0% CPU**.
- **Linux & macOS**: Installs cleanly in user-space (`systemd --user` on Linux, `LaunchAgent` on macOS) without requiring root privileges. On macOS 13+, approving the App Management permission still requires an administrator password.

## Updating

Starting with v1.2.0, the fixer can update itself to the latest version published on GitHub Releases:

```bash
# Check for a newer release and install it (asks for confirmation)
./helium-drm-fixer update

# Non-interactive update
./helium-drm-fixer update --yes

# Only check availability, install nothing
./helium-drm-fixer update --check

# Reinstall the latest release even if the version matches
./helium-drm-fixer update --force

# Update from a fork (useful for testing)
./helium-drm-fixer update --repo owner/repo

# Show the installed version
./helium-drm-fixer version
```

> **Upgrading from v1.1.0 or older?** Those builds predate the self-updater. Download the latest release manually once; after that, `helium-drm-fixer update` keeps the binary current.

- The correct asset for your platform (`helium-drm-fixer-<os>-<arch>`) is downloaded and checked against the `SHA256SUMS` file published with the release. If the checksum file is missing, cannot be downloaded, or does not match, the update aborts. Use `--skip-verify` only when you trust the download source.
- The previous binary is kept as `<binary>.old` until the next successful update, so a failed replacement restores the original automatically. To roll back a bad update manually, stop the service, rename `<binary>.old` over the binary, and start the service again.
- **If the background service is running**, it is stopped before the binary is swapped and started again afterwards — no manual `service uninstall` / `service install` cycle is needed after a patch release. Run `update` using the **installed executable path printed by `service install`**, not the original download; otherwise you update a different copy and the service keeps its existing version. For example, on macOS: `"$HOME/Library/Application Support/helium-drm-fixer/bin/helium-drm-fixer" update`.
- **Windows note:** updating while the background service is installed requires an elevated (Administrator) terminal.
- **Linux/macOS note:** run `update` as the same user that installed the user-level service. Running it through `sudo` can hide the service from `systemctl --user` / `launchctl`; the update may then abort, or the binary may be replaced without restarting the service.
- The background service already re-applies the DRM fix whenever Helium updates. It intentionally does **not** replace its own binary (on Windows a running image cannot be safely overwritten and the service would have to restart itself). To keep the fixer updated automatically, schedule `helium-drm-fixer update --yes` with Task Scheduler, cron, or a systemd timer.

## Platform Support

| Platform | Auto-download | Local Chrome fallback |
|---|---|---|
| **Windows** | Yes | Yes |
| **macOS** | Yes | Yes |
| **Linux** | Yes | Yes |

You can also pass custom paths manually if needed:

```bash
# macOS
./helium-drm-fixer --chrome-path "/Applications/Google Chrome.app/Contents/Frameworks/Google Chrome Framework.framework/Versions/133.0.6943.142/Libraries/WidevineCdm"

# Linux
./helium-drm-fixer --chrome-path "/opt/google/chrome/WidevineCdm"
```

## Troubleshooting

### "Helium browser not found"
Ensure Helium is installed. Download from [https://helium.computer/](https://helium.computer/). On Linux, launch it at least once before running the tool.

### "Failed to copy WidevineCdm" (permission denied)
Make sure you have write permissions to the Helium application directory.

On macOS 13+, this usually means the fixer lacks **App Management** permission:

1. Open *System Settings → Privacy & Security → App Management* (or **Full Disk
   Access**, which also grants app management).
2. Add and enable the fixer executable (the installed copy under
   `~/Library/Application Support/helium-drm-fixer/bin/`) and/or the terminal
   app you launch it from.
3. Quit and reopen the process so macOS applies the permission. For the
   background service, run `helium-drm-fixer service restart` using the installed
   executable path.

`sudo` does **not** bypass App Management and is not required.

### "Failed to re-sign Helium.app" (macOS)
Grant the terminal (or the fixer executable) App Management permission as
described above, then run:
```bash
codesign --force --deep --sign - "/Applications/Helium.app"
```
Do not use `sudo`; it does not bypass macOS privacy controls.

## Project Structure

```
├── main.go                       # CLI entry point & service subcommands
├── internal/
│   ├── detector/                 # Chrome & Helium detection (Win, macOS, Linux)
│   │   ├── detector.go           # Path resolution, version sorting & manifest parser
│   │   ├── registry_windows.go   # Windows registry Chrome detection
│   │   └── registry_other.go     # Non-Windows stub
│   ├── dl/                       # Shared HTTP download with progress bar & SHA-256
│   ├── fixer/                    # Orchestration, copy, codesign & hint files
│   │   ├── console_windows.go    # Windows console VT processing & elevation checks
│   │   ├── console_other.go      # Non-Windows console stub
│   │   ├── fixer.go              # Core workflow & IsFixNeeded inspection
│   │   ├── logger.go             # Formatted ANSI logger & color toggle
│   │   └── options.go            # CLI configuration options
│   ├── memory/                   # Zero-overhead memory trimming
│   │   ├── trim_windows.go       # Win32 EmptyWorkingSet API memory trimmer
│   │   └── trim_other.go         # Non-Windows GC scavenger
│   ├── service/                  # Cross-platform service daemon (Win, Linux, macOS)
│   │   ├── service.go            # kardianos/service integration & monitoring loop
│   │   └── install.go            # Permanent executable installation & platform paths
│   ├── updater/                  # Self-update from GitHub Releases
│   │   └── updater.go            # Latest-release lookup, version compare, safe binary swap
│   └── widevine/                 # Widevine CDM acquisition & extraction
│       ├── download.go           # Google Component Updater client & cache
│       └── extract.go            # Pure Go CRX3 / ZIP unpacking
├── go.mod / go.sum               # Go modules
└── LICENSE
```

## Credits

- [Helium Browser](https://helium.computer/) — the browser this tool fixes
- Google Chrome Omaha / Component Updater API — official source for Widevine CDM components

## License

MIT
