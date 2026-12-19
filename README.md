# default-browser-hook

Tiny Linux URL router written in Go.

`default-browser-hook` can be used as a desktop URL opener. It receives a URL, inspects the calling process ancestry, matches ordered TOML rules, and launches the configured browser or with a different profile.

## Build

```bash
go build ./cmd/default-browser-hook
```

## Install

Install the command to `~/.local/bin/default-browser-hook`, install the app icon, and create the desktop entry:

```bash
make install
```

Override the install prefix if needed:

```bash
make install PREFIX=/usr/local
```

## Configuration

Default config path:

- `$XDG_CONFIG_HOME/default-browser-hook/config.toml`
- fallback: `~/.config/default-browser-hook/config.toml`

Example:

```toml
default = "chrome"

[browsers]
firefox = ["firefox", "--new-tab"]
chrome = ["google-chrome", "--new-tab"]

[[rules]]
caller_regex = "(^|/)code$|(^|/)code-insiders$"
browser = "firefox"

[[rules]]
name = "youtube-to-firefox"
url_regex = "www\\.youtube\\.com"
browser = "firefox"
```

See `config.example.toml` for a copyable sample.

Rules are evaluated top to bottom. First match wins. If a rule has both `caller_regex` and `url_regex`, both must match. If no rule matches, `default` is used.

Browser commands are arrays and no shell expansion is performed. By default, the URL is appended automatically. If a command contains an argument exactly equal to `{url}`, that argument is replaced with the URL and the URL is not appended; use this for launchers such as Flatpak Chrome that need `@@u {url} @@`.

## Usage

Open a URL:

```bash
default-browser-hook https://www.youtube.com
```

Use a custom config:

```bash
default-browser-hook -config ./config.toml https://example.com
```

Preview routing without launching a browser:

```bash
default-browser-hook -dry-run https://www.youtube.com
```

Include caller ancestry diagnostics:

```bash
default-browser-hook -dry-run -verbose https://www.youtube.com
```

The desktop entry is written to:

- `$(PREFIX)/share/applications/default-browser-hook.desktop`
- default: `~/.local/share/applications/default-browser-hook.desktop`

`make install` does not set default handlers automatically. Set it as the default handler with your desktop environment or commands such as:

```bash
xdg-settings set default-web-browser default-browser-hook.desktop
xdg-mime default default-browser-hook.desktop x-scheme-handler/http
xdg-mime default default-browser-hook.desktop x-scheme-handler/https
```

## Notes

- Regex uses Go regexp syntax and is case-sensitive by default. Use `(?i)` for case-insensitive patterns.
- Caller matching checks full Linux process ancestry through `/proc`.
- Matching evaluates each ancestor entry individually against executable paths, basenames, process names (`comm`), and script/app paths from `cmdline`.
