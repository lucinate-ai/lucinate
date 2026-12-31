package tui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/lucinate-ai/lucinate/internal/backend"
)

// Gateway exec and plugin approvals, answered from the ask panel. Those of
// this session join the ask queue; those of other sessions wait in
// m.otherAsks and are only announced.

// approvalsLoadedMsg carries one family's pending list. held is what the
// model held when the list was requested: only those can be dropped for
// being absent from it.
type approvalsLoadedMsg struct {
	kind      backend.ApprovalKind
	held      []string
	approvals []backend.Approval
	err       error
}

// approvalResolvedMsg carries the outcome of a resolve call.
type approvalResolvedMsg struct {
	ask      *pendingAsk
	decision string
	err      error
}

type approvalExpiredMsg struct {
	id string
}

const noteExpired = "approval expired before it was answered"

// expiryMargin is how close to its deadline a denial is put down to expiry:
// the gateway reports a lapsed approval as resolved with deny.
const expiryMargin = 2 * time.Second

// loadApprovals lists the pending approvals, or returns nil when this
// connection has none to list.
func (m *chatModel) loadApprovals() tea.Cmd {
	ab, ok := m.backend.(backend.ApprovalBackend)
	if !ok || m.transcript {
		return nil
	}
	held := m.heldApprovalIDs()
	var cmds []tea.Cmd
	for _, kind := range backend.ApprovalKinds {
		cmds = append(cmds, func() tea.Msg {
			approvals, err := ab.ApprovalsList(context.Background(), kind)
			return approvalsLoadedMsg{kind: kind, held: held, approvals: approvals, err: err}
		})
	}
	return tea.Batch(cmds...)
}

func (m *chatModel) heldApprovalIDs() []string {
	var ids []string
	for _, p := range slices.Concat([]*pendingAsk{m.ask}, m.askQueue, m.otherAsks) {
		if p != nil && p.approval != nil {
			ids = append(ids, p.approval.ID)
		}
	}
	return ids
}

func (m *chatModel) applyApprovals(msg approvalsLoadedMsg) tea.Cmd {
	if msg.err != nil {
		m.notifyError(fmt.Sprintf("could not load pending %s approvals: %v", msg.kind, msg.err))
		m.updateViewport()
		return nil
	}
	listed := map[string]bool{}
	for _, a := range msg.approvals {
		listed[a.ID] = true
	}
	for _, id := range msg.held {
		if p := m.findApproval(id); p != nil && p.approval.Kind == msg.kind && !listed[id] {
			m.closeApproval(id, "approval no longer pending")
		}
	}

	slices.SortStableFunc(msg.approvals, func(a, b backend.Approval) int {
		return cmp.Compare(a.CreatedAtMs, b.CreatedAtMs)
	})
	var cmds []tea.Cmd
	for _, a := range msg.approvals {
		// The gateway says it is pending, so an expiry already past by the
		// local clock means the clocks disagree: set no timer.
		var deadline time.Time
		if at := time.UnixMilli(a.ExpiresAtMs); at.After(time.Now()) {
			deadline = at
		}
		cmds = append(cmds, m.addApproval(a, deadline))
	}
	m.applyLayout()
	m.updateViewport()
	return tea.Batch(cmds...)
}

// handleApprovalEvent applies a requested, resolved or removed event.
func (m *chatModel) handleApprovalEvent(ev backend.ApprovalEvent) tea.Cmd {
	_, canAnswer := m.backend.(backend.ApprovalBackend)
	a := ev.Approval
	if ev.Requested {
		if !canAnswer {
			return nil
		}
		// Time the request's lifetime from now, which needs no agreement
		// between the gateway's clock and this one.
		var deadline time.Time
		if ttl := a.ExpiresAtMs - a.CreatedAtMs; a.CreatedAtMs > 0 && ttl > 0 {
			deadline = time.Now().Add(time.Duration(ttl) * time.Millisecond)
		}
		cmd := m.addApproval(a, deadline)
		m.applyLayout()
		m.updateViewport()
		return cmd
	}

	// A `!!` request is never offered to the connection that made it, so an
	// approval this chat has not seen is the only kind that can be its own.
	held := m.findApproval(a.ID)
	seen := held != nil || m.resolving[a.ID] || m.closedApprovals.contains(a.ID)
	m.closedApprovals.add(a.ID)
	note := "approval withdrawn"
	if ev.Decision != "" {
		note = "approval resolved elsewhere (" + decisionLabel(ev.Decision) + ")"
	}
	if ev.Decision == backend.DecisionDeny && held != nil && !held.deadline.IsZero() && time.Until(held.deadline) < expiryMargin {
		note = noteExpired
	}
	if m.resolving[a.ID] {
		note = ""
	}
	m.closeApproval(a.ID, note)

	if !seen && a.Kind == backend.ApprovalExec && ev.Decision == backend.DecisionDeny &&
		eventBelongsToSession(a.SessionKey, m.sessionKey, m.agentID) {
		return m.denyPendingExec()
	}
	return nil
}

// denyPendingExec fails the `!!` command waiting on the gateway, if any.
func (m *chatModel) denyPendingExec() tea.Cmd {
	if len(m.messages) == 0 {
		return nil
	}
	last := &m.messages[len(m.messages)-1]
	if last.role != "system" || last.content != "running on gateway..." {
		return nil
	}
	last.content = ""
	last.errMsg = "command execution denied"
	m.updateViewport()
	return m.drainQueueSkipRefresh()
}

// addApproval files a pending approval and returns its expiry timer.
func (m *chatModel) addApproval(a backend.Approval, deadline time.Time) tea.Cmd {
	if m.transcript || m.resolving[a.ID] || m.closedApprovals.contains(a.ID) || m.findApproval(a.ID) != nil {
		return nil
	}
	p := &pendingAsk{kind: "approval", sessionKey: a.SessionKey, requestID: a.ID, approval: &a, deadline: deadline}
	// A request belonging to no session would otherwise be answerable nowhere.
	if eventBelongsToSession(a.SessionKey, m.sessionKey, m.agentID) {
		m.enqueueAsk(p)
	} else {
		m.otherAsks = append(m.otherAsks, p)
	}
	if deadline.IsZero() {
		return nil
	}
	return tea.Tick(time.Until(deadline), func(time.Time) tea.Msg { return approvalExpiredMsg{id: a.ID} })
}

func (m *chatModel) findApproval(id string) *pendingAsk {
	for _, p := range slices.Concat([]*pendingAsk{m.ask}, m.askQueue, m.otherAsks) {
		if p != nil && p.approval != nil && p.approval.ID == id {
			return p
		}
	}
	return nil
}

// closeApproval drops an approval without answering it. If it was on screen,
// note records why it went.
func (m *chatModel) closeApproval(id, note string) {
	match := func(p *pendingAsk) bool { return p.approval != nil && p.approval.ID == id }
	m.otherAsks = slices.DeleteFunc(m.otherAsks, match)
	if shown := m.removeAsks(match); shown != nil && note != "" {
		m.insertNote(chatMessage{role: "system", content: note + ": " + approvalSummary(shown.approval)})
	}
	m.applyLayout()
	m.updateViewport()
}

func (m *chatModel) expireApproval(id string) {
	p := m.findApproval(id)
	if p == nil || p.deadline.IsZero() || time.Now().Before(p.deadline) {
		return
	}
	m.closedApprovals.add(id)
	m.closeApproval(id, noteExpired)
}

// handleApprovalKey answers the approval on screen. A key whose decision the
// gateway did not allow is not the panel's: there is no fallback to another.
func (m *chatModel) handleApprovalKey(key string) (bool, tea.Cmd) {
	var decision string
	switch key {
	case "y":
		decision = backend.DecisionAllowOnce
	case "a":
		decision = backend.DecisionAllowAlways
	case "n", "esc":
		decision = backend.DecisionDeny
	}
	ab, ok := m.backend.(backend.ApprovalBackend)
	if !ok || !m.ask.approval.Allows(decision) {
		return false, nil
	}

	p := m.ask
	a := *p.approval
	if m.resolving == nil {
		m.resolving = map[string]bool{}
	}
	m.resolving[a.ID] = true
	m.ask = nil
	m.insertNote(chatMessage{role: "system", content: "answered: " + decisionLabel(decision) + " — " + approvalSummary(&a)})
	m.showNextAsk()
	m.applyLayout()
	m.updateViewport()
	return true, func() tea.Msg {
		err := ab.ApprovalResolve(context.Background(), a.Kind, a.ID, decision)
		return approvalResolvedMsg{ask: p, decision: decision, err: err}
	}
}

func (m *chatModel) applyApprovalResolved(msg approvalResolvedMsg) {
	a := msg.ask.approval
	delete(m.resolving, a.ID)
	switch {
	case msg.err == nil:
		m.closedApprovals.add(a.ID)
		return
	case errors.Is(msg.err, backend.ErrApprovalGone):
		m.closedApprovals.add(a.ID)
		m.closeApproval(a.ID, "")
		m.insertNote(chatMessage{role: "system", errMsg: fmt.Sprintf(
			"%q was not applied: the approval had already been resolved or had expired (%s)",
			decisionLabel(msg.decision), approvalSummary(a))})
	default:
		m.insertNote(chatMessage{role: "system", errMsg: fmt.Sprintf("could not answer the approval: %v", msg.err)})
		expired := !msg.ask.deadline.IsZero() && !time.Now().Before(msg.ask.deadline)
		if !expired && !m.closedApprovals.contains(a.ID) && m.findApproval(a.ID) == nil {
			if eventBelongsToSession(a.SessionKey, m.sessionKey, m.agentID) {
				m.requeueAsk(msg.ask)
			} else {
				m.otherAsks = append(m.otherAsks, msg.ask)
			}
		}
	}
	m.applyLayout()
	m.updateViewport()
}

func decisionLabel(decision string) string {
	return strings.ReplaceAll(visibleText(decision), "-", " ")
}

// approvalSummary names an approval in one transcript line.
func approvalSummary(a *backend.Approval) string {
	text := a.Command
	if a.Kind == backend.ApprovalPlugin {
		text = a.Title
	}
	if text == "" {
		text = a.ID
	}
	return truncateForArgs(visibleText(text))
}

// visibleText spells out control and format characters in gateway-supplied
// text, so it can neither drive the terminal nor hide part of a command.
func visibleText(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\t", "    ")
	var b strings.Builder
	for _, r := range s {
		if r != '\n' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r)) {
			fmt.Fprintf(&b, `\u{%x}`, r)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// approvalBlocks are the panel's paragraphs for an approval, wrapped to the
// chat width and not yet clipped.
func (m *chatModel) approvalBlocks(a *backend.Approval) [][]string {
	var blocks [][]string
	// Hard wrapping keeps every space, so a command reads as it will run.
	add := func(text string) {
		if text = visibleText(text); strings.TrimSpace(text) == "" {
			return
		}
		if m.width > 0 {
			text = ansi.Hardwrap(text, m.width, true)
		}
		blocks = append(blocks, strings.Split(text, "\n"))
	}
	asker := m.askerName()
	if a.AgentID != "" && a.AgentID != m.agentID {
		asker = a.AgentID
	}

	if a.Kind == backend.ApprovalPlugin {
		add(asker + " asks for approval: " + a.Title)
		add(a.Description)
		var meta []string
		for _, f := range []struct{ name, value string }{
			{"Tool", a.ToolName}, {"Plugin", a.PluginID}, {"Severity", a.Severity},
		} {
			if f.value != "" {
				meta = append(meta, f.name+": "+f.value)
			}
		}
		add(strings.Join(meta, " · "))
		add(a.Detail)
	} else {
		line := asker + " asks to run " + a.Command
		if a.Cwd != "" {
			line += " in " + a.Cwd
		}
		add(line)
		if a.Host != "" {
			add("Host: " + a.Host)
		}
		if len(a.EnvKeys) > 0 {
			add("Sets environment: " + strings.Join(a.EnvKeys, ", "))
		}
		add(a.Warning)
	}
	add(a.Scope)
	return blocks
}

// askBlockRows caps each paragraph of the panel; 0 means no cap.
func (m *chatModel) askBlockRows() int {
	if m.height <= 0 {
		return 0
	}
	return max(4, m.height/5)
}

// spillAsk writes an approval or question too long for the panel into the
// transcript, so no part of it has to be answered unread.
func (m *chatModel) spillAsk() {
	rows := m.askBlockRows()
	if m.ask == nil || rows == 0 {
		return
	}
	var blocks [][]string
	var full string
	switch {
	case m.ask.approval != nil:
		blocks, full = m.approvalBlocks(m.ask.approval), "Approval request in full:"
	case m.ask.form != nil:
		blocks, full = m.ask.form.blocks(m.askerName(), m.width), "Question in full:"
	}
	if !slices.ContainsFunc(blocks, func(b []string) bool { return len(b) > rows }) {
		return
	}
	for _, b := range blocks {
		full += "\n" + strings.Join(b, "\n")
	}
	if slices.ContainsFunc(m.messages, func(msg chatMessage) bool { return msg.content == full }) {
		return
	}
	m.insertNote(chatMessage{role: "system", content: full})
}

// clipBlock shortens a paragraph longer than rows to its head and tail.
func clipBlock(b []string, rows int) []string {
	if rows <= 0 || len(b) <= rows {
		return b
	}
	head := rows - 3
	return slices.Concat(b[:head],
		[]string{helpStyle.Render(fmt.Sprintf("⋯ %d lines hidden, full text in the transcript (pgup/pgdn)", len(b)-head-2))},
		b[len(b)-2:])
}

func (m *chatModel) approvalPanelLines() []string {
	a := m.ask.approval
	rows := m.askBlockRows()
	var lines []string
	for _, b := range m.approvalBlocks(a) {
		lines = append(lines, clipBlock(b, rows)...)
	}
	var keys []string
	if a.Allows(backend.DecisionAllowOnce) {
		keys = append(keys, "y allow once")
	}
	if a.Allows(backend.DecisionAllowAlways) {
		keys = append(keys, "a allow always")
	}
	if a.Allows(backend.DecisionDeny) {
		keys = append(keys, "n/esc deny")
	}
	if len(keys) == 0 {
		return append(lines, helpStyle.Render("this request cannot be answered here"))
	}
	return append(lines, helpStyle.Render(strings.Join(keys, " · ")))
}

// otherSessionsLine announces what this chat cannot answer.
func (m *chatModel) otherSessionsLine() string {
	if len(m.otherAsks) == 0 {
		return ""
	}
	var sessions []string
	noun := ""
	for _, p := range m.otherAsks {
		if key := visibleText(p.sessionKey); !slices.Contains(sessions, key) {
			sessions = append(sessions, key)
		}
		kind := "approval"
		if p.kind == questionAsk {
			kind = "question"
		}
		if noun == "" {
			noun = kind
		} else if noun != kind {
			noun = "request"
		}
	}
	if len(m.otherAsks) > 1 {
		noun += "s"
	}
	line := fmt.Sprintf("%d %s waiting in another session, open it to answer: %s",
		len(m.otherAsks), noun, strings.Join(sessions, ", "))
	return helpStyle.Render(m.wrapAskLine(line))
}
