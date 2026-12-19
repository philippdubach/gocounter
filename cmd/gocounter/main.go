// GoCounter is self-hosted web analytics for people who write. Its code is in
// internal/app.
package main

import "code.philippdubach.com/philippdubach/gocounter/internal/app"

// The Docker build sets these with -ldflags "-X main.release=... -X main.commit=...".
var release, commit = "dev", ""

func main() { app.Main(release, commit) }
