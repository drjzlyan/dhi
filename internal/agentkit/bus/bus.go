// Package bus is DHI's message bus: channels (#name), direct messages,
// and threads, persisted as JSONL under .dhi/channels/ and replayed on
// open. The human posts as "you"; agents post under their manifest ids.
// @agent mentions in text are the trigger the runtime turns into LLM
// conversations.
package bus

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/drjzlyan/dhi/internal/jsonl"
	"github.com/drjzlyan/dhi/internal/workspace"
)

// ChannelSegmentBytes is the size at which a channel's active file is
// rotated into a numbered segment (F-153). Reads span all segments.
const ChannelSegmentBytes int64 = 8 << 20

// Author is the human.
const Human = "you"

// Message is one immutable chat record.
type Message struct {
	ID      int64     `json:"id"`
	Channel string    `json:"channel"` // "#general" or "dm:<agent-id>"
	Thread  int64     `json:"thread,omitempty"`
	Author  string    `json:"author"`
	Text    string    `json:"text"`
	At      time.Time `json:"at"`
	// Kind is "" for an ordinary message, KindReply for an agent's final
	// reply, and KindStream for a progress / command / error line relayed
	// live from an agent's CLI run (F-065): shown in the thread, but not
	// part of the conversation a prompt replays.
	Kind string `json:"kind,omitempty"`
}

// Message kinds (F-065).
const (
	// KindStream marks a relayed CLI stream line or a runtime notice.
	KindStream = "stream"
	// KindReply marks an agent's final reply to a turn: the only
	// agent-authored text a later prompt replays as "you (earlier)".
	// Older replies carry no kind and are not replayed — positive
	// marking, so legacy unmarked progress lines never leak back in.
	KindReply = "reply"
	// KindAlert marks a runtime event the human must act on (a budget
	// stop, an auth failure, a failed or stuck task — F-072): shown in
	// chat as a system line and counted as attention, but never replayed
	// to the agent as its own words.
	KindAlert = "alert"
	// KindAuto marks what DHI posts in the human's name (F-213): a scheduled
	// card, an approved plan. The human did not type it, so it is never
	// kept as their words, and nobody is waiting to be amused.
	KindAuto = "auto"
)

// Typed reports whether the human wrote m themselves.
func Typed(m Message) bool { return m.Author == Human && m.Kind == "" }

// Conversational reports whether m is part of the human-readable
// conversation: everything except relayed stream lines and routine
// notices (F-072), which belong to the trace view.
func Conversational(m Message) bool { return m.Kind != KindStream }

// ChannelLabel names a channel for people: a DM reads as the agent's id
// ("dm:scout" → "scout"); named channels keep their "#".
func ChannelLabel(ch string) string {
	if id, ok := strings.CutPrefix(ch, "dm:"); ok {
		return id
	}
	return ch
}

// IsDM reports whether ch is a direct-message channel.
func IsDM(ch string) bool { return strings.HasPrefix(ch, "dm:") }

// MayRead reports whether agent may read ch: every group channel, and of
// the direct messages only its own chat with the human (ADR-0058).
func MayRead(agent, ch string) bool { return !IsDM(ch) || ch == "dm:"+agent }

var nameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// ValidChannel reports whether name is addressable: "#slug" for channels
// or "dm:<agent-id>" for direct messages. The slug form guards the
// on-disk layout against traversal.
func ValidChannel(name string) bool {
	switch {
	case strings.HasPrefix(name, "#"):
		return nameRe.MatchString(strings.TrimPrefix(name, "#"))
	case strings.HasPrefix(name, "dm:"):
		return nameRe.MatchString(strings.TrimPrefix(name, "dm:"))
	default:
		return false
	}
}

func fileFor(root, channel string) (string, error) {
	if !ValidChannel(channel) {
		return "", fmt.Errorf("bus: bad channel %q", channel)
	}
	var rel string
	if strings.HasPrefix(channel, "#") {
		rel = filepath.Join(workspace.DirChannels, "channels", strings.TrimPrefix(channel, "#")+".jsonl")
	} else {
		rel = filepath.Join(workspace.DirChannels, "dm", strings.TrimPrefix(channel, "dm:")+".jsonl")
	}
	return filepath.Join(root, rel), nil
}

// Bus is the loaded message store. It is safe for concurrent use; Post
// assigns IDs and timestamps, appends to disk, then fans out.
type Bus struct {
	root   string // workspace root
	mu     sync.Mutex
	nextID int64
	subs   map[string]map[int]chan Message
	subSeq int

	repaired []string // corrupt lines quarantined at Open (F-078)

	// cache keeps each channel file's parsed records until the file
	// changes (size or mtime), so a UI frame or a prompt that reads a
	// channel several times parses it once.
	cacheMu sync.Mutex
	cache   map[string]fileCache

	// Redact, when set, scrubs known secret values from every posted
	// text before it is persisted or delivered (F-088).
	Redact func(string) string

	// SegmentBytes overrides ChannelSegmentBytes (tests); 0 = default.
	SegmentBytes int64

	// Now stamps message timestamps; nil = wall clock. Tests pin it so
	// transcript renders (HH:MM stamps, day dividers) stay deterministic.
	Now func() time.Time
}

// now returns the stamped timestamp source (injected clock or wall).
func (b *Bus) now() time.Time {
	if b.Now != nil {
		return b.Now()
	}
	return time.Now()
}

// Open replays persisted history from ws's .dhi/channels/ tree (seeding
// the ID counter); a missing tree is an empty bus.
func Open(ws *workspace.Workspace) (*Bus, error) {
	b := &Bus{root: ws.Root, subs: map[string]map[int]chan Message{}}
	base := filepath.Join(ws.Root, workspace.DirChannels)
	load := func(dir string) error {
		entries, err := os.ReadDir(dir)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("bus: read %s: %w", dir, err)
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
				continue
			}
			// Every segment counts: the ID counter must clear them all.
			for _, p := range jsonl.Files(filepath.Join(dir, e.Name())) {
				msgs, skipped, err := jsonl.ReadTolerant[Message](p)
				if err != nil {
					return err
				}
				if skipped > 0 {
					// A corrupt line is quarantined, never a lost channel
					// (F-078): the rest of the history stays readable.
					if n, rerr := jsonl.Repair[Message](p); rerr == nil && n > 0 {
						b.repaired = append(b.repaired, fmt.Sprintf("%s: %s moved to %s.corrupt", p, plural(n, "corrupt line"), filepath.Base(p)))
					}
				}
				b.mu.Lock()
				for _, m := range msgs {
					if m.ID > b.nextID {
						b.nextID = m.ID
					}
				}
				b.mu.Unlock()
			}
		}
		return nil
	}
	if err := load(filepath.Join(base, "channels")); err != nil {
		return nil, err
	}
	return b, load(filepath.Join(base, "dm"))
}

// fileCache is one parsed channel file.
type fileCache struct {
	files   int // active file plus segments (F-153)
	size    int64
	mod     int64
	msgs    []Message
	replies map[int64]int // thread root → conversational replies
}

// all returns every record of channel's file, parsed once per change.
// Callers must not modify the returned slice.
func (b *Bus) all(channel string) fileCache {
	path, err := fileFor(b.root, channel)
	if err != nil {
		return fileCache{}
	}
	files, size, mod := jsonl.Stamp(path)
	if files == 0 {
		return fileCache{}
	}
	b.cacheMu.Lock()
	defer b.cacheMu.Unlock()
	if c, ok := b.cache[path]; ok && c.files == files && c.size == size && c.mod == mod {
		return c
	}
	msgs, _, err := jsonl.ReadTolerantSegments[Message](path)
	if err != nil {
		return fileCache{}
	}
	c := fileCache{files: files, size: size, mod: mod, msgs: msgs, replies: map[int64]int{}}
	for _, m := range msgs {
		if m.Thread != 0 && Conversational(m) {
			c.replies[m.Thread]++
		}
	}
	if b.cache == nil {
		b.cache = map[string]fileCache{}
	}
	b.cache[path] = c
	return c
}

// History returns a snapshot of one channel (thread==0) or one thread,
// oldest first. Unknown channels read as empty.
func (b *Bus) History(channel string, thread int64) []Message {
	var out []Message
	for _, m := range b.all(channel).msgs {
		if thread == 0 && m.Thread == 0 || thread != 0 && m.Thread == thread {
			out = append(out, m)
		}
	}
	return out
}

// All is every message of channel, top level and thread replies, in the
// order they were posted (the editor sidebar's flat view, F-117).
func (b *Bus) All(channel string) []Message {
	return append([]Message(nil), b.all(channel).msgs...)
}

// ReplyCount is how many conversational replies thread root has
// (relayed stream lines excluded) — the chat's "↳ N replies" without a
// scan per message (F-072).
func (b *Bus) ReplyCount(channel string, root int64) int { return b.all(channel).replies[root] }

// Repaired names the channel files whose corrupt lines Open quarantined.
func (b *Bus) Repaired() []string { return append([]string(nil), b.repaired...) }

// Recent is History over only the newest window records of the channel
// file (F-078): prompts read a bounded slice instead of a channel's whole
// life. A thread older than the window yields what remains of it.
func (b *Bus) Recent(channel string, thread int64, window int) []Message {
	path, err := fileFor(b.root, channel)
	if err != nil {
		return nil
	}
	msgs, err := jsonl.TailSegments[Message](path, window)
	if err != nil {
		return nil
	}
	out := msgs[:0]
	sawRoot := false
	for _, m := range msgs {
		if thread == 0 && m.Thread == 0 || thread != 0 && (m.Thread == thread || m.ID == thread) {
			out = append(out, m)
			sawRoot = sawRoot || m.ID == thread
		}
	}
	if thread != 0 && !sawRoot {
		// A thread's root is its brief: one that fell out of the window
		// is fetched and kept first, never dropped.
		for _, m := range b.all(channel).msgs {
			if m.ID == thread {
				out = append([]Message{m}, out...)
				break
			}
		}
	}
	return out
}

// Channels lists every channel holding at least one message, sorted.
func (b *Bus) Channels() []string {
	seen := map[string]bool{}
	scan := func(dir, prefix string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
				continue
			}
			seen[prefix+strings.TrimSuffix(e.Name(), ".jsonl")] = true
		}
	}
	base := filepath.Join(b.root, workspace.DirChannels)
	scan(filepath.Join(base, "channels"), "#")
	scan(filepath.Join(base, "dm"), "dm:")
	out := make([]string, 0, len(seen))
	for c := range seen {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// AllChannels subscribes to every channel at once (notifications, F-117).
// It is not a valid channel to post to.
const AllChannels = "*"

// Subscribe receives every subsequently posted message for channel
// (AllChannels: every message on the bus).
// Delivery is best-effort (a full subscriber buffer drops messages);
// call the returned cancel func when done.
func (b *Bus) Subscribe(channel string) (<-chan Message, func()) {
	ch := make(chan Message, 64)
	b.mu.Lock()
	b.subSeq++
	id := b.subSeq
	if b.subs[channel] == nil {
		b.subs[channel] = map[int]chan Message{}
	}
	b.subs[channel][id] = ch
	b.mu.Unlock()
	return ch, func() {
		b.mu.Lock()
		delete(b.subs[channel], id)
		b.mu.Unlock()
	}
}

// Post stamps, persists, and broadcasts one message. The returned value
// carries the assigned ID/timestamp.
func (b *Bus) Post(m Message) (Message, error) {
	if !ValidChannel(m.Channel) {
		return Message{}, fmt.Errorf("bus: bad channel %q", m.Channel)
	}
	if strings.TrimSpace(m.Text) == "" {
		return Message{}, fmt.Errorf("bus: empty text")
	}
	if m.Author == "" {
		return Message{}, fmt.Errorf("bus: empty author")
	}
	if b.Redact != nil {
		m.Text = b.Redact(m.Text)
	}
	path, err := fileFor(b.root, m.Channel)
	if err != nil {
		return Message{}, err
	}
	b.mu.Lock()
	b.nextID++
	m.ID = b.nextID
	m.At = b.now()
	b.mu.Unlock()

	segBytes := ChannelSegmentBytes
	if b.SegmentBytes > 0 {
		segBytes = b.SegmentBytes
	}
	if _, err := jsonl.Rotate(path, segBytes); err != nil {
		return Message{}, fmt.Errorf("bus: rotate: %w", err)
	}
	if err := jsonl.Append(path, m); err != nil {
		return Message{}, fmt.Errorf("bus: persist: %w", err)
	}
	b.mu.Lock()
	for _, ch := range []string{m.Channel, AllChannels} {
		for _, sub := range b.subs[ch] {
			select {
			case sub <- m:
			default:
			}
		}
	}
	b.mu.Unlock()
	return m, nil
}

// mentionRe finds "@agent" tokens (word-ish slugs), in any case: the crew
// is shown as "Forge", so that is what people type.
var mentionRe = regexp.MustCompile(`(?i)(?:^|\s)@([a-z0-9][a-z0-9._-]*)`)

// Mentions extracts distinct agent ids mentioned in text, in order. Ids are
// lowercase, and a full stop after the name ends the sentence, not the name.
func Mentions(text string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range mentionRe.FindAllStringSubmatch(text, -1) {
		id := strings.ToLower(strings.TrimRight(m[1], "."))
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// Addressed reports whether text names someone: a known id in any case, or
// a lowercase @name even when nobody has it (a typo is not the default
// agent's). "@Override" and "@README.md" are neither.
func Addressed(text string, known func(id string) bool) bool {
	for _, m := range mentionRe.FindAllStringSubmatch(text, -1) {
		name := strings.TrimRight(m[1], ".")
		if id := strings.ToLower(name); id == name || known(id) {
			return true
		}
	}
	return false
}

// ThreadOf returns the thread root id for m (its own id at top level).
func ThreadOf(m Message) int64 {
	if m.Thread != 0 {
		return m.Thread
	}
	return m.ID
}

// plural renders "1 tool" / "2 tools" for user-facing text (F-093).
func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
