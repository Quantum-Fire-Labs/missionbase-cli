package main

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
)

const testBlockedTaskJSON = `{"task":{"id":42,"title":"Ship the homepage","status":"blocked","blocked":{"note":"Logo","blocked_by":[{"id":12}]}}}`

func TestTaskBlockSendsTheTasksItWaitsOnAndTheNote(t *testing.T) {
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"POST /api/v1/tasks/42/block": fixed(201, testBlockedTaskJSON),
	})
	setAgentEnv(t, server.URL)

	out, err := runCapture(t, "task", "block", "#42", "--by", "#12", "--by", "13,#14", "--note", "Waiting on the logo")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"status":"blocked"`) {
		t.Fatalf("output = %q, want the server's task JSON", out)
	}
	if len(*requests) != 1 {
		t.Fatalf("requests = %d, want 1", len(*requests))
	}
	payload := (*requests)[0].payload
	if got := payload["blocked_by"]; !reflect.DeepEqual(got, []any{"12", "13", "14"}) {
		t.Fatalf("blocked_by = %#v, want the ids without #", got)
	}
	if payload["note"] != "Waiting on the logo" {
		t.Fatalf("note = %#v", payload["note"])
	}
}

func TestTaskBlockSendsAnEmptyNoteOnlyWhenAsked(t *testing.T) {
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"POST /api/v1/tasks/42/block": fixed(201, testBlockedTaskJSON),
	})
	setAgentEnv(t, server.URL)

	if _, err := runCapture(t, "task", "block", "42", "--by", "12"); err != nil {
		t.Fatal(err)
	}
	if _, ok := (*requests)[0].payload["note"]; ok {
		t.Fatalf("payload = %#v, note must not be sent without --note", (*requests)[0].payload)
	}

	if _, err := runCapture(t, "task", "block", "42", "--note", ""); err != nil {
		t.Fatal(err)
	}
	payload := (*requests)[1].payload
	if note, ok := payload["note"]; !ok || note != "" {
		t.Fatalf("payload = %#v, want an empty note to clear it", payload)
	}
	if _, ok := payload["blocked_by"]; ok {
		t.Fatalf("payload = %#v, blocked_by must not be sent without --by", payload)
	}
}

func TestTaskBlockRefusesBadArgumentsWithoutARequest(t *testing.T) {
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){})
	setAgentEnv(t, server.URL)

	cases := map[string][]string{
		"nothing to wait on": {"task", "block", "42"},
		"no task":            {"task", "block", "--by", "12"},
		"not an id":          {"task", "block", "42", "--by", "soon"},
		"missing value":      {"task", "block", "42", "--note"},
		"unknown option":     {"task", "block", "42", "--until", "friday"},
		"two tasks":          {"task", "block", "42", "43", "--by", "12"},
	}
	for name, args := range cases {
		if _, err := runCapture(t, args...); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if len(*requests) != 0 {
		t.Fatalf("requests = %d, want none", len(*requests))
	}
}

func TestTaskUnblockDeletesTheBlock(t *testing.T) {
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"DELETE /api/v1/tasks/42/block": fixed(200, `{"task":{"id":42,"status":"in_progress"}}`),
	})
	setAgentEnv(t, server.URL)

	out, err := runCapture(t, "task", "unblock", "#42", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"status":"in_progress"`) || len(*requests) != 1 {
		t.Fatalf("output = %q, requests = %d", out, len(*requests))
	}
	if _, err := runCapture(t, "task", "unblock"); err == nil {
		t.Fatal("want a usage error without a task id")
	}
}
