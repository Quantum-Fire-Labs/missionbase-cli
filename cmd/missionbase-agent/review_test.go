package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ---- task review (#349, items #544) ----

func writeTemp(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTaskReviewPostsTheCompletionMessageAndItems(t *testing.T) {
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"POST /api/v1/tasks/42/review": fixed(201, `{"task":{"id":42,"status":"review","review":{"result":"Live (337e9902)","count":2}}}`),
	})
	setAgentEnv(t, server.URL)
	bodyFile := writeTemp(t, "done.md", "Live (337e9902)\n\nDetails.\n")

	out, err := runCapture(t, "task", "review", "42", "--item", "  Reload Home ", "--body-file", bodyFile, "--item", "Undo puts it back", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if len(*requests) != 1 {
		t.Fatalf("requests = %#v, want one POST", *requests)
	}
	req := (*requests)[0]
	if req.slug != "missionbase-dev" || !strings.HasPrefix(req.payload["body"].(string), "Live (337e9902)") {
		t.Fatalf("request = %#v, want the body as the agent", req)
	}
	items, _ := req.payload["items"].([]any)
	if len(items) != 2 || items[0].(map[string]any)["line"] != "Reload Home" || items[1].(map[string]any)["line"] != "Undo puts it back" {
		t.Fatalf("items = %#v, want the two trimmed lines in order", req.payload["items"])
	}
	if _, ok := items[0].(map[string]any)["detail"]; ok {
		t.Fatalf("items = %#v, an --item has no detail", items)
	}
	for _, key := range []string{"json", "check"} {
		if _, ok := req.payload[key]; ok {
			t.Fatalf("payload = %#v, %s must not be sent", req.payload, key)
		}
	}
	if !strings.Contains(out, `"status":"review"`) {
		t.Fatalf("out = %q, want the server's task JSON", out)
	}
}

func TestTaskReviewReadsItemsWithDetailFromAFile(t *testing.T) {
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"POST /api/v1/tasks/42/review": fixed(201, `{"task":{"id":42,"status":"review"}}`),
	})
	setAgentEnv(t, server.URL)
	bodyFile := writeTemp(t, "done.md", "Shipped\n")
	itemsFile := writeTemp(t, "items.json", `[{"line": "Home shows progress", "detail": "1. Reload [Home](/)\n2. Look at the row"}, {"line": "Undo works"}]`)

	if _, err := runCapture(t, "task", "review", "42", "--body-file", bodyFile, "--items-file", itemsFile); err != nil {
		t.Fatal(err)
	}
	items, _ := (*requests)[0].payload["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("items = %#v, want two", items)
	}
	first := items[0].(map[string]any)
	if first["line"] != "Home shows progress" || first["detail"] != "1. Reload [Home](/)\n2. Look at the row" {
		t.Fatalf("first item = %#v, want its line and detail", first)
	}
}

func TestTaskReviewNeedsABodyAndWellFormedItems(t *testing.T) {
	server, requests := recordServer(t, nil)
	setAgentEnv(t, server.URL)
	bodyFile := writeTemp(t, "done.md", "Shipped\n")
	items := writeTemp(t, "items.json", `[{"line": "Look"}]`)
	typo := writeTemp(t, "typo.json", `[{"check": "Look"}]`)
	notArray := writeTemp(t, "object.json", `{"line": "Look"}`)
	eleven := []string{"task", "review", "42", "--body-file", bodyFile}
	for i := 0; i < 11; i++ {
		eleven = append(eleven, "--item", "Look")
	}

	cases := []struct {
		args []string
		want string
	}{
		{[]string{"task", "review"}, "usage: missionbase-agent task review"},
		{[]string{"task", "review", "42", "--item", "Look"}, "--body-file is required"},
		{[]string{"task", "review", "42", "--body-file", bodyFile}, "what the owner should check is required"},
		{[]string{"task", "review", "42", "--body-file", bodyFile, "--check", "Look"}, "--check is gone"},
		{[]string{"task", "review", "42", "--body-file", bodyFile, "--item", "one\ntwo"}, "is one line"},
		{[]string{"task", "review", "42", "--body-file", bodyFile, "--item", " "}, "has no line"},
		{[]string{"task", "review", "42", "--body-file", bodyFile, "--item", strings.Repeat("x", 281)}, "longer than 280"},
		{eleven, "at most 10 review items"},
		{[]string{"task", "review", "42", "--body-file", bodyFile, "--item", "Look", "--items-file", items}, "either --item or --items-file"},
		{[]string{"task", "review", "42", "--body-file", bodyFile, "--items-file", typo}, "not a valid items file"},
		{[]string{"task", "review", "42", "--body-file", bodyFile, "--items-file", notArray}, "must be a JSON array"},
		{[]string{"task", "review", "42", "--body", "Shipped"}, "unknown task review option"},
	}
	for _, tc := range cases {
		if _, err := runCapture(t, tc.args...); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%v: err = %v, want %q", tc.args, err, tc.want)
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

func TestTaskStatusAndReviewHelp(t *testing.T) {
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
	out, err = runCapture(t, "task", "review", "--help")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"your run stays open", "their notes come back as task messages", "When the owner moves", "it to Ready to Deploy (you get a task chat message), merge it into master and deploy it", "deployed"} {
		if !strings.Contains(out, want) {
			t.Fatalf("task review --help missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "complete") || strings.Contains(out, "ends your run") || strings.Contains(out, "approves") || strings.Contains(out, "In Progress") {
		t.Fatalf("task review --help still describes the old flow:\n%s", out)
	}
}
