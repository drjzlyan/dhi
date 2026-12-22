# F-195 — One look for selection, dialogs and paths

Status: done (session 75) · kit, workspace, reviewer, ideator, editor · builds on F-024, F-064, F-096

## Problem
Screenshots of all views at 150 and 72 columns in the three themes showed rows that were half selected
(REPOS, REVIEWS, FILES), dialogs whose long errors ran past the edge of the screen, the start page cut
off by a column on narrow terminals, and REPOS showing absolute paths and telling you to edit a file.

## Behaviour
- The selected row is highlighted across its full width in REPOS, REVIEWS and FILES, as elsewhere.
- A dialog is never wider than its pane: `kit.Modal.MaxWidth` wraps long errors and long field values.
- The start page fits its pane at 72 columns.
- REPOS shows paths relative to the workspace, with `~` outside it. DEPENDENCIES shows only when there
  are any.
- `[` and `]` are text while you type a message, a board filter or a trace search. They used to switch
  sections, so `a[0]` arrived as `a`.

## Acceptance
- [x] `TestModalWrapsWhatDoesNotFit`, `TestStartPageNamesNewResults` (72 columns),
      `TestBracketsAreTextWhileTyping`
- [x] After screenshots: both widths, three themes
