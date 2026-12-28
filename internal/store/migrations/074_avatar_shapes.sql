-- The user's own avatar shapes (an uploaded SVG or one drawn by Claude), next to the built-in ones; parts and eye_at are the
-- checked JSON of internal/avatars. An avatar names one by id: "bot:my-<12 hex>:<body>:<eyes>".
CREATE TABLE avatar_shapes (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  parts TEXT NOT NULL,
  eye_at TEXT NOT NULL,
  created_at TEXT NOT NULL
);
