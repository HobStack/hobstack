# Themes, mods and the gallery

How it works and why, moved from CLAUDE.md. Read before changing this area; keep it up to date.

Removed (community packages): packages (a team + workflow as hobstack.json, installed from the Gallery, applied to a project or used
for a new one, Share as template, published with gh) existed from migration 050 and were removed entirely on 2026-12-15 (the spec stays
in docs/superpowers/specs/2026-12-07-hobstack-community-packages-design.md as history): internal/pkgs, the /api/packages, /api/gallery/package,
/share and /api/projects/setup/from-package routes, store.PackageBundle, the wizard's package mode, package-apply.js / package-share.js.
Migration 061 drops the packages / project_packages / published_packages tables and startup deletes <data>/packages (best effort).
The Gallery stays, mods only: package internal/gallery (gallery.go: the index from config.GalleryURL / HOBSTACK_GALLERY_URL http/https,
10 min in memory, the last good copy in <data>/gallery.json; an older index's "packages" list is ignored; indexbuild.go: the builder,
topic:hobstack-mod; source.go: ParseSource for the mods' and themes' GitHub links), GET /api/gallery -> {index: {mods}, status}
(web/api_gallery.go, 503 without SetGallery), cmd/hobstack-gallery + scripts/gallery (the Action, every 30 min, writes index.json only
when the mods change; a failed search keeps the old file). gallery.js is one page (#/gallery; ?tab=mods from old links shows the same):
the install bar, the installed mods and "From the community" (gallery-logic.js modCards / filterMods / sortMods, tested); a gallery that
cannot be reached is told in that section, not as a warning at the top.
In the UI the Gallery is called Mods (2026-12-15): the main menu item, the page title, the tab title, Settings > Mods' link and the
onboarding tip say Mods, and the address is #/mods (#/gallery still opens it). The code keeps the name gallery (gallery.js, the menu id
"gallery" for menuSection / data attributes, /api/gallery, internal/gallery).

Done (themes with layout variants, spec in docs/superpowers/specs/2026-12-07-hobstack-themes-layout-design.md, format in docs/themes.md):
a theme is a folder (or .zip, or a bare .json for colors only) with theme.json schema 2 (schema 1 = name / colorScheme / vars): vars (the
palette plus --sans / --display / --mono = a bundled family or system-ui / serif / monospace / rounded, --radius / --radius-sm / --border-w
in px, --shadow none / soft / deep, --glow), layout {nav top|side|rail, board columns|list|grid, chat drawer|docked|floating, card
normal|compact|large, density normal|compact|airy, projects table|cards|list, brand icon|name, menu top|side}, fonts (woff2, use text / display / mono),
background {image, opacity (default 1), blur 0..40, fit cover|contain|tile}, css, preview. Package internal/themes:
Parse (the only validator; Default and the built-in names are taken), CheckCSS (theme.css refused with the line on @import, any backslash,
url( / image-set( / src( outside the theme's own files, expression(, behavior, -moz-binding), Store (built-ins from the embedded
static/themes/<slug>/, which shadow an imported folder of the same slug and cannot be removed or replaced; imported in <data>/themes/<slug>/,
written through a staging folder; hidden paths (.git/, .gitignore...), README* and *.md other than LICENSE.md are skipped before
counting (ignoredEntry), so a git checkout or GitHub's Download ZIP imports; limits 50 files / 10 MB / 2 MB per file / css 200 KB / name 40; OFL.txt / LICENSE kept and exported but
never served; Rev = a hash for ?v= cache-busting). API (web/api_themes.go): GET/POST /api/themes, DELETE /api/themes/{slug}, GET
/api/themes/{slug}/export (zip), GET/PUT /api/appearance {theme?, overrides?}, POST /api/appearance/migrate (the first version's localStorage
"hobstack-themes" uploaded once; a built-in name maps to the built-in), GET /themes/{slug}/{file...} (allowed types only, nosniff, a sandbox CSP
on SVG); app.json theme (slug, "" = Default) + appearance {nav?, board?, chat?, card?, density?, projects?, brand?, menu?} (missing = from the theme);
the SSE event "appearance" (also after re-importing the active theme) and a refetch on focus. UI: theme-logic.js mergeAppearance (override > theme > default) / fontFaceCSS /
backgroundCSS (html::before, z -1), theme.js (the html attributes data-theme / data-nav / data-board / data-chat / data-card / data-density /
data-projects / data-brand / data-menu, the vars, color-scheme (app.css reads --radius-sm (default --radius - 1px: task / Needs you cards; buttons -2px, fields -1px),
--radius (+2px columns / Needs you, +4px modals), --border-w (1px) and --shadow (unset = each surface keeps its own; set = modals, the
agent panel, menus); the defaults are pixel-identical to the look without a theme), <link id="theme-css"> after layouts.css, the cache "hobstack-appearance" read by the inline bootstrap in
index.html), static/layouts.css (every variant, gated by those attributes; under 1100 px nav -> top and chat -> drawer; --nav-w
and --topbar-h 61px for side / rail; the --sp-* density scale). ?theme=default ignores theme and overrides for that load
(no cache) with the bar "Reset appearance to Default" (and a note at the top of Settings > Appearance). Settings > Appearance (appearance-settings.js, #/settings/appearance; the tabs Theme / Layout, the choice kept only while the page is open): theme cards
(preview or swatches, Built-in / Uses custom CSS / Current, Export, Remove), one Import theme… button and drag and drop on the section (theme-logic.js importKind tells a .zip, a bare .json and a folder's files apart; a dropped folder is walked, hidden entries skipped; asks before replacing),
Layout rows with schematic tiles and "From theme", Reset to theme; everything applies live. Built-ins:
Default; Neon night (the old neon-night.json palette, side / grid / docked / large / projects cards / brand name / menu side, its own glow + stars in theme.css, Orbitron OFL woff2 as --display, a night
city skyline bg.svg at 0.18, neon edges on .col / .task:hover / .modal); since 2026-12-28 also Lilac TTY, Daylight (light), Obsidian and Rebel (moved from examples/themes;
Sakura went the other way, to examples/themes; themes.builtinOrder). The five keep --muted / status colors at 4.5+ and --dim at 3.6+ on their cards. The grays between a theme's colors (--fill, --fill-low, --dip, --press, --canvas,
--node, --amber-hi, --red-hi, --red-ink, --pink, --sky, --code) are not set by themes: app.css :root has Default's values and html[data-theme]:not([data-theme="default"]) mixes them from the theme's colors; no fixed gray or accent rgba in app.css / layouts.css / map.css. The stable contract for theme.css (attributes, variables, hook
classes) is in docs/themes.md. Decorative effects (glow, stars, petals, scanlines, grain, the old fx / data-fx / Effects tab) were removed from the system: themes draw their own in theme.css; themes.Parse still accepts an old `fx` field and ignores it, and an old app.json / PUT with appearance fx is ignored. TestBuiltinThemesValid (internal/web) imports every built-in folder like a user theme.
The projects zone (the Projects page): projects.js view() builds the table (the same markup as before), the cards (.proj-cards, a grid
of .proj-card tiles: the colored initial as on the project tabs, name + badges + star, the status line, the category label that filters,
lead + team, progress, the activity bars and the cost) or the list (.proj-list of .proj-row lines, wrapping under 700 px); the pieces are
shared helpers (starButton, projectBadges, teamStack, progressBar, activityBars, costBlock...). A MutationObserver on data-projects rebuilds
the view in place and re-runs filter(), so the search and the category stay; the styles are in layouts.css, scoped by class.

Done (mods, spec in docs/superpowers/specs/2026-12-09-hobstack-mods-design.md, contract in docs/mods.md): a mod is a folder of trusted JS (mod.json
schema 1 + main.js exporting activate(hs), optional style.css / README / preview) that adds features to the web UI. Package internal/mods
(manifest.go: Parse is the only validator, permissions exec / network / data / notify / clipboard as a disclosure and not a sandbox, places
project-tab / task-tab / sidebar / command / key / link / needs / page, settings form, reserved slugs; store.go: files under <data>/mods, staging, zip /
folder / GitHub / linked-folder sources, limits 200 files / 10 MB / 2 MB per file, settings.json 64 KB and data.json 5 MB at 0600). Migration 053 (mods,
mod_requests). API /api/mods* (list, install, link, enable, delete, update check / prepare, export, settings, error / ok reports) and /mods/<slug>/<rev>/<file>
(content-hash rev); the app-level SSE stream /api/events ("mods", "appearance"; events.Hub PublishApp) beside the project's. Host endpoints
POST /api/mods/<slug>/exec (no shell, cwd only in a project folder or the mod's files folder, 30 s default / 600 s max, 1 MB per stream), /fetch (hosts from
mod.json, 5 redirects, 30 s / 10 MB, private and loopback addresses only when declared literally, dial-time address check; ${setting:key} replaced
server-side, so secrets never reach the page, and settings-filled headers follow redirects to other declared hosts), /data (GET/PUT/DELETE) and /notify; each
checks the declared permission. The MCP tool propose_mod (agents; max 3 open per project, folder read through os.OpenRoot) makes a request in Needs you
(api_mod_requests.go), and the user ALWAYS approves, even with Full autonomy. UI: static/js/mods.js (loader after the first route, the hs API: projectTab /
taskTab / sidebarBlock / command / key / needsCard / page / linkHandler, css, on, background (one page only, navigator.locks), projects / project / tasks / task /
agents / memory / needs / current, createTask / comment / sendMessage / answer / remember / open / openTask / toast, exec / fetch / data / settings / notify /
clipboard, ui, api); a reload imports the new version before unloading the old one, and a failing new version leaves the old one running;
mods-logic.js (tested: key specs, "+" cannot be bound, shift+digit never matches, registry, link matching), mods-install.js (the install screen),
mods-settings.js (Settings > Mods: managing only, the global "Load mods" switch and a link to the Gallery), the Gallery (index topic hobstack-mod), where mods are installed: mods-add.js modInstallBar (GitHub, .zip / files, Link a folder (dev), a folder or .zip dropped on the page; reviewMod is shared with the updates in Settings); the page also lists the installed mods of any source with the Settings rows (modsSettings({ listOnly, alive })). ?mods=off skips the loader for
a page load. hs.openTask from a mod's project tab opens the task modal over that tab ("?task=N" on the address, workspace.js
parseWorkspaceRoute; closing it stays on the tab), elsewhere over the board. docs/mods.md documents it all; docs/examples/mods/hello is the example. At startup web.SeedLibrary also adds once (seeds table) the published,
non-default skill hobstack-mods (internal/web/seed/hobstack-mods/SKILL.md = the workflow + docs/mods.md, kept equal by a test).

Done (examples in the repo): examples/themes/<slug>/ (mixtape, neon-sign, pixel, sakura) and
examples/mods/team-chat/, the ones offered on the landing page. They are not release assets: the landing's Gallery reads examples/ on
main from GitHub in the browser (hobstack-landing app/src/lib/examples.js), links to the folders and gives an install prompt for an agent.
Themes import from GitHub too: POST /api/themes JSON {url} (owner/repo/folder or a github.com link; api_themes_github.go, pinned to the
folder's last commit through skillsrc, shared fetchGitHubFolder with the mods) and Settings > Appearance > From GitHub.
internal/web/examples_test.go imports each example like a user (themes with the built-ins' checks, mods through mods.Store.Stage); the
folder name must be the slug.

Done (HobStack - Creator): web.SeedCreator (seed_creator.go, from main at every start; once per installation, seeds "creator-project"; a deleted one stays deleted) makes a project in <workspaces>/hobstack-creator with one lead for themes and mods, the
documentation in reference/ (themes.md, mods.md, two examples; rewritten when the version changes it; internal/web/seed/creator kept equal to docs/ by TestCreatorMatchesDocs), a first message and, on a HobStack with no other project, two held starter tasks, which ask the user what they want (several ask_user in one run) before anything is made.
The MCP tool install_theme {path, use} (every agent; team/install_theme.go, web/install_theme.go): the agent's folder goes through themes.ImportFiles with no approval (a theme has no code); use switches HobStack to it only for work the user asked for
(requestOf or a ByUser task); a theme of the same name is replaced only by the project that made it (theme_makers, migration 083; importing or removing it by hand clears the row).
