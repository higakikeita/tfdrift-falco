// Package version holds the build version, set once at startup from the
// CLI's ldflags-injected value so every surface reports the same release.
package version

// Version is the build version. main overwrites it with the
// ldflags-injected value; the default matches the current release.
var Version = "0.14.0"
