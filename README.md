# codeshell

A lightweight browser workspace that runs inside a container, built to replace Node-RED for per-client integrations and one-off jobs.
You get a file editor, VS Code-style terminals, and a supervised `start.sh`. You don't need a git repo or a CI/CD pipeline for every small custom integration.

- **Backend:** Go, one ~10 MB static binary with the UI embedded. It only serves plain files, PTYs and the `git` CLI: no language servers and no compilers.
- **Frontend:** Svelte 5, CodeMirror 6 (editor, with @codemirror/merge for diffs) and xterm.js (terminals). Syntax modes are loaded per file type.

## How it works

| Path / thing | Behaviour |
| --- | --- |
| `/code` (volume, **required**) | Your code. This is the root of the file tree and the working directory of every terminal. |
| `/code/start.sh` | Runs on every container start, restart and recreate. Install dependencies here, run migrations, then `exec` the long-running process. A commented template is created on first boot. |
| Terminals | Temporary. Anything started or installed from a terminal is gone after a restart unless `start.sh` does it again. Terminals survive page reloads and reconnects (scrollback is kept on the server). |
| start.sh output | Shown as the `start.sh` entry in the terminal panel, with **Restart** and **Stop** buttons. The status shows in the top bar. |
| Other volumes (optional) | Persist `/data`, `/root` (package caches), `/opt` (runtimes) and so on, so `start.sh` gets faster after the first run. |
| Extra ports (optional) | Publish whatever port your `start.sh` process listens on (`-p 3000:3000`). |

## Run

```sh
docker run -d --name myapp \
  -p 8080:8080 -p 3000:3000 \
  -e CODESHELL_PASSWORD=change-me \
  -v myapp-code:/code -v myapp-state:/var/lib/codeshell \
  ghcr.io/panth977/code-shell:latest
```

Images are published for `linux/amd64` and `linux/arm64`: `:latest` (main), `:<branch>`, `:<branch>-<short sha>` and `:vX.Y.Z` for
release tags. To build it yourself, run `docker build -t codeshell .`

Open http://localhost:8080 and sign in as `admin` with your password. A link can sign in for you: `http://localhost:8080/?login=admin:<password>` skips the login page (the parameter is removed from the address bar right away; the password still ends up in browser history and proxy logs, so use it only on links you control). See `docker-compose.example.yml` for a compose setup.

### Example `start.sh`

```bash
#!/usr/bin/env bash
set -e
command -v node >/dev/null || (apt-get update && apt-get install -y nodejs npm)
npm ci
exec node index.js
```

## Configuration

| Env | Default | |
| --- | --- | --- |
| `CODESHELL_PASSWORD` | random (logged on start) | Login password. `-` turns login off (only behind something that already controls access). |
| `CODESHELL_USER` | `admin` | Login user. |
| `CODESHELL_ADDR` | `:8080` | UI/API listen address. |
| `CODESHELL_CODE_DIR` | `/code` | Workspace root. |
| `CODESHELL_START_RESTART` | `on-failure` | `no`, `on-failure` or `always`. Restarts back off from 1s to 60s. |
| `CODESHELL_STATE_DIR` | `/var/lib/codeshell` | Holds the session-signing secret. Mount it to stay logged in across a recreate. |
| `CODESHELL_SECRET` | – | Fixed session secret, used instead of the state dir. |
| `CODESHELL_SESSION_HOURS` | `168` | How long a login lasts. |
| `CODESHELL_SHELL` | `$SHELL` or bash | Shell used for new terminals. |
| `CODESHELL_ALLOWED_ORIGINS` | same host | Comma-separated origin patterns allowed to open terminal websockets. Set this when the UI is served behind a proxy on another host. |

`CODESHELL_PASSWORD` and `CODESHELL_SECRET` are removed from the environment of terminals and `start.sh`.

## Shortcuts

| | macOS | Linux / Windows |
| --- | --- | --- |
| Quick open file | ⌘P | Ctrl+P |
| Save / Save all | ⌘S / ⌘⌥S | Ctrl+S / Ctrl+Alt+S |
| Split editor right | ⌘\ | Ctrl+\ |
| Focus editor group 1–4 | ⌘1–4 | Ctrl+1–4 |
| Close tab / prev, next tab | ⌥W / ⌥[ ⌥] | Alt+W / Alt+[ Alt+] |
| Toggle sidebar / panel | ⌘B / ⌘J | Ctrl+B / Ctrl+J |
| Toggle terminal / new terminal | Ctrl+` / Ctrl+Shift+` | same |
| Find / replace, go to line | ⌘F, ⌘⌥G | Ctrl+F, Ctrl+Alt+G |
| Toggle comment, select next match, move line | ⌘/, ⌘D, ⌥↑↓ | Ctrl+/, Ctrl+D, Alt+↑↓ |

On Linux and Windows, Ctrl+letter keys typed inside a terminal go to the shell (Ctrl+P, Ctrl+B and so on). Use Ctrl+Shift+C to copy there.

### Terminals and TUIs (Claude Code and friends)

- **Full-size terminal:** drag a terminal from the panel's list into the editor area (or use the *Move Terminal into Editor Area* button). It becomes an editor tab that can be split and moved like a file; close the tab or drag it back onto the panel to return it there.
- **Copy:** apps that copy with OSC 52 (Claude Code, tmux, neovim) put the text on your browser's clipboard. If the browser blocks it (plain-HTTP origin, page not focused), the next click or key press finishes the copy.
- **Shift+Enter** sends `ESC CR` (the same as Option+Enter), which TUIs read as "new line" rather than "submit".
- **Paths and files:** drop a file from the explorer onto a terminal to type its absolute path. Drop files from your computer, or paste a screenshot/image/copied file with ⌘V (Ctrl+Shift+V), and they are uploaded to `$TMPDIR/codeshell-drops/` (removed after a day, never in `/code`) and their paths are typed in. Ctrl+V with an image on the clipboard does the same (Claude Code's image-paste key); otherwise it is sent to the terminal as usual.

### Git

codeshell shows the git repositories in `/code` visually: the code dir itself (or a repo that contains it) and any repo up to four folders below it, so a `/code` with several checkouts works. It runs the container's `git`; nothing is reimplemented.

- **Explorer:** changed files are coloured and carry a letter (`M` modified, `A` added, `U` untracked, `D` deleted, `R` renamed, `!` conflict); folders with changes inside get a dot. Files and folders your `.gitignore` hides (and `.git`) are dimmed.
- **Editor gutter:** a bar next to the text marks lines added (green) or changed (blue) since the last commit, and a red wedge marks deleted lines. It updates as you type. Click it to open the diff.
- **Diff tabs:** side by side, HEAD (or the staged version) on the left, the file on the right. The working-tree side is editable and saves like any tab; the arrows between the sides revert one change. Also opened from Source Control, a tab's *Open Changes* or a commit in the history.
- **Source Control** (sidebar tab, or click the branch in the status bar): staged changes, changes and merge conflicts per repo, with stage, unstage and discard per file or all at once; a commit box (⌘Enter / Ctrl+Enter; *Commit All* when nothing is staged; *Amend*); fetch, pull (fast-forward only) and push; and the commit history, where each commit lists its files and opens their diffs.

OS and editor junk (`.DS_Store`, `._*`, `Thumbs.db`, `__pycache__/`, `*.pyc`, `*.swp`, `*~`…) is always ignored, on top of your own global excludes (`core.excludesFile` or `~/.config/git/ignore`). `git` in a terminal does not know these defaults; add them to your global excludes file to match.

Pull and push never prompt for credentials: set up an SSH key or a credential helper in the container first (from a terminal).

Editor tabs can be dragged between groups, or dropped on the right side of a group to open a new split. Files can be dragged in the explorer to move them, or dropped from your desktop to upload them.

## Develop

```sh
make web                 # build the UI into internal/web/dist (embedded by go:embed)
make run                 # build the binary and serve ./.dev/code on :8080 (password: dev)
cd web && npm run dev    # hot-reload UI on :5173, proxies /api to :8080
make check               # go vet + svelte-check
```

## Layout

```
cmd/codeshell/       main: wiring, CSRF guard, gzip, graceful stop
internal/config/     env config
internal/auth/       single-user login, HMAC session cookie, login back-off
internal/fsapi/      list/read/write/create/rename/delete/find/upload/download, confined to the code dir
internal/gitapi/     git status, file at a ref, stage/unstage/discard/commit, fetch/pull/push, history (runs `git`)
internal/term/       PTY sessions, websocket bridge, start.sh supervisor
internal/web/        embedded UI
web/                 Svelte app
```

## Security notes

Anyone who can sign in has a root shell in the container. Put codeshell behind HTTPS (a reverse proxy) and use a strong password.
Every state-changing request needs the session cookie (`SameSite=Strict`) and an `X-Codeshell` header. Repeated failed logins from one IP are locked out for longer each time.

## License

[Apache-2.0](LICENSE)
