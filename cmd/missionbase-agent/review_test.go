package main

import (
	"net/http"
	"strings"
	"testing"
)

// ---- task review is gone (#829): Review is only a status ----

func TestTaskReviewNamesTheOrdinaryCommandsAndSendsNothing(t *testing.T) {
	server, requests := recordServer(t, nil)
	setAgentEnv(t, server.URL)

	for _, args := range [][]string{
		{"task", "review", "42", "--body-file", "done.md", "--item", "Reload Home"},
		{"task", "review", "--help"},
		{"task", "review"},
	} {
		_, err := runCapture(t, args...)
		if err == nil || exitCodeFor(err) != 1 {
			t.Fatalf("%v: err = %v, want a refusal with exit 1", args, err)
		}
		for _, want := range []string{"`task review` is gone", "task message <id> --body-file PATH", "task status <id> review"} {
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("%v: err = %q, want it to name %q", args, err, want)
			}
		}
		if strings.Contains(err.Error(), "\n") {
			t.Fatalf("%v: err = %q, want one line", args, err)
		}
	}
	if len(*requests) != 0 {
		t.Fatalf("requests = %#v, want nothing sent", *requests)
	}
}

func TestAgentsCantSetTheRemovedCompleteStatus(t *testing.T) {
	server, requests := recordServer(t, nil)
	setAgentEnv(t, server.URL)

	for _, args := range [][]string{
		{"task", "complete", "42"},
		{"task", "status", "42", "complete"},
		{"task", "create", "--title", "Born done", "--project", "5", "--status", "complete"},
		{"tasks", "ls", "--project", "5", "--status", "todo,complete"},
	} {
		_, err := runCapture(t, args...)
		if err == nil || !strings.Contains(err.Error(), "complete is no longer a status: use done") || exitCodeFor(err) != 1 {
			t.Fatalf("%v: err = %v (exit %d), want the complete refusal", args, err, exitCodeFor(err))
		}
	}
	if len(*requests) != 0 {
		t.Fatalf("requests = %#v, want nothing sent", *requests)
	}
}

// Agents may set any status in the project's flow (#709): the server checks
// it, so review, ready_to_deploy, deployed and done are sent as they are.
func TestAgentsSetAnyStatusInTheFlow(t *testing.T) {
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"PATCH /api/v1/tasks/42": fixed(200, `{"task":{"id":42}}`),
		"POST /api/v1/tasks":     fixed(201, `{"task":{"id":43}}`),
	})
	setAgentEnv(t, server.URL)

	keys := []string{"review", "ready_to_deploy", "deployed", "done", "not_doing"}
	for _, key := range keys {
		if _, err := runCapture(t, "task", "status", "42", key); err != nil {
			t.Fatalf("task status %s: %v", key, err)
		}
	}
	if _, err := runCapture(t, "task", "create", "--title", "Already live", "--project", "5", "--status", "deployed"); err != nil {
		t.Fatalf("task create --status deployed: %v", err)
	}
	if len(*requests) != len(keys)+1 {
		t.Fatalf("requests = %#v", *requests)
	}
	for i, key := range keys {
		req := (*requests)[i]
		if req.method != "PATCH" || req.path != "/api/v1/tasks/42" || len(req.payload) != 1 || req.payload["status"] != key {
			t.Fatalf("task status %s: request = %#v", key, req)
		}
	}
	if created := (*requests)[len(keys)]; created.method != "POST" || created.payload["status"] != "deployed" {
		t.Fatalf("task create: request = %#v", created)
	}
}

func TestTaskStatusRejectedByTheFlowShowsTheServerError(t *testing.T) {
	server, _ := recordServer(t, map[string]func(*http.Request) (int, string){
		"PATCH /api/v1/tasks/42": fixed(422, `{"error":{"code":"validation_error","message":"status must be one of: backlog, todo, planning, in_progress, done, not_doing (Engage Spot uses the simple flow)"}}`),
	})
	setAgentEnv(t, server.URL)

	_, err := runCapture(t, "task", "status", "42", "review")
	if err == nil || !strings.Contains(err.Error(), "Engage Spot uses the simple flow") || exitCodeFor(err) != 1 {
		t.Fatalf("err = %v (exit %d), want the server's flow error", err, exitCodeFor(err))
	}
}

func TestTaskStatusHelp(t *testing.T) {
	setAgentEnv(t, "http://127.0.0.1:1")
	out, err := runCapture(t, "task", "status", "--help")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"triage, backlog, todo, blocked, planning, in_progress, review, ready_to_deploy, deployed,\n  done, not_doing", "project flow decides", "projects task-statuses <project-id>"} {
		if !strings.Contains(out, want) {
			t.Fatalf("task status --help missing %q:\n%s", want, out)
		}
	}
}
