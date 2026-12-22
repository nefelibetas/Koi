# Koi

[English](README.md) | [简体中文](README.zh-CN.md)

Koi is a fast, keyboard-driven launcher for Windows, built with Go and [MyGo](https://github.com/egoist/mygo).

It combines instant app and NTFS file search with web search, a clipboard history, bookmarks, and a small set of Windows system actions in a single native panel that stays out of the way until you summon it with a global shortcut.

<img src="images/home.png" alt="Koi home screen" width="800">

## Features

- **Instant app search** — indexes installed applications and matches names, pinyin, and initials. Results refresh while Koi is running so newly installed apps show up without a restart.
- **NTFS file search** — scans NTFS volumes through their MFT and keeps search results current with the USN Journal, with an on-disk index cache for faster startups. File search requires administrator rights; if UAC is declined, Koi continues to run as a standard user without file search.
- **Mixed home search** — search apps, files, and windows together from the home page and cycle through the three result sections with `Tab` / `Shift+Tab`.
- **Search filters** — available only in the file search mode: the filter button at the right of the search box opens a filter settings panel at the top of the content area with extension, folder, size, modified time, kind, and exclusion categories; a badge on the button shows the number of active filters. Typed syntax still works: enter `ext:pdf,docx`, `in:downloads` (or an absolute path), `size:>100mb` / `size:1kb..10mb`, `date:today|yesterday|week|month|7d|2026-01-01..2026-02-01`, `is:dir` / `is:file`, or `-node_modules` in file search and end it with a space to turn it into a chip below the search bar instead of showing the raw syntax. Filters combine with keywords (e.g. `ext:pdf report`) or browse on their own; unrecognized tokens remain ordinary keywords, and mixed home search does not apply filters.
- **Frecency ordering** — app and file results put frequently and recently opened items first within the same match tier without outranking more precise matches. Usage keeps the top 1000 entries in `usage.json` under the config directory.
- **File preview** — when showing file results, a right-hand pane previews the selected file on demand: the first 16 KB of text, PNG/JPEG/GIF images, and properties such as type, size, modified time, and full path for files and folders. Network paths, binary files, and oversized images show properties only. Stale loads are cancelled when selection changes, the page changes, or the panel is hidden.
- **Window switching** — a “Switch windows” home action opens the window-switcher mode, and typing a query in mixed home search also shows a “Windows” section. Search open top-level windows by title or process name in Z order; press `Enter` or click to bring one to the foreground, with a notice if activation fails.
- **Web search** — built-in Bing, Baidu, Google, and DuckDuckGo engines plus custom engines using `%s` as the query placeholder. Search engine favicons are fetched and cached locally.
- **Built-in tools** — a “Tools” home action lists the calculator, timestamp, Base64, UUID, and hash tools (`>calc`, `>ts`, `>b64`, `>uuid`, `>hash`). Typing `>` in the home search box filters the tool list; typing a tool token followed by a space (e.g. `>calc `) enters that tool's argument mode: the left side of the search bar shows the tool name with a vertical `|` separator before the input, and the filter button is hidden. Results regenerate as you type; press `Enter` to copy one and keep the panel open. The calculator uses 256-bit arithmetic and shows 30 significant digits, supporting arithmetic, parentheses, `^`, `!`, constants `pi` / `e` / `tau`, and functions such as `sqrt`, `cbrt`, `abs`, `sin`, `cos`, `tan`, `asin`, `acos`, `atan`, `atan2`, `sinh`, `cosh`, `tanh`, `ln`, `log` / `log10`, `log2`, `exp`, `pow`, `mod`, `floor`, `ceil`, `round`, `deg`, `rad`, and `fact`. Base64 shows an Encode / Decode switch on the right of the input, preserving the current text and recomputing results when toggled; Hash lists MD5, SHA-1, SHA-224, SHA-256, SHA-384, and SHA-512 results together, each row labeled with its algorithm, and `Enter` copies the complete digest. Invalid input shows a hint.
- **Clipboard history** — captures text, images, file lists, and other clipboard formats in memory by default, with previews and metadata for each entry; copy an entry back to the clipboard or delete it. The history is capped at 200 entries and 32 MiB, dropping the oldest entries first. Settings can optionally save it encrypted on disk with Windows DPAPI (off by default, current user only; turning it off deletes the saved history).
- **Bookmarks and home page** — pin apps and add URL or file path bookmarks, reorder home items, and choose between list and grid layouts.
- **Windows integration** — tray icon, configurable global shortcut, launch at login with administrator rights, single-instance behavior, and context actions such as run as administrator, copy path, open file location, open with, and properties.
- **Native UI** — built with MyGo's `ui` package in a frameless acrylic panel, with Simplified Chinese and English interface languages.
- **Index diagnostics** — the Settings window includes an “Index & diagnostics” section showing indexed entries, ignore-rule exclusions, per-volume USN status, cache size, and process memory.

## Usage

Start Koi and press its global shortcut (default: `Alt+Space`) to show or hide the panel. Type to search. The settings button in the bottom-right corner opens options for the interface language, shortcut, startup behavior, default search engine, home layout, and ignored file-search directories, and shows the “Index & diagnostics” section.

Filters apply only in the file search mode. Click the filter button at the right of the search box to open the filter settings panel, choose a category, enter a value, and click Add (or press `Enter` in the panel input); you can also paste raw syntax such as `size:>100mb`. Typing a filter in file search and ending it with a space still turns it into a chip below the search bar (for example `ext:pdf` becomes “Type PDF”). Remove a chip with its close button, `Backspace` while the input is empty, Clear filters in the panel, or `Esc`; `Esc` clears keywords first, then filters, then returns home or hides the panel.

Type `>` to list built-in tools filtered by your input; type a tool token followed by a space to enter tool mode, for example `>calc 2*(3+4)`, `>ts 1766400000`, `>b64 hello`, `>uuid`, or `>hash hello`. Base64 provides an Encode / Decode switch on the right of the input (encode `hello` to `aGVsbG8=`, or switch to Decode and enter `aGVsbG8=` to get `hello`), keeping the current text when toggled; Hash lists MD5, SHA-1, SHA-224, SHA-256, SHA-384, and SHA-512 results at once. You can also open the tool list from the “Tools” home action and pick a tool. Results update while you type; press `Enter` to copy one and keep the panel open.

| Key | Action |
| --- | --- |
| `Alt+Space` | Show or hide Koi (configurable in Settings) |
| `Up` / `Down` | Move selection (arrow keys also navigate the grid layout) |
| `Tab` / `Shift+Tab` | Cycle through Apps, Files, and Windows in mixed home search |
| `Enter` | Open the selected item |
| `Ctrl+Enter` | Run the selected app or pinned app as administrator, where supported |
| `>` | Pick a built-in tool from the home search box, or type a tool token and press Space to enter tool mode |
| `Backspace` | Remove the last filter when the input is empty |
| `Esc` | Close an add form, clear keywords then filters, return to home, or hide the panel |
| Right-click | Open the context menu for the selected item |

When Koi is running elevated, items opened normally are handed to a non-elevated helper process so they do not inherit administrator privileges. Choosing **Run as administrator** raises a UAC prompt through the helper instead.

## Requirements

- Windows
- [Go](https://go.dev/) 1.27.3 or newer (as declared in `go.mod`)
- Rust toolchain with Cargo for building the native NTFS module
- `bash` (Git Bash or WSL) for `scripts/build.sh`

The MyGo CLI is declared as a Go tool dependency in `go.mod`; `go tool mygo` works without a separate installation once modules are downloaded.

## Development

```sh
git clone https://github.com/nefelibetas/Koi.git
cd Koi

# Run a development build
go tool mygo dev
```

Build release artifacts for Windows:

```sh
bash scripts/build.sh
```

The build writes `Koi.exe` and the installer (`Koi-setup-<version>-<arch>.exe`) under `build/windows-amd64/`. The script renames MyGo's lowercase `koi-setup-*.exe` installer to the `Koi-` prefix.

Run the checks:

```sh
go tool mygo vet .
CGO_ENABLED=0 go test ./...
go tool mygo i18n check -generated
```

After changing strings in `locales/en.json` or `locales/zh-Hans.json`, regenerate the Go catalog:

```sh
go tool mygo generate
```

## Data and files

| Path | Contents |
| --- | --- |
| `%APPDATA%\Koi\settings.json` | User settings: shortcut, home layout/order, default engine, ignored paths |
| `%APPDATA%\Koi\locale` | Saved interface language (MyGo user data) |
| `%APPDATA%\Koi\bookmarks.json` | Bookmarks and pinned apps |
| `%APPDATA%\Koi\search-engines.json` | Custom web search engines |
| `%APPDATA%\Koi\clipboard.dat` | DPAPI-encrypted clipboard history when persistence is enabled (current user only) |
| `%LOCALAPPDATA%\Koi\files.db` | Cached NTFS file index |
| `%LOCALAPPDATA%\Koi\icons\` | Cached search engine favicons |
| Scheduled task `Koi` | Administrator launch at login when enabled, managed through Task Scheduler |

Clipboard history is kept in memory only by default and is not written to disk. Enabling “Keep clipboard history” in Settings saves it encrypted with Windows DPAPI to `%APPDATA%\Koi\clipboard.dat`; turning the setting off deletes that file.

## Performance comparison

Measured on the same Windows x64 machine (16 logical cores, C: NTFS volume) on 2026-12-18. Memory figures are approximate private working set values observed in Task Manager (the "Memory" column), not a controlled stress benchmark; CPU figures are average process CPU time during idle sampling. Koi ran with default settings (`GOGC=50`, no optional ignore paths enabled); Listary's memory and CPU are summed across its four processes.

### File search modes and index

| Application | File search mode | Indexed entries |
| --- | --- | ---: |
| Koi | NTFS MFT full scan + USN Journal updates; in-memory index plus an on-disk `files.db` snapshot (same memory + database model as Everything) | 2,865,535 |
| Everything | NTFS MFT + USN Journal; in-memory database saved to `Everything.db` daily and on exit | 2,865,535 |
| Listary | Background disk index for NTFS volumes with real-time updates | 2,865,535 |

### Memory and idle CPU

| Application | Idle memory | Memory with large file result sets (~8000+) | Memory behavior | Idle CPU (one core / all 16 cores) |
| --- | ---: | --- | --- | ---: |
| Koi | ~171 MiB | Roughly 245–260+ MiB observed | Memory rises with a large file result set and was observed around 245–260+ MiB; no guaranteed hard ceiling was verified. Returns to idle after clearing the query | 0.13% / 0.008% |
| Everything | ~210 MiB | Stable, within ~10 MiB fluctuation | No significant spike | 0.21% / 0.013% |
| Listary | ~217 MiB (4 processes) | Stable, within ~10 MiB fluctuation | No significant spike | 0.30% / 0.019% |

Indexed entry count is the same for all three tools: **2,865,535** entries (2,389,831 files + 475,704 directories for the C: NTFS volume; Koi counts each hard-link name and NTFS `$` metadata entries with no optional ignore paths enabled). Idle CPU is a sampled average; searches, index updates, and garbage collection can cause short spikes. Figures are for reference only and vary with versions, settings, and system activity.

## Project layout

```text
.
├── main.go                 application entry point, elevation and single-instance setup
├── internal/
│   ├── app/                launcher state, window, tray, settings, shortcuts, elevation helpers
│   ├── apps/               installed app catalog, pinyin search and icon cache
│   ├── bookmarks/          bookmark storage
│   ├── clipboard/          clipboard history snapshots
│   ├── components/         shared UI components
│   ├── design/             design tokens, styles and motion
│   ├── files/              NTFS file index, filtering, incremental updates and cache
│   ├── icons/              embedded SVG icons
│   ├── launcher/           page/mode/action/search-engine models
│   ├── modules/ntfs/       native Rust NTFS module (MFT and USN Journal)
│   ├── pages/              input, content, utility, settings and clipboard panes
│   ├── search/             shared text search index
│   └── shell/              Windows shell integration, elevation and autostart
├── locales/                zh-Hans and en message catalogs plus generated Go accessors
├── resources/              application icon
└── scripts/                build helper
```

## Credits

- Built with [MyGo](https://github.com/egoist/mygo).
- NTFS parsing uses [ntfs-rs](https://github.com/nefelibetas/ntfs-rs).
- Icons are based on [Lucide](https://lucide.dev/); see `internal/icons/LICENSE`.
