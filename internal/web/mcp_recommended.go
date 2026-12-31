package web

import "net/http"

// recommendedMCP is a server of the "Recommended" list on Add MCP server. Only servers HobStack can really connect: the
// remote ones let a new app register by itself (checked 2026-12-29). Not here, because they do not: Figma, Asana, Slack,
// Google Workspace. The icon is static/mcp-icons/<name>.svg.
type recommendedMCP struct {
	Name        string   `json:"name"` // in Library
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Kind        string   `json:"kind"` // "local" | "remote"
	Command     string   `json:"command"`
	Args        []string `json:"args"`
	URL         string   `json:"url"`
	InLibrary   bool     `json:"inLibrary"`
}

var recommendedServers = []recommendedMCP{
	{Name: "playwright", Title: "Playwright", Description: "Drives a real browser: open pages, click, type, take screenshots", Kind: "local", Command: "npx", Args: []string{"-y", "@playwright/mcp@latest"}},
	{Name: "chrome-devtools", Title: "Chrome DevTools", Description: "Inspects pages in Chrome: console, network, performance", Kind: "local", Command: "npx", Args: []string{"-y", "chrome-devtools-mcp@latest"}},
	// Mozilla's own; its default tools have no console and no network, the developer ones do
	{Name: "firefox", Title: "Firefox", Description: "Inspects and drives pages in Firefox: console, network, performance", Kind: "local", Command: "npx", Args: []string{"-y", "@mozilla/firefox-mcp@latest", "--tool-preset", "developer"}},
	// the name is the one Docker Desktop writes in Claude's config (MCP_DOCKER), so one taken from there counts as in Library
	{Name: "mcp-docker", Title: "Docker", Description: "Finds and runs the servers of Docker's MCP catalog, in containers. Needs Docker Desktop", Kind: "local", Command: "docker", Args: []string{"mcp", "gateway", "run"}},
	{Name: "context7", Title: "Context7", Description: "Up-to-date documentation of libraries and frameworks", Kind: "remote", URL: "https://mcp.context7.com/mcp"},
	{Name: "sentry", Title: "Sentry", Description: "Errors, issues and traces from Sentry", Kind: "remote", URL: "https://mcp.sentry.dev/mcp"},
	{Name: "atlassian", Title: "Atlassian (Jira)", Description: "Jira issues and Confluence pages", Kind: "remote", URL: "https://mcp.atlassian.com/v2/mcp"},
	{Name: "trello", Title: "Trello", Description: "Trello boards, lists and cards", Kind: "remote", URL: "https://mcp.trello.com/v1"},
	{Name: "clickup", Title: "ClickUp", Description: "ClickUp tasks, lists and docs", Kind: "remote", URL: "https://mcp.clickup.com/mcp"},
	{Name: "notion", Title: "Notion", Description: "Notion pages and databases", Kind: "remote", URL: "https://mcp.notion.com/mcp"},
	{Name: "vercel", Title: "Vercel", Description: "Vercel projects, deployments and their logs", Kind: "remote", URL: "https://mcp.vercel.com"},
	{Name: "cloudflare", Title: "Cloudflare", Description: "The Cloudflare account: Workers, DNS, storage", Kind: "remote", URL: "https://mcp.cloudflare.com/mcp"},
	{Name: "stripe", Title: "Stripe", Description: "Stripe customers, payments and documentation", Kind: "remote", URL: "https://mcp.stripe.com"},
	{Name: "posthog", Title: "PostHog", Description: "PostHog analytics, feature flags and errors", Kind: "remote", URL: "https://mcp.posthog.com/mcp"},
}

// listRecommendedMCP: GET /api/library/recommended-mcp
func (s *Server) listRecommendedMCP(w http.ResponseWriter, r *http.Request) {
	if !s.libraryOK(w) {
		return
	}
	ix, err := s.mcpLibraryIndex()
	if err != nil {
		fail(w, err)
		return
	}
	out := make([]recommendedMCP, 0, len(recommendedServers))
	for _, sv := range recommendedServers {
		sv.InLibrary = ix.has(sv.Name, sv.Command, sv.Args, sv.URL)
		out = append(out, sv)
	}
	writeJSON(w, http.StatusOK, map[string]any{"servers": out})
}
