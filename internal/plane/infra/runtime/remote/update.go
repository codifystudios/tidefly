package remote

import (
	"context"
	"encoding/json"
	"fmt"
)

// MethodUpdateAgent asks a worker to replace its agent. The agent answers it
// itself; one that cannot says the method is not supported.
const MethodUpdateAgent = "UpdateAgent"

// UpdateAgent returns once the worker has the new image and hands over to it.
func (r *Runtime) UpdateAgent(ctx context.Context, version string) error {
	return r.call(ctx, MethodUpdateAgent, request{ID: version}, nil)
}

// UpdateVersion reads which version a call of MethodUpdateAgent asks for.
func UpdateVersion(args []byte) (string, error) {
	var r request
	if err := json.Unmarshal(args, &r); err != nil {
		return "", fmt.Errorf("decode %s: %w", MethodUpdateAgent, err)
	}
	return r.ID, nil
}
