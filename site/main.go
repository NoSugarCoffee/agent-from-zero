// Command afz-site generates the static tutorial site from chapters/*/README.md.
package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 || os.Args[1] != "build" {
		fmt.Fprintln(os.Stderr, "usage: go run . build --chapters ../chapters --out build")
		os.Exit(2)
	}
	flags := flag.NewFlagSet("build", flag.ExitOnError)
	chapters := flags.String("chapters", "../chapters", "directory holding the chapter directories")
	out := flags.String("out", "build", "output directory, cleared before writing")
	flags.Parse(os.Args[2:])
	if err := Build(*chapters, *out); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
