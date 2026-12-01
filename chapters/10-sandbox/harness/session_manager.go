package harness

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"afz/agent"
	"afz/ai"
)

// SessionVersion is the version this program writes into the session header.
const SessionVersion = 1

// SessionEntry is one line of a session file after the header.
type SessionEntry struct {
	ID       string
	ParentID string // "" for an entry without a parent
	Message  agent.AgentMessage
}

// SessionManager holds the tree of one session and appends to its file.
//
// The persistence listener calls AppendMessage on the goroutine of a run while
// the caller may read the tree, so every method takes mu.
type SessionManager struct {
	path string // "" for an in-memory session

	mu      sync.Mutex
	entries []SessionEntry
	index   map[string]int // entry ID → position in entries
	leafID  string
	lastID  int
	// onDisk: the header is in the file, so the next write appends one line.
	onDisk bool
	// tornTail: the file ends without a newline, the rest of a write that did not finish.
	tornTail bool
	// openFile is os.OpenFile; a test replaces it to make a write fail halfway.
	openFile func(name string, flag int, perm os.FileMode) (io.WriteCloser, error)
}

type headerLine struct {
	Type    string `json:"type"`
	Version int    `json:"version"`
}

// entryLine is an entry as it is written. ParentID is a pointer so a root entry writes null.
type entryLine struct {
	Type     string     `json:"type"`
	ID       string     `json:"id"`
	ParentID *string    `json:"parentId"`
	Message  ai.Message `json:"message"`
}

// entryReadLine is an entry as it is read; the message is decoded after its role is known.
type entryReadLine struct {
	ID       string          `json:"id"`
	ParentID *string         `json:"parentId"`
	Message  json.RawMessage `json:"message"`
}

// OpenSession loads the file at path. A missing file is a new session; the file is created by the first AppendMessage.
func OpenSession(path string) (*SessionManager, error) {
	if path == "" {
		return nil, errors.New("harness: OpenSession needs a file path; use InMemorySession for a session that is not saved")
	}
	m := &SessionManager{path: path, index: map[string]int{}, openFile: openOSFile}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return nil, fmt.Errorf("harness: read session file: %w", err)
	}
	if err := m.load(data); err != nil {
		return nil, fmt.Errorf("harness: session file %s: %w", path, err)
	}
	return m, nil
}

func openOSFile(name string, flag int, perm os.FileMode) (io.WriteCloser, error) {
	return os.OpenFile(name, flag, perm)
}

// InMemorySession keeps the tree in memory and never touches the disk.
func InMemorySession() *SessionManager {
	return &SessionManager{index: map[string]int{}}
}

// load fills an empty manager from the bytes of its file. An empty file counts
// as a session nothing was written to yet.
func (m *SessionManager) load(data []byte) error {
	if len(data) == 0 {
		return nil
	}
	m.onDisk = true
	m.tornTail = data[len(data)-1] != '\n'
	lines := bytes.Split(data, []byte("\n"))

	var header headerLine
	if err := json.Unmarshal(lines[0], &header); err != nil || header.Type != "session" || header.Version < 1 {
		return fmt.Errorf(`line 1 is not a session header like {"type":"session","version":%d}; this is not a session file`, SessionVersion)
	}
	if header.Version > SessionVersion {
		return fmt.Errorf("line 1: written in session format version %d, and this program reads up to version %d; open it with a newer afz", header.Version, SessionVersion)
	}

	for i, line := range lines[1:] {
		lineNo := i + 2
		var head struct {
			Type string `json:"type"`
		}
		// A line that is not JSON is the half line of a write that did not finish.
		if len(line) == 0 || json.Unmarshal(line, &head) != nil {
			continue
		}
		if head.Type != "message" {
			return fmt.Errorf("line %d: unknown entry type %q; this program knows only message entries", lineNo, head.Type)
		}
		entry, err := m.decodeEntry(line)
		if err != nil {
			return fmt.Errorf("line %d: %w", lineNo, err)
		}
		m.addLocked(entry)
	}
	if len(m.entries) > 0 {
		m.leafID = m.entries[len(m.entries)-1].ID
	}
	return nil
}

// decodeEntry decodes a message entry and checks it against the entries loaded before it.
func (m *SessionManager) decodeEntry(line []byte) (SessionEntry, error) {
	var w entryReadLine
	if err := json.Unmarshal(line, &w); err != nil {
		return SessionEntry{}, fmt.Errorf("decode entry: %w", err)
	}
	// A canonical decimal ID keeps "max plus one" and the order of children well defined.
	if n, err := strconv.Atoi(w.ID); err != nil || n < 1 || strconv.Itoa(n) != w.ID {
		return SessionEntry{}, fmt.Errorf("entry id %q is not a decimal number from 1 up", w.ID)
	}
	if _, ok := m.index[w.ID]; ok {
		return SessionEntry{}, fmt.Errorf("entry id %s appears twice", w.ID)
	}
	entry := SessionEntry{ID: w.ID}
	if w.ParentID != nil {
		if _, ok := m.index[*w.ParentID]; !ok {
			return SessionEntry{}, fmt.Errorf("entry %s names parent %q, which no earlier line holds", w.ID, *w.ParentID)
		}
		entry.ParentID = *w.ParentID
	}
	message, err := UnmarshalMessage(w.Message)
	if err != nil {
		return SessionEntry{}, fmt.Errorf("entry %s: %w", w.ID, err)
	}
	entry.Message = message
	return entry, nil
}

// addLocked puts entry into the tree. m.mu must be held, or m not yet shared.
func (m *SessionManager) addLocked(entry SessionEntry) {
	m.index[entry.ID] = len(m.entries)
	m.entries = append(m.entries, entry)
	// load has checked that every ID is a decimal number.
	n, _ := strconv.Atoi(entry.ID)
	m.lastID = max(m.lastID, n)
}

// AppendMessage adds an entry under the current leaf, writes its line and makes it the leaf.
func (m *SessionManager) AppendMessage(message agent.AgentMessage) (SessionEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry := SessionEntry{ID: strconv.Itoa(m.lastID + 1), ParentID: m.leafID, Message: message}
	// The tree changes only after the line is written, so a failed write leaves it as it was.
	if m.path != "" {
		if err := m.writeLocked(entry); err != nil {
			return SessionEntry{}, err
		}
	}
	m.addLocked(entry)
	m.leafID = entry.ID
	return entry, nil
}

// writeLocked appends the line of entry, creating the file with its header on the first write.
func (m *SessionManager) writeLocked(entry SessionEntry) error {
	var buf bytes.Buffer
	flags := os.O_WRONLY | os.O_APPEND
	headerBytes := 0
	if !m.onDisk {
		if err := os.MkdirAll(filepath.Dir(m.path), 0o755); err != nil {
			return fmt.Errorf("harness: create the session directory: %w", err)
		}
		// A previous first write may have left only part of the header. Replace
		// that unusable file instead of appending another header after it.
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
		encodeLine(&buf, headerLine{Type: "session", Version: SessionVersion})
		headerBytes = buf.Len()
	} else if m.tornTail {
		// Without it the new line would continue the half line and both would be lost.
		buf.WriteByte('\n')
	}
	line := entryLine{Type: "message", ID: entry.ID, Message: entry.Message}
	if entry.ParentID != "" {
		line.ParentID = &entry.ParentID
	}
	if err := encodeLine(&buf, line); err != nil {
		return fmt.Errorf("harness: encode session entry %s: %w", entry.ID, err)
	}

	f, err := m.openFile(m.path, flags, 0o644)
	if err != nil {
		return fmt.Errorf("harness: append to the session file: %w; check that the file and its directory are writable", err)
	}
	n, err := f.Write(buf.Bytes())
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if n > 0 && n >= headerBytes {
		m.onDisk = true
		m.tornTail = buf.Bytes()[n-1] != '\n'
		// The whole line may be in the file even when the write reports failure
		// (a failed Close, a short write that missed only the newline). Handing
		// out its id again would put the id in the file twice, and a file with a
		// duplicate id does not load.
		if n > headerBytes {
			id, _ := strconv.Atoi(entry.ID)
			m.lastID = max(m.lastID, id)
		}
	}
	if err != nil {
		return fmt.Errorf("harness: append to the session file: %w; check that the disk has space and the file is writable", err)
	}
	return nil
}

// encodeLine writes v as one line of JSON. HTML escaping is off so the file
// holds "<" as typed, like the messages it embeds.
func encodeLine(buf *bytes.Buffer, v any) error {
	enc := json.NewEncoder(buf)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// Entries returns every entry in file order.
func (m *SessionManager) Entries() []SessionEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.entries)
}

// LeafID is the entry the next AppendMessage hangs under; "" in an empty session.
func (m *SessionManager) LeafID() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.leafID
}

// Path is the file of the session; "" for an in-memory session.
func (m *SessionManager) Path() string { return m.path }

// Branch moves the leaf to an earlier entry. Nothing is written until the next AppendMessage.
func (m *SessionManager) Branch(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, err := m.contextAtLocked(id); err != nil {
		return err
	}
	m.leafID = id
	return nil
}

// BuildContext returns the messages on the path from the root to the leaf.
func (m *SessionManager) BuildContext() []agent.AgentMessage {
	m.mu.Lock()
	defer m.mu.Unlock()
	return messagesOf(m.pathLocked(m.leafID))
}

// contextAt returns the messages a branch to id would leave, or why id cannot be branched to.
func (m *SessionManager) contextAt(id string) ([]agent.AgentMessage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.contextAtLocked(id)
}

// setLeaf moves the leaf to id, which contextAt has accepted.
func (m *SessionManager) setLeaf(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.leafID = id
}

func (m *SessionManager) contextAtLocked(id string) ([]agent.AgentMessage, error) {
	if _, ok := m.index[id]; !ok {
		return nil, fmt.Errorf("harness: cannot branch to entry %q: the session has no such entry", id)
	}
	path := m.pathLocked(id)
	// A model rejects a request whose tool call has no result, so the next prompt
	// after such a branch would fail.
	open := openCalls(path)
	if len(open) == 0 {
		return messagesOf(path), nil
	}
	first := open[0]
	instead := m.completedDescendantLocked(id)
	if instead == "" {
		instead = m.entries[m.index[first.entryID]].ParentID
	}
	if instead == "" {
		return nil, fmt.Errorf("harness: cannot branch to entry %s: tool call %s (%s) in entry %s has no result on the way there, and no other entry can take its place", id, first.call.ID, first.call.Name, first.entryID)
	}
	return nil, fmt.Errorf("harness: cannot branch to entry %s: tool call %s (%s) in entry %s has no result on the way there; branch to entry %s instead", id, first.call.ID, first.call.Name, first.entryID, instead)
}

// pathLocked returns the entries from the root down to id; nil for "".
func (m *SessionManager) pathLocked(id string) []SessionEntry {
	var path []SessionEntry
	for id != "" {
		entry := m.entries[m.index[id]]
		path = append(path, entry)
		id = entry.ParentID
	}
	slices.Reverse(path)
	return path
}

func messagesOf(path []SessionEntry) []agent.AgentMessage {
	messages := make([]agent.AgentMessage, 0, len(path))
	for _, entry := range path {
		messages = append(messages, entry.Message)
	}
	return messages
}

type openCall struct {
	entryID string
	call    ai.ToolCall
}

// openCalls returns the tool calls on path whose result is not on path, in call order.
func openCalls(path []SessionEntry) []openCall {
	var open []openCall
	for _, entry := range path {
		switch m := entry.Message.(type) {
		case ai.AssistantMessage:
			// The loop never runs the calls of a failed or aborted answer and the
			// provider leaves that answer out of requests, so its calls wait for nothing.
			if m.StopReason == ai.StopReasonError || m.StopReason == ai.StopReasonAborted {
				continue
			}
			for _, call := range m.ToolCalls() {
				open = append(open, openCall{entryID: entry.ID, call: call})
			}
		case ai.ToolResultMessage:
			open = slices.DeleteFunc(open, func(c openCall) bool { return c.call.ID == m.ToolCallID })
		}
	}
	return open
}

// openCallsAtLeaf returns the tool calls on the path to the leaf that have no result.
func (m *SessionManager) openCallsAtLeaf() []ai.ToolCall {
	m.mu.Lock()
	defer m.mu.Unlock()
	var calls []ai.ToolCall
	for _, open := range openCalls(m.pathLocked(m.leafID)) {
		calls = append(calls, open.call)
	}
	return calls
}

// rewindOpenCallsAtLeaf moves the leaf before the first assistant message with
// an unanswered tool call. Saved descendants remain as another branch.
func (m *SessionManager) rewindOpenCallsAtLeaf() {
	m.mu.Lock()
	defer m.mu.Unlock()
	open := openCalls(m.pathLocked(m.leafID))
	if len(open) > 0 {
		m.leafID = m.entries[m.index[open[0].entryID]].ParentID
	}
}

// completedDescendantLocked returns the first entry below id whose path has every
// tool result, the nearest place to branch to instead; "" if there is none.
func (m *SessionManager) completedDescendantLocked(id string) string {
	for _, entry := range m.entries[m.index[id]+1:] {
		path := m.pathLocked(entry.ID)
		below := slices.ContainsFunc(path, func(e SessionEntry) bool { return e.ID == id })
		if below && len(openCalls(path)) == 0 {
			return entry.ID
		}
	}
	return ""
}

// RenderTree draws the tree as text, one entry per line.
func RenderTree(m *SessionManager) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	children := map[string][]SessionEntry{}
	for _, entry := range m.entries {
		children[entry.ParentID] = append(children[entry.ParentID], entry)
	}
	// A file this program wrote is already in ID order; one edited by hand may not be.
	for _, list := range children {
		slices.SortStableFunc(list, func(a, b SessionEntry) int {
			x, _ := strconv.Atoi(a.ID)
			y, _ := strconv.Atoi(b.ID)
			return x - y
		})
	}
	var b strings.Builder
	// A chain of single children stays in one column, so a linear session does
	// not drift right; only a fork indents, with branch marks that show where.
	var draw func(entry SessionEntry, first, rest string)
	drawChildren := func(parentID, prefix string) {
		kids := children[parentID]
		if len(kids) == 1 {
			draw(kids[0], prefix, prefix)
			return
		}
		for i, kid := range kids {
			if i == len(kids)-1 {
				draw(kid, prefix+"└─ ", prefix+"   ")
			} else {
				draw(kid, prefix+"├─ ", prefix+"│  ")
			}
		}
	}
	draw = func(entry SessionEntry, first, rest string) {
		b.WriteString(first + entry.ID + " " + string(entry.Message.Role()) + ":")
		if summary := entrySummary(entry.Message); summary != "" {
			b.WriteString(" " + summary)
		}
		if entry.ID == m.leafID {
			b.WriteString(" ←")
		}
		b.WriteString("\n")
		drawChildren(entry.ID, rest)
	}
	drawChildren("", "")
	return b.String()
}

const summaryRunes = 30

// entrySummary is the start of the message's text, followed by the names of its tool calls.
func entrySummary(message agent.AgentMessage) string {
	var text string
	var calls []ai.ToolCall
	switch m := message.(type) {
	case ai.UserMessage:
		text = m.Text
	case ai.AssistantMessage:
		text, calls = m.Text(), m.ToolCalls()
	case ai.ToolResultMessage:
		text = m.Text
	case BashExecutionMessage:
		text = "!" + m.Command
	}
	// A tool result's closing newline would become a trailing space.
	text = strings.ReplaceAll(strings.TrimSpace(text), "\n", " ")
	if utf8.RuneCountInString(text) > summaryRunes {
		text = string([]rune(text)[:summaryRunes]) + "…"
	}
	parts := []string{}
	if text != "" {
		parts = append(parts, text)
	}
	for _, call := range calls {
		parts = append(parts, "["+call.Name+"]")
	}
	return strings.Join(parts, " ")
}
