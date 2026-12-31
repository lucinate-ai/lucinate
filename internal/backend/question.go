package backend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/a3tai/openclaw-go/protocol"
)

// Question is one question put to the user. It is not tied to a backend.
type Question struct {
	ID          string
	Header      string
	Text        string
	Options     []QuestionOption
	MultiSelect bool
	// Custom reports that an answer outside Options may be typed. A question
	// with no options is always answered by typing.
	Custom bool
	// Secret answers are typed masked and kept out of everything local.
	Secret bool
	// Optional questions may be answered with nothing.
	Optional bool
	// Note is shown with the question, or "".
	Note string
}

// QuestionOption is one of the answers a Question offers.
type QuestionOption struct {
	Label       string
	Description string
	// Value is what is sent back for this option, when not the label.
	Value string
}

// Answer is what choosing the option sends.
func (o QuestionOption) Answer() string {
	if o.Value != "" {
		return o.Value
	}
	return o.Label
}

// QuestionRequest is a set of questions answered together.
type QuestionRequest struct {
	ID         string
	SessionKey string // "" when the request belongs to no session
	Questions  []Question
}

// QuestionBackend lets the user answer the questions the gateway is blocked
// on. Like approvals they outlive the connection: they are listed on demand
// and answered by ID.
type QuestionBackend interface {
	QuestionsList(ctx context.Context) ([]QuestionRequest, error)
	// QuestionAnswer sends the chosen values of every question, keyed by
	// question ID.
	QuestionAnswer(ctx context.Context, id string, answers map[string][]string) error
	// QuestionSkip declines the whole request.
	QuestionSkip(ctx context.Context, id string) error
}

// ErrQuestionGone reports that the request is no longer pending, so what was
// sent was not applied.
var ErrQuestionGone = errors.New("question no longer pending")

// How a question request ended.
const (
	QuestionAnswered  = "answered"
	QuestionCancelled = "cancelled"
	QuestionExpired   = "expired"
)

// QuestionEvent is a decoded question lifecycle event.
type QuestionEvent struct {
	// Requested is true for a new request, in which case Request is fully
	// populated. Otherwise only Request.ID is set.
	Requested bool
	Request   QuestionRequest
	// Status is how an ended request ended.
	Status string
}

type gatewayQuestionRecord struct {
	ID         string `json:"id"`
	SessionKey string `json:"sessionKey"`
	Questions  []struct {
		QuestionID string `json:"questionId"`
		Header     string `json:"header"`
		Question   string `json:"question"`
		Options    []struct {
			Label       string `json:"label"`
			Description string `json:"description"`
			Value       string `json:"value"`
		} `json:"options"`
		MultiSelect bool `json:"multiSelect"`
		IsOther     bool `json:"isOther"`
		IsSecret    bool `json:"isSecret"`
		AllowEmpty  bool `json:"allowEmpty"`
		SecretStore *struct {
			Name         string   `json:"name"`
			AllowedHosts []string `json:"allowedHosts"`
			Reason       string   `json:"reason"`
		} `json:"secretStore"`
		SecretStoreExisting *struct{} `json:"secretStoreExisting"`
	} `json:"questions"`
}

// DecodeQuestionRequest reads a gateway question record.
func DecodeQuestionRequest(raw json.RawMessage) (QuestionRequest, error) {
	var rec gatewayQuestionRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		return QuestionRequest{}, fmt.Errorf("question record: %w", err)
	}
	if rec.ID == "" || len(rec.Questions) == 0 {
		return QuestionRequest{}, errors.New("question record: no id or no questions")
	}
	req := QuestionRequest{ID: rec.ID, SessionKey: rec.SessionKey}
	for _, q := range rec.Questions {
		out := Question{
			ID:          q.QuestionID,
			Header:      q.Header,
			Text:        q.Question,
			MultiSelect: q.MultiSelect,
			Custom:      q.IsOther || len(q.Options) == 0,
			Secret:      q.IsSecret,
			Optional:    q.AllowEmpty,
		}
		for _, o := range q.Options {
			out.Options = append(out.Options, QuestionOption{Label: o.Label, Description: o.Description, Value: o.Value})
		}
		if s := q.SecretStore; s != nil {
			note := []string{"Saved to the gateway secret store as " + s.Name}
			if q.SecretStoreExisting != nil {
				note[0] += ", replacing the current value"
			}
			if len(s.AllowedHosts) > 0 {
				note = append(note, "Allowed hosts: "+strings.Join(s.AllowedHosts, ", "))
			}
			if s.Reason != "" {
				note = append(note, "Reason: "+s.Reason)
			}
			out.Note = strings.Join(note, "\n")
		}
		req.Questions = append(req.Questions, out)
	}
	return req, nil
}

// DecodeQuestionEvent reads question.requested and question.resolved; ok is
// false for any other event and for one that cannot be read.
func DecodeQuestionEvent(ev protocol.Event) (QuestionEvent, bool) {
	switch ev.EventName {
	case "question.requested":
		req, err := DecodeQuestionRequest(ev.Payload)
		if err != nil {
			return QuestionEvent{}, false
		}
		return QuestionEvent{Requested: true, Request: req}, true
	case "question.resolved":
		var end struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		}
		if json.Unmarshal(ev.Payload, &end) != nil || end.ID == "" {
			return QuestionEvent{}, false
		}
		return QuestionEvent{Request: QuestionRequest{ID: end.ID}, Status: end.Status}, true
	}
	return QuestionEvent{}, false
}
