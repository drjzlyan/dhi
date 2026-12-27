package boot

// Launch is what decides the first screen (ADR-0059).
type Launch struct {
	Blocked     bool // boot refused: the reasons show on the Editor's start page
	Workspace   bool // a workspace is loaded
	Touring     bool // a queued tour starts now, and starts in the Editor
	OfficeFirst bool // setting office_first
	Agents      int  // agents on the roster
}

// Landings.
const (
	LandOffice = "office" // the Workspace on CREW
	LandEditor = "editor" // the start page with the setup checklist
)

// Landing is the screen DHI opens on: the office once somebody works
// there, else the start page, which has the steps to get that far.
func Landing(l Launch) string {
	if l.Blocked || !l.Workspace || l.Touring || !l.OfficeFirst || l.Agents == 0 {
		return LandEditor
	}
	return LandOffice
}
