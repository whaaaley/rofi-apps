# rofi-apps

**Your app list in rofi, in columns that line up.**

Rofi-apps is a replacement for [rofi](https://github.com/davatorium/rofi)'s `drun` app list. Rofi runs it as a script mode, and it lists your installed apps in three columns: the app's name, a tag from its name such as `Script` or `Flatpak`, and its generic name such as `Web Browser`. It shares `drun`'s history, so your most-used apps come first, and passes each app's icon for rofi to show when icons are turned on. Pick a row to launch that app.

![rofi-apps listing apps in rofi, with tags such as Script, Nix and AppImage in a middle column and generic names right-aligned](docs/launcher.png)

<sub>The rofi theme in this screenshot is [rofi/config.rasi](rofi/config.rasi): Arc-Dark with JetBrains Mono, flat dark rows and a teal highlight.</sub>

The program starts in `main.go`. Its one setting is the `--width` flag, described in [Usage](#usage).

## Background

Rofi's own app list, `rofi -show drun`, prints each app's generic name in parentheses straight after the name, so the generic names start at a different place on every row and never line up. Rofi has no setting to right-align part of a row, and `drun` builds its list inside rofi, with no output another program could reformat.

Rofi-apps takes `drun`'s place instead. Rofi runs it as a script mode: rofi-apps prints the rows, and rofi draws them and handles typing and picking. Rofi-apps lines the columns up by padding each row with spaces. This works only when rofi uses a monospaced font, where every character is the same width; with a proportional font the columns drift.

## Install

Rofi-apps needs three things on your system:

- **Go 1.21 or later**, to build it, unless you download a built binary as described below. If your Go is older than the version `go.mod` names, Go downloads that version itself, as long as `GOTOOLCHAIN` is left at its default, `auto`.
- **Rofi**, set to a monospaced font, as [Background](#background) explains. [`rofi/config.rasi`](rofi/config.rasi) is the theme the screenshots use; copy it to `~/.config/rofi/config.rasi` to get the same look. It leaves icons off; add `show-icons: true;` to its `configuration` block to show them.
- **`gtk-launch`**, which starts the app you pick. On Debian and Ubuntu it is in the `libgtk-3-bin` package.

To install it:

1. Run `go install github.com/whaaaley/rofi-apps@latest`. Go puts the `rofi-apps` program in `$GOBIN`, or in `$GOPATH/bin` when that is unset, which is `~/go/bin` by default. That folder must be on your `PATH`.
2. Run `rofi -show apps -modi apps:rofi-apps`. Rofi opens with the list of apps. Press Escape to close it.

To install without Go, download `rofi-apps-linux-amd64` or `rofi-apps-linux-arm64` from the [latest release](https://github.com/whaaaley/rofi-apps/releases/latest), check it against the release's `checksums.txt` with `sha256sum --check --ignore-missing checksums.txt`, then rename it to `rofi-apps`, make it executable with `chmod +x rofi-apps`, and move it into a folder on your `PATH`, such as `~/.local/bin`.

To build from a clone instead, run `go install .` from the clone's root.

## Usage

Rofi runs rofi-apps; you run rofi:

```sh
rofi -show apps -modi apps:rofi-apps
```

`-modi apps:rofi-apps` names a mode `apps` that runs `rofi-apps`, and `-show apps` opens rofi on it. To use it as your launcher, bind that command to a key in place of `rofi -show drun`. For example, in sway's config:

```text
bindsym $mod+d exec rofi -show apps -modi apps:rofi-apps
```

Rofi-apps takes one flag, written into the mode's command:

- `--width <cells>` sets the row width in characters. The generic names end at this width. It defaults to 82, chosen for a 960-pixel rofi window with a 14-point font. If the generic names stop short of the window's right edge, or wrap past it, change the width until they reach the edge, as in `rofi -show apps -modi "apps:rofi-apps --width 80"`.

Type to filter the list, as in any rofi menu. The filter ignores case and matches text anywhere in the row, so typing `ter` finds both `Chatterino` and every `Terminal`:

![rofi-apps filtered by "ter", matching app names, tags and generic names](docs/search.png)

Enter launches the selected app and closes rofi. Escape closes rofi without launching anything.

Rofi-apps exits with one of these codes:

- 0 after printing the list, or after launching an app.
- 1 when `gtk-launch` cannot be started. It prints the reason on standard error.
- 2 on bad usage, such as an unknown flag or a `--width` that is not a whole number of at least 1. It prints the usage on standard error.

## What it does

### Finding apps

Rofi-apps reads the `.desktop` files that describe installed apps, and decides which to list the way `drun` does. It looks in the `applications/` folder inside each of these data folders, in order, including subfolders:

1. `$XDG_DATA_HOME`, or `~/.local/share` when it is unset.
2. Each folder listed in `$XDG_DATA_DIRS`, or `/usr/local/share` and `/usr/share` when it is unset. An empty entry in the list, or a folder listed twice, is skipped.

Each file has a desktop id: its path under `applications/`, with each `/` turned into `-`, such as `kde-dolphin.desktop`. When two data folders hold the same id, the first folder wins. This is how a copy in your own `~/.local/share/applications` replaces the system's copy of the same app.

A file is skipped, and replaces nothing, when it cannot be read, is not valid UTF-8, or has no `[Desktop Entry]` group. It is also skipped when a line is not a `[Group]` header, a `#` or `;` comment, a blank line or a `Key=Value` pair, or when a key comes before the first group.

An app is listed when its `[Desktop Entry]` group has all of these:

- `Type=Application`, a `Name` and an `Exec`.
- Neither `Hidden=true` nor `NoDisplay=true`.
- No `OnlyShowIn` that leaves out every desktop in `$XDG_CURRENT_DESKTOP`, and no `NotShowIn` naming one of them. Both are checked only when `$XDG_CURRENT_DESKTOP` is set.
- No `TryExec`, or a `TryExec` that is an executable file or a program on your `PATH`.

As in `drun`, a file still claims its id when it is `Hidden`, `NoDisplay`, or shown only in another desktop, so a copy in your own folder with `Hidden=true` hides that app, even when the system has a valid copy. A file with no `Name`, an application with no `Exec`, a `TryExec` that is not executable, or a `Type` other than `Application`, `Link` or `Service` claims nothing, so a later folder's copy still shows. `drun` also lists `Link` and `Service` entries; rofi-apps lets them claim their id, as `drun` does, but lists applications only, since `gtk-launch` starts applications only. Only the plain `Name`, `GenericName` and `Icon` keys are read, not translated ones such as `Name[de]`.

### The table

Each row has three columns, after the app's icon when rofi shows icons:

1. **Name.** The app's `Name`, less any tag.
2. **Tag.** When the name ends in a part in parentheses, such as `Zed Font Size (Script)`, that part becomes the tag, without its parentheses. Every tag starts at the same column, two characters past the longest name.
3. **Generic name.** The app's `GenericName`, right-aligned so it ends at the row's width.

The icon is the entry's `Icon`, which rofi finds in your icon theme as `drun` does. Rofi draws icons only with `show-icons: true` in its config; without it the rows have no icon column.

The tag and generic name are shown in italics at 59% opacity. They are dimmed with opacity rather than a fixed color, so they keep rofi's own text color: gray on most rows, and a faded white on the highlighted row, where rofi's text turns white. A fixed color would stay gray on the highlighted row, since rofi cannot change a color set in a row's markup. They stay the same size as the name, because the padding counts characters and only lines up when every character is the same width. When a row is too long for the width, its generic name still gets one space before it. An app with no tag or no generic name leaves that column empty.

### Order and history

Rofi-apps uses `drun`'s own history file, `rofi3.druncache` in `$XDG_CACHE_HOME`, or `~/.cache` when it is unset. Launching an app from either `drun` or rofi-apps counts toward the same history.

Apps the history names come first, in the file's order. The rest follow, sorted by name, ignoring case; apps with the same name stay in the order they were found: data folders in search order, then by path within each folder.

The file holds one `<count> <desktop id>` line per app, as rofi writes it. When you launch an app, rofi-apps adds 1 to its count, or adds it with a count of 1, then writes the file back the way rofi does: sorted from the highest count down, every count lowered by the smallest one, and at most 25 lines. A missing history file counts as empty, and a history file that cannot be written does not stop the app from launching.

### Launching

Rofi calls rofi-apps twice:

1. **To list the apps.** Rofi-apps prints two option lines, which set the prompt to `apps` and turn on markup in the rows, then one line per app. Each line holds the row's markup, a NUL byte, and the row's options, the icon and the desktop id, as `rofi-script(5)` describes.
2. **When you pick a row.** Rofi runs rofi-apps again with `ROFI_RETV=1`, the row's desktop id in `ROFI_INFO`, and the row's text as the last argument. Rofi-apps ignores that text, which is ambiguous when two apps share a name, and launches by the id alone. It counts the launch in the history, runs `gtk-launch` with the id minus `.desktop`, and exits without waiting for the app or printing anything, so rofi closes.

A call with `ROFI_RETV` set to anything other than `0` or `1`, or with `ROFI_RETV=1` and no `ROFI_INFO`, launches nothing and prints nothing. With `ROFI_RETV` unset or `0`, rofi-apps lists the apps whatever `ROFI_INFO` holds. `gtk-launch` reads the entry's `Exec` line and starts the app, so rofi-apps never parses `Exec`.

## Prior art

- [Rofi's `drun` mode](https://github.com/davatorium/rofi/blob/next/source/modes/drun.c) is the app list rofi-apps replaces. Rofi-apps follows its rules for which desktop entries to list, its history file and its sort order, reimplemented in Go rather than copied from rofi's C code.
- [J4-dmenu-desktop](https://github.com/enkore/j4-dmenu-desktop) also reads desktop entries and keeps a usage history, but sends the list to a separate dmenu-style menu program rather than running inside rofi.

## Project structure

- `main.go`: the program's entry point. It passes its arguments and environment to `cli.Run` and exits with the code it returns.
- `go.mod`: the module, `github.com/whaaaley/rofi-apps`, and the Go version it builds with.
- `src/`: the code, one Go package per folder, each with its tests beside it:
  - `desktop/`: finds the data folders and reads their desktop entries, filtered as `drun` filters them.
  - `history/`: reads and updates `drun`'s history file.
  - `rows/`: splits off each name's tag and lays out the padded rows with their row options.
  - `cli/`: answers rofi's two calls, listing the rows or launching the chosen app.
- `scripts/check`: runs the lint and test checks in [Testing instructions](#testing-instructions).
- `.github/workflows/check.yaml`: runs those checks on every pull request, and before each release.
- `.github/workflows/release.yaml`, `scripts/ci/build-binaries.sh` and `scripts/ci/create-release.sh`: on every push to `main`, run the checks, build Linux binaries for amd64 and arm64 with a checksums file, and publish them as a GitHub release tagged `v0.1.<run>`, where `<run>` is the workflow's run number. The build runs without a write token; a separate job with a fresh checkout publishes the files.
- `docs/`: the screenshots in this README.
- `rofi/config.rasi`: the rofi theme the screenshots use.
- `canon.toml` and `.canon-shared/`: the rules `canon check` holds the project to, the shared ones word for word as in the sibling projects.
- `AGENTS.md` and `CLAUDE.md`: links to this README, for coding agents that look for those file names.

## Testing instructions

Run the checks from the repository's root. `scripts/check` runs the same checks CI runs:

- `scripts/check lint` fails if `gofmt` would reformat any file, then runs `go vet ./...` and `canon check`, which needs [canon](https://github.com/whaaaley/canon) installed and does not run in CI.
- `scripts/check test` runs `go test ./...`.

The tests need no setup. Each one writes its own desktop entries and history file into a temporary folder, and the `cli` tests replace the environment and `gtk-launch` with stand-ins, so the tests never need rofi, open a window or start an app.

## Code style

Rofi-apps is standard Go with no dependencies outside the standard library. CI fails when `gofmt` would change a file or `go vet` reports a problem.

Keep the pure logic in `desktop`, `history` and `rows`, which take values and paths and return values. Only `cli` reads the environment or starts processes, so the rest stays testable without a desktop.

Coding agents load the `go` skill for Go changes and the `write-docs` skill for this README.

## Unsupported

These were proposed and decided against:

- **Lenient INI parsing.** Rofi-apps reads desktop entries by the desktop entry format alone. A general INI parser such as Python's `configparser` also accepts `Key: Value` lines and indented continuation lines, and copies keys from a `[DEFAULT]` group into every other group. No desktop entry uses any of these. A file with `Key: Value` or continuation lines is skipped, as [Finding apps](#finding-apps) describes, and a `[DEFAULT]` group is read as an ordinary group whose keys stay in it.

## Common issues

**The generic names stop short of the window's right edge, or run past it.** Rofi-apps cannot see how wide your rofi window is, so it pads each row to `--width` characters, 82 by default. Your rofi theme's width, font, padding and icon size decide how many characters actually fit. Pass a larger `--width` if the names stop short, or a smaller one if they wrap or are cut off, as in `rofi -show apps -modi "apps:rofi-apps --width 80"`.

**The columns do not line up.** Rofi is using a proportional font, where characters differ in width, so the padding spaces do not match the text they pad. Set a monospaced font in your rofi config, such as `font: "JetBrains Mono 14";` in `config.rasi`.

## Contributing

1. Clone the repository. On the first build, Go downloads the version `go.mod` names if yours is older.
2. Make your change, and run both checks in [Testing instructions](#testing-instructions) before each commit.
3. Write each commit message as a [Conventional Commits](https://www.conventionalcommits.org/) subject, such as `fix: keep equal names in discovery order`.
4. Run `git config core.hooksPath .hooks` once in your clone, so git refuses a message in another form.

A pull request runs `.github/workflows/check.yaml`. Each push to `main` runs `.github/workflows/release.yaml`, which publishes a release tagged `v0.1.<run>` once the checks pass.

## License

Rofi-apps is released under the [MIT license](LICENSE), copyright 2026 Dustin Dowell.
