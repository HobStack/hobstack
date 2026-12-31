# Terminal
Your own shell (zsh, PowerShell...) inside a project, in a panel above the bar at the bottom, to run commands without leaving HobStack.

Open it: **>_ Terminal** at the right end of the bar at the bottom of a project (`#/p/{project}/tasks` and the other sections), or Ctrl+`.
It opens in the project's folder, with your PATH, aliases and prompt.

## Using it
- **+** opens another terminal; with several folders it asks in which one. Each has its tab, named after the folder.
- **x** on a tab closes it; when a command is still running it asks first. `exit` closes it too.
- Drag the panel's top edge to change the height. The arrow at the right (or Ctrl+`) hides the panel; the terminals keep running.
- They also keep running while you are on another page or project. They end when HobStack quits or restarts.

## Good to know
- The command rules (Allow / Ask / Block) are for agents; they do not apply to what you type here.
- Agents cannot use your terminals.
- The automatic update waits while a command runs in a terminal; **Update and restart** and **Quit HobStack** ask first.

## Common problems
- No **>_ Terminal** button: it exists only in HobStack's own window (macOS, Windows 10 1809 or newer). There is none in a browser, on Linux, or in a
  project of another machine. Settings → App → "Open HobStack in" switches from the browser to the app window.
