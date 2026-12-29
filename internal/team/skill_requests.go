package team

import "hobstack/internal/store"

// userAsks: the texts of the messages written by the user among a run's notes (only they can request skills;
// the notes from agents and HobStack cannot, even if they quote a "/x").
func userAsks(msgs []store.Message) []string {
	var out []string
	for _, m := range msgs {
		if m.Author == store.AuthorUser {
			out = append(out, m.Text)
		}
	}
	return out
}
