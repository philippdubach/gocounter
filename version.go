package main

import "runtime/debug"

// release and commit are set when the Docker image is built. A build from
// source says "dev" and reads its commit from what Go recorded.
var release, commit = "dev", ""

// versionText is such as "0.1.0 (4097064)".
func versionText() string {
	c := commit
	if info, ok := debug.ReadBuildInfo(); ok && c == "" {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" {
				c = s.Value
			}
		}
	}
	if c == "" {
		return release
	}
	return release + " (" + c[:min(7, len(c))] + ")"
}
