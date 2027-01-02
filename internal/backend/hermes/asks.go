package hermes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/a3tai/openclaw-go/protocol"

	"github.com/lucinate-ai/lucinate/internal/backend"
	"github.com/lucinate-ai/lucinate/internal/backend/hermes/rpc"
)

// Asks are what the agent is blocked on: approval, clarify, sudo and secret.
// The gateway sends each as a JSON-RPC request whose response is the answer,
// lists the ones still open when a session is resumed, and keeps approvals in
// a queue of their own that can be read with approval.pending.
//
// A dashboard relaying to a separate session owner sends approval and clarify
// as prompts instead: an approval.request / clarify.request event, listed
// under "prompts" on resume and answered by RPC. It rewrites them into server
// requests only for a socket that has already sent an older request shape, so
// both forms arrive and either may name the same prompt.

// answerKey is the question ID of a sudo or secret request.
const answerKey = "value"

// relayPrefix starts the request id the dashboard mints when it rewrites a
// prompt into a server request; the rest is the prompt id.
const relayPrefix = "relay-prompt-"

// clarifyQuestion is one entry of a server→client clarify request's
// questions array.
type clarifyQuestion struct {
	QID         string   `json:"qid"`
	Question    string   `json:"question"`
	Choices     []string `json:"choices"`
	MultiSelect bool     `json:"multi_select"`
}

// serverAskParams is the params object of an inbound ask, and one entry of
// approval.pending. The gateway's live shape uses request_id (older casts
// used prompt_id); both are accepted. Everything except the id is optional so
// one missing key never fails the whole request.
type serverAskParams struct {
	SessionID   string            `json:"session_id"`
	PromptID    string            `json:"prompt_id"`
	RequestID   string            `json:"request_id"`
	Command     string            `json:"command"`
	Description string            `json:"description"`
	Question    string            `json:"question"`
	Choices     []string          `json:"choices"`
	Cwd         string            `json:"cwd"`
	Questions   []clarifyQuestion `json:"questions"`
	// Answers holds clarify answers already locked, on a replayed request.
	Answers map[string]*string `json:"answers"`
	// EnvVar and Prompt describe a secret request.
	EnvVar string `json:"env_var"`
	Prompt string `json:"prompt"`
	// These shape the choices of an approval that names none.
	AllowSession   *bool `json:"allow_session"`
	AllowPermanent *bool `json:"allow_permanent"`
	SmartDenied    bool  `json:"smart_denied"`
}

// id returns the ask's stable payload id, falling back to the JSON-RPC
// request id when the payload carries neither prompt_id nor request_id.
func (p serverAskParams) id(rpcID json.RawMessage) string {
	if p.PromptID != "" {
		return p.PromptID
	}
	if p.RequestID != "" {
		return p.RequestID
	}
	if id, relayed := strings.CutPrefix(unquoteID(rpcID), relayPrefix); relayed {
		return id
	}
	return "rpc-" + unquoteID(rpcID)
}

func unquoteID(rpcID json.RawMessage) string { return strings.Trim(string(rpcID), `"`) }

// approvalChoices are the choices the gateway offers for an approval that
// does not list them, as in approval.pending.
func (p serverAskParams) approvalChoices() []string {
	if len(p.Choices) > 0 {
		return p.Choices
	}
	choices := []string{"once"}
	if !p.SmartDenied && (p.AllowSession == nil || *p.AllowSession) {
		choices = append(choices, "session")
		if p.AllowPermanent == nil || *p.AllowPermanent {
			choices = append(choices, "always")
		}
	}
	return append(choices, "deny")
}

// openRequest is one unanswered server request in a resume snapshot.
type openRequest struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

// ownerPrompt is an approval or clarify prompt of a session owner, as its
// event payload and as an entry of a resume's "prompts".
type ownerPrompt struct {
	Kind        string          `json:"kind"`
	PromptID    string          `json:"prompt_id"`
	Generation  json.RawMessage `json:"execution_generation"`
	Command     string          `json:"command"`
	Description string          `json:"description"`
	Question    string          `json:"question"`
	Choices     []string        `json:"choices"`
	MultiSelect bool            `json:"multi_select"`
}

// ask is the prompt as a pending ask of the live session.
func (p ownerPrompt) ask(live, kind string) *pendingAsk {
	params := serverAskParams{SessionID: live, PromptID: p.PromptID, Command: p.Command, Description: p.Description, Choices: p.Choices}
	if kind == "clarify" {
		params.Questions = []clarifyQuestion{{QID: p.PromptID, Question: p.Question, Choices: p.Choices, MultiSelect: p.MultiSelect}}
	}
	pa := newPendingAsk(nil, kind, params)
	pa.generation = p.Generation
	return pa
}

// pendingAsk is one ask the backend has forwarded to the client and is
// waiting on. done is closed when it is answered or withdrawn, stopping the
// timeout watcher.
type pendingAsk struct {
	// rpcID is the request id exactly as the gateway sent it (a JSON
	// string "srq-…" on the live gateway), so the answer can echo it. It
	// is empty for an owner's prompt and for an approval known only from
	// approval.pending, which are answered by RPC.
	rpcID json.RawMessage
	// generation is the turn an owner's prompt belongs to, which the
	// answer has to name.
	generation  json.RawMessage
	method      string // "approval" | "clarify" | "sudo" | "secret"
	requestID   string
	sessionID   string // live session handle
	command     string
	description string
	question    string
	choices     []string
	cwd         string
	questions   []clarifyQuestion
	locked      map[string]*string
	envVar      string
	prompt      string
	seq         int // arrival order
	timer       *time.Timer
	done        chan struct{}
}

func newPendingAsk(rpcID json.RawMessage, method string, p serverAskParams) *pendingAsk {
	pa := &pendingAsk{
		rpcID:       rpcID,
		method:      method,
		requestID:   p.id(rpcID),
		sessionID:   p.SessionID,
		command:     p.Command,
		description: p.Description,
		question:    p.Question,
		choices:     p.Choices,
		cwd:         p.Cwd,
		locked:      p.Answers,
		envVar:      p.EnvVar,
		prompt:      p.Prompt,
	}
	if method == "clarify" {
		pa.questions = p.Questions
		if len(pa.questions) == 0 {
			pa.questions = []clarifyQuestion{{QID: "q0", Question: p.Question, Choices: p.Choices}}
		}
		pa.question, pa.choices = "", nil
	}
	return pa
}

func (pa *pendingAsk) key() string {
	if len(pa.rpcID) == 0 {
		return "rpc:" + pa.requestID
	}
	return string(pa.rpcID)
}

// asked are the clarify questions still to be answered.
func (pa *pendingAsk) asked() []clarifyQuestion {
	return slices.DeleteFunc(slices.Clone(pa.questions), func(q clarifyQuestion) bool {
		_, locked := pa.locked[q.QID]
		return locked
	})
}

// form is the ask as questions for the client's question panel; approvals
// have none.
func (pa *pendingAsk) form() []backend.Question {
	switch pa.method {
	case "clarify":
		var out []backend.Question
		for _, q := range pa.asked() {
			question := backend.Question{
				ID:          q.QID,
				Text:        q.Question,
				MultiSelect: q.MultiSelect && len(q.Choices) > 0,
				Custom:      len(q.Choices) > 0,
			}
			for _, c := range q.Choices {
				question.Options = append(question.Options, backend.QuestionOption{Label: c})
			}
			out = append(out, question)
		}
		return out
	case "sudo":
		q := backend.Question{ID: answerKey, Header: "sudo password", Text: "Enter the sudo password for the Hermes host.", Secret: true}
		if pa.command != "" {
			q.Note = "Command: " + pa.command
		}
		return []backend.Question{q}
	case "secret":
		q := backend.Question{ID: answerKey, Header: pa.envVar, Text: pa.prompt, Secret: true}
		if pa.envVar != "" {
			q.Note = "Hermes stores the value as " + pa.envVar + "."
		}
		return []backend.Question{q}
	}
	return nil
}

// askAgentEvent builds the "ask" agent event for one pending request. The
// Data keys are the TUI's contract; empty optional fields are omitted.
func askAgentEvent(pa *pendingAsk, sessionKey string) protocol.Event {
	data := map[string]any{
		"sessionKey": sessionKey,
		"requestId":  pa.requestID,
		"token":      string(pa.rpcID),
		"kind":       pa.method,
	}
	if form := pa.form(); len(form) > 0 {
		data["questions"] = form
	} else {
		for k, v := range map[string]string{
			"command": pa.command, "description": pa.description,
			"cwd": pa.cwd, "question": pa.question,
		} {
			if v != "" {
				data[k] = v
			}
		}
		if len(pa.choices) > 0 {
			data["choices"] = pa.choices
		}
	}
	return protocol.Event{
		EventName: protocol.EventAgent,
		Payload:   mustMarshal(protocol.AgentEvent{Stream: "ask", Data: data}),
	}
}

// askKeyLocked is the session key the client knows a live handle by.
func (b *Backend) askKeyLocked(live string) string {
	if s := b.sessions[b.active]; s != nil && s.live == live {
		return b.active
	}
	for key, s := range b.sessions {
		if s.live == live {
			return key
		}
	}
	return live
}

// handleServerRequest answers one server→client JSON-RPC request. The
// gateway sends approval/clarify/sudo/secret here after the client
// advertised server_requests; an unknown method is answered -32601 so the
// gateway settles it at once instead of waiting for a callback that will
// never come.
func (b *Backend) handleServerRequest(cli *rpc.Client, req rpc.Request) {
	switch req.Method {
	case "approval", "clarify", "sudo", "secret":
		var p serverAskParams
		_ = json.Unmarshal(req.Params, &p)
		pa := newPendingAsk(req.ID, req.Method, p)
		b.mu.Lock()
		b.trackAskLocked(pa)
		ev := askAgentEvent(pa, b.askKeyLocked(pa.sessionID))
		b.mu.Unlock()
		b.emit(ev)
	default:
		if err := cli.RespondError(req.ID, -32601, "method not found: "+req.Method); err != nil {
			slog.Debug("respond -32601 failed", "method", req.Method, "err", err)
		}
	}
}

// trackAskLocked files pa and arms its timeout. An ask already held is only
// moved to the session handle pa names.
func (b *Backend) trackAskLocked(pa *pendingAsk) {
	delete(b.answeredAsks, pa.requestID)
	if held := b.pendingAsks[pa.key()]; held != nil {
		held.sessionID = pa.sessionID
		if len(pa.generation) > 0 {
			held.generation = pa.generation
		}
		return
	}
	// The newer form of the same ask says how it is to be answered now.
	if held := b.takeAskLocked("", pa.requestID); held != nil {
		pa.seq = held.seq
		if len(pa.generation) == 0 && len(pa.rpcID) == 0 {
			pa.generation = held.generation
		}
	}
	if pa.seq == 0 {
		b.askSeq++
		pa.seq = b.askSeq
	}
	pa.timer = time.NewTimer(b.askTimeout)
	pa.done = make(chan struct{})
	b.pendingAsks[pa.key()] = pa
	go b.watchAskTimeout(pa, pa.timer, pa.done)
}

// watchAskTimeout denies/cancels an ask nobody answered within askTimeout,
// so a turn blocked on a question the user walked away from cannot hang.
// An answered or withdrawn ask closes done and the watcher returns.
func (b *Backend) watchAskTimeout(pa *pendingAsk, timer *time.Timer, done <-chan struct{}) {
	select {
	case <-timer.C:
	case <-done:
		return
	}
	b.mu.Lock()
	if b.pendingAsks[pa.key()] != pa || pa.timer != timer {
		b.mu.Unlock()
		return
	}
	delete(b.pendingAsks, pa.key())
	cli := b.cli
	notice := b.tr.InjectSystemLine(pa.sessionID, askTimeoutNotice(pa.method))
	b.mu.Unlock()

	b.emit(notice)
	if cli == nil {
		return
	}
	if err := b.respondServerAsk(context.Background(), cli, pa, "deny", nil); err != nil {
		slog.Debug("ask timeout respond failed", "err", err, "request_id", pa.requestID)
	}
}

// askTimeoutNotice is the transcript line for an ask that expired
// unanswered.
func askTimeoutNotice(method string) string {
	outcome := "skipped"
	if method == "approval" {
		outcome = "denied"
	}
	return fmt.Sprintf("Hermes's %s request timed out — %s.", method, outcome)
}

func (b *Backend) dropAskLocked(pa *pendingAsk) {
	delete(b.pendingAsks, pa.key())
	pa.timer.Stop()
	close(pa.done)
}

// takeAskLocked removes an ask from the pending set and reports it. It
// matches on the JSON-RPC id first, then on the payload's request id.
func (b *Backend) takeAskLocked(rpcID, requestID string) *pendingAsk {
	if rpcID != "" {
		if pa, ok := b.pendingAsks[rpcID]; ok {
			b.dropAskLocked(pa)
			return pa
		}
	}
	if requestID != "" {
		for _, pa := range b.pendingAsks {
			if pa.requestID == requestID {
				b.dropAskLocked(pa)
				return pa
			}
		}
	}
	return nil
}

// cancelAskLocked drops every pending ask a request.cancel names, by its
// JSON-RPC id or its payload id, and returns them.
func (b *Backend) cancelAskLocked(id string) []*pendingAsk {
	var gone []*pendingAsk
	prompt := strings.TrimPrefix(id, relayPrefix)
	for _, pa := range b.pendingAsks {
		if pa.requestID == prompt || unquoteID(pa.rpcID) == id {
			b.dropAskLocked(pa)
			gone = append(gone, pa)
		}
	}
	return gone
}

// RespondAsk answers a pending ask. One that is no longer pending (expired,
// withdrawn, or answered twice) is reported as backend.ErrQuestionGone and
// not sent. An ask whose answer could not be sent stays pending. The answer
// is never logged.
func (b *Backend) RespondAsk(ctx context.Context, resp backend.AskResponse) error {
	b.mu.Lock()
	pa := b.takeAskLocked(resp.Token, resp.RequestID)
	cli := b.cli
	if pa != nil {
		b.answeredAsks[pa.requestID] = true
	}
	b.mu.Unlock()
	if pa == nil {
		slog.Debug("ask answer dropped: no pending ask", "request_id", resp.RequestID, "token", resp.Token)
		return backend.ErrQuestionGone
	}
	err := fmt.Errorf("hermes gateway not connected")
	if cli != nil {
		err = b.respondServerAsk(ctx, cli, pa, resp.Choice, resp.Answers)
	}
	if err != nil && !errors.Is(err, backend.ErrQuestionGone) {
		b.mu.Lock()
		if !b.closed {
			b.trackAskLocked(pa)
		}
		b.mu.Unlock()
	}
	return err
}

// respondServerAsk sends the answer to one pending ask. Approval returns
// {"choice": …} with a choice that must be among the offered ones (anything
// else becomes deny); clarify returns
// {"answers": {qid: text|null}, "outcome": submitted|cancelled}, a
// multi-select answer being a JSON array in a string; sudo and secret return
// {"value": …}, empty to skip. Nil answers skip.
func (b *Backend) respondServerAsk(ctx context.Context, cli *rpc.Client, pa *pendingAsk, choice string, answers map[string][]string) error {
	first := func(id string) string {
		if v := answers[id]; len(v) > 0 {
			return v[0]
		}
		return ""
	}
	switch pa.method {
	case "approval":
		choice = validatedChoice(choice, pa.choices)
		if len(pa.rpcID) > 0 {
			return cli.Respond(pa.rpcID, map[string]any{"choice": choice})
		}
		return b.respondByCall(ctx, cli, pa, "approval.respond", "choice", choice)
	case "clarify":
		out := map[string]any{}
		for _, q := range pa.asked() {
			values := answers[q.QID]
			switch {
			case len(values) == 0:
				out[q.QID] = nil
			case q.MultiSelect && len(q.Choices) > 0:
				out[q.QID] = string(mustMarshal(values))
			default:
				out[q.QID] = values[0]
			}
		}
		if len(pa.rpcID) == 0 {
			// A prompt is one question; the empty answer skips it.
			text, _ := out[pa.requestID].(string)
			return b.respondByCall(ctx, cli, pa, "clarify.respond", "answer", text)
		}
		outcome := "submitted"
		if answers == nil {
			outcome = "cancelled"
		}
		return cli.Respond(pa.rpcID, map[string]any{"answers": out, "outcome": outcome})
	case "sudo", "secret":
		return cli.Respond(pa.rpcID, map[string]any{"value": first(answerKey)})
	default:
		return fmt.Errorf("hermes: unknown ask method %q", pa.method)
	}
}

// respondByCall answers an ask that has no request to respond to. An owner's
// prompt is named by prompt id and generation, a queued approval by request id.
func (b *Backend) respondByCall(ctx context.Context, cli *rpc.Client, pa *pendingAsk, method, field, value string) error {
	params := map[string]any{"session_id": pa.sessionID, field: value}
	if len(pa.generation) > 0 {
		params["prompt_id"], params["execution_generation"] = pa.requestID, pa.generation
	} else {
		params["request_id"] = pa.requestID
	}
	var res struct {
		Resolved *int   `json:"resolved"`
		Status   string `json:"status"`
	}
	ctx, cancel := context.WithTimeout(ctx, b.opts.ConnectTimeout)
	defer cancel()
	if err := cli.Call(ctx, method, params, &res); err != nil {
		return err
	}
	if res.Status == "already_resolved" || res.Resolved != nil && *res.Resolved == 0 {
		return backend.ErrQuestionGone
	}
	return nil
}

// handlePromptEvent takes on or withdraws the prompt an owner's event names,
// and reports whether the notification was one.
func (b *Backend) handlePromptEvent(n rpc.Notification) bool {
	var env eventEnvelope
	if n.Method != "event" || json.Unmarshal(n.Params, &env) != nil {
		return false
	}
	kind, what, _ := strings.Cut(env.Type, ".")
	if kind != "approval" && kind != "clarify" || what != "request" && what != "settled" {
		return false
	}
	var p ownerPrompt
	_ = json.Unmarshal(env.Payload, &p)
	if p.PromptID == "" {
		return true
	}
	if len(p.Generation) == 0 {
		var outer ownerPrompt
		_ = json.Unmarshal(n.Params, &outer)
		p.Generation = outer.Generation
	}
	var events []protocol.Event
	b.mu.Lock()
	if what == "settled" {
		for _, pa := range b.cancelAskLocked(p.PromptID) {
			events = append(events, askCancelEvent("", b.askKeyLocked(pa.sessionID), pa.requestID))
		}
	} else {
		pa := p.ask(env.SessionID, kind)
		b.trackAskLocked(pa)
		events = append(events, askAgentEvent(pa, b.askKeyLocked(pa.sessionID)))
	}
	b.mu.Unlock()
	for _, ev := range events {
		b.emit(ev)
	}
	return true
}

// validatedChoice returns choice when the gateway offered it, otherwise
// deny. The gateway forces a deny for an unknown choice anyway, so make the
// contract explicit rather than sending a value it will discard.
func validatedChoice(choice string, choices []string) string {
	if len(choices) == 0 {
		if choice == "" {
			return "deny"
		}
		return choice
	}
	for _, c := range choices {
		if strings.EqualFold(c, choice) {
			return c
		}
	}
	return "deny"
}

// asksOfLocked are the pending asks of one live session, oldest first.
func (b *Backend) asksOfLocked(live string) []*pendingAsk {
	var out []*pendingAsk
	for _, pa := range b.pendingAsks {
		if pa.sessionID == live {
			out = append(out, pa)
		}
	}
	slices.SortFunc(out, func(x, y *pendingAsk) int { return x.seq - y.seq })
	return out
}

// adoptOpenLocked takes on the prompts and open requests of a resume
// snapshot, filed under the session handle the resume returned.
func (b *Backend) adoptOpenLocked(live string, prompts []ownerPrompt, open []openRequest) {
	for _, p := range prompts {
		if p.PromptID != "" && (p.Kind == "approval" || p.Kind == "clarify") {
			b.trackAskLocked(p.ask(live, p.Kind))
		}
	}
	for _, r := range open {
		switch r.Method {
		case "approval", "clarify", "sudo", "secret":
			var p serverAskParams
			_ = json.Unmarshal(r.Params, &p)
			p.SessionID = live
			b.trackAskLocked(newPendingAsk(r.ID, r.Method, p))
		}
	}
}

// reconcileAsksLocked applies the snapshot of a session resumed after a
// reconnect. before holds the asks that were pending before the resume; those
// the snapshot no longer lists are withdrawn. It returns the cancel events to
// emit.
func (b *Backend) reconcileAsksLocked(before []*pendingAsk, live string, prompts []ownerPrompt, open []openRequest) []protocol.Event {
	b.adoptOpenLocked(live, prompts, open)
	var events []protocol.Event
	for _, pa := range before {
		if b.pendingAsks[pa.key()] != pa {
			continue // answered meanwhile, or replaced by what the snapshot listed
		}
		listed := slices.ContainsFunc(prompts, func(p ownerPrompt) bool { return p.PromptID == pa.requestID }) ||
			slices.ContainsFunc(open, func(r openRequest) bool { return string(r.ID) == string(pa.rpcID) })
		if listed {
			pa.sessionID = live
			continue
		}
		if len(pa.rpcID) == 0 && len(pa.generation) == 0 {
			pa.sessionID = live // approval.pending decides whether it is still there
			continue
		}
		b.dropAskLocked(pa)
		events = append(events, askCancelEvent("", b.askKeyLocked(live), pa.requestID))
	}
	return events
}

// PendingAsks returns the events for every ask the session is blocked on,
// including approvals that only approval.pending reports. The events are
// returned even when that call fails.
func (b *Backend) PendingAsks(ctx context.Context, sessionKey string) ([]protocol.Event, error) {
	b.mu.Lock()
	cli := b.cli
	var live string
	if s := b.sessions[sessionKey]; s != nil {
		live = s.live
	}
	b.mu.Unlock()
	if cli == nil || live == "" {
		return nil, nil
	}
	var res struct {
		Approvals []serverAskParams `json:"approvals"`
	}
	err := cli.Call(ctx, "approval.pending", map[string]string{"session_id": live}, &res)

	b.mu.Lock()
	defer b.mu.Unlock()
	var events []protocol.Event
	if err == nil {
		held := b.asksOfLocked(live)
		for _, p := range res.Approvals {
			id := p.PromptID + p.RequestID
			if id == "" || b.answeredAsks[id] ||
				slices.ContainsFunc(held, func(pa *pendingAsk) bool { return pa.requestID == id }) {
				continue
			}
			p.SessionID, p.Choices = live, p.approvalChoices()
			b.trackAskLocked(newPendingAsk(nil, "approval", p))
		}
		for _, pa := range held {
			listed := slices.ContainsFunc(res.Approvals, func(p serverAskParams) bool { return p.PromptID+p.RequestID == pa.requestID })
			if pa.method == "approval" && len(pa.rpcID) == 0 && !listed {
				b.dropAskLocked(pa)
				events = append(events, askCancelEvent("", sessionKey, pa.requestID))
			}
		}
	}
	for _, pa := range b.asksOfLocked(live) {
		events = append(events, askAgentEvent(pa, sessionKey))
	}
	return events, err
}
