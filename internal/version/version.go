// Package version is the running build's version, stamped by the release job
// with -ldflags "-X github.com/Andr0id88/hivemind/internal/version.Version=v1.2.3".
package version

// Version is "dev" for anything the release job did not build.
var Version = "dev"

// SourceDir identifies the checkout used for a local build, even when the
// executable is installed elsewhere and launched from a desktop shortcut.
// It is only a discovery hint: callers must validate that sources still exist.
var SourceDir string
