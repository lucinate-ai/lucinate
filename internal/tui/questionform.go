package tui

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/lucinate-ai/lucinate/internal/backend"
)

// questionForm collects the answers to a set of questions in the ask panel.
// It knows nothing about who asked: answers, keyed by question ID, go to
// submit and a refusal goes to skip.
type questionForm struct {
	questions []backend.Question
	submit    func(context.Context, map[string][]string) error
	skip      func(context.Context) error

	at     int            // question on screen
	cursor int            // highlighted option row
	picked []map[int]bool // chosen options, per question
	typed  []string       // typed answer, per question
	typing bool           // the input field has the keys
	input  textinput.Model
	hint   string // why the last key did nothing
}

type formOutcome int

const (
	formOpen formOutcome = iota
	formSubmit
	formSkip
)

// formPasteMsg carries a clipboard read back to the form that asked for it,
// so that it can never land in the composer.
type formPasteMsg struct {
	form *questionForm
	msg  tea.Msg
}

const hintOneLine = "only a single line can be entered here"

func newQuestionForm(questions []backend.Question, submit func(context.Context, map[string][]string) error, skip func(context.Context) error) *questionForm {
	f := &questionForm{
		questions: questions,
		submit:    submit,
		skip:      skip,
		picked:    make([]map[int]bool, len(questions)),
		typed:     make([]string, len(questions)),
	}
	for i := range f.picked {
		f.picked[i] = map[int]bool{}
	}
	f.show(0)
	return f
}

func (f *questionForm) question() backend.Question { return f.questions[f.at] }

// otherRow is the index of the row that opens the input field, or -1.
func (f *questionForm) otherRow() int {
	q := f.question()
	if q.Custom && len(q.Options) > 0 {
		return len(q.Options)
	}
	return -1
}

func (f *questionForm) rows() int {
	if f.otherRow() >= 0 {
		return len(f.question().Options) + 1
	}
	return len(f.question().Options)
}

// show moves to question i, with the cursor on what was chosen before.
func (f *questionForm) show(i int) {
	f.at, f.cursor, f.hint, f.typing = i, 0, "", false
	if len(f.question().Options) == 0 {
		f.startTyping()
		return
	}
	for j := range f.question().Options {
		if f.picked[i][j] {
			f.cursor = j
			return
		}
	}
	if f.typed[i] != "" && f.otherRow() >= 0 {
		f.cursor = f.otherRow()
	}
}

func (f *questionForm) startTyping() {
	in := textinput.New()
	in.Prompt = "› "
	styles := in.Styles()
	styles.Cursor.Blink = false
	in.SetStyles(styles)
	if f.question().Secret {
		in.EchoMode = textinput.EchoPassword
	}
	in.Focus()
	in.SetValue(f.typed[f.at])
	f.input, f.typing = in, true
}

// isFormKey reports the keys the option list answers to.
func (f *questionForm) isFormKey(key string) bool {
	switch key {
	case "up", "down", "left", "shift+tab", "esc", "enter", "space":
		return true
	}
	return len(key) == 1 && key[0] >= '1' && key[0] <= '9' && int(key[0]-'1') < f.rows()
}

// handleKey applies a key. consumed is false for a key that is not the
// form's, which the chat then handles as usual.
func (f *questionForm) handleKey(msg tea.KeyPressMsg) (consumed bool, outcome formOutcome, cmd tea.Cmd) {
	key := msg.String()
	if f.typing {
		return f.handleTypingKey(msg)
	}
	if !f.isFormKey(key) {
		return false, formOpen, nil
	}
	f.hint = ""
	multi := f.question().MultiSelect
	switch key {
	case "up":
		f.cursor = max(0, f.cursor-1)
	case "down":
		f.cursor = min(f.rows()-1, f.cursor+1)
	case "left", "shift+tab":
		if f.at > 0 {
			f.show(f.at - 1)
		}
	case "esc":
		return true, formSkip, nil
	case "enter":
		switch {
		case f.cursor == f.otherRow() && (!multi || f.typed[f.at] == ""):
			f.startTyping()
		case multi:
			return true, f.confirm(), nil
		default:
			return true, f.choose(f.cursor), nil
		}
	default:
		if key != "space" {
			f.cursor = int(key[0] - '1')
		}
		switch {
		case f.cursor == f.otherRow() && multi && f.typed[f.at] != "":
			f.typed[f.at] = ""
		case f.cursor == f.otherRow():
			f.startTyping()
		case multi:
			if f.picked[f.at][f.cursor] {
				delete(f.picked[f.at], f.cursor)
			} else {
				f.picked[f.at][f.cursor] = true
			}
		case key != "space":
			return true, f.choose(f.cursor), nil
		}
	}
	return true, formOpen, nil
}

func (f *questionForm) handleTypingKey(msg tea.KeyPressMsg) (bool, formOutcome, tea.Cmd) {
	q := f.question()
	switch msg.String() {
	case "ctrl+c", "pgup", "pgdown":
		return false, formOpen, nil
	case "esc":
		if len(q.Options) == 0 {
			return true, formSkip, nil
		}
		f.typing, f.hint = false, ""
	case "shift+tab":
		if f.at > 0 {
			f.typed[f.at] = f.input.Value()
			f.show(f.at - 1)
		}
	case "enter":
		return true, f.accept(), nil
	case "ctrl+v":
		return true, formOpen, func() tea.Msg { return formPasteMsg{form: f, msg: textinput.Paste()} }
	default:
		f.hint = ""
		var cmd tea.Cmd
		f.input, cmd = f.input.Update(msg)
		return true, formOpen, cmd
	}
	return true, formOpen, nil
}

// accept takes what is in the input field as the answer.
func (f *questionForm) accept() formOutcome {
	q := f.question()
	value := f.input.Value()
	if !q.Secret {
		value = strings.TrimSpace(value)
	}
	f.hint = ""
	switch {
	case value == "" && len(q.Options) > 0:
		f.typed[f.at], f.typing = "", false
		return formOpen
	case value == "" && !q.Optional:
		f.hint = "type an answer first"
		return formOpen
	}
	f.typed[f.at] = value
	if len(q.Options) > 0 {
		if q.MultiSelect {
			f.typing = false
			return formOpen
		}
		clear(f.picked[f.at])
	}
	return f.advance()
}

func (f *questionForm) choose(i int) formOutcome {
	clear(f.picked[f.at])
	f.picked[f.at][i] = true
	f.typed[f.at] = ""
	return f.advance()
}

func (f *questionForm) confirm() formOutcome {
	if len(f.picked[f.at]) == 0 && f.typed[f.at] == "" && !f.question().Optional {
		f.hint = "choose at least one"
		return formOpen
	}
	return f.advance()
}

func (f *questionForm) advance() formOutcome {
	if f.at+1 < len(f.questions) {
		f.show(f.at + 1)
		return formOpen
	}
	return formSubmit
}

// paste puts pasted text in the input field. A secret is never flattened to
// fit: one of several lines is refused.
func (f *questionForm) paste(content string) {
	content = strings.TrimRight(content, "\r\n")
	if f.question().Secret && strings.ContainsAny(content, "\r\n") {
		f.hint = hintOneLine
		return
	}
	f.hint = ""
	f.input, _ = f.input.Update(tea.PasteMsg{Content: content})
}

// pasteRead applies the result of a clipboard read.
func (f *questionForm) pasteRead(msg tea.Msg) {
	if v := reflect.ValueOf(msg); v.Kind() == reflect.String {
		f.paste(v.String())
	}
}

// answers are the chosen values of every question, keyed by question ID.
func (f *questionForm) answers() map[string][]string {
	out := make(map[string][]string, len(f.questions))
	for i, q := range f.questions {
		values := []string{}
		for j, o := range q.Options {
			if f.picked[i][j] {
				values = append(values, o.Answer())
			}
		}
		if f.typed[i] != "" {
			values = append(values, f.typed[i])
		}
		out[q.ID] = values
	}
	return out
}

// scrub removes typed secrets from an error before it is shown or logged.
func (f *questionForm) scrub(err error) error {
	if err == nil || errors.Is(err, backend.ErrQuestionGone) {
		return err
	}
	text := err.Error()
	for i, q := range f.questions {
		if q.Secret && f.typed[i] != "" {
			text = strings.ReplaceAll(text, f.typed[i], "(hidden)")
		}
	}
	return errors.New(text)
}

// forgetSecrets drops typed secrets and returns to the question the form was
// submitted from, ready to be answered again.
func (f *questionForm) forgetSecrets() {
	for i, q := range f.questions {
		if q.Secret {
			f.typed[i] = ""
		}
	}
	f.show(f.at)
}

// title names one question in a transcript line.
func (f *questionForm) title(i int) string {
	q := f.questions[i]
	text := q.Header
	if text == "" {
		text = q.Text
	}
	return truncateForArgs(visibleText(text))
}

// summary records the answers in one transcript line, secrets withheld.
func (f *questionForm) summary() string {
	parts := make([]string, len(f.questions))
	for i, q := range f.questions {
		var values []string
		for j, o := range q.Options {
			if f.picked[i][j] {
				values = append(values, o.Label)
			}
		}
		if f.typed[i] != "" {
			values = append(values, f.typed[i])
		}
		answer := "(none)"
		switch {
		case q.Secret && f.typed[i] != "":
			answer = "(hidden)"
		case len(values) > 0:
			answer = truncateForArgs(visibleText(strings.Join(values, ", ")))
		}
		parts[i] = f.title(i) + ": " + answer
	}
	return strings.Join(parts, "; ")
}

func wrapLines(text string, width int) []string {
	if width > 0 {
		text = wordWrap(text, width)
		text = ansi.Hardwrap(text, width, true)
	}
	return strings.Split(text, "\n")
}

// blocks are the paragraphs of the question on screen, wrapped and not yet
// clipped.
func (f *questionForm) blocks(asker string, width int) [][]string {
	q := f.question()
	head := asker + " asks"
	if n := len(f.questions); n > 1 {
		head += fmt.Sprintf(" (%d/%d)", f.at+1, n)
	}
	if q.Header != "" {
		head += " · " + visibleText(q.Header)
	}
	blocks := [][]string{wrapLines(head, width), wrapLines(visibleText(q.Text), width)}
	if q.Note != "" {
		blocks = append(blocks, wrapLines(visibleText(q.Note), width))
	}
	return blocks
}

// optionRows draws the option list in at most budget lines: descriptions are
// dropped from the rows not highlighted, then the list scrolls.
func (f *questionForm) optionRows(width, budget int) []string {
	q := f.question()
	draw := func(i int, describe bool) []string {
		marker := "  "
		if i == f.cursor {
			marker = "› "
		}
		label, description, chosen := "Other…", "", false
		if i < len(q.Options) {
			o := q.Options[i]
			label, description, chosen = visibleText(o.Label), visibleText(o.Description), f.picked[f.at][i]
		} else if typed := f.typed[f.at]; typed != "" {
			chosen = true
			if !q.Secret {
				label = "Other: " + visibleText(typed)
			}
		}
		box := ""
		if q.MultiSelect {
			box = "[ ] "
			if chosen {
				box = "[x] "
			}
		}
		text := fmt.Sprintf("%s%d) %s", box, i+1, label)
		if description != "" && describe {
			text += " — " + description
		}
		lines := wrapLines(text, max(0, width-2))
		if budget > 0 && len(lines) > budget {
			lines = append(lines[:budget-1:budget-1], "⋯")
		}
		for n := range lines {
			if n > 0 {
				marker = "  "
			}
			lines[n] = marker + lines[n]
		}
		return lines
	}

	var rows [][]string
	for _, describeAll := range []bool{true, false} {
		rows = rows[:0]
		total := 0
		for i := range f.rows() {
			rows = append(rows, draw(i, describeAll || i == f.cursor))
			total += len(rows[i])
		}
		if budget <= 0 || total <= budget {
			return slices.Concat(rows...)
		}
	}

	from, to, total := f.cursor, f.cursor+1, len(rows[f.cursor])
	for {
		switch {
		case to < len(rows) && total+len(rows[to]) <= budget-2:
			total += len(rows[to])
			to++
		case from > 0 && total+len(rows[from-1]) <= budget-2:
			from--
			total += len(rows[from])
		default:
			var lines []string
			if from > 0 {
				lines = append(lines, helpStyle.Render(fmt.Sprintf("⋯ %d more above", from)))
			}
			lines = append(lines, slices.Concat(rows[from:to]...)...)
			if to < len(rows) {
				lines = append(lines, helpStyle.Render(fmt.Sprintf("⋯ %d more below", len(rows)-to)))
			}
			return lines
		}
	}
}

// lines draws the question on screen. rows caps each paragraph (0 means no
// cap); blocked, when not empty, says why the form does not have the keys.
func (f *questionForm) lines(asker string, width, rows int, blocked string) []string {
	var lines []string
	for _, b := range f.blocks(asker, width) {
		lines = append(lines, clipBlock(b, rows)...)
	}
	if f.rows() > 0 {
		budget := 0
		if rows > 0 {
			budget = max(6, rows*2)
		}
		lines = append(lines, f.optionRows(width, budget)...)
	}
	if f.typing {
		f.input.SetWidth(max(0, width-4))
		lines = append(lines, f.input.View())
	}
	if f.hint != "" {
		lines = append(lines, errorStyle.Render(f.hint))
	}

	var keys []string
	q := f.question()
	switch {
	case blocked != "":
		keys = []string{blocked}
	case f.typing:
		if q.Secret {
			keys = []string{"input is hidden"}
		}
		escape := "esc to skip"
		if len(q.Options) > 0 {
			escape = "esc back to the options"
		}
		keys = append(keys, "enter to confirm", escape)
	case q.MultiSelect:
		keys = []string{"↑↓ move", "space toggle", "enter confirm", "esc skip"}
	default:
		keys = []string{"↑↓ move", "enter choose", "esc skip"}
	}
	if blocked == "" && f.at > 0 {
		keys = append(keys, "shift+tab previous")
	}
	return append(lines, wrapLines(helpStyle.Render(strings.Join(keys, " · ")), width)...)
}
