package backend

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/a3tai/openclaw-go/protocol"
)

func TestDecodeApproval_Decisions(t *testing.T) {
	const once, always, deny = DecisionAllowOnce, DecisionAllowAlways, DecisionDeny
	cases := []struct {
		name    string
		kind    ApprovalKind
		request string
		want    []string
	}{
		{"exec list used as is", ApprovalExec, `{"allowedDecisions":["allow-once","deny"]}`, []string{once, deny}},
		{"exec without deny gains none", ApprovalExec, `{"allowedDecisions":["allow-once"]}`, []string{once}},
		{"exec empty list allows nothing", ApprovalExec, `{"allowedDecisions":[]}`, []string{}},
		{"exec unknown values ignored", ApprovalExec, `{"allowedDecisions":["allow-forever","deny"]}`, []string{deny}},
		{"exec default", ApprovalExec, `{}`, []string{once, always, deny}},
		{"exec ask always", ApprovalExec, `{"ask":"always"}`, []string{once, deny}},
		{"exec unavailable", ApprovalExec, `{"unavailableDecisions":["allow-always"]}`, []string{once, deny}},
		{"plugin default", ApprovalPlugin, `{}`, []string{once, always, deny}},
		{"plugin always allows deny", ApprovalPlugin, `{"allowedDecisions":["allow-once"]}`, []string{once, deny}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, err := DecodeApproval(tc.kind, json.RawMessage(`{"id":"a1","request":`+tc.request+`}`))
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(a.Decisions, tc.want) {
				t.Fatalf("Decisions = %v, want %v", a.Decisions, tc.want)
			}
		})
	}
}

func TestDecodeApprovalEvent(t *testing.T) {
	ev := func(name, payload string) protocol.Event {
		return protocol.Event{EventName: protocol.EventName(name), Payload: json.RawMessage(payload)}
	}

	got, ok := DecodeApprovalEvent(ev("plugin.approval.requested", `{"id":"plugin:1","createdAtMs":1,"expiresAtMs":2,
		"request":{"title":"Send mail","description":"to bob","severity":"critical","toolName":"mail",
		"pluginId":"mailer","sessionKey":"agent:main:main","agentId":"main",
		"scope":{"kind":"payment","amount":"5","currency":"AUD","target":"shop"}}}`))
	if !ok || !got.Requested {
		t.Fatalf("event = %+v, ok=%v", got, ok)
	}
	a := got.Approval
	if a.Kind != ApprovalPlugin || a.ID != "plugin:1" || a.Title != "Send mail" || a.Severity != "critical" ||
		a.SessionKey != "agent:main:main" || a.Scope != "Pay 5 AUD to shop" || a.ExpiresAtMs != 2 {
		t.Fatalf("approval = %+v", a)
	}

	got, ok = DecodeApprovalEvent(ev("exec.approval.resolved", `{"id":"e1","decision":"deny","request":{"sessionKey":"s"}}`))
	if !ok || got.Requested || got.Decision != DecisionDeny || got.Approval.SessionKey != "s" {
		t.Fatalf("resolved = %+v, ok=%v", got, ok)
	}
	if got, ok = DecodeApprovalEvent(ev("plugin.approval.removed", `{"id":"p"}`)); !ok || got.Requested || got.Decision != "" {
		t.Fatalf("removed = %+v, ok=%v", got, ok)
	}

	for _, other := range []protocol.Event{
		ev("chat", `{"id":"x"}`),
		ev("openclaw.approval.requested", `{"id":"x"}`),
		ev("exec.approval.other", `{"id":"x"}`),
		ev("exec.approval.requested", `{}`),
		ev("exec.approval.requested", `not json`),
	} {
		if _, ok := DecodeApprovalEvent(other); ok {
			t.Errorf("%s %s decoded as an approval", other.EventName, other.Payload)
		}
	}
}
