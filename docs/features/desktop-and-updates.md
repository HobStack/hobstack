# Desktop app, installs and updates

How it works and why, moved from CLAUDE.md. Read before changing this area; keep it up to date.

Done (logs for bug reports): the app log <data>/hobstack.log (config.Paths.LogFile, over 10 MB moved to .1) is always written, also with a
terminal (then tee to stderr; cmd/hobstack logToFile); the first line has the version and OS / arch. Failures that pause a project go to it
(Cannot start <agent>, Claude sign-in failures) and so does every failed run (project, run id, agent, the error's first line). A claude that
cannot start leaves no run log (runner.Start removes the file it created; runner.RemoveEmptyLogs sweeps the empty ones of older versions at
startup). Report a bug offers "Include the recent HobStack log" (on): GET /api/feedback/log gives the last 200 lines, redacted (web.redactLogLine:
the home folder -> ~, /mcp/<token>, /mcp-proxy/<secret>, sk-ant-..., Bearer, token= / secret= / password= / api_key= values -> <hidden>);
feedback-logic.js fitLog keeps the newest lines that fit in GitHub's address (MAX_URL 7500, oldest dropped first) and feedbackURL adds them as a
folded <details> block; the popup shows exactly what is sent, and Show log file (POST /api/feedback/log/reveal) reveals the whole file to drag in.

Done (rename to HobStack): the Go module, cmd/hobstack, the binary, the texts and the prompts (HOBSTACK_MCP_REGISTRY_URL,
X-HobStack). On first start config.MoveLegacyData moves ~/.foreman to ~/.hobstack (foreman.db -> hobstack.db, with -wal/-shm)
and leaves a symlink on the old path; store.RewriteDataRoot replaces the path in the agents' instructions, briefs, recurring
tasks and task_changes.path. The history stays as it was written (the old events have the actor "Foreman"; two real agents
are named that). The localStorage keys "foreman-*" move to "hobstack-*" in app.js. The default folder for new projects: ~/HobStack.

Done (versions and in-app update, spec in docs/superpowers/specs/2026-11-05-hobstack-self-update-design.md):
tags vX.Y.Z (the first v1.0.0), config.Version through -ldflags (a plain go build = "dev"; scripts/build.sh puts git describe),
`hobstack version`. On a tag push, .github/workflows/release.yml runs the tests and scripts/build-release.sh (archives
hobstack_<ver>_<os>_<arch>.tar.gz/.zip + checksums.txt) and publishes the release (the notes = the annotated tag's message). The package
internal/selfupdate: the list of releases from GitHub (config.UpdateRepo, /releases?per_page=30, the highest version that is not a draft / pre-release; not /releases/latest, which is the last one published) at startup + hourly, Newer by semver; Update:
sha256 from checksums.txt, the binary in <exe>.new, probe `version`, the old one -> .prev, team.Hold until no run is running anymore,
a VACUUM INTO copy in ~/.hobstack/backups (the last 3), restart through selfupdate.Reexec with --no-open. UI (update.js): modal on
entry with the version and the notes (Later / Skip this version), the badge in the top bar (ui.setTopbarExtra), Settings > Version;
/api/update*.

Done (automatic update + Settings sections): Settings > Updates "Update automatically" (app.json autoUpdate, off by default; PUT
/api/update/auto, refused on local builds: only release versions, web.SetUpdater autoOK). cmd/hobstack autoUpdate looks every minute and
calls Updater.StartAuto once selfupdate.AutoDue (a newer installable release, not skipped, state idle, no agent working for AutoIdle = 5 min;
a failed update waits for the user). StartAuto never holds the team while waiting (restartWhenIdle gentle: Hold only at a moment with no
run, re-checked after the hold); Status.Auto. Before the restart main records app.json autoUpdated {from, to, at}: Settings shows "Updated
automatically from vX" and the first page on the new version a toast. "Skip this version" moved to the server (app.json skipVersion, PUT
/api/update/skip; the old localStorage key is migrated once); GET /api/update adds autoUpdate / autoSupported / skipped / autoUpdated. With
auto on, the update window does not open by itself and the badge reads "vX installs when idle". Any page reloads when the server comes
back with another version. Settings (settings.js) is a menu on the left with one section at a time (#/settings/<general|interface|
notifications|accounts|commands|updates>, replaceState on switch; a row of links under 760 px); app-settings.js has settingRow / toggle /
sectionHead (rows with the control on the right) and the General / Interface / Notifications sections.

Done (Claude Code from the app, spec in docs/superpowers/specs/2026-11-05-hobstack-claude-setup-design.md): HobStack starts
even without claude (claudecli.Find: PATH, ~/.local/bin, npm global...; team.Hold is a counter, shared with the update;
runner.SetClaude after the install, runner.ErrNoClaude while it is missing). The start page claude-setup.js: Install (the official installer, live output),
Add to PATH (Windows: the user PATH; macOS/Linux: ~/.zshrc / ~/.bash_profile), Log in (terminal with claude auth login);
/api/claude*. With no command (double-click) the binary does start; on error in its own console (Windows) it waits for Enter.

Done (icon, no terminal, start at login, spec in docs/superpowers/specs/2026-11-05-hobstack-background-design.md):
assets/hobstack.ico + cmd/hobstack/rsrc_windows_amd64.syso (scripts/winres, stdlib only), favicon.png. On Windows the release is a
GUI exe (-H windowsgui, no window; a windowless console through cmd.exe CREATE_NO_WINDOW + AttachConsole, inherited
by the agents' commands) and writes to hobstack.log (errors in a MessageBox); started a second time it opens the instance
that is running; the icon next to the clock (cmd/hobstack/tray_windows.go, Shell_NotifyIconW: click = Open, menu Open / Quit).
internal/autostart (Run key / LaunchAgent app.hobstack / XDG autostart; on by default once per release version, the
autostart-chosen marker in the data folder keeps the choice; when on, the entry is moved at every start to the current exe) and Quit in Settings > App (/api/app*).
Windows installer: installer/hobstack.nsi (NSIS, no admin, folder of choice, Desktop / Start menu shortcuts, uninstaller),
built in scripts/build-release.sh; hobstack.portable next to the exe = the data in <folder>/data (config.InstallDir, a move
from ~/.hobstack through config.MoveToInstall); `hobstack quit [--force]` stops the running instance.

Done (macOS and Linux like Windows, spec in docs/superpowers/specs/2026-11-05-hobstack-background-design.md): macOS:
the menu bar (cmd/hobstack/menubar_darwin.go, cgo + Cocoa; start in a goroutine, [NSApp run] on the main thread),
a universal HobStack.app in HobStack-<v>.dmg (scripts/build-mac.sh, job `mac` on macos-latest; afterSwap re-signs the
bundle after an update), PATH from the login shell when started without a terminal. Linux: tray through fyne.io/systray
(StatusNotifierItem) and `hobstack install` / `uninstall` (menu, Desktop, ~/.local/bin, data next to the exe). After
starting a release version, <exe>.prev is deleted (selfupdate.CleanupPrevious).

Done (macOS Developer ID signing + notarization, only in GitHub Actions; guide in docs/macos-signing.md): scripts/build-mac.sh
without MACOS_SIGN_IDENTITY stays ad-hoc (nothing is configured locally); with it, it signs the binaries in the tar.gz, the .app and the
.dmg (hardened runtime, timestamp) and notarization is mandatory (MACOS_NOTARY_APPLE_ID / _TEAM_ID / _PASSWORD, otherwise an
error): notarized .dmg + staple, the binaries sent in a zip (the tar.gz files unchanged), at the end spctl. The `mac` job
imports the certificate (the secrets MACOS_CERT_P12, MACOS_CERT_PASSWORD) into a temporary keychain with `security`, only if
the secret exists; without it the build is ad-hoc. The in-app update re-signs ad-hoc (no quarantine, Gatekeeper does not check).

Done (own window on macOS, spec in docs/superpowers/specs/2026-11-18-hobstack-app-window-design.md): HobStack opens by default in an NSWindow with
a WKWebView (cmd/hobstack/window_darwin.go, Objective-C next to the menu bar) on the UI at 127.0.0.1; window_other.go = browser (Linux).
The preference "Open HobStack in"
(App window / Browser, Settings > App) and the size / position / zoom in <data>/app.json (internal/appprefs, saved with a
delay on move / resize / zoom). main.openUI decides window or browser; a second start = POST
/api/app/show (old version: browser); after an update --show-window only if the window was open (restartArgs). In the window:
the Dock icon comes from Info.plist in HobStack.app, and outside the bundle (local build, tar.gz) from dockicon.png
(NSApp.applicationIconImage, hsSetDockIcon); the menus HobStack / Edit / View (zoom only: no Reload / Back / Forward, no swipe gestures) / Window, confirm / alert / prompt as sheets, NSOpenPanel for
input file, other origins and target=_blank in the system browser; when closed it hides (the page stays), leaves the Dock; a click on the Dock
reopens it; Quit from the Dock / logout = a clean stop (NSTerminateLater). Outside the bundle macOS names the app after the
executable file (Mission Control, Cmd+Tab; setProcessName and an embedded __info_plist do not change it, verified), so
scripts/build.sh on macOS writes the local build as ./HobStack (removing the old file first: a rename over "hobstack" keeps
the lowercase name; ./hobstack still runs it, the file system ignores case). The UI knows about the window through window.hobstackApp: a[download]
goes through POST /api/app/download (the server calls its handler, ~/Downloads, "name (2).ext") + /api/app/reveal.

Done (own window on Windows, plan in docs/superpowers/plans/2026-11-19-hobstack-app-window-windows.md): a Win32
window + WebView2 through github.com/wailsapp/go-webview2 (pure Go, the release stays CGO_ENABLED=0; cmd/hobstack/window_windows.go),
on its own thread (LockOSThread, COM STA, per-monitor DPI), the WebView2 data in <data>/webview2. Without the WebView2 Runtime
(webviewloader) = browser and the reason in Settings. X / Alt+F4 / Ctrl+W hide the window, Ctrl+, = Settings; WebView2's browser keys (F5, Ctrl+R, Alt+Left, Ctrl+F, F12...)
and swipe navigation are off (Settings3 / Settings6), the shim cancels the mouse's back / forward buttons; editing keys and zoom stay. External links, target=_blank, window.open and the title go through window_shim.js (injected,
JSON messages to Go, verified by parseBridge in window_logic.go: http/https to another origin, the /api/ files opened
with target=_blank and mailto, re-escaped; only in the main page, after the page's handlers). A WebView2 that does not start
(error / 20 s) = one more try after 2 s, then browser until restart; the library does os.Exit after the error callback,
so onError closes the window and stays in the message loop. Before the restart after an update closeWindow closes the
controller (vtable Close) so the new process finds <data>/webview2 free. WM_DPICHANGED = RasterizationScale;
hidden / minimized = PutIsVisible(false). The WEBVIEW2_* set by the library are removed from the environment (the agents do not inherit them).
The second start calls AllowSetForegroundWindow before /api/app/show. Not yet tested on a real Windows machine.

Done (system notifications, spec in docs/superpowers/specs/2026-11-19-hobstack-notifications-design.md): the package
internal/notify (Watcher, logic only): "<Project> finished" / "is waiting for you" when a project that ran at least one run on a
task sits stopped for 60 s (pause = stopped; a new run cancels), "<Project> needs you" for the new items in Needs you (stable
key per card, gathered for 10 s; "waiting" no longer comes if "needs you" left just then). At startup what exists is "seen".
web.NotifySnapshots (the same sources as "N need you", the short row per card), Viewing (POST /api/app/viewing from viewing.js:
the open project + focus, expires at 45 s; then nothing is sent). Switches: Settings > App (app.json notifyDone /
notifyNeeds, PUT /api/app/notify) and per project in Instructions (projects.notify, migration 040, PUT /api/projects/{id}/notify).
cmd/hobstack/notify_loop.go every 5 s (each notification in the log); macOS: UNUserNotificationCenter in HobStack.app (click =
the project), otherwise osascript with no click; Windows: the icon's balloon (NIF_INFO, click NIN_BALLOONUSERCLICK); Linux: notify-send
(--action --wait, not on old versions). Click = openUI on url#/p/<id>; an already open window moves to the hash (windowHash).
UNUserNotificationCenter and the Windows balloon not yet tested (verified on macOS only the osascript path).

Done (menu bar status, short design in docs/superpowers/specs/2026-12-25-hobstack-menubar-status-design.md): on macOS the status item shows the H
plus ⚡N (active runs) and !N (the Needs you items of every project, as the notifications count them; zero counts hidden), and its menu lists RUNNING
(one row per active run: "<project>  T-N  <title>" or "<agent> · chat / brainstorm", the run's age) and WAITING ON YOU (the notification lines,
newest first, no time last; red = Item.Urgent: stuck, blocked command, failed account, usage limit), 8 rows each then "+N more" (opens HobStack),
then Open / Quit. A row opens #/p/<pid>/tasks/<id> or #/p/<pid>. The notification loop builds it every 5 s from the same snapshots:
notify.Item has TaskID / At / Urgent, notify.Snapshot has Running (team.ActiveRuns, activeRun.started); cmd/hobstack/menubar_logic.go
buildMenu (tested) -> setMenuState (JSON to Objective-C only when changed; the menu is rebuilt in menuNeedsUpdate:; no-op off macOS).

Done (Finder in front): on macOS the folders / files opened from HobStack (the links in chat, Show in Finder) go
through opener.Native = cmd/hobstack/finder_darwin.go: NSWorkspace (openURLs with activates / activateFileViewerSelectingURLs)
after yieldActivationToApplication to Finder (macOS 14+). With `open` from the background Finder became active, but its window
stayed under the HobStack window. Without cgo / on other systems: the system commands, as before.

Done (Windows window at DPI scale): everything looked small at 125% / 150% because go-webview2 v1.0.23
(ICoreWebView2Controller3.PutRasterizationScale) sends a pointer instead of a double, and Embed turns off scale detection
(raw pixels), so the page stayed at 1.0. window_windows.go putRasterScale calls the vtbl directly with
math.Float64bits (like PutZoomFactor; correct only on amd64, the only Windows build), at startup and at WM_DPICHANGED,
with a log on error; scaleFromDPI (window_logic.go, tested) = DPI / 96. GetRasterizationScale from the library is correct (out pointer).

Done (floating button, spec in docs/superpowers/specs/2026-12-03-hobstack-floating-button-design.md): Settings > App
"Floating button on the desktop" (off by default, applied at once) shows a round 48 pt HobStack button above all windows, on
every Space and over full-screen apps (cmd/hobstack/floating_darwin.go: a borderless, non-activating NSPanel at the status
level). It hides while HobStack itself is the active app (NSApplicationDidBecomeActive / DidResignActive) and comes back when another app is.
Click = openUI (like Open HobStack in the menu bar); a press that moves 4 pt or more drags it, and the origin is saved
in app.json (floating, floatPos). floatOrigin (floating_logic.go, tested) keeps the saved origin only while the whole button fits
on a connected screen, otherwise the bottom-right corner of the main screen's visible frame, 24 pt from the edges. GET /api/app
has floating / floatingSupported, PUT /api/app/floating {on} (409 where not supported). macOS (cgo build) only; elsewhere the
switch is not shown (floating_other.go).

Done (weekly feedback prompt, short design in docs/superpowers/specs/2026-12-08-hobstack-feedback-prompt-design.md): feedback.js
"What's missing in HobStack?" (textarea, Don't ask again / Later / Send on GitHub). Send opens GitHub's new-issue page on
config.UpdateRepo prefilled by feedback-logic.js feedbackURL (title = first line, max 80; body = the text, max 4000, + "HobStack v<ver> · <OS>";
template=feedback.md: .github/ISSUE_TEMPLATE/feedback.md gives the label feedback to anyone; no labels= parameter, which needs triage rights); the user submits it there, the app holds no token. app.json feedbackNext /
feedbackAsk (nil = on); GET /api/feedback {due, ask, repo, version, os} (the first call only sets next = now + 7 days, web.feedbackDue),
PUT {ask?, snooze?} (snooze = now + 7 days: Send, Later, Esc, outside click). app.js calls maybeAskFeedback after the first route: once per
page load, 5 s later, only after the intro and never over .cs-overlay / .upd-overlay / .modal-overlay. Settings > General > Feedback: the
weekly switch and Send feedback… (the same popup at any time). Report a bug: the same popup with kind "bug" (other texts, template=bug.md: .github/ISSUE_TEMPLATE/bug.md gives the label bug; it does not move the weekly question), in Settings > General > Feedback and, with Feedback, under the side menu's links (ui.js sideMenu .side-extra, shown only with menu side; feedback.js imported on click).

Done (old run logs): logs/runs keeps 30 days (main.go sweepRunLogs, at startup and daily; runner.RemoveOldLogs, by the file's last write). Only the
raw stream-json of a run goes; tasks, messages, costs and tokens are in the database and nothing in the UI reads the files after the run.

Done (older version on newer data): store.Open refuses a database with more migrations than the binary knows (ErrNewerDatabase), before touching it.
The message goes to stderr, the Windows message box or, on macOS with no terminal (start at login), a notification.
