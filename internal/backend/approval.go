package backend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/a3tai/openclaw-go/protocol"
)

// ApprovalKind names the gateway approval family an Approval belongs to.
// Each family has its own list and resolve methods.
type ApprovalKind string

const (
	ApprovalExec   ApprovalKind = "exec"
	ApprovalPlugin ApprovalKind = "plugin"
)

// ApprovalKinds are the families a client lists and answers.
var ApprovalKinds = []ApprovalKind{ApprovalExec, ApprovalPlugin}

// The decisions a gateway approval can allow.
const (
	DecisionAllowOnce   = "allow-once"
	DecisionAllowAlways = "allow-always"
	DecisionDeny        = "deny"
)

// ApprovalBackend lets the user answer the gateway's exec and plugin
// approvals. Unlike AskBackend, approvals outlive the connection: they are
// listed on demand and resolved by ID.
type ApprovalBackend interface {
	// EnableApprovals declares that someone is there to answer. Call it
	// before Connect: approval delivery is negotiated at the handshake.
	EnableApprovals()
	ApprovalsList(ctx context.Context, kind ApprovalKind) ([]Approval, error)
	ApprovalResolve(ctx context.Context, kind ApprovalKind, id, decision string) error
}

// ErrApprovalGone reports that the gateway no longer has the approval
// pending, so the decision sent was not applied.
var ErrApprovalGone = errors.New("approval no longer pending")

// Approval is one pending decision the gateway is blocked on.
type Approval struct {
	Kind       ApprovalKind
	ID         string
	SessionKey string // "" when the request belongs to no session
	AgentID    string

	// Exec.
	Command string
	Cwd     string
	Host    string
	Warning string
	EnvKeys []string

	// Plugin.
	Title       string
	Description string
	Detail      string
	Severity    string
	PluginID    string
	ToolName    string

	// Scope describes what allowing grants beyond the one call, or "".
	Scope string

	// Decisions are the answers the gateway allows for this request.
	Decisions []string

	CreatedAtMs int64
	ExpiresAtMs int64
}

// Allows reports whether the gateway accepts decision for this approval.
func (a Approval) Allows(decision string) bool {
	return slices.Contains(a.Decisions, decision)
}

// ApprovalEvent is a decoded approval lifecycle event.
type ApprovalEvent struct {
	// Requested is true for a new pending approval, in which case Approval
	// is fully populated. Otherwise the approval has ended and only Kind,
	// ID and SessionKey are reliable.
	Requested bool
	Approval  Approval
	// Decision is the recorded answer of a resolved event, "" for removed.
	Decision string
}

type approvalScope struct {
	Kind           string   `json:"kind"`
	Target         string   `json:"target"`
	RecipientCount int      `json:"recipientCount"`
	Recipients     []string `json:"recipients"`
	Audience       string   `json:"audience"`
	Amount         string   `json:"amount"`
	Currency       string   `json:"currency"`
	Visibility     string   `json:"visibility"`
	Automation     string   `json:"automation"`
	ExpiresInDays  *int     `json:"expiresInDays"`
}

type approvalRequest struct {
	Command              string         `json:"command"`
	Cwd                  string         `json:"cwd"`
	Host                 string         `json:"host"`
	NodeID               string         `json:"nodeId"`
	Ask                  string         `json:"ask"`
	WarningText          string         `json:"warningText"`
	EnvKeys              []string       `json:"envKeys"`
	UnavailableDecisions []string       `json:"unavailableDecisions"`
	Title                string         `json:"title"`
	Description          string         `json:"description"`
	Detail               string         `json:"detail"`
	Severity             string         `json:"severity"`
	PluginID             string         `json:"pluginId"`
	ToolName             string         `json:"toolName"`
	Scope                *approvalScope `json:"scope"`
	AllowedDecisions     []string       `json:"allowedDecisions"`
	AgentID              string         `json:"agentId"`
	SessionKey           string         `json:"sessionKey"`
}

type approvalRecord struct {
	ID          string          `json:"id"`
	Request     approvalRequest `json:"request"`
	CreatedAtMs int64           `json:"createdAtMs"`
	ExpiresAtMs int64           `json:"expiresAtMs"`
	Decision    string          `json:"decision"`
}

// DecodeApproval parses one pending record, the shape shared by the
// requested events and the list results.
func DecodeApproval(kind ApprovalKind, raw json.RawMessage) (Approval, error) {
	var rec approvalRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		return Approval{}, fmt.Errorf("decode %s approval: %w", kind, err)
	}
	if rec.ID == "" {
		return Approval{}, fmt.Errorf("decode %s approval: missing id", kind)
	}
	return rec.approval(kind), nil
}

// DecodeApprovalEvent reports ok=false for any event that is not an exec
// or plugin approval event carrying an ID.
func DecodeApprovalEvent(ev protocol.Event) (ApprovalEvent, bool) {
	family, action, found := strings.Cut(string(ev.EventName), ".approval.")
	kind := ApprovalKind(family)
	if !found || !slices.Contains(ApprovalKinds, kind) {
		return ApprovalEvent{}, false
	}
	if action != "requested" && action != "resolved" && action != "removed" {
		return ApprovalEvent{}, false
	}
	var rec approvalRecord
	if err := json.Unmarshal(ev.Payload, &rec); err != nil || rec.ID == "" {
		return ApprovalEvent{}, false
	}
	return ApprovalEvent{
		Requested: action == "requested",
		Approval:  rec.approval(kind),
		Decision:  rec.Decision,
	}, true
}

func (rec approvalRecord) approval(kind ApprovalKind) Approval {
	req := rec.Request
	a := Approval{
		Kind:        kind,
		ID:          rec.ID,
		SessionKey:  req.SessionKey,
		AgentID:     req.AgentID,
		Command:     req.Command,
		Cwd:         req.Cwd,
		Host:        req.Host,
		Warning:     req.WarningText,
		EnvKeys:     req.EnvKeys,
		Title:       req.Title,
		Description: req.Description,
		Detail:      req.Detail,
		Severity:    req.Severity,
		PluginID:    req.PluginID,
		ToolName:    req.ToolName,
		Scope:       req.Scope.summary(),
		Decisions:   req.decisions(kind),
		CreatedAtMs: rec.CreatedAtMs,
		ExpiresAtMs: rec.ExpiresAtMs,
	}
	if req.NodeID != "" {
		a.Host = strings.TrimSpace(req.Host + " " + req.NodeID)
	}
	return a
}

// decisions returns the request's allowed decisions, applying the
// gateway's own defaulting rules when it lists none.
func (req approvalRequest) decisions(kind ApprovalKind) []string {
	all := []string{DecisionAllowOnce, DecisionAllowAlways, DecisionDeny}
	allowed := req.AllowedDecisions
	switch kind {
	case ApprovalPlugin:
		if len(allowed) == 0 {
			return all
		}
		// The gateway accepts deny for every plugin approval.
		allowed = append(slices.Clone(allowed), DecisionDeny)
	default:
		if allowed == nil {
			allowed = slices.DeleteFunc(all, func(d string) bool {
				if d == DecisionAllowAlways && req.Ask == "always" {
					return true
				}
				return d != DecisionDeny && slices.Contains(req.UnavailableDecisions, d)
			})
		}
	}
	out := []string{}
	for _, d := range allowed {
		known := d == DecisionAllowOnce || d == DecisionAllowAlways || d == DecisionDeny
		if known && !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	return out
}

// summary words a scope the way the gateway's own reviewers do.
func (s *approvalScope) summary() string {
	if s == nil {
		return ""
	}
	switch s.Kind {
	case "message-send":
		text := fmt.Sprintf("Send to %d recipient(s) via %s", s.RecipientCount, s.Target)
		if s.Audience != "" {
			text += " (" + s.Audience + ")"
		}
		if len(s.Recipients) > 0 {
			text += ": " + strings.Join(s.Recipients, ", ")
			if more := s.RecipientCount - len(s.Recipients); more > 0 {
				text += fmt.Sprintf(", +%d more", more)
			}
		}
		return text
	case "payment":
		return fmt.Sprintf("Pay %s %s to %s", s.Amount, s.Currency, s.Target)
	case "external-post":
		visibility := "restricted"
		if s.Visibility == "public" {
			visibility = "publicly"
		}
		return fmt.Sprintf("Post %s to %s", visibility, s.Target)
	case "standing-grant":
		duration := "until revoked"
		if s.ExpiresInDays != nil {
			duration = fmt.Sprintf("for %d days", *s.ExpiresInDays)
		}
		return fmt.Sprintf("Allow always runs this exact command for %q without asking, %s (revocable)", s.Automation, duration)
	}
	return ""
}
