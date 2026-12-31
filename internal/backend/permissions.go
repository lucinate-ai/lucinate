package backend

import "context"

// PermissionModes lists the session permission modes, strictest first.
var PermissionModes = []string{"read-only", "guarded", "workspace", "full"}

// PermissionModeBackend exposes the per-session permission mode behind
// /permissions. An empty mode means the session has no override and the
// backend's configured default applies.
type PermissionModeBackend interface {
	SessionPermissionMode(ctx context.Context, sessionKey string) (string, error)
	SessionPatchPermissionMode(ctx context.Context, sessionKey, mode string) error
}
