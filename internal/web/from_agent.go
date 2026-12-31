package web

import (
	"log"
	"net/http"
	"strings"

	"hobstack/internal/caller"
)

const fromAgentErr = "Refused: this request comes from an agent's run. Only the user changes this, in HobStack; agents use their HobStack tools."

// refuseAgents refuses the requests that change something when a process of a run made them (curl, a script, a browser it
// started): an agent would approve its own requests or change its own rules. Reading stays open, and what agents have by
// design is not under it: /mcp, /mcp-proxy and the hooks' report (its address has a secret). With no run in progress it
// costs nothing, else about 70 ms.
func (s *Server) refuseAgents(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		changes := strings.HasPrefix(r.URL.Path, "/api/") && r.Method != http.MethodGet && r.Method != http.MethodHead &&
			!strings.HasPrefix(r.URL.Path, "/api/hook-report/")
		if changes && s.runs != nil {
			from, err := caller.IsFrom(r.RemoteAddr, s.runs.PIDs())
			if err != nil { // the pages must keep working
				log.Printf("who made %s %s: %v", r.Method, r.URL.Path, err)
			}
			if from {
				log.Printf("refused %s %s: it came from an agent's run", r.Method, r.URL.Path)
				writeErr(w, http.StatusForbidden, fromAgentErr)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
