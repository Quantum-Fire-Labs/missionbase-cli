package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// testFileServer serves /blob/1 and /blob/2 (signed URLs: no API key may be
// sent) and 404s anything else.
func testFileServer(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Errorf("the signed file URL was sent the API key")
		}
		switch r.URL.Path {
		case "/blob/1":
			_, _ = w.Write([]byte("PNG!"))
		case "/blob/2":
			_, _ = w.Write([]byte("ZIP!"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func TestDMShowSavesEachMessagesFilesAndAddsTheirPaths(t *testing.T) {
	files := testFileServer(t)
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"GET /api/v1/agent/direct_messages/44": fixed(200, `{"chat":{"id":44,"title":"Daniel Lemky","messages":[
		  {"id":7,"body":"The contract and the logo","files":[
		    {"filename":"../contract.pdf","content_type":"application/pdf","byte_size":4,"image":false,"url":"`+files.URL+`/blob/2"},
		    {"filename":"logo.png","content_type":"image/png","byte_size":4,"image":true,"url":"`+files.URL+`/missing"}]},
		  {"id":8,"body":"Thanks","files":[]}]}}`),
	})
	setAgentEnv(t, server.URL)
	t.Setenv("MISSIONBASE_AGENT_SLUG", "prime")
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)

	out, err := runCapture(t, "dm", "show", "44")
	if err != nil {
		t.Fatal(err)
	}
	if len(*requests) != 1 || (*requests)[0].slug != "prime" {
		t.Fatalf("requests = %#v", *requests)
	}
	var response struct {
		Chat struct {
			Messages []struct {
				ID    int64            `json:"id"`
				Body  string           `json:"body"`
				Files []map[string]any `json:"files"`
			} `json:"messages"`
		} `json:"chat"`
	}
	if err := json.Unmarshal([]byte(out), &response); err != nil {
		t.Fatalf("output isn't JSON: %v\n%s", err, out)
	}
	messages := response.Chat.Messages
	if len(messages) != 2 || messages[0].Body != "The contract and the logo" || len(messages[0].Files) != 2 {
		t.Fatalf("messages = %#v", messages)
	}
	saved := filepath.Join(cache, "missionbase", "dms", "44", "m7-1-contract.pdf")
	if got := messages[0].Files[0]["local_path"]; got != saved {
		t.Fatalf("local_path = %v, want %s", got, saved)
	}
	if data, err := os.ReadFile(saved); err != nil || string(data) != "ZIP!" {
		t.Fatalf("saved = %q, %v", data, err)
	}
	if got := messages[0].Files[1]["download_error"]; got != "download failed: HTTP 404" {
		t.Fatalf("download_error = %v", got)
	}
	if _, ok := messages[0].Files[1]["local_path"]; ok {
		t.Fatalf("a failed download has a local_path: %#v", messages[0].Files[1])
	}
}
