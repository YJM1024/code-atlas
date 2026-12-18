package resource

import "context"

// PinnedObjects is only for the trusted host. Never serialize the object directory.
// The caller must keep its checkout lease and check permission on every operation.
func PinnedObjects(ctx context.Context, r Repo) (string, error) {
	if err := permit(ctx, r.ID); err != nil {
		return "", err
	}
	v, ok := workspaces.Load(r.Dir)
	if !ok {
		return "", ErrClosed
	}
	ws := v.(workspace)
	if ws.r != r || ws.objectDir == "" {
		return "", ErrVersion
	}
	return ws.objectDir, nil
}
