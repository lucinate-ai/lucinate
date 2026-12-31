package backend

import (
	"encoding/json"
	"testing"

	"github.com/a3tai/openclaw-go/protocol"
)

func TestDecodeQuestionRequest(t *testing.T) {
	req, err := DecodeQuestionRequest(json.RawMessage(`{
		"id": "q1", "sessionKey": "agent:main:main", "createdAtMs": 1, "expiresAtMs": 2, "status": "pending",
		"questions": [
			{"questionId": "target", "header": "Target", "question": "Where?", "isOther": true,
			 "multiSelect": true,
			 "options": [{"label": "Staging", "description": "safe", "value": "stg"}, {"label": "Production"}]},
			{"questionId": "required_action", "header": "Manual step", "question": "Sign in", "isOther": false,
			 "options": [{"label": "Ready to recheck"}, {"label": "Stop this task"}]},
			{"questionId": "key", "header": "Key", "question": "Key?", "options": [], "isSecret": true,
			 "secretStore": {"name": "SERVICE_KEY", "kind": "secret", "allowedHosts": ["a.example"], "reason": "deploys"},
			 "secretStoreExisting": {"updatedAtMs": 1}}
		]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if req.ID != "q1" || req.SessionKey != "agent:main:main" || len(req.Questions) != 3 {
		t.Fatalf("request = %+v", req)
	}
	target, action, key := req.Questions[0], req.Questions[1], req.Questions[2]
	if !target.MultiSelect || !target.Custom || target.Options[0].Answer() != "stg" || target.Options[1].Answer() != "Production" {
		t.Errorf("target = %+v", target)
	}
	if action.Custom {
		t.Error("a required action takes no custom answer")
	}
	want := "Saved to the gateway secret store as SERVICE_KEY, replacing the current value\nAllowed hosts: a.example\nReason: deploys"
	if !key.Secret || !key.Custom || key.Note != want {
		t.Errorf("key = %+v", key)
	}
}

func TestDecodeQuestionEvent(t *testing.T) {
	event := func(name, payload string) (QuestionEvent, bool) {
		return DecodeQuestionEvent(protocol.Event{EventName: protocol.EventName(name), Payload: json.RawMessage(payload)})
	}
	got, ok := event("question.resolved", `{"id":"q1","status":"expired"}`)
	if !ok || got.Requested || got.Request.ID != "q1" || got.Status != QuestionExpired {
		t.Errorf("resolved = %+v, %v", got, ok)
	}
	for _, bad := range [][2]string{
		{"question.requested", `{"id":"q1","questions":[]}`},
		{"question.resolved", `{}`},
		{"exec.approval.requested", `{"id":"q1"}`},
	} {
		if _, ok := event(bad[0], bad[1]); ok {
			t.Errorf("%s %s decoded", bad[0], bad[1])
		}
	}
}
