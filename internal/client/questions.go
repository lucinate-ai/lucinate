package client

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/a3tai/openclaw-go/protocol"
)

// canAnswerQuestions is false only when the granted scope set is known and
// includes nothing that reaches the question methods. Without
// operator.questions or admin the gateway narrows them to this user's own
// runs.
func canAnswerQuestions(scopes []string) bool {
	return len(scopes) == 0 || slices.ContainsFunc(scopes, func(s string) bool {
		return s == "operator.questions" || s == "operator.sessions.write" ||
			s == string(protocol.ScopeOperatorWrite) || s == string(protocol.ScopeOperatorAdmin)
	})
}

// QuestionList returns the raw pending question records; none from a
// gateway that has no questions.
func (c *Client) QuestionList(ctx context.Context) ([]json.RawMessage, error) {
	if !canAnswerQuestions(c.grantedScopes()) {
		return nil, nil
	}
	payload, err := c.call(ctx, "question.list", struct{}{})
	if err != nil {
		if strings.Contains(err.Error(), "unknown method") {
			return nil, nil
		}
		return nil, err
	}
	var result struct {
		Questions []json.RawMessage `json:"questions"`
	}
	if err := json.Unmarshal(payload, &result); err != nil {
		return nil, fmt.Errorf("question.list: %w", err)
	}
	return result.Questions, nil
}

// QuestionResolve answers a pending question request.
func (c *Client) QuestionResolve(ctx context.Context, id string, answers map[string][]string) error {
	_, err := c.call(ctx, "question.resolve", map[string]any{
		"id":      id,
		"answers": map[string]any{"answers": answers},
	})
	return err
}

// QuestionCancel declines a pending question request.
func (c *Client) QuestionCancel(ctx context.Context, id string) error {
	_, err := c.call(ctx, "question.resolve", map[string]any{"id": id, "cancel": true})
	return err
}

// IsQuestionGone reports the gateway refusals that mean a question request
// is no longer pending.
func IsQuestionGone(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "question '") &&
		(strings.Contains(msg, "was not found") || strings.Contains(msg, "' is already ")) ||
		strings.Contains(msg, "The question ended or changed")
}
