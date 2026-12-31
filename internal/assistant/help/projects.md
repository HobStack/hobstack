# Projects
A project is one or more folders plus a team of Claude agents; the Projects page lists them all.

Open it: `#/` (Projects in the main menu).

## The Projects page
- Each project shows its name, Lead, Team, Progress, Activity · 7d, Links (linked projects) and Total cost.
- Badges next to the name: "N need you" (amber: things waiting for you), "autonomous" (Full autonomy is on) and
  the Claude account the project uses (when it is not Default).
- The star adds a project to the favorites. Category filters (All / a category / Uncategorized) sit above the list
  when projects have categories. The search box appears with more than 5 projects or with categories.
- How the list looks (Table / Cards / List) is chosen in Settings → Appearance → Layout ("Projects page").

## Creating a project
The **New project** button at the top right (`#/setup`) asks where the project starts:
- **A folder on this computer**: pick it (+ Add folder for a product with several parts), then **Analyze**. With code in it nothing
  else is needed; **+ Add a note for the analysis** is optional. An empty folder asks "What do you want to build?".
- **A git repository**: its address (`https://…`, `git@…` or `owner/repo` for GitHub) and where to put it (`~/HobStack/<name>` unless
  changed), then **Clone and analyze**. It uses the git access this computer already has; Cancel stops the clone and leaves nothing behind.
- **From scratch**: say what you want to build, then **Propose the team**. The folder is made when you create the project.
A project started in an empty folder or from scratch is a git repository from the beginning (branch main, a .gitignore, a first commit), ready to be put on GitHub from the Git panel later (see Git and Docker bar). A folder with files in it is left as it is.
The model of the analysis and the Claude account are under **Options**. An AI analyst reads the folders (read-only) and proposes the
project, its context and the team. While it works a card shows on Projects (Analyzing… / Ready to review / Failed) with
Watch, Stop, Review proposal, Retry or Dismiss. On the proposal you can change every agent (Include, Role, Model,
Effort, Reports to, Reviewed by, Folder, Tools); the chat with Raphael
beside it changes the proposal on request (its own conversation, about this proposal only; Undo takes a change back).
Under Category, **Linked projects** shows the chosen category's projects as toggles (click to link, ✓ = linked) and
"Link another project…" for any other; the links are made when you click Create project.
**Create project** opens the chat with the lead, who asks what to start with.
The old hand-filled form (`#/new`) is no longer linked from Projects, but its address still opens it.

A project just created starts mapping its code into memory by itself (see Memory and code notes).

## HobStack - Creator
A project HobStack comes with: its lead makes themes and mods for HobStack itself. Ask it in its chat; when you leave the look or the feature open it asks you a few questions first (Needs you). A theme shows at once, a mod waits
in Needs you. Its folder (`~/HobStack/hobstack-creator`) has the documentation and examples in `reference`. Nothing runs there until you ask,
and once deleted it does not come back.

## Opening and switching projects
- Click a row. Each opened project gets a tab on the top bar (up to 8; Cmd/Ctrl+1..9 switch). Turn tabs off in
  Settings → Interface.
- In the **Assistant** layout (Settings → Appearance → Layout → How you work) the tabs are Raphael and the projects' leads, and a project
  opens on its lead's chat; its **Tasks** section is the board.
- Right-click a tab (a project's or a lead's) → **Pin**: pinned tabs stay first, never close by themselves and do not count toward the 8.
  Click the pin, or right-click → **Unpin**, to undo it.
- ⌘K / Ctrl+K focuses the search field on the top bar: type a project name or a task (title or T-number).
  Its last row, **+ New project** (also when you type "new" or "new project"), opens the AI wizard like the New project button.
- A project where something waits for you gets a tab by itself, also when you did not open it (see Needs you).

## Changing or deleting a project
The project's **Settings** button (top right on the project page) opens `#/p/{project}/edit` (see Project settings).
**Delete project** is at the top of that page.

## Common problems
- "The project needs a name." / "Choose the repository first.": fill in the name / pick a folder.
- "Git on <computer> is not signed in to github.com": HobStack never asks for a git password. Run the command it shows (`git ls-remote <address>`) once in a terminal
  on that computer and sign in when it asks; git remembers it, then try again. The same message comes for a wrong address: GitHub does not say which.
- The analysis failed: Retry on its card, or check the Claude account (see Claude accounts and Troubleshooting).
- "At most 6 folders.": a project holds at most 6 folders.
- "This folder is already in the project X" (amber, under a folder path): another project uses that folder (or one
  inside it). Only a warning: two teams on the same files undo each other's work; open X with the link.
