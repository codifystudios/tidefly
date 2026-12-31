package manifest

import (
	"fmt"
	"slices"

	"github.com/go-git/go-git/v5/plumbing/transport"
)

// CheckGitURL refuses addresses that are not on a server: go-git reads anything
// else as a path on the plane.
func CheckGitURL(raw string) error {
	endpoint, err := transport.NewEndpoint(raw)
	if err != nil || !slices.Contains([]string{"https", "http", "ssh"}, endpoint.Protocol) {
		return fmt.Errorf("%w: git_url must be an https, http or ssh address", ErrInvalidManifest)
	}
	return nil
}
