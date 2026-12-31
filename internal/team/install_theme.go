package team

import (
	"errors"
	"fmt"

	"hobstack/internal/mcp"
)

// install_theme: an agent built a HobStack theme (a folder with theme.json in its own folder) and installs it. A theme has
// no code (themes.CheckCSS refuses anything that leaves the theme), so it needs no approval, unlike a mod. The look of
// HobStack changes only when the user asked for the work: a run from their chat message or a task of theirs.

// ThemeInstaller imports the folder dir (relative to the agent's folder) as a theme and, with use, makes it the active one
// (web, through the themes store).
type ThemeInstaller func(projectID, agentID int64, dir string, use bool) (name string, replaced bool, err error)

// SetThemeInstaller: how install_theme imports the agent's folder.
func (t *Team) SetThemeInstaller(f ThemeInstaller) { t.installTheme = f }

// InstallTheme is the install_theme tool.
func (t *Team) InstallTheme(c mcp.Caller, path string, use bool) (string, error) {
	if t.installTheme == nil {
		return "", errors.New("themes are not available in this HobStack")
	}
	dir, err := cleanModPath(path)
	if err != nil {
		return "", errors.New("path: the theme's folder, relative to your folder, e.g. themes/forest")
	}
	task := t.callerTask(c.TaskID)
	_, asked := t.requestOf(c.AgentID, c.RunID)
	asked = asked || task != nil && task.ByUser
	name, replaced, err := t.installTheme(c.ProjectID, c.AgentID, dir, use && asked)
	if err != nil {
		return "", err
	}
	did := "Installed"
	if replaced {
		did = "Updated"
	}
	if task != nil {
		if a, err := t.st.GetAgent(c.AgentID); err == nil {
			t.taskEvent(*task, "theme_installed", a.Name, fmt.Sprintf("%s the theme %q", did, name))
		}
	}
	switch {
	case use && asked:
		return fmt.Sprintf("%s the theme %q and switched HobStack to it: the user sees it now. They go back in Settings → Appearance.", did, name), nil
	case use:
		return fmt.Sprintf("%s the theme %q, but the look did not change: the user did not ask for this work. It waits in Settings → Appearance.", did, name), nil
	}
	return fmt.Sprintf("%s the theme %q. It is in Settings → Appearance; call again with use: true when the user wants to see it.", did, name), nil
}
