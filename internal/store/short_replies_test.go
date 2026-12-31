package store

import (
	"testing"
	"time"
)

func TestShortReplies(t *testing.T) {
	st := newStore(t)
	var leads []Agent
	for _, name := range []string{"Shop", "Bot"} {
		p := Project{Name: name, Workdir: t.TempDir()}
		lead, err := st.CreateProject(&p)
		if err != nil {
			t.Fatal(err)
		}
		leads = append(leads, lead)
	}
	say := func(a Agent, author, text, via string) {
		t.Helper()
		if err := st.AddMessage(&Message{ProjectID: a.ProjectID, AgentID: a.ID, Author: author, Kind: KindMsg, Text: text, Via: via}); err != nil {
			t.Fatal(err)
		}
	}
	shop, bot := leads[0], leads[1]
	say(shop, shop.Name, "Two commits wait.\n\nShall I push them?", "")
	say(shop, AuthorUser, "fa push", "")
	say(shop, shop.Name, "Secret of the shop. Publish?", "")
	say(shop, AuthorUser, "Fă  push!", "")
	for range 2 {
		say(shop, AuthorUser, "only of the shop", "")
		say(shop, AuthorUser, "ce e nou?", "") // a question
		say(shop, AuthorUser, "1", "")
		say(shop, AuthorUser, "sent for the user", "Raphael")
	}
	say(shop, AuthorUser, "da", "")
	say(bot, AuthorUser, "da", "")
	say(shop, AuthorUser, "once", "")
	if err := st.AddAssistantMessage(&AssistantMessage{Role: "user", Text: "Da."}); err != nil {
		t.Fatal(err)
	}

	got, err := st.ShortReplies(shop.ProjectID, time.Now().Add(-time.Hour))
	if err != nil || len(got) != 3 || got[0].Text != "Fă push" || got[0].Count != 2 || got[0].After != "Secret of the shop. Publish?" ||
		got[1].Text != "only of the shop" || got[2].Text != "Da" || got[2].Count != 3 {
		t.Fatalf("%+v %v", got, err)
	}
	// another project gets the habit, never what was said there, nor words used only there
	if got, err = st.ShortReplies(bot.ProjectID, time.Now().Add(-time.Hour)); err != nil || len(got) != 1 || got[0].Text != "Da" || got[0].After != "" {
		t.Fatalf("the other project: %+v %v", got, err)
	}
	if got, _ = st.ShortReplies(0, time.Now().Add(-time.Hour)); len(got) != 1 {
		t.Fatalf("the assistant: %+v", got)
	}
	if got, _ = st.ShortReplies(shop.ProjectID, time.Now().Add(time.Hour)); len(got) != 0 {
		t.Fatalf("too old: %+v", got)
	}
}
