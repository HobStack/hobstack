# Navigation and shared UI

How it works and why, moved from CLAUDE.md. Read before changing this area; keep it up to date.

Done (UI redesign after the mockups in ../screenshots): cool slate theme + Figtree font (static/fonts); top bar (ui.topbar)
instead of the sidebar; Projects as a table; on a project the board is full width with "Needs you" as the first column, Done with "Show N more" (workspace.js fitDone: only the latest cards that fit, at most 12 and at least 3, so the page scrolls only when another column is taller; refit on resize);
the chat and the agent's details in a side panel that closes (state in localStorage "hobstack-drawer"); the task modal in
two columns (content + details); avatars colored by name (ui.toneOf, amber = root); the canvas fits the nodes.
The team sits on the top bar's first row (see two-row navigation below; click = chat with the agent); over TEAM_SHOWN (5)
the first 4 are seen and "+N", which opens the list of the rest.

Done (project switcher, replaced by the shared field of the two-row navigation below): the order of the projects
with no text is the recently opened first (localStorage "hobstack-recent-projects", max 20, updated in app.js on
entering #/p/<id>; project-switcher.js readRecent / touchRecent), then the favorites, the current one last; with text, the name starts
with / contains, then the category (omnibox-logic.js rankProjects). The project list stays in memory (project-cache.js, also filled by the Projects page): it appears immediately and is requested
again in the background only after a successful non-GET request on /api/projects* / /api/setup* (api.js) or if it is over 60 s old.
In the app's own window (window.hobstackApp), recent-rail.js puts on the left in the middle at most 5 recent projects (the order in the
switcher, without the current one; the initial in the project's color, an amber dot with "need you", the name on hover); click = the project.
Settings > App "Recent projects on the side" (localStorage "hobstack-recent-rail", on by default); .page / .ws-main get
room on the left while the bar is visible.

Done (tab title): "<Project> · <Section> — HobStack" (app.js updateTitle).

Done (own confirmation dialog): no browser confirm() anywhere: static/js/dialog.js confirmDialog(message, {title, ok, cancel, danger}) -> a promise of a boolean (Enter / the confirm button = true; Cancel, Esc, a click outside = false; one at a time, focus restored, holds the keyboard: the code explorer's window listener skips keys while .hs-dialog-overlay is up). Without a title the first "...?" sentence is the title and the rest the body (dialog-logic.js splitConfirm, tested). Every call site passes a verb for the button (Delete, Discard, New chat...) and danger for destructive ones (red button + "!" badge). The mods' hs.ui.confirm uses it too (takes the same options). Theme hooks .hs-dialog* in docs/themes.md.

Done (project tabs, spec in docs/superpowers/specs/2026-11-19-hobstack-project-tabs-design.md): project-tabs.js,
on the top bar's first row (ui.topbar -> tabStrip) on all pages; with the tabs off only the current project's tab shows, and the tab's
tooltip carries the project's state (status, category, need you). The open project enters
the queue by itself (max 8, the oldest that is not current leaves); x / middle click closes (the current tab -> the neighbor); each
tab remembers the last address in the project; Cmd/Ctrl+1..9; colored initial, teal dot (Running) and amber number (needsCount),
re-read every 15 s. localStorage "hobstack-tabs" / "hobstack-tab-routes" / "hobstack-tabs-off" (Settings > App "Project tabs").
Settings > App "Close tabs I haven't opened for" (Never / 1 h / 4 h / 12 h / 1 day / 3 days / 1 week; "hobstack-tabs-max-age"): each
tab keeps when its project was last on screen ("hobstack-tab-seen", the current one refreshed on every redraw / every 15 s) and the older
ones close on their own, never the current one; only Monday-Friday time counts (weekdayMs, local time), so tabs do not close over the weekend,
and "1 week" = 5 weekdays (the old 7-day value is mapped); a tab with no time yet starts counting then (project-tabs-logic.js pruneTabs, tested).
The tab's x always keeps its place (visibility only), so the tabs do not move on hover.
A right click on a tab (tab-menu.js) pins it: "hobstack-tabs-pinned" (+ "-leads"), pinned first (pinnedFirst, tested), the pin in the x's place (click = unpin), never pruned nor pushed out, not counted in the 8.
The transition between pages (app.js route): the new page is drawn hidden (.view-pending, absolute over #view) while the old one
stays on screen faded (.view-leaving, only under the top bar: .ws-body on a project); when r.view ends (or after 2.5 s)
the old one leaves, scroll to top and an opacity fade (no transform: it would move the fixed elements). The thin .route-progress bar
appears after 120 ms. Everything off with prefers-reduced-motion.

Done (two-row navigation, spec in docs/superpowers/specs/2026-11-29-hobstack-two-row-nav-design.md): the top bar
(ui.topbar / ui.projectTopbar, --topbar-h 113px) has two rows on every page. Row 1: logo, project tabs, + (focuses the field), and on a
project the team (the root lead first as a chip with idle / working / paused, then the avatars) and Start / Stop team; the update badge.
Row 2 (a grid: left | center | right): the main nav, the breadcrumbs or the project's sections (Tasks, Files, Memory, Map,
Brainstorm, Stats as one group), the shared field (omnibox.js, max 640 px, centered in the window while the sides fit) and the page's
buttons at the right edge (Open, Instructions, + Task on a project; Open has "Code explorer" first, then, on a project with several folders, "Folder" (this project's folders as
"<name> — <path with ~>"), then Open in Folder / Browser / Editor). The breadcrumbs, the status chips and
"Chat with <root>" are gone from the project page. The field: Cmd/Ctrl+K focuses it from anywhere (the bar rises over the modals while
focused, body.omni-up); empty = recent projects, then a "+ New project" row (the AI wizard, #/setup; with text it shows after the projects when the text starts a word of "new project" / "create project"... or contains one: omnibox-logic matchesNewProject, tested; Cmd/Ctrl+Enter = a new browser tab); typing = the current project's tasks (the board's rule: title without diacritics or
T-N; open first, then Done by most recent; max 6) and the projects (max 5); Enter opens the task's modal / the project (Cmd/Ctrl+Enter
= new browser tab). With the assistant available, a "✦ Ask Kai" row comes first when nothing matches or the text looks like a
sentence (Enter opens the assistant's panel with the question sent), the matches below it, and "Send to <root>" (the text as a chat message
to the root lead, opening that chat) is the last row; without the assistant, no match = Send to <root> only. The Projects page keeps
its own table search instead (Cmd/Ctrl+K focuses it). The pure logic is in omnibox-logic.js, tested with
`node --test scripts/jstest/*.test.mjs` (Node 22; a directory argument does not work).

Done (project avatars and the theme-driven sidebar, spec in docs/superpowers/specs/2026-12-08-hobstack-project-avatar-sidebar-design.md):
a project can have an avatar (an uploaded image) instead of its colored initial. projects.avatar (migration 051; "" = the initial,
"image:<16 hex of the PNG's sha256>.png"; emoji avatars existed briefly and were removed: migration 052 clears them), changed only through store.SetProjectAvatar (UpdateProject never touches it).
web/api_avatar.go: PUT /api/projects/{id}/avatar takes multipart "image" (max 512 KB, must sniff as PNG and fully decode with image/png,
max 1024 x 1024; the server re-encodes it with png.Encode and stores only its own bytes in <data>/projects/<pid>/avatar/; anything else = 400); changes of one project are serialized and the old files deleted after the row is
saved; DELETE resets it; GET .../avatar/{file} serves only the current image (image/png, nosniff, immutable cache). project-mark.js
projectMark(p, cls) is the one place that draws a project's mark (img / the initial on toneOf, exactly as before;
the parsing in project-mark-logic.js, tested): the project tabs (row 1 and the side / rail list), the Projects table / cards / list and the
recent-projects rail. Instructions > General has the Avatar field (avatar-field.js, saved at once): Upload image… (drawn into a 256 x 256
canvas with a centered square crop, sent as PNG; SVGs are rasterized), Remove. Two more layout zones for themes: brand icon|name and menu top|side (themes.Zones, appprefs overrides, data-brand / data-menu,
Settings > Appearance rows). ui.js barRow1 always holds span.logo-name ("HobStack") after .logo and, last, nav.side-menu (Projects, Library,
Gallery, Settings from MAIN_NAV, shared with row 2's mainnav: a 16 px icon + label each, aria-current on the route's section from
menu-logic.js menuSection, tested: #/, #/setup*, #/new = projects; #/library*, #/gallery*, #/settings*; project pages none); both are hidden
by default (pixel-identical Default). layouts.css: brand name shows the name in --display beside the logo in the sidebar, and on the top bar
only from 1280 px (rail: never); menu side with nav side / rail (from 1101 px) makes the menu the sidebar's last grid row, pinned at the
bottom (the tabs scroll, the team and the update badge above it), icons only with the label visually hidden in the rail, active / hover
like the project tabs, and hides .tb-row2 .mainnav; with nav top (and under 1100 px) the menu stays on row 2. Neon night: brand name +
menu side. .logo-name / .side-menu are in docs/themes.md's stable contract.

Done (agent names in bold): on a project's pages every name of one of its agents is bold wherever it appears in text: markdown
(chat, reports, descriptions, conversation, memory, map notes), the user's messages, the chat's event rows, task titles on cards and
in the modal, and the Needs you texts (questions, agent / MCP / project requests, fill-ins). md.js setAgentNames (set by workspace.js
renderAll, cleared by app.js off project pages) + agentText (<strong class="agent-mention">); the matching is in agent-mention-logic.js
(tested: exact case, whole words with Unicode letters, longest name first, "You" skipped). Not inside `code` or code blocks.
Project names link to the project: in markdown (md.js plain) and the user's messages (userText), not in agentText's other callers
(titles on draggable cards, Needs you lines), the name of another project (exact case, whole words, 3+ characters; agent-mention-logic.js
projectMentions, tested) becomes <a class="project-mention" href="#/p/<id>">, on any page (Kai's panel too); the list is
project-cache.js cachedProjects (kept loaded by the project tabs), the project on screen is skipped, the regex is rebuilt only when the
list or the current project changes (md.js projectRe).

Done (windows ask before dropping text): dialog.js guardClose(overlay, close, {dirty, busy}) closes a window on a click outside and returns the
asking close for Esc; with something written it asks "Discard what you wrote?" (Keep editing / Discard). Cancel closes without asking. Every
new window with fields uses it.

Done (first start: setup, tips; it replaces the text intro of docs/superpowers/specs/2026-11-30-hobstack-onboarding-design.md): setup-first.js maybeShowSetup on the first #/ (after claude-setup.js, never with the
update window or inside another machine's frame): a panel at the bottom (.first-setup) over the real, inert page; steps in setup-logic.js STEPS (tested: every zone of theme-logic ZONES has its place): how you work, theme, navigation, board, projects,
chat, done. Each pick is PUT /api/appearance at once and the page behind is the one it changes (pageOf: Kai / a board / Projects). A pick equal to the theme's own value is no override. localStorage "hobstack-setup-step" = where a reload goes on,
"hobstack-intro-done" = done; a workLayout already chosen elsewhere = done. Skip keeps the choices. Settings > Interface "Set up again" resets both and the tips. The drawings of the zones are in layout-tiles.js, shared with Settings > Appearance.
onboarding.js keeps the tip card of each page's first visit ("Got it"; texts in TIPS by onboarding-logic.js pageKey, tested; localStorage "hobstack-tips-seen"), none before the setup is done.

Done (assistant layout, spec in docs/superpowers/specs/2026-12-28-hobstack-assistant-layout-design.md): app.json workLayout "assistant" | "board"
("" = not chosen, shown as the board), read / written through /api/appearance (event "appearance"); work-layout.js holds it in the page
(html[data-work="assistant"]; always the board inside another machine's frame), themes cannot set it. Chosen in the setup's first step
(work-choice.js; Skip = board), on a one-time card on Projects (workOffer) and in Settings → Appearance → Layout ("How you work"). In the
assistant layout the tabs are Kai (kaiTab, no x) and the projects' leads, ids "<project>/<agent>" in their own lists (localStorage
"hobstack-tabs-leads"..., "hobstack-lead-last" = the lead last talked to per project), "+" = agent-picker over the leads (leadPlus). The rules are in
lead-logic.js (tested): leadTabs (a gone lead -> the current one, none -> the project's tab) and leadAddress, asked by app.js route() before every page
(#/p/N -> #/p/N/chat/<lead>; a task over the chat, ?task=, unless the project's own board was the previous address, taken from the hashchange
event's oldURL; null = the projects' list is read first). The page is the project section "chat" (workspace.js placeChat moves the panel's
own head, Team dropdown and chat into .lead-page and back; works in the board layout too, by address; no side panel there; drafts kept per
agent in memory; chatAsks = the agent's chat questions and access requests, the last child of the thread, with no scroll of its own), with kai-work.js workColumn({projectId}) on the right,
shared with Kai's page. What waits on the user with no task is drawn there too (needs-logic.js chatNeeds, the board's own boxes: needBox), so the work column's rows open the chat (#/p/N/chat, or the asking root lead's), never the board; a row pressed in that very chat brings its box into view.

Done (no blink in the sidebar): project-tabs.js draw keeps each tab's element while it shows the same thing (kits: id -> {key, node}; the highlight and the href change in place) and a new page takes the old page's row of tabs (keepStrip, app.js reveal);
rail-tip.js does not show a clicked icon's box again until the mouse goes elsewhere.
