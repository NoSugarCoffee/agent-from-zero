// Package replay is a local HTTP server that answers like an OpenAI-compatible
// endpoint from hand-written fixtures, so the demos run without a network.
package replay

import (
	_ "embed"
	"fmt"
	"net"
	"net/http"
	"sync"
)

// TextReply is a streamed text answer with a usage chunk.
//
//go:embed text.sse
var TextReply []byte

// ToolCallReply is a streamed call of the read tool.
//
//go:embed toolcall.sse
var ToolCallReply []byte

// Serve starts an HTTP server on 127.0.0.1 that answers each POST /chat/completions
// with the next fixture, as text/event-stream. After the last fixture it answers 500.
func Serve(fixtures ...[]byte) (baseURL string, stop func()) {
	var mu sync.Mutex // handlers run on separate goroutines
	next := 0

	mux := http.NewServeMux()
	mux.HandleFunc("POST /chat/completions", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		i := next
		next++
		mu.Unlock()

		if i >= len(fixtures) {
			http.Error(w, fmt.Sprintf("replay: no fixture left for request %d", i+1), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write(fixtures[i])
	})

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		// Binding the loopback interface only fails when the machine has no free port.
		panic(fmt.Sprintf("replay: cannot listen on 127.0.0.1: %v", err))
	}
	srv := &http.Server{Handler: mux}
	go srv.Serve(listener)
	return "http://" + listener.Addr().String(), func() { srv.Close() }
}
