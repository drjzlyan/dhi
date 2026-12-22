# F-187 — Search shows results as you type, over your work

Status: done (M39) · editor

## Problem
Search and find-a-file blanked the whole screen around a small box. Search showed nothing until enter.

## Behaviour
- Both open over the editor; the tree and the buffer stay visible around them.
- Search runs 180 ms after the last key, from two characters. A new key cancels the running search. A
  hit from a cancelled search is dropped (every message carries its search's generation).
- Live results stop at 500 hits and say so. `enter` opens the full results list, reusing the live
  search when it was not capped.
- `esc` cancels the search and returns to where you were.
- Nothing runs on the UI thread (F-184).

## Acceptance
- [x] Typing starts one search after the pause; an older tick starts none
- [x] A late hit of a cancelled search never lands in the new results
- [x] The live search caps and enter reads everything
- [x] The editor shows around both boxes from 72 columns; both fit from 40; long lines are clipped
