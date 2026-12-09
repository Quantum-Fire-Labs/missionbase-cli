package main

import (
	"net/http"
	"strings"
	"testing"
)

const testDailyNoteJSON = `{"daily_note":{"date":"2026-12-09","body":"# Wednesday\n- Shipped notes","updated_at":"2026-12-09T18:00:00-05:00"}}`

func TestDailyNotesShowPrintsTheOwnersNoteForToday(t *testing.T) {
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"GET /api/v1/daily_notes/today":      fixed(200, testDailyNoteJSON),
		"GET /api/v1/daily_notes/2026-12-01": fixed(200, `{"daily_note":{"date":"2026-12-01","body":"","updated_at":null}}`),
	})
	setAgentEnv(t, server.URL)

	out, err := runCapture(t, "notes", "daily", "show")
	if err != nil {
		t.Fatal(err)
	}
	if out != "# Wednesday\n- Shipped notes\n" {
		t.Fatalf("out = %q", out)
	}
	if got := (*requests)[0]; got.slug != "missionbase-dev" || got.query != "" {
		t.Fatalf("request = %#v", got)
	}

	out, err = runCapture(t, "notes", "daily", "show", "2026-12-01", "--user", "@DanielLemky")
	if err != nil || out != "(no note for 2026-12-01 yet)\n" {
		t.Fatalf("out = %q, err = %v", out, err)
	}
	if (*requests)[1].query != "user=%40DanielLemky" {
		t.Fatalf("query = %q", (*requests)[1].query)
	}

	out, err = runCapture(t, "notes", "daily", "show", "today", "--json")
	if err != nil || strings.TrimSpace(out) != testDailyNoteJSON {
		t.Fatalf("--json out = %q, err = %v", out, err)
	}
}

func TestDailyNotesListPagesNewestFirst(t *testing.T) {
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"GET /api/v1/daily_notes": fixed(200, `{"daily_notes":[{"date":"2026-12-09","preview":"Wednesday Shipped notes"},{"date":"2026-12-08","preview":"Tuesday"}],"next_before":"2026-12-08"}`),
	})
	setAgentEnv(t, server.URL)

	out, err := runCapture(t, "notes", "daily", "list", "--before", "2026-12-10", "--limit", "2", "--user", "1")
	if err != nil {
		t.Fatal(err)
	}
	want := "2026-12-09  Wednesday Shipped notes\n2026-12-08  Tuesday\nOlder days: missionbase-agent notes daily list --before 2026-12-08\n"
	if out != want {
		t.Fatalf("out = %q, want %q", out, want)
	}
	if (*requests)[0].query != "before=2026-12-10&limit=2&user=1" {
		t.Fatalf("query = %q", (*requests)[0].query)
	}
}

func TestDailyNotesListSaysWhenThereAreNone(t *testing.T) {
	server, _ := recordServer(t, map[string]func(*http.Request) (int, string){
		"GET /api/v1/daily_notes": fixed(200, `{"daily_notes":[],"next_before":null}`),
	})
	setAgentEnv(t, server.URL)

	out, err := runCapture(t, "notes", "daily", "list")
	if err != nil || out != "No daily notes.\n" {
		t.Fatalf("out = %q, err = %v", out, err)
	}
}

func TestDailyNotesAppendAndEditSendTheBodyFile(t *testing.T) {
	bodyFile := writeTextFile(t, "note.md", "- Prime logged this\n")
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"POST /api/v1/daily_notes/today/appends": fixed(201, testDailyNoteJSON),
		"PATCH /api/v1/daily_notes/2026-12-09":   fixed(200, testDailyNoteJSON),
	})
	setAgentEnv(t, server.URL)

	out, err := runCapture(t, "notes", "daily", "append", "--body-file", bodyFile)
	if err != nil || out != "Added to the daily note for 2026-12-09.\n" {
		t.Fatalf("out = %q, err = %v", out, err)
	}
	if payload := (*requests)[0].payload; payload["body"] != "- Prime logged this\n" || len(payload) != 1 {
		t.Fatalf("payload = %#v", payload)
	}

	out, err = runCapture(t, "notes", "daily", "edit", "2026-12-09", "--body-file", bodyFile, "--user", "@DanielLemky")
	if err != nil || out != "Saved the daily note for 2026-12-09.\n" {
		t.Fatalf("out = %q, err = %v", out, err)
	}
	if payload := (*requests)[1].payload; payload["body"] != "- Prime logged this\n" || payload["user"] != "@DanielLemky" {
		t.Fatalf("payload = %#v", payload)
	}
}

func TestDailyNotesRefusalFromTheServerIsAnError(t *testing.T) {
	server, _ := recordServer(t, map[string]func(*http.Request) (int, string){
		"GET /api/v1/daily_notes/today": fixed(403, `{"error":{"code":"forbidden","message":"An agent reaches only its owner's daily notes","details":{}}}`),
	})
	setAgentEnv(t, server.URL)

	_, err := runCapture(t, "notes", "daily", "show", "--user", "@JaneSmith")
	if err == nil || !strings.Contains(err.Error(), "only its owner's daily notes") {
		t.Fatalf("err = %v", err)
	}
	if code := exitCodeFor(err); code == 0 {
		t.Fatalf("exit code = 0, want non-zero")
	}
}

func TestDailyNotesArgumentErrors(t *testing.T) {
	setAgentEnv(t, "http://127.0.0.1:1")
	empty := writeTextFile(t, "empty.md", "  \n")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"notes", "weekly"}, `unknown notes command "weekly"`},
		{[]string{"notes", "daily", "publish"}, `unknown notes daily command "publish"`},
		{[]string{"notes", "daily", "append"}, "--body-file is required"},
		{[]string{"notes", "daily", "edit", "today"}, "--body-file is required"},
		{[]string{"notes", "daily", "append", "--body", "hi"}, "--body is not supported; use --body-file PATH"},
		{[]string{"notes", "daily", "show", "Dec-9"}, "date must be YYYY-MM-DD or today"},
		{[]string{"notes", "daily", "show", "today", "2026-12-09"}, `unexpected argument "2026-12-09"`},
		{[]string{"notes", "daily", "list", "today"}, `unexpected argument "today"`},
		{[]string{"notes", "daily", "list", "--before", "soon"}, "--before must be YYYY-MM-DD or today"},
		{[]string{"notes", "daily", "list", "--limit", "0"}, "--limit must be a positive number"},
		{[]string{"notes", "daily", "show", "--user"}, "--user requires a value"},
		{[]string{"notes", "daily", "show", "--body-file", "x"}, `unknown notes daily show option "--body-file"`},
		{[]string{"notes", "daily", "append", "--body-file", "/no/such/file.md"}, "read body file"},
		{[]string{"notes", "daily", "append", "--body-file", empty}, "the body file is empty"},
	} {
		if _, err := runCapture(t, tc.args...); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%v: err = %v, want %q", tc.args, err, tc.want)
		}
	}

	for _, args := range [][]string{{"notes"}, {"notes", "daily"}, {"notes", "daily", "show", "--help"}} {
		out, err := runCapture(t, args...)
		if err != nil || !strings.Contains(out, "notes daily append [DATE|today] --body-file PATH") {
			t.Fatalf("%v: help out = %q, err = %v", args, out, err)
		}
	}
}
