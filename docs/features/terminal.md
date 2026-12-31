# Terminal

How it works and why. Read before changing this area; keep it up to date.

Done (terminal panel, spec in docs/superpowers/specs/2026-12-31-hobstack-terminal-design.md): the user's own shell inside a project, in a panel above
the git and Docker bar (both in `.ws-dock`), on every section. Opened by `>_ Terminal` at the bar's right end or Cmd+T / Ctrl+T (also Ctrl+`; open without the
keyboard = focus, else hide; nothing under an open modal) (terminal.js; the bar now shows
on a project without git or compose files too, when the terminal is available). One tab per shell, always opened in the project's path (its first
folder; the user asked for no folder question on +); x closes it, after a confirm when a command runs; `exit` closes its tab; the last tab closed hides the panel. The top edge drags the
height (localStorage "hobstack-term-height"); the panel comes back open with the same tab ("hobstack-term-open-<pid>"). Ask Kai's button stands above the
open panel (--term-h).

Sessions (internal/term): they belong to the app, not to the page. Leaving the page only detaches; attaching replays the last 256 KB, then the live output.
At most 20. A page more than 1024 chunks behind is dropped and attaches again by itself. HobStack's shutdown ends them all (hang up, SIGKILL after 2 s).
macOS / Linux: creack/pty, $SHELL -l (login shell: the user's PATH, aliases, prompt), LANG=en_US.UTF-8 when there is no locale (started from Finder).
Busy = the terminal's foreground process group is not the shell. Windows (term_windows.go): ConPTY through golang.org/x/sys (Windows 10 1809+), pwsh, else
powershell, else %ComSpec%; Busy = the shell has a child process. Programs started from it that are not attached to the console (an editor) stay after close.

Transport (internal/web/api_term.go): GET / POST /api/projects/{id}/terminals, DELETE .../{term}, and the only WebSocket of the app at .../{term}/ws
(coder/websocket): binary = output / keys, text = {cols, rows}; the first message is the replay; close code 1000 = the shell ended. SSE + one POST per key
would lag. xterm.js answers the terminal's questions (cursor position...) found in the output; on a replay those answers are thrown away, or they would be
typed into the shell.

Security: only the app's own window has the terminal. The API has no sign-in, so an agent with curl could open a shell past the command rules. The window
gives its page a key made at every start (window.hobstackApp.terminalKey: WKUserScript / window_shim.js); terminal.js takes it at load, before any mod
runs, and deletes it from the global. All four routes ask for it (header X-HobStack-Terminal; the WebSocket: the second offered protocol), and the WebSocket
also wants our own Origin. Never put the key in an HTTP answer, a log, a file or an environment. So there is no button in a browser, on Linux (no app
window) or inside another machine's frame (embed.js). The command rules do not apply to what the user types. POST takes no folder and no command.

Restart: the automatic update waits while a command runs in a terminal (main.go), a manual update and Quit in Settings ask first (409 {running,
terminals}; GET /api/update `terminals`). An idle shell does not hold anything and closes. The tray / menu bar's Quit asks only about agents.

Vendored: static/vendor/xterm (xterm.js 6.0.0, addon-fit 0.11.0, MIT), loaded on the first open; colors from the theme's variables, read again when the
theme changes.

Verified: macOS, in the app window (output, size, paste) and in headless Chrome (vim, Ctrl+C, 200,000 lines, coming back to the page, themes).
Not verified: Windows (compiles; internal/term/term_windows_test.go needs a real one). On Windows Ctrl+W hides the HobStack window, also from the terminal.
