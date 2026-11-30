package tasks

import (
	"os"
	"strings"
)

// Explicit task commands and Git mutations keep user identity/transport, but
// cannot inherit a caller's other repository, index or injected Git config.
func taskCommandEnv() []string {
	allowed := map[string]bool{"GIT_AUTHOR_NAME": true, "GIT_AUTHOR_EMAIL": true, "GIT_AUTHOR_DATE": true, "GIT_COMMITTER_NAME": true, "GIT_COMMITTER_EMAIL": true, "GIT_COMMITTER_DATE": true, "GIT_SSH": true, "GIT_SSH_COMMAND": true, "GIT_SSH_VARIANT": true, "GIT_ASKPASS": true, "GIT_CONFIG_NOSYSTEM": true}
	var env []string
	for _, value := range os.Environ() {
		key, _, _ := strings.Cut(value, "=")
		if !strings.HasPrefix(key, "GIT_") || allowed[key] {
			env = append(env, value)
		}
	}
	return env
}
