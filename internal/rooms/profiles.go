package rooms

import (
	"context"
	"os"
	"strings"
)

// ProfilesMethod lists the agents (profiles) the gateway serves. A room's
// roster can only seat profiles the gateway serves, so this is the invite
// list; it is read from the gateway, never from the local filesystem.
const ProfilesMethod = "profiles.list"

// Profiles returns the names of the profiles the gateway serves, in the
// gateway's order.
func (c *Client) Profiles(ctx context.Context) ([]string, error) {
	var out struct {
		Profiles []struct {
			Name string `json:"name"`
		} `json:"profiles"`
	}
	if err := c.call(ctx, ProfilesMethod, map[string]any{"include_sessions": false}, &out); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(out.Profiles))
	for _, p := range out.Profiles {
		if n := strings.TrimSpace(p.Name); n != "" {
			names = append(names, n)
		}
	}
	return names, nil
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
