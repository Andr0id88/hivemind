package services

import "strings"

// Project scope is an explicit execution directory and its descendants.
// Linked worktrees retain their own selectable directory.
func projectMatch(dir, project string) bool {
	return project == "" || dir == project || strings.HasPrefix(dir, strings.TrimRight(project, "/")+"/")
}
