package workspace

import (
	"github.com/drjzlyan/dhi/internal/agentkit/bus"
	"github.com/drjzlyan/dhi/internal/agentkit/org"
)

// The new-task dialog (F-186): a title is enough. The id follows it until
// you edit the id; who and which team are choices, not names to remember.
const (
	ntTitle = iota
	ntID
	ntAssign
	ntTeam
)

func (m *Model) newTaskForm() formState {
	who := []string{"nobody yet", bus.Human}
	if roster, err := org.LoadRoster(m.ws); err == nil {
		for _, a := range roster {
			who = append(who, a.ID)
		}
	}
	teams := []string{"no team"}
	if m.org != nil {
		for _, t := range m.org.Teams() {
			teams = append(teams, t.Name)
		}
	}
	return openForm(fTaskNew, "",
		textField("title", ""), textField("id", ""),
		toggleField("assign to", who), toggleField("team", teams))
}

// choice is toggle field i's value, "" for its first entry (none).
func (fs *formState) choice(i int) string {
	if fs.f.ToggleIndex(i) == 0 {
		return ""
	}
	return fs.f.Fields[i].Selected()
}

func (m *Model) newTaskKey(key string) {
	f := &m.form
	at, id := f.f.Cur(), f.f.Fields[ntID].Value
	f.f.HandleKey(key)
	f.err = ""
	switch now := f.f.Fields[ntID].Value; {
	case at == ntID && now != id:
		f.ownID = now != "" // emptied: it follows the title again
	case at == ntTitle && !f.ownID && m.taskStore != nil:
		slug := ""
		if title := f.f.Fields[ntTitle].Value; title != "" {
			slug = m.taskStore.FreeSlug(title)
		}
		f.f.Fields[ntID] = textField(f.f.Fields[ntID].Label, slug)
	}
}
