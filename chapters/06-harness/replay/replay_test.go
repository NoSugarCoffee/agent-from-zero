package replay

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestServeAnswersFixturesInOrder(t *testing.T) {
	first, second := []byte("data: one\n\n"), []byte("data: two\n\n")
	baseURL, stop := Serve(first, second)
	defer stop()

	post := func() (int, string, []byte) {
		resp, err := http.Post(baseURL+"/chat/completions", "application/json", strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, resp.Header.Get("Content-Type"), body
	}

	for i, want := range [][]byte{first, second} {
		status, contentType, body := post()
		if status != http.StatusOK || contentType != "text/event-stream" || !bytes.Equal(body, want) {
			t.Errorf("request %d: got %d %q %q, want 200 text/event-stream %q", i+1, status, contentType, body, want)
		}
	}
	if status, _, _ := post(); status != http.StatusInternalServerError {
		t.Errorf("third request: got status %d, want 500", status)
	}
}
