package main

import (
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const testSessionJSON = `{"id":12,"chat_id":345,"title":"Missionbase · Claude","url":"https://dash.missionbase.app/chats/345","status":"open","agent":{"slug":"claude","name":"Claude"},"cli":"claude","model":"claude-opus-5-5","effort":"high","folder":"/home/d/Projects/app","project":{"id":5,"name":"Missionbase"},"machine":{"id":"runner-m3","name":"omarchy-m3"},"last_owner_message_id":900,"created_at":"2026-12-07T20:00:00Z"}`

func TestSessionsCreateSendsWhatWasPickedAndPrintsTheChatLink(t *testing.T) {
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"POST /api/v1/sessions": fixed(201, `{"session":`+testSessionJSON+`}`),
	})
	setAgentEnv(t, server.URL)
	kickoff := filepath.Join(t.TempDir(), "kickoff.md")
	if err := os.WriteFile(kickoff, []byte("Read `AGENTS.md`.\n\nSay when you're ready.\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	out, err := runCapture(t, "sessions", "create", "--project", "5", "--provider", "Claude", "--machine", "omarchy-m3", "--model", "claude-opus-5-5",
		"--effort", "high", "--folder", "/home/d/Projects/app", "--title", "Missionbase Lead", "--body-file", kickoff)
	if err != nil {
		t.Fatal(err)
	}
	if len(*requests) != 1 {
		t.Fatalf("requests = %#v", *requests)
	}
	req := (*requests)[0]
	want := map[string]any{"project_id": float64(5), "provider": "claude", "machine": "omarchy-m3", "model": "claude-opus-5-5", "effort": "high",
		"folder": "/home/d/Projects/app", "title": "Missionbase Lead", "body": "Read `AGENTS.md`.\n\nSay when you're ready.\n"}
	if req.slug != "missionbase-dev" || !reflect.DeepEqual(req.payload, want) {
		t.Fatalf("slug %q payload = %#v", req.slug, req.payload)
	}
	wantOut := "Started session 12 \"Missionbase · Claude\": Claude claude-opus-5-5 · high · omarchy-m3, in /home/d/Projects/app\n" +
		"https://dash.missionbase.app/chats/345\nThe kickoff is its first turn.\n"
	if out != wantOut {
		t.Fatalf("output = %q", out)
	}
}

func TestSessionsCreateTakesTheProjectThisFolderIsLinkedTo(t *testing.T) {
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"POST /api/v1/sessions": fixed(201, `{"session":`+testSessionJSON+`}`),
	})
	setAgentEnv(t, server.URL)
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".missionbase"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".missionbase", "project.json"), []byte(`{"project_id":5,"project_name":"Missionbase"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)

	out, err := runCapture(t, "sessions", "create", "--provider", "gemini", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]any{"project_id": float64(5), "provider": "gemini"}; !reflect.DeepEqual((*requests)[0].payload, want) {
		t.Fatalf("payload = %#v", (*requests)[0].payload)
	}
	if out != `{"session":`+testSessionJSON+"}\n" {
		t.Fatalf("--json output = %q", out)
	}
}

// A session runs in a project's folder: with no --project and no linked folder, the machine's default project isn't used.
func TestSessionsCreateNeedsAProjectAndTheMachineDefaultIsNotOne(t *testing.T) {
	setAgentEnv(t, "http://127.0.0.1:1")
	if _, err := runCapture(t, "project", "default", "55"); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())

	_, err := runCapture(t, "sessions", "create", "--provider", "claude")
	if code := exitCodeFor(err); code != exitProjectUnresolved || !strings.Contains(err.Error(), "pass --project ID, or run it in a folder linked to one") {
		t.Fatalf("err = %v, exit code %d", err, code)
	}
}

func TestSessionsCreateChecksItsArgumentsBeforeSending(t *testing.T) {
	setAgentEnv(t, "http://127.0.0.1:1")
	empty := filepath.Join(t.TempDir(), "empty.md")
	if err := os.WriteFile(empty, []byte(" \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--project", "5"}, "--provider is required: claude, gemini, codex"},
		{[]string{"--project", "5", "--provider", "gpt"}, `--provider must be one of claude, gemini, codex, got "gpt"`},
		{[]string{"--project", "five", "--provider", "claude"}, "--project must be a project id"},
		{[]string{"--project", "5", "--provider"}, "--provider requires a value"},
		{[]string{"--project", "5", "--provider", "claude", "--model", " "}, "--model requires a value"},
		{[]string{"--project", "5", "--provider", "claude", "--body", "Hello"}, "--body is not supported; use --body-file PATH"},
		{[]string{"--project", "5", "--provider", "claude", "--body-file", empty}, "is empty"},
		{[]string{"--project", "5", "--provider", "claude", "--body-file", empty + ".missing"}, "read body file"},
		{[]string{"--project", "5", "--provider", "claude", "--cwd", "/tmp"}, `unknown sessions create option "--cwd"`},
		{[]string{"--project", "5", "--provider", "claude", "extra"}, `unknown sessions create option "extra"`},
	} {
		_, err := runCapture(t, append([]string{"sessions", "create"}, tc.args...)...)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%v: err = %v, want %q", tc.args, err, tc.want)
		}
		if exitCodeFor(err) != 1 {
			t.Fatalf("%v: exit code %d", tc.args, exitCodeFor(err))
		}
	}
}

func TestSessionsCreateShowsTheServersRefusal(t *testing.T) {
	server, _ := recordServer(t, map[string]func(*http.Request) (int, string){
		"POST /api/v1/sessions": fixed(422, `{"error":{"code":"validation_error","message":"Missionbase has more than one folder on omarchy-m3. Pick one: /home/d/Projects/app, /home/d/Projects/app/cli","details":{}}}`),
	})
	setAgentEnv(t, server.URL)

	out, err := runCapture(t, "sessions", "create", "--project", "5", "--provider", "claude")
	if err == nil || !strings.Contains(err.Error(), "Missionbase has more than one folder on omarchy-m3. Pick one: /home/d/Projects/app, /home/d/Projects/app/cli (HTTP 422 validation_error)") {
		t.Fatalf("err = %v", err)
	}
	if out != "" || exitCodeFor(err) != 1 {
		t.Fatalf("out = %q, exit code %d", out, exitCodeFor(err))
	}
}

func TestSessionsLsListsTheOwnersOpenSessions(t *testing.T) {
	gemini := `{"id":13,"chat_id":346,"title":"Engage Spot · Gemini","url":"https://dash.missionbase.app/chats/346","agent":{"slug":"gemini","name":"Gemini"},"cli":"agy","model":"gemini-4-neon-high","effort":null,"folder":"/home/d/Projects/engage","machine":{"id":"runner-intel","name":"omarchy-intel"}}`
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"GET /api/v1/sessions": fixed(200, `{"sessions":[`+testSessionJSON+`,`+gemini+`]}`),
	})
	setAgentEnv(t, server.URL)

	out, err := runCapture(t, "sessions", "ls")
	if err != nil {
		t.Fatal(err)
	}
	if req := (*requests)[0]; req.slug != "missionbase-dev" || req.query != "" {
		t.Fatalf("request = %#v", req)
	}
	want := "12  Missionbase · Claude  Claude claude-opus-5-5 · high · omarchy-m3  /home/d/Projects/app  https://dash.missionbase.app/chats/345\n" +
		"13  Engage Spot · Gemini  Gemini gemini-4-neon-high · omarchy-intel  /home/d/Projects/engage  https://dash.missionbase.app/chats/346\n"
	if out != want {
		t.Fatalf("output = %q", out)
	}

	out, err = runCapture(t, "session", "list", "--json")
	if err != nil || out != `{"sessions":[`+testSessionJSON+`,`+gemini+"]}\n" {
		t.Fatalf("--json output = %q, err = %v", out, err)
	}
}

func TestSessionsLsWithNoneAndBadArguments(t *testing.T) {
	server, _ := recordServer(t, map[string]func(*http.Request) (int, string){
		"GET /api/v1/sessions": fixed(200, `{"sessions":[]}`),
	})
	setAgentEnv(t, server.URL)

	if out, err := runCapture(t, "sessions", "ls"); err != nil || out != "No open sessions\n" {
		t.Fatalf("out = %q, err = %v", out, err)
	}
	if _, err := runCapture(t, "sessions", "ls", "--all"); err == nil || !strings.Contains(err.Error(), `unknown sessions ls option "--all"`) {
		t.Fatalf("err = %v", err)
	}
	if _, err := runCapture(t, "sessions", "end", "12"); err == nil || !strings.Contains(err.Error(), `unknown sessions command "end"`) {
		t.Fatalf("err = %v", err)
	}
	if out, err := runCapture(t, "sessions"); err != nil || !strings.Contains(out, "usage: missionbase-agent sessions <create|ls> [options]") {
		t.Fatalf("out = %q, err = %v", out, err)
	}
}
