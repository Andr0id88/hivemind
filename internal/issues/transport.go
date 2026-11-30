package issues

import "errors"

// Command shares the existing bounded, noninteractive git/gh transport with
// explicit reviewed publication workflows. It is not exposed as an RPC method.
// Tests inject Run and never need GitHub credentials or a remote write.
func (c Client) Command(dir, input, program string, args ...string) ([]byte, error) {
	if program != "git" && program != "gh" {
		return nil, errors.New("unsupported repository transport")
	}
	return c.run(dir, input, program, args...)
}
