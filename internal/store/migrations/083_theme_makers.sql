-- The project whose agent made an imported theme (install_theme): only that project's agents may replace it.
CREATE TABLE IF NOT EXISTS theme_makers (
  slug       TEXT PRIMARY KEY,
  project_id INTEGER NOT NULL
);
