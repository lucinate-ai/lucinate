package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/lucinate-ai/lucinate/internal/backend"
)

// Gateway questions, answered from the ask panel. Like approvals, those of
// this session join the ask queue and those of other sessions wait in
// m.otherAsks and are only announced.

const questionAsk = "question" // pendingAsk.kind of a gateway question

// questionsLoadedMsg carries the pending list. held is what the model held
// when the list was requested: only those can be dropped for being absent
// from it.
type questionsLoadedMsg struct {
	held     []string
	requests []backend.QuestionRequest
	err      error
}

// formSentMsg carries the outcome of submitting or skipping a form.
type formSentMsg struct {
	ask *pendingAsk
	err error
}

// loadQuestions lists the pending questions, or returns nil when this
// connection has none to list.
func (m *chatModel) loadQuestions() tea.Cmd {
	qb, ok := m.backend.(backend.QuestionBackend)
	if !ok || m.transcript {
		return nil
	}
	var held []string
	for _, p := range slices.Concat([]*pendingAsk{m.ask}, m.askQueue, m.otherAsks) {
		if p != nil && p.kind == questionAsk {
			held = append(held, p.requestID)
		}
	}
	return func() tea.Msg {
		requests, err := qb.QuestionsList(context.Background())
		return questionsLoadedMsg{held: held, requests: requests, err: err}
	}
}

func (m *chatModel) applyQuestions(msg questionsLoadedMsg) {
	if msg.err != nil {
		m.notifyError(fmt.Sprintf("could not load pending questions: %v", msg.err))
		m.updateViewport()
		return
	}
	for _, id := range msg.held {
		if !slices.ContainsFunc(msg.requests, func(r backend.QuestionRequest) bool { return r.ID == id }) {
			m.closeQuestion(id, "question no longer pending")
		}
	}
	for _, r := range msg.requests {
		m.addQuestion(r)
	}
	m.applyLayout()
	m.updateViewport()
}

// handleQuestionEvent applies a requested or resolved event.
func (m *chatModel) handleQuestionEvent(ev backend.QuestionEvent) {
	id := ev.Request.ID
	if ev.Requested {
		m.addQuestion(ev.Request)
		m.applyLayout()
		m.updateViewport()
		return
	}
	note := "question withdrawn"
	switch ev.Status {
	case backend.QuestionAnswered:
		note = "question answered elsewhere"
	case backend.QuestionCancelled:
		note = "question skipped elsewhere or withdrawn"
	case backend.QuestionExpired:
		note = "question expired before it was answered"
	}
	// The event for this chat's own answer needs no note.
	if m.resolving[id] {
		note = ""
	}
	m.closedQuestions.add(id)
	m.closeQuestion(id, note)
}

// addQuestion files a pending question request.
func (m *chatModel) addQuestion(r backend.QuestionRequest) {
	qb, ok := m.backend.(backend.QuestionBackend)
	if !ok || m.transcript || m.resolving[r.ID] || m.closedQuestions.contains(r.ID) || m.findQuestion(r.ID) != nil {
		return
	}
	form := newQuestionForm(r.Questions,
		func(ctx context.Context, answers map[string][]string) error {
			return qb.QuestionAnswer(ctx, r.ID, answers)
		},
		func(ctx context.Context) error { return qb.QuestionSkip(ctx, r.ID) })
	p := &pendingAsk{kind: questionAsk, sessionKey: r.SessionKey, requestID: r.ID, form: form}
	m.fileAsk(p)
}

// fileAsk queues p if this session can answer it and announces it if not.
func (m *chatModel) fileAsk(p *pendingAsk) {
	if eventBelongsToSession(p.sessionKey, m.sessionKey, m.agentID) {
		m.enqueueAsk(p)
	} else {
		m.otherAsks = append(m.otherAsks, p)
	}
}

func (m *chatModel) findQuestion(id string) *pendingAsk {
	for _, p := range slices.Concat([]*pendingAsk{m.ask}, m.askQueue, m.otherAsks) {
		if p != nil && p.kind == questionAsk && p.requestID == id {
			return p
		}
	}
	return nil
}

// closeQuestion drops a question without answering it. If it was on screen,
// note records why it went.
func (m *chatModel) closeQuestion(id, note string) {
	match := func(p *pendingAsk) bool { return p.kind == questionAsk && p.requestID == id }
	m.otherAsks = slices.DeleteFunc(m.otherAsks, match)
	if shown := m.removeAsks(match); shown != nil && note != "" {
		m.insertNote(chatMessage{role: "system", content: note + ": " + shown.form.title(0)})
	}
	m.applyLayout()
	m.updateViewport()
}

// formBlocked says why the form on screen does not have the keyboard, or ""
// when it does. As with other asks, a typed draft keeps it.
func (m *chatModel) formBlocked() string {
	switch {
	case m.pendingConfirm != nil || m.pendingNavConfirm != nil:
		return "answer the (y/n) prompt first"
	case strings.TrimSpace(m.textarea.Value()) != "":
		return "send or clear the draft to answer"
	}
	return ""
}

// formHasKeys reports whether the form on screen takes the keyboard.
func (m *chatModel) formHasKeys() bool {
	return m.ask != nil && m.ask.form != nil && m.formBlocked() == ""
}

// formTyping reports whether keys and pastes go to the form's input field.
func (m *chatModel) formTyping() bool {
	return m.formHasKeys() && m.ask.form.typing
}

// extendSecretHold restarts the hold on a secret that has just swallowed input,
// so what is still being typed for the composer never reaches the field.
func (m *chatModel) extendSecretHold() {
	if m.ask.form.question().Secret {
		m.ask.holdUntil = time.Now().Add(askKeyHold)
	}
}

// handleFormKey routes a keystroke to the form on screen.
func (m *chatModel) handleFormKey(msg tea.KeyPressMsg) (bool, tea.Cmd) {
	if !m.formHasKeys() {
		return false, nil
	}
	form := m.ask.form
	if key := msg.String(); time.Now().Before(m.ask.holdUntil) {
		if form.typing && key != "ctrl+c" || !form.typing && form.isFormKey(key) {
			m.extendSecretHold()
			return true, nil
		}
	}
	consumed, outcome, cmd := form.handleKey(msg)
	switch outcome {
	case formSubmit:
		return true, m.sendForm(false)
	case formSkip:
		return true, m.sendForm(true)
	}
	if consumed {
		m.spillAsk()
		m.applyLayout()
		m.updateViewport()
	}
	return consumed, cmd
}

// handleFormPaste takes a paste meant for the form. With a draft in the
// composer it is the draft's.
func (m *chatModel) handleFormPaste(content string) bool {
	if m.ask == nil || m.ask.form == nil || strings.TrimSpace(m.textarea.Value()) != "" {
		return false
	}
	if !m.formTyping() {
		// Behind a (y/n) prompt a secret still keeps pastes from the composer.
		return m.ask.form.question().Secret
	}
	if time.Now().Before(m.ask.holdUntil) {
		m.extendSecretHold()
		return true
	}
	m.ask.form.paste(content)
	m.applyLayout()
	m.updateViewport()
	return true
}

// sendForm submits or skips the form on screen.
func (m *chatModel) sendForm(skip bool) tea.Cmd {
	p := m.ask
	form := p.form
	if m.resolving == nil {
		m.resolving = map[string]bool{}
	}
	m.resolving[p.requestID] = true
	m.ask = nil
	note := "skipped: " + form.title(0)
	if !skip {
		note = "answered: " + form.summary()
	}
	m.insertNote(chatMessage{role: "system", content: note})
	m.showNextAsk()
	m.applyLayout()
	m.updateViewport()

	answers := form.answers()
	return func() tea.Msg {
		var err error
		if skip {
			err = form.skip(context.Background())
		} else {
			err = form.submit(context.Background(), answers)
		}
		return formSentMsg{ask: p, err: form.scrub(err)}
	}
}

func (m *chatModel) applyFormSent(msg formSentMsg) {
	id := msg.ask.requestID
	delete(m.resolving, id)
	switch {
	case msg.err == nil:
		m.closedQuestions.add(id)
		return
	case errors.Is(msg.err, backend.ErrQuestionGone):
		m.closedQuestions.add(id)
		m.insertNote(chatMessage{role: "system", errMsg: fmt.Sprintf(
			"your answer was not applied: the question had already been answered or had expired (%s)",
			msg.ask.form.title(0))})
	default:
		m.insertNote(chatMessage{role: "system", errMsg: fmt.Sprintf("could not answer the question: %v", msg.err)})
		if !m.closedQuestions.contains(id) && m.findQuestion(id) == nil && !m.holdsAsk(msg.ask) {
			msg.ask.form.forgetSecrets()
			if eventBelongsToSession(msg.ask.sessionKey, m.sessionKey, m.agentID) {
				m.requeueAsk(msg.ask)
			} else {
				m.otherAsks = append(m.otherAsks, msg.ask)
			}
		}
	}
	m.applyLayout()
	m.updateViewport()
}
