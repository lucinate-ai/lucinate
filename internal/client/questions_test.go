package client

import (
	"context"
	"errors"
	"testing"

	"github.com/a3tai/openclaw-go/protocol"
)

func TestQuestionListResolveAndCancel(t *testing.T) {
	g := &approvalGateway{reply: func(req protocol.Request) (any, string) {
		if req.Method == "question.list" {
			return map[string]any{"questions": []map[string]any{{"id": "q1"}}}, ""
		}
		return map[string]any{"status": "answered"}, ""
	}}
	c := g.connect(t, false)
	ctx := context.Background()

	records, err := c.QuestionList(ctx)
	if err != nil || len(records) != 1 {
		t.Fatalf("list = %s, %v", records, err)
	}
	if err := c.QuestionResolve(ctx, "q1", map[string][]string{"a": {"One", "Two"}}); err != nil {
		t.Fatal(err)
	}
	if err := c.QuestionCancel(ctx, "q1"); err != nil {
		t.Fatal(err)
	}

	g.mu.Lock()
	defer g.mu.Unlock()
	want := []string{
		`{"answers":{"answers":{"a":["One","Two"]}},"id":"q1"}`,
		`{"cancel":true,"id":"q1"}`,
	}
	for i, params := range want {
		got := g.requests[i+1]
		if got.Method != "question.resolve" || string(got.Params) != params {
			t.Errorf("request = %s %s", got.Method, got.Params)
		}
	}
}

func TestQuestionList_OlderGateway(t *testing.T) {
	g := &approvalGateway{reply: func(protocol.Request) (any, string) {
		return nil, "unknown method: question.list"
	}}
	records, err := g.connect(t, false).QuestionList(context.Background())
	if err != nil || records != nil {
		t.Fatalf("list = %s, %v", records, err)
	}
}

func TestIsQuestionGone(t *testing.T) {
	for _, msg := range []string{
		"question.resolve: INVALID_REQUEST: question 'q1' was not found",
		"question.resolve: INVALID_REQUEST: question 'q1' is already answered",
		"question.resolve: INVALID_REQUEST: question 'q1' is already expired",
		"question.resolve: UNAVAILABLE: The question ended or changed. Request a new question.",
	} {
		if !IsQuestionGone(errors.New(msg)) {
			t.Errorf("IsQuestionGone(%q) = false", msg)
		}
	}
	for _, err := range []error{nil, ErrNotConnected, errors.New("question 'a' requires an answer")} {
		if IsQuestionGone(err) {
			t.Errorf("IsQuestionGone(%v) = true", err)
		}
	}
}

func TestCanAnswerQuestions(t *testing.T) {
	for _, tc := range []struct {
		scopes []string
		want   bool
	}{
		{nil, true},
		{[]string{"operator.admin"}, true},
		{[]string{"operator.read", "operator.write"}, true},
		{[]string{"operator.questions"}, true},
		{[]string{"operator.read", "operator.approvals"}, false},
	} {
		if got := canAnswerQuestions(tc.scopes); got != tc.want {
			t.Errorf("canAnswerQuestions(%v) = %v", tc.scopes, got)
		}
	}
}
