//go:build demo

// gocounter-demo writes the made-up answers that the static demo of the dashboard
// reads: gocounter-demo DIR. The demo's GitHub workflow runs it every hour. It
// builds only with -tags demo, so GoCounter itself never contains the demo.
package main

import (
	"fmt"
	"os"
	"time"

	"code.philippdubach.com/philippdubach/gocounter/internal/app"
)

// The workflow sets these with -ldflags "-X main.release=... -X main.commit=...".
var release, commit = "dev", ""

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: gocounter-demo DIR")
		os.Exit(2)
	}
	if err := app.Demo(os.Args[1], time.Now(), release, commit); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
