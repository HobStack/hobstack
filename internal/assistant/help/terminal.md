# Terminal
Your own shell (zsh, PowerShell...) inside a project, in a panel above the bar at the bottom, to run commands without leaving HobStack.

Open it: **>_ Terminal** at the right end of the bar at the bottom of a project (`#/p/{project}/tasks` and the other sections), or **⌘T** (Ctrl+T on Windows; Ctrl+` works too).
It opens in the project's path (the first folder in Project Settings · General), with your PATH, aliases and prompt.

## Using it
- **+** opens another terminal in the same place, in its own tab. For another folder of the project, `cd` to it.
- **x** on a tab closes it; when a command is still running it asks first. `exit` closes it too.
- Drag the panel's top edge to change the height. The arrow at the right (or ⌘T / Ctrl+T while you type in it) hides the panel; the terminals keep running.
- They also keep running while you are on another page or project. They end when HobStack quits or restarts.

## Good to know
- The command rules (Allow / Ask / Block) are for agents; they do not apply to what you type here.
- Agents cannot use your terminals.
- The automatic update waits while a command runs in a terminal; **Update and restart** and **Quit HobStack** ask first.

## Common problems
- No **>_ Terminal** button: it exists only in HobStack's own window (macOS, Windows 10 1809 or newer). There is none in a browser, on Linux, or in a
  project of another machine. Settings → App → "Open HobStack in" switches from the browser to the app window.
