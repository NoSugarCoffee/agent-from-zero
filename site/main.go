// Command afz-site generates the static tutorial site from chapters/*/README.md and previews it locally.
package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"
)

const usage = `usage:
  go run . build --chapters ../chapters --out build [--base /agent-from-zero/]
  go run . serve --dir build [--addr 127.0.0.1:8000]`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "build":
		err = runBuild(os.Args[2:])
	case "serve":
		err = runServe(os.Args[2:])
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func runBuild(args []string) error {
	flags := flag.NewFlagSet("build", flag.ExitOnError)
	chapters := flags.String("chapters", "../chapters", "directory holding the chapter directories")
	out := flags.String("out", "build", "output directory, cleared before writing")
	base := flags.String("base", "/agent-from-zero/", "path the site is served under; only the 404 page needs it")
	flags.Parse(args)
	return Build(*chapters, *out, *base)
}

func runServe(args []string) error {
	flags := flag.NewFlagSet("serve", flag.ExitOnError)
	dir := flags.String("dir", "build", "built site to serve; run `make site` first")
	// Loopback by default: a preview of unpublished chapters should not be reachable from the network.
	addr := flags.String("addr", "127.0.0.1:8000", "address to listen on")
	flags.Parse(args)
	if info, err := os.Stat(*dir); err != nil || !info.IsDir() {
		return fmt.Errorf("%s is not a directory; build the site first with `make site`", *dir)
	}
	fmt.Printf("serving %s at http://%s/\n", *dir, *addr)
	return http.ListenAndServe(*addr, http.FileServer(http.Dir(*dir)))
}
