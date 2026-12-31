package hermes

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/lucinate-ai/lucinate/internal/backend"
)

func commandTestBackend(t *testing.T) (*fakeGateway, *Backend, string) {
	t.Helper()
	g := newFakeGateway(t, "tok")
	g.on("session.create", func(id uint64, _ json.RawMessage) {
		g.respond(id, map[string]any{"session_id": "live1", "stored_session_id": "stored1"})
	})
	b := newTestBackend(t, g, "tok")
	connectBackend(t, b)
	key, err := b.CreateSession(context.Background(), syntheticAgentID, "")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	return g, b, key
}

func (g *fakeGateway) fail(id uint64, code int, message string, data any) {
	g.write(map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": code, "message": message, "data": data}})
}

func callParams(t *testing.T, g *fakeGateway, method string) map[string]string {
	t.Helper()
	var params map[string]string
	if err := json.Unmarshal(g.waitCall(method).Params, &params); err != nil {
		t.Fatalf("decode %s params: %v", method, err)
	}
	return params
}

func TestCommandsReadsCatalogue(t *testing.T) {
	g, b, key := commandTestBackend(t)
	g.on("commands.catalog", func(id uint64, _ json.RawMessage) {
		g.respond(id, map[string]any{
			"pairs": [][]string{
				{"/background", "Run in the background"},
				{"/browser", "Client-side browser"},
				{"/logs", "Show logs"},
				{"/permission", "Show or set this session's permission mode"},
				{"/review-pr", "A skill"},
			},
			"canon": map[string]string{
				"/background": "/background", "/bg": "/background", "/btw": "/background",
				"/permission": "/permission",
			},
			"commands": map[string]any{
				"/background": map[string]any{"slash_exec": true},
				"/browser":    map[string]any{"slash_exec": false},
				"/permission": map[string]any{"argument_mode": "mixed"},
			},
			"categories": []map[string]any{{"name": "TUI", "pairs": [][]string{{"/logs", "Show logs"}}}},
		})
	})

	got, err := b.Commands(context.Background(), syntheticAgentID, key)
	if err != nil {
		t.Fatalf("Commands: %v", err)
	}
	want := []backend.Command{
		{Name: "/background", Aliases: []string{"/bg", "/btw"}, Description: "Run in the background"},
		{Name: "/permission", Description: "Show or set this session's permission mode"},
		{Name: "/review-pr", Description: "A skill"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("commands = %#v, want %#v", got, want)
	}
	if params := callParams(t, g, "commands.catalog"); params["session_id"] != "live1" {
		t.Errorf("params = %v", params)
	}
}

func TestRunCommandReplies(t *testing.T) {
	tests := []struct {
		name  string
		reply map[string]any
		want  backend.CommandResult
	}{
		{"output", map[string]any{"output": "Permission mode: read-only."}, backend.CommandResult{Output: "Permission mode: read-only."}},
		{"plugin directive", map[string]any{"type": "exec", "output": "done"}, backend.CommandResult{Output: "done"}},
		{"ansi and warning", map[string]any{"output": "\x1b[1mbold\x1b[0m", "warning": "careful"}, backend.CommandResult{Output: "bold", Notice: "careful"}},
		{"skill", map[string]any{"type": "skill", "message": "expanded", "notice": "loading"}, backend.CommandResult{Prompt: "expanded", Notice: "loading"}},
		{"send", map[string]any{"type": "send", "message": "queued prompt"}, backend.CommandResult{Prompt: "queued prompt"}},
		{"prefill", map[string]any{"type": "prefill", "message": "edit me"}, backend.CommandResult{Prefill: "edit me"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, b, key := commandTestBackend(t)
			g.on("slash.exec", func(id uint64, _ json.RawMessage) { g.respond(id, tt.reply) })
			got, err := b.RunCommand(context.Background(), key, "/Permission s /Some/Dir", "run-1")
			if err != nil {
				t.Fatalf("RunCommand: %v", err)
			}
			if !reflect.DeepEqual(*got, tt.want) {
				t.Errorf("result = %#v, want %#v", *got, tt.want)
			}
			params := callParams(t, g, "slash.exec")
			if params["command"] != "/Permission s /Some/Dir" || params["session_id"] != "live1" {
				t.Errorf("params = %v", params)
			}
		})
	}
}

func TestRunCommandFallsBackToDispatchForSkills(t *testing.T) {
	g, b, key := commandTestBackend(t)
	g.on("slash.exec", func(id uint64, _ json.RawMessage) {
		g.fail(id, 4018, "skill command: use command.dispatch for /review-pr", nil)
	})
	g.on("command.dispatch", func(id uint64, _ json.RawMessage) {
		g.respond(id, map[string]any{"type": "skill", "message": "expanded"})
	})

	got, err := b.RunCommand(context.Background(), key, "/review-pr  Fix The Bug", "run-1")
	if err != nil {
		t.Fatalf("RunCommand: %v", err)
	}
	if got.Prompt != "expanded" {
		t.Errorf("result = %#v", got)
	}
	params := callParams(t, g, "command.dispatch")
	if params["name"] != "review-pr" || params["arg"] != "Fix The Bug" {
		t.Errorf("params = %v", params)
	}
}

func TestRunCommandFollowsAlias(t *testing.T) {
	g, b, key := commandTestBackend(t)
	g.on("slash.exec", func(id uint64, raw json.RawMessage) {
		if strings.Contains(string(raw), `"/pp `) {
			g.respond(id, map[string]any{"type": "alias", "target": "/permission"})
			return
		}
		g.respond(id, map[string]any{"output": "ok"})
	})

	got, err := b.RunCommand(context.Background(), key, "/pp Status", "run-1")
	if err != nil {
		t.Fatalf("RunCommand: %v", err)
	}
	if got.Output != "ok" {
		t.Errorf("result = %#v", got)
	}
	callParams(t, g, "slash.exec")
	if params := callParams(t, g, "slash.exec"); params["command"] != "/permission Status" {
		t.Errorf("params = %v", params)
	}
}

func TestRunCommandRefusalShowsDetail(t *testing.T) {
	g, b, key := commandTestBackend(t)
	g.on("slash.exec", func(id uint64, _ json.RawMessage) {
		g.fail(id, 4001, "unsupported_command", map[string]any{"reason": "unsupported_command", "detail": "Run it in a terminal."})
	})

	_, err := b.RunCommand(context.Background(), key, "/backup", "run-1")
	if err == nil || !strings.Contains(err.Error(), "unsupported_command") || !strings.Contains(err.Error(), "Run it in a terminal.") {
		t.Errorf("error = %v", err)
	}
}
