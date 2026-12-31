package web

import (
	"fmt"

	"hobstack/internal/appprefs"
	"hobstack/internal/themes"
)

// installAgentTheme is team's ThemeInstaller. A theme with the same name is replaced only when this project's agents made it.
func (s *Server) installAgentTheme(projectID, agentID int64, dir string, use bool) (string, bool, error) {
	st, root := s.themeStore(), s.prefsRoot()
	if st == nil || root == "" {
		return "", false, fmt.Errorf("themes are not available in this HobStack")
	}
	files, err := s.readAgentFolder(projectID, agentID, dir, "theme")
	if err != nil {
		return "", false, err
	}
	if len(files) == 0 || files["theme.json"] == nil {
		return "", false, fmt.Errorf("%s has no theme.json", dir)
	}
	m, err := themes.Parse(files["theme.json"])
	if err != nil {
		return "", false, err
	}
	slug := themes.Slug(m.Name)
	replaced := false
	if _, err := st.Get(slug); err == nil {
		maker, err := s.st.ThemeMaker(slug)
		if err != nil {
			return "", false, err
		}
		if maker != projectID {
			return "", false, fmt.Errorf("a theme named %q is already there and is not yours; pick another name", m.Name)
		}
		replaced = true
	}
	th, err := st.ImportFiles(files)
	if err != nil {
		return "", false, err
	}
	if err := s.st.SetThemeMaker(th.Slug, projectID); err != nil {
		return "", false, err
	}
	if use {
		if err := appprefs.Update(root, func(p *appprefs.Prefs) { p.Theme = th.Slug }); err != nil {
			return "", false, err
		}
	}
	if use || appprefs.Load(root).Theme == th.Slug {
		s.hub.PublishAll("appearance", nil)
	}
	return m.Name, replaced, nil
}
