package boot

import "testing"

func TestLanding(t *testing.T) {
	ready := Launch{Workspace: true, OfficeFirst: true, Agents: 3}
	for name, tc := range map[string]struct {
		change func(*Launch)
		want   string
	}{
		"a team":           {func(*Launch) {}, LandOffice},
		"no team yet":      {func(l *Launch) { l.Agents = 0 }, LandEditor},
		"no workspace":     {func(l *Launch) { l.Workspace = false }, LandEditor},
		"boot is blocked":  {func(l *Launch) { l.Blocked = true }, LandEditor},
		"a queued tour":    {func(l *Launch) { l.Touring = true }, LandEditor},
		"office_first off": {func(l *Launch) { l.OfficeFirst = false }, LandEditor},
	} {
		l := ready
		tc.change(&l)
		if got := Landing(l); got != tc.want {
			t.Errorf("%s: opens on %s, want %s", name, got, tc.want)
		}
	}
}
