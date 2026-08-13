// Package version holds build-time version information set via ldflags.
package version

var (
	// Version is the semantic version tag (e.g. "v1.2.3"), set via ldflags.
	Version = "dev"
	// Commit is the abbreviated git commit hash, set via ldflags.
	Commit = "none"
	// Date is the build date in RFC 3339 format, set via ldflags.
	Date = "unknown"
)
