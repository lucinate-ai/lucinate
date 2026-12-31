package hermes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"

	"github.com/lucinate-ai/lucinate/internal/backend"
	"github.com/lucinate-ai/lucinate/internal/backend/hermes/rpc"
)

// maxAliasHops bounds a chain of quick-command aliases.
const maxAliasHops = 4

// terminalOnlyCategory groups the commands Hermes's own TUI runs itself;
// no gateway RPC answers them.
const terminalOnlyCategory = "TUI"

// commandCatalog is the part of commands.catalog this client reads.
type commandCatalog struct {
	// Pairs is [name, description] for every command, skills included.
	Pairs [][]string `json:"pairs"`
	// Canon maps a lower-cased name or alias to the canonical name.
	Canon    map[string]string `json:"canon"`
	Commands map[string]struct {
		// SlashExec is false for a command only a client-local handler
		// can run.
		SlashExec *bool `json:"slash_exec"`
	} `json:"commands"`
	Categories []struct {
		Name  string     `json:"name"`
		Pairs [][]string `json:"pairs"`
	} `json:"categories"`
}

// commandReply is the result of slash.exec and command.dispatch: plain
// output, or a directive named by Type.
type commandReply struct {
	Output  string `json:"output"`
	Warning string `json:"warning"`
	Type    string `json:"type"`
	Target  string `json:"target"`
	Message string `json:"message"`
	Notice  string `json:"notice"`
}

// Commands lists the gateway's catalogue: built-ins, quick commands,
// plugin commands and skills.
func (b *Backend) Commands(ctx context.Context, agentID, sessionKey string) ([]backend.Command, error) {
	cli, err := b.client()
	if err != nil {
		return nil, err
	}
	// Scope the catalogue to the session without resuming one: listing
	// must not change which session is attached.
	params := map[string]string{}
	profile := profileFor(agentID)
	b.mu.Lock()
	if sess, ok := b.sessions[sessionKey]; ok {
		params["session_id"] = sess.live
		if sess.profile != "" {
			profile = sess.profile
		}
	}
	b.mu.Unlock()
	if profile != "" {
		params["profile"] = profile
	}
	var res commandCatalog
	if err := cli.Call(ctx, "commands.catalog", params, &res); err != nil {
		return nil, commandError(err)
	}
	return res.commands(), nil
}

func (c commandCatalog) commands() []backend.Command {
	skip := map[string]bool{}
	for _, category := range c.Categories {
		if category.Name != terminalOnlyCategory {
			continue
		}
		for _, pair := range category.Pairs {
			if len(pair) > 0 {
				skip[pair[0]] = true
			}
		}
	}
	aliases := map[string][]string{}
	for alias, name := range c.Canon {
		if alias != strings.ToLower(name) {
			aliases[name] = append(aliases[name], alias)
		}
	}
	var out []backend.Command
	for _, pair := range c.Pairs {
		if len(pair) == 0 || skip[pair[0]] {
			continue
		}
		name := pair[0]
		if meta, ok := c.Commands[name]; ok && meta.SlashExec != nil && !*meta.SlashExec {
			continue
		}
		command := backend.Command{Name: name, Aliases: aliases[name]}
		slices.Sort(command.Aliases)
		if len(pair) > 1 {
			command.Description = pair[1]
		}
		out = append(out, command)
	}
	return out
}

// RunCommand runs one command line with slash.exec and follows whatever
// directive the gateway answers with. The reply is returned inline, so the
// idempotency key is unused.
func (b *Backend) RunCommand(ctx context.Context, sessionKey, line, _ string) (*backend.CommandResult, error) {
	sess, err := b.resolve(ctx, sessionKey)
	if err != nil {
		return nil, err
	}
	cli, err := b.client()
	if err != nil {
		return nil, err
	}
	for range maxAliasHops {
		reply, err := execSlash(ctx, cli, sess, line)
		if err != nil {
			return nil, commandError(err)
		}
		if reply.Type != "alias" {
			return reply.result()
		}
		target := strings.TrimPrefix(strings.TrimSpace(reply.Target), "/")
		if target == "" {
			return nil, fmt.Errorf("the gateway returned an alias with no target")
		}
		_, arg := splitCommandLine(line)
		line = strings.TrimSpace("/" + target + " " + arg)
	}
	return nil, fmt.Errorf("command alias chain is too long")
}

// execSlash calls slash.exec, falling back to command.dispatch for the
// commands a standalone dashboard refuses to run there (skills).
func execSlash(ctx context.Context, cli *rpc.Client, sess *session, line string) (commandReply, error) {
	params := map[string]string{"session_id": sess.live, "command": line}
	if sess.profile != "" {
		params["profile"] = sess.profile
	}
	var reply commandReply
	err := cli.Call(ctx, "slash.exec", params, &reply)
	var rpcErr *rpc.RPCError
	if errors.As(err, &rpcErr) && rpcErr.Code == 4018 && strings.Contains(rpcErr.Message, "command.dispatch") {
		name, arg := splitCommandLine(line)
		delete(params, "command")
		params["name"] = strings.TrimPrefix(name, "/")
		params["arg"] = arg
		err = cli.Call(ctx, "command.dispatch", params, &reply)
	}
	return reply, err
}

func (r commandReply) result() (*backend.CommandResult, error) {
	result := &backend.CommandResult{Notice: ansi.Strip(strings.TrimSpace(strings.Join([]string{r.Notice, r.Warning}, "\n")))}
	switch r.Type {
	case "", "exec", "plugin":
		result.Output = ansi.Strip(r.Output)
	case "send", "skill":
		if r.Message == "" {
			return nil, fmt.Errorf("the gateway returned no prompt to submit")
		}
		result.Prompt = r.Message
	case "prefill":
		result.Prefill = r.Message
	default:
		return nil, fmt.Errorf("unsupported command reply %q", r.Type)
	}
	return result, nil
}

// splitCommandLine separates the command token from its arguments, which
// are returned as typed.
func splitCommandLine(line string) (name, arg string) {
	i := strings.IndexFunc(line, unicode.IsSpace)
	if i < 0 {
		return line, ""
	}
	return line[:i], strings.TrimLeftFunc(line[i:], unicode.IsSpace)
}

// commandError adds the gateway's detail to a refusal, whose message alone
// is only a reason code.
func commandError(err error) error {
	var rpcErr *rpc.RPCError
	if !errors.As(err, &rpcErr) || len(rpcErr.Data) == 0 {
		return err
	}
	var data struct {
		Detail string `json:"detail"`
	}
	if json.Unmarshal(rpcErr.Data, &data) != nil || data.Detail == "" {
		return err
	}
	return fmt.Errorf("%w: %s", err, data.Detail)
}

var _ backend.CommandBackend = (*Backend)(nil)
