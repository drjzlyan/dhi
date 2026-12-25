package wizard

import (
	"charm.land/bubbletea/v2"

	"github.com/drjzlyan/dhi/internal/tui/kit"
	"github.com/drjzlyan/dhi/internal/tui/theme"
)

const (
	ownLook = "look, test and plan"
	ownWait = "wait for me"
)

// initiativeStep asks what the team may do without being asked (F-210).
type initiativeStep struct {
	base
	env  *Env
	form *kit.Form
	// asked: the user answered before, so the step opens on what is so now
	// instead of on the suggestion.
	asked bool
}

func (*initiativeStep) ID() string    { return "initiative" }
func (*initiativeStep) Title() string { return "initiative" }

// Applies once there is a team to work on its own.
func (s *initiativeStep) Applies() bool {
	return s.env.Root != "" && s.env.SetInitiative != nil && s.env.RosterCount != nil && s.env.RosterCount() > 0
}

func (s *initiativeStep) Enter() tea.Cmd {
	at := 0
	if s.asked && s.env.Initiative != nil && !s.env.Initiative() {
		at = 1
	}
	s.form = kit.NewForm("initiative", kit.NewToggleField("on their own", []string{ownLook, ownWait}, at))
	return nil
}

func (s *initiativeStep) HandleKey(key string) Action {
	switch s.form.HandleKey(key) {
	case kit.FormCancel:
		return Skip
	case kit.FormSubmit:
		return Next
	}
	return Stay
}

func (s *initiativeStep) Apply() error {
	on := s.form.Values()[0] == ownLook
	if s.env.Initiative == nil || s.env.Initiative() != on {
		if err := s.env.SetInitiative(on); err != nil {
			s.form.SetError(err.Error())
			return err
		}
		s.env.Changed = true // schedules are read at launch
	}
	line := "your team waits for you"
	if on {
		line = "your team looks, tests and plans on its own"
	}
	s.env.Applied = append(s.env.Applied, line)
	return nil
}

func (s *initiativeStep) View(w, f int) []string {
	out := []string{theme.TextStyle().Render("What may your team do without being asked?"), ""}
	l := s.form.ViewWidth(w)
	out = append(out, l[:len(l)-1]...)
	out = append(out, "")
	text := []string{"Nothing runs until you ask."}
	if s.form.Values()[0] == ownLook {
		text = []string{
			"On days DHI is open: run your tests on a copy of the last commit, suggest one next step, and review recent commits.",
			"Never without your yes: change your files, install anything, commit or push. A suggested step waits for you to approve it.",
			"This is three short runs a day on your coding CLI's plan. Change it in Settings → AUTOPILOTS.",
		}
	}
	for _, t := range text {
		for _, l := range kit.WrapWords(t, w) {
			out = append(out, dim(l))
		}
	}
	return out
}
