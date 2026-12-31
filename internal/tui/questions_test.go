package tui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/lucinate-ai/lucinate/internal/backend"
	"github.com/lucinate-ai/lucinate/internal/client"
)

type questionBackend struct {
	*approvalBackend
	listed   []backend.QuestionRequest
	answered []map[string][]string
	skipped  []string
	sendErr  error
}

func (b *questionBackend) QuestionsList(context.Context) ([]backend.QuestionRequest, error) {
	return b.listed, nil
}

func (b *questionBackend) QuestionAnswer(_ context.Context, _ string, answers map[string][]string) error {
	b.answered = append(b.answered, answers)
	return b.sendErr
}

func (b *questionBackend) QuestionSkip(_ context.Context, id string) error {
	b.skipped = append(b.skipped, id)
	return b.sendErr
}

func newQuestionChat(t *testing.T) (chatModel, *questionBackend) {
	t.Helper()
	b := &questionBackend{approvalBackend: newApprovalBackend()}
	m := newAskTestModel(t, b)
	m.setSize(80, 40)
	return m, b
}

// questionRequested builds a question.requested event.
func questionRequested(id string, questions ...map[string]any) GatewayEventMsg {
	return approvalEvent("question.requested", map[string]any{
		"id": id, "sessionKey": "live1", "questions": questions, "status": "pending",
	})
}

func questionResolved(id, status string) GatewayEventMsg {
	return approvalEvent("question.resolved", map[string]any{"id": id, "status": status})
}

func choiceQuestion(id string, multi bool, labels ...string) map[string]any {
	var options []map[string]any
	for _, label := range labels {
		options = append(options, map[string]any{"label": label, "description": "about " + label})
	}
	return map[string]any{
		"questionId": id, "header": "H " + id, "question": "Which " + id + "?",
		"options": options, "multiSelect": multi, "isOther": true,
	}
}

func secretQuestion() map[string]any {
	return map[string]any{
		"questionId": "key", "header": "API key", "question": "Enter the key", "options": []any{},
		"isSecret":    true,
		"secretStore": map[string]any{"name": "SERVICE_KEY", "kind": "secret", "allowedHosts": []string{"api.example.com"}},
	}
}

// press sends keys once any hold-off has lapsed, returning the last command.
func press(m chatModel, keys ...tea.KeyPressMsg) (chatModel, tea.Cmd) {
	var cmd tea.Cmd
	for _, key := range keys {
		if m.ask != nil {
			m.ask.holdUntil = time.Time{}
		}
		m, cmd = m.Update(key)
	}
	return m, cmd
}

func keyOf(code rune) tea.KeyPressMsg {
	if code == tea.KeySpace {
		return tea.KeyPressMsg{Code: code, Text: " "}
	}
	if code < 0x80 && code >= 0x20 {
		return tea.KeyPressMsg{Code: code, Text: string(code)}
	}
	return tea.KeyPressMsg{Code: code}
}

func typeText(text string) []tea.KeyPressMsg {
	var keys []tea.KeyPressMsg
	for _, r := range text {
		keys = append(keys, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return keys
}

// finish runs the command that submits or skips, and applies its result.
func finish(t *testing.T, m chatModel, cmd tea.Cmd) chatModel {
	t.Helper()
	if cmd == nil {
		t.Fatal("nothing was sent")
	}
	return send(m, cmd())
}

func TestQuestions_SeveralAreAnsweredTogether(t *testing.T) {
	m, b := newQuestionChat(t)
	m = send(m, questionRequested("q1",
		choiceQuestion("target", false, "Staging", "Production"),
		choiceQuestion("checks", true, "Unit", "Lint", "Vet"),
	))

	panel := panelText(m)
	for _, want := range []string{"(1/2)", "H target", "Which target?", "Staging — about Staging", "Other…", "esc skip"} {
		if !strings.Contains(panel, want) {
			t.Errorf("panel lacks %q:\n%s", want, panel)
		}
	}

	m, cmd := press(m, keyOf(tea.KeyDown), keyOf(tea.KeyEnter))
	if cmd != nil || len(b.answered) != 0 {
		t.Fatal("sent before every question was answered")
	}
	if !strings.Contains(panelText(m), "(2/2)") {
		t.Fatalf("second question not shown:\n%s", panelText(m))
	}

	// Tick two options, add a custom one, then confirm.
	m, _ = press(m, keyOf('1'), keyOf(tea.KeyDown), keyOf(tea.KeyDown), keyOf(tea.KeySpace), keyOf('4'))
	m, _ = press(m, typeText("race")...)
	m, _ = press(m, keyOf(tea.KeyEnter))
	if !strings.Contains(panelText(m), "[x] 4) Other: race") {
		t.Fatalf("custom choice not ticked:\n%s", panelText(m))
	}
	m, _ = press(m, keyOf(tea.KeyUp))
	m, cmd = press(m, keyOf(tea.KeyEnter))
	m = finish(t, m, cmd)

	want := map[string][]string{"target": {"Production"}, "checks": {"Unit", "Vet", "race"}}
	if len(b.answered) != 1 || !reflect.DeepEqual(b.answered[0], want) {
		t.Fatalf("answers = %v", b.answered)
	}
	if m.ask != nil {
		t.Error("panel still open")
	}
	if got := transcriptText(m); !strings.Contains(got, "answered: H target: Production; H checks: Unit, Vet, race") {
		t.Errorf("transcript = %q", got)
	}
}

func TestQuestions_PreviousQuestionKeepsItsChoice(t *testing.T) {
	m, b := newQuestionChat(t)
	m = send(m, questionRequested("q1",
		choiceQuestion("a", false, "One", "Two"),
		choiceQuestion("b", false, "Three", "Four"),
	))
	m, _ = press(m, keyOf('2'), keyOf(tea.KeyLeft))
	if !strings.Contains(panelText(m), "› 2) Two") {
		t.Fatalf("previous choice not highlighted:\n%s", panelText(m))
	}
	m, cmd := press(m, keyOf(tea.KeyEnter), keyOf('1'))
	finish(t, m, cmd)
	want := map[string][]string{"a": {"Two"}, "b": {"Three"}}
	if len(b.answered) != 1 || !reflect.DeepEqual(b.answered[0], want) {
		t.Fatalf("answers = %v", b.answered)
	}
}

func TestQuestions_OtherFieldAndSkip(t *testing.T) {
	m, b := newQuestionChat(t)
	m = send(m, questionRequested("q1", choiceQuestion("target", false, "Staging", "Production")))

	m, _ = press(m, keyOf('3'))
	m, _ = press(m, typeText("qa 2")...)
	// The first esc only leaves the field.
	m, cmd := press(m, keyOf(tea.KeyEsc))
	if cmd != nil || m.ask == nil || m.ask.form.typing {
		t.Fatal("esc in the Other field did not return to the options")
	}
	if m.textarea.Value() != "" {
		t.Errorf("composer = %q", m.textarea.Value())
	}
	m, cmd = press(m, keyOf(tea.KeyEsc))
	m = finish(t, m, cmd)
	if len(b.skipped) != 1 || len(b.answered) != 0 {
		t.Fatalf("skipped = %v, answered = %v", b.skipped, b.answered)
	}
	if !strings.Contains(transcriptText(m), "skipped: H target") {
		t.Errorf("transcript = %q", transcriptText(m))
	}
}

func TestQuestions_WithoutOptionsTakesText(t *testing.T) {
	m, b := newQuestionChat(t)
	m = send(m, questionRequested("q1", map[string]any{"questionId": "name", "question": "Name?", "options": []any{}}))
	m, cmd := press(m, keyOf(tea.KeyEnter))
	if cmd != nil || !strings.Contains(panelText(m), "type an answer first") {
		t.Fatal("an empty answer was accepted")
	}
	m, _ = press(m, typeText("blue 1")...)
	m = send(m, tea.PasteMsg{Content: " green\n"})
	m, cmd = press(m, keyOf(tea.KeyEnter))
	finish(t, m, cmd)
	want := map[string][]string{"name": {"blue 1 green"}}
	if len(b.answered) != 1 || !reflect.DeepEqual(b.answered[0], want) {
		t.Fatalf("answers = %v", b.answered)
	}
}

func TestQuestions_SecretIsKeptOutOfEverything(t *testing.T) {
	const secret = "s3cr3t-Value"
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	m, b := newQuestionChat(t)
	m = send(m, questionRequested("q1", secretQuestion()))

	panel := panelText(m)
	for _, want := range []string{"Saved to the gateway secret store as SERVICE_KEY", "Allowed hosts: api.example.com", "input is hidden"} {
		if !strings.Contains(panel, want) {
			t.Errorf("panel lacks %q:\n%s", want, panel)
		}
	}

	m, _ = press(m, typeText(secret[:6])...)
	m = send(m, tea.PasteMsg{Content: secret[6:] + "\n"})
	if view := ansi.Strip(m.View()); strings.Contains(view, secret[:6]) || strings.Contains(view, secret[6:]) {
		t.Errorf("secret on screen:\n%s", view)
	}
	if !strings.Contains(panelText(m), strings.Repeat("*", len(secret))) {
		t.Errorf("no masked input:\n%s", panelText(m))
	}
	m, cmd := press(m, keyOf(tea.KeyEnter))
	m = finish(t, m, cmd)

	if len(b.answered) != 1 || !reflect.DeepEqual(b.answered[0], map[string][]string{"key": {secret}}) {
		t.Fatalf("answers = %v", b.answered)
	}
	if m.textarea.Value() != "" {
		t.Errorf("composer = %q", m.textarea.Value())
	}
	if !strings.Contains(transcriptText(m), "answered: API key: (hidden)") {
		t.Errorf("transcript = %q", transcriptText(m))
	}
	everything := transcriptText(m) + ansi.Strip(m.View()) + log.String() + fmt.Sprintf("%+v %v", m.messages, m.pendingMessages)
	for _, part := range []string{secret, secret[:6], secret[6:]} {
		if strings.Contains(everything, part) {
			t.Errorf("%q kept somewhere", part)
		}
	}
	// Typing is not logged key by key either.
	if strings.Contains(log.String(), "string=s ") {
		t.Errorf("key presses logged:\n%s", log.String())
	}
}

func TestQuestions_SecretRefusesSeveralLines(t *testing.T) {
	m, _ := newQuestionChat(t)
	m = send(m, questionRequested("q1", secretQuestion()))
	m.ask.holdUntil = time.Time{}
	m = send(m, tea.PasteMsg{Content: "line one\nline two"})
	if m.ask.form.input.Value() != "" || m.textarea.Value() != "" {
		t.Fatalf("multi-line paste kept: field %q, composer %q", m.ask.form.input.Value(), m.textarea.Value())
	}
	if !strings.Contains(panelText(m), hintOneLine) {
		t.Errorf("panel = %s", panelText(m))
	}
}

func TestQuestions_PasteNeverReachesComposerBehindASecret(t *testing.T) {
	m, _ := newQuestionChat(t)
	m = send(m, questionRequested("q1", secretQuestion()))
	m.pendingConfirm = &pendingConfirmation{}
	m = send(m, tea.PasteMsg{Content: "s3cr3t"})
	if m.textarea.Value() != "" || m.ask.form.input.Value() != "" {
		t.Fatalf("composer %q, field %q", m.textarea.Value(), m.ask.form.input.Value())
	}
	if !strings.Contains(panelText(m), "answer the (y/n) prompt first") {
		t.Errorf("panel = %q", panelText(m))
	}
}

func TestQuestions_FailedSecretIsScrubbedAndAskedAgain(t *testing.T) {
	m, b := newQuestionChat(t)
	b.sendErr = errors.New("store rejected value s3cr3t")
	m = send(m, questionRequested("q1", secretQuestion()))
	m, _ = press(m, typeText("s3cr3t")...)
	m, cmd := press(m, keyOf(tea.KeyEnter))
	m = finish(t, m, cmd)

	got := transcriptText(m)
	if strings.Contains(got, "s3cr3t") || !strings.Contains(got, "could not answer the question: store rejected value (hidden)") {
		t.Errorf("transcript = %q", got)
	}
	if m.ask == nil || m.ask.form.input.Value() != "" || m.ask.form.typed[0] != "" {
		t.Fatal("question not asked again with an empty field")
	}
}

func TestQuestions_FailedAnswerKeepsChoices(t *testing.T) {
	m, b := newQuestionChat(t)
	b.sendErr = errors.New("timeout")
	m = send(m, questionRequested("q1", choiceQuestion("target", false, "Staging", "Production")))
	m, cmd := press(m, keyOf('2'))
	m = finish(t, m, cmd)
	if m.ask == nil || !strings.Contains(panelText(m), "› 2) Production") {
		t.Fatalf("question not restored:\n%s", panelText(m))
	}
}

func TestQuestions_GoneAnswerIsReported(t *testing.T) {
	m, b := newQuestionChat(t)
	b.sendErr = fmt.Errorf("%w: question 'q1' is already answered", backend.ErrQuestionGone)
	m = send(m, questionRequested("q1", choiceQuestion("target", false, "Staging", "Production")))
	m, cmd := press(m, keyOf('1'))
	m = finish(t, m, cmd)
	if m.ask != nil || !strings.Contains(transcriptText(m), "your answer was not applied") {
		t.Errorf("ask = %v, transcript = %q", m.ask, transcriptText(m))
	}
}

func TestQuestions_EndedElsewhere(t *testing.T) {
	for status, note := range map[string]string{
		"answered":  "question answered elsewhere",
		"cancelled": "question skipped elsewhere or withdrawn",
		"expired":   "question expired before it was answered",
	} {
		m, _ := newQuestionChat(t)
		event := questionRequested("q1", choiceQuestion("target", false, "Staging", "Production"))
		m = send(m, event, questionResolved("q1", status))
		if m.ask != nil || !strings.Contains(transcriptText(m), note+": H target") {
			t.Errorf("%s: ask = %v, transcript = %q", status, m.ask, transcriptText(m))
		}
		// A late replay does not bring it back.
		if m = send(m, event); m.ask != nil {
			t.Errorf("%s: revived", status)
		}
	}
}

func TestQuestions_OwnResolutionAddsNoNote(t *testing.T) {
	m, _ := newQuestionChat(t)
	m = send(m, questionRequested("q1", choiceQuestion("target", false, "Staging", "Production")))
	m, cmd := press(m, keyOf('1'))
	m = send(m, questionResolved("q1", "answered"))
	m = finish(t, m, cmd)
	if got := transcriptText(m); strings.Contains(got, "elsewhere") {
		t.Errorf("transcript = %q", got)
	}
}

func TestQuestions_ListedOnOpenAndReconnect(t *testing.T) {
	m, b := newQuestionChat(t)
	request := func(id string) backend.QuestionRequest {
		return backend.QuestionRequest{ID: id, SessionKey: "live1", Questions: []backend.Question{{ID: "n", Text: "Name " + id + "?", Custom: true}}}
	}
	b.listed = []backend.QuestionRequest{request("q1")}
	m = send(m, m.loadQuestions()())
	if m.ask == nil || m.ask.requestID != "q1" {
		t.Fatal("pending question not shown on open")
	}

	// Answered and replaced while the connection was down.
	b.listed = []backend.QuestionRequest{request("q2")}
	m.connState = ConnStateMsg{Status: client.StatusReconnecting}
	cmd := m.applyConnState(ConnStateMsg{Status: client.StatusConnected})
	if cmd == nil {
		t.Fatal("reconnect listed nothing")
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			m = send(m, c())
		}
	} else {
		m = send(m, msg)
	}
	if m.ask == nil || m.ask.requestID != "q2" || len(m.askQueue) != 0 {
		t.Fatalf("ask = %+v, queued %d", m.ask, len(m.askQueue))
	}
	if !strings.Contains(transcriptText(m), "question no longer pending") {
		t.Errorf("transcript = %q", transcriptText(m))
	}
}

func TestQuestions_OtherSessionIsAnnounced(t *testing.T) {
	m, _ := newQuestionChat(t)
	m = send(m, approvalEvent("question.requested", map[string]any{
		"id": "q1", "sessionKey": "agent:librarian:elsewhere",
		"questions": []any{choiceQuestion("target", false, "Staging", "Production")},
	}))
	if m.ask != nil {
		t.Fatal("answerable from another session")
	}
	if got := panelText(m); !strings.Contains(got, "1 question waiting in another session") {
		t.Errorf("panel = %q", got)
	}
	m = send(m, execRequest("e1", map[string]any{"sessionKey": "agent:librarian:elsewhere"}))
	if got := panelText(m); !strings.Contains(got, "2 requests waiting in another session") {
		t.Errorf("panel = %q", got)
	}
	m = send(m, questionResolved("q1", "answered"))
	if got := panelText(m); !strings.Contains(got, "1 approval waiting") {
		t.Errorf("panel = %q", got)
	}
}

func TestQuestions_KeysHeldWhenItAppears(t *testing.T) {
	m, b := newQuestionChat(t)
	m = send(m, questionRequested("q1", choiceQuestion("target", false, "Staging", "Production")))
	for _, key := range []tea.KeyPressMsg{keyOf('1'), keyOf(tea.KeyEnter), keyOf(tea.KeyEsc)} {
		var cmd tea.Cmd
		if m, cmd = m.Update(key); cmd != nil {
			t.Fatalf("%q answered during the hold", key.String())
		}
	}
	if m.ask == nil || len(b.answered)+len(b.skipped) != 0 || m.textarea.Value() != "" {
		t.Fatal("held keys had an effect")
	}
}

func TestQuestions_DraftKeepsTheKeys(t *testing.T) {
	m, _ := newQuestionChat(t)
	m.textarea.SetValue("draft")
	m = send(m, questionRequested("q1", choiceQuestion("target", false, "Staging", "Production")))
	m, _ = press(m, keyOf('1'))
	m = send(m, tea.PasteMsg{Content: " pasted"})
	if m.ask == nil || !strings.Contains(m.textarea.Value(), "1") || !strings.Contains(m.textarea.Value(), "pasted") {
		t.Fatalf("composer = %q", m.textarea.Value())
	}
	if !strings.Contains(panelText(m), "send or clear the draft to answer") {
		t.Errorf("panel = %q", panelText(m))
	}
}

func TestQuestions_SecretLeavesADraftTheKeys(t *testing.T) {
	m, b := newQuestionChat(t)
	m.textarea.SetValue("draft")
	m = send(m, questionRequested("q1", secretQuestion()))
	m, _ = press(m, keyOf('x'))
	m = send(m, tea.PasteMsg{Content: " pasted"})

	if got := m.textarea.Value(); !strings.Contains(got, "x") || !strings.Contains(got, "pasted") {
		t.Fatalf("composer = %q", got)
	}
	if m.ask.form.input.Value() != "" || len(b.answered) != 0 {
		t.Fatalf("field = %q, answers = %v", m.ask.form.input.Value(), b.answered)
	}
	if !strings.Contains(panelText(m), "send or clear the draft to answer") {
		t.Errorf("panel = %q", panelText(m))
	}
}

func TestQuestions_EmptyingTheComposerHoldsTheSecretsKeys(t *testing.T) {
	for name, tc := range map[string]struct {
		block func(*chatModel)
		free  tea.KeyPressMsg
	}{
		"draft sent":   {func(m *chatModel) { m.textarea.SetValue("draft") }, keyOf(tea.KeyEnter)},
		"draft erased": {func(m *chatModel) { m.textarea.SetValue("d") }, tea.KeyPressMsg{Code: tea.KeyBackspace}},
		"prompt answered": {func(m *chatModel) {
			m.pendingConfirm = &pendingConfirmation{}
			m.textarea.SetValue("n")
		}, keyOf(tea.KeyEnter)},
	} {
		t.Run(name, func(t *testing.T) {
			m, b := newQuestionChat(t)
			tc.block(&m)
			m = send(m, questionRequested("q1", secretQuestion()))
			m.ask.holdUntil = time.Time{}
			m = send(m, tc.free)
			if m.textarea.Value() != "" {
				t.Fatalf("composer = %q", m.textarea.Value())
			}

			for _, msg := range []tea.Msg{keyOf('a'), tea.PasteMsg{Content: "for the draft"}, keyOf(tea.KeyEnter)} {
				// About to lapse: each swallowed input has to restart it.
				if time.Until(m.ask.holdUntil) <= 0 {
					t.Fatal("keys not held")
				}
				m.ask.holdUntil = time.Now().Add(askKeyHold / 10)
				m = send(m, msg)
				if time.Until(m.ask.holdUntil) <= askKeyHold/2 {
					t.Fatalf("hold not restarted by %v", msg)
				}
			}
			if m.ask.form.input.Value() != "" || m.textarea.Value() != "" || len(b.answered)+len(b.skipped) != 0 {
				t.Fatalf("field %q, composer %q, answers %v", m.ask.form.input.Value(), m.textarea.Value(), b.answered)
			}

			m, _ = press(m, typeText("s3cr3t")...)
			m, cmd := press(m, keyOf(tea.KeyEnter))
			finish(t, m, cmd)
			if len(b.answered) != 1 || !reflect.DeepEqual(b.answered[0], map[string][]string{"key": {"s3cr3t"}}) {
				t.Fatalf("answers = %v", b.answered)
			}
		})
	}
}

func TestQuestions_PasteIsHeldWhenASecretAppears(t *testing.T) {
	m, _ := newQuestionChat(t)
	m = send(m, questionRequested("q1", secretQuestion()), tea.PasteMsg{Content: "for the draft"})
	if m.ask.form.input.Value() != "" || m.textarea.Value() != "" {
		t.Fatalf("field %q, composer %q", m.ask.form.input.Value(), m.textarea.Value())
	}
}

func TestQuestions_QueueBehindApproval(t *testing.T) {
	m, _ := newQuestionChat(t)
	m = send(m,
		execRequest("e1", nil),
		questionRequested("q1", choiceQuestion("target", false, "Staging", "Production")),
	)
	if shownID(m) != "e1" || len(m.askQueue) != 1 {
		t.Fatalf("shown %q, queued %d", shownID(m), len(m.askQueue))
	}
	m, _ = answer(m, 'y')
	if m.ask == nil || m.ask.requestID != "q1" {
		t.Fatal("question not shown after the approval")
	}
}

func TestQuestions_LongContentStaysReadable(t *testing.T) {
	m, _ := newQuestionChat(t)
	m.setSize(60, 24)
	var labels []string
	for i := range 30 {
		labels = append(labels, fmt.Sprintf("choice-%02d", i))
	}
	question := choiceQuestion("many", false, labels...)
	question["question"] = strings.Repeat("a long line of background\n", 20) + "the actual question?"
	m = send(m, questionRequested("q1", question))

	if !strings.Contains(transcriptText(m), "Question in full:") {
		t.Error("long question not written to the transcript")
	}
	for range 20 {
		m, _ = press(m, keyOf(tea.KeyDown))
	}
	panel := panelText(m)
	for _, want := range []string{"lines hidden", "the actual question?", "› 21) choice-20", "more above", "more below"} {
		if !strings.Contains(panel, want) {
			t.Errorf("panel lacks %q:\n%s", want, panel)
		}
	}
	if rows := strings.Count(panel, "\n") + 1; rows > 24 {
		t.Errorf("panel is %d rows", rows)
	}
}

func TestQuestions_ControlCharactersAreSpelledOut(t *testing.T) {
	m, _ := newQuestionChat(t)
	question := choiceQuestion("a", false, "ok\x1b[2J", "No")
	question["question"] = "Proceed?\u202e"
	m = send(m, questionRequested("q1", question))
	panel := panelText(m)
	if !strings.Contains(panel, `ok\u{1b}[2J`) || !strings.Contains(panel, `Proceed?\u{202e}`) {
		t.Errorf("panel = %q", panel)
	}
}

func TestQuestions_RoutedToChatFromAnotherView(t *testing.T) {
	for _, msg := range []tea.Msg{
		questionRequested("q1", choiceQuestion("a", false, "One", "Two")),
		questionResolved("q1", "answered"),
		questionsLoadedMsg{},
		formSentMsg{},
		formPasteMsg{},
	} {
		if !isAskTraffic(msg) {
			t.Errorf("%T not routed", msg)
		}
	}
}

func TestQuestions_ClipboardReadGoesToItsForm(t *testing.T) {
	m, _ := newQuestionChat(t)
	m = send(m, questionRequested("q1", secretQuestion()))
	type clipboard string
	form := m.ask.form
	m = send(m, formPasteMsg{form: form, msg: clipboard("pasted")})
	if form.input.Value() != "pasted" {
		t.Errorf("field = %q", form.input.Value())
	}
	m = send(m, questionResolved("q1", "answered"), formPasteMsg{form: form, msg: clipboard("late")})
	if strings.Contains(m.textarea.Value(), "late") {
		t.Errorf("composer = %q", m.textarea.Value())
	}
}
