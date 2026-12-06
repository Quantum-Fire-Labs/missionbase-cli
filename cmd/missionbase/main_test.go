package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAgentActorModeBlocksUserActingCommands(t *testing.T) {
	t.Setenv("MISSIONBASE_ACTOR_MODE", "agent")
	t.Setenv("MISSIONBASE_AGENT_SLUG", "missionbase-dev")

	err := run([]string{"me"})
	if err == nil || !strings.Contains(err.Error(), "locked to Missionbase agent \"missionbase-dev\"") {
		t.Fatalf("err = %v", err)
	}

	if err := run([]string{"version"}); err != nil {
		t.Fatalf("version should remain available: %v", err)
	}
}

func TestMeUsesUserEndpointOnly(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.URL.Path != "/api/v1/users/me" {
			t.Fatalf("path = %s, want /api/v1/users/me", r.URL.Path)
		}
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "" {
			t.Fatalf("agent slug header = %q, want empty", got)
		}
		_, _ = w.Write([]byte(`{"user":{"id":1}}`))
	}))
	defer server.Close()

	setUserEnv(t, server.URL)
	if err := run([]string{"me"}); err != nil {
		t.Fatalf("run me: %v", err)
	}
	if !called {
		t.Fatal("server was not called")
	}
}

func TestWorkUsesUserWorkEndpointWithoutAgentHeader(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.URL.Path != "/api/v1/users/work" {
			t.Fatalf("path = %s, want /api/v1/users/work", r.URL.Path)
		}
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "" {
			t.Fatalf("agent slug header = %q, want empty", got)
		}
		_, _ = w.Write([]byte(`{"user":{"id":1},"tasks":[],"unread_conversations":[],"meta":{"total":0}}`))
	}))
	defer server.Close()

	setUserEnv(t, server.URL)
	if err := run([]string{"work"}); err != nil {
		t.Fatalf("run work: %v", err)
	}
	if !called {
		t.Fatal("server was not called")
	}
}

func TestScratchpadCommandsUseUserScopedEndpoint(t *testing.T) {
	bodyFile := filepath.Join(t.TempDir(), "scratchpad.md")
	if err := os.WriteFile(bodyFile, []byte("<p>From file</p>"), 0o600); err != nil {
		t.Fatal(err)
	}

	seen := map[string]bool{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "" {
			t.Fatalf("agent slug header = %q, want empty", got)
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/scratchpad":
			seen["show"] = true
		case "PATCH /api/v1/scratchpad":
			seen["edit"] = true
			var payload map[string]string
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			if payload["scratchpad"] != "<p>From file</p>" {
				t.Fatalf("scratchpad payload = %q", payload["scratchpad"])
			}
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.String())
		}
		_, _ = w.Write([]byte(`{"scratchpad":{"plain_text":"ok"}}`))
	}))
	defer server.Close()

	setUserEnv(t, server.URL)
	if err := run([]string{"scratchpad", "show"}); err != nil {
		t.Fatalf("run scratchpad show: %v", err)
	}
	if err := run([]string{"scratchpad", "edit", "--body-file", bodyFile}); err != nil {
		t.Fatalf("run scratchpad edit: %v", err)
	}
	for _, key := range []string{"show", "edit"} {
		if !seen[key] {
			t.Fatalf("%s request was not seen", key)
		}
	}
}

func TestUserModeIgnoresAgentDirectoryConfigAndHeader(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "" {
			t.Fatalf("agent slug header = %q, want empty", got)
		}
		if r.URL.Path != "/api/v1/projects" {
			t.Fatalf("path = %s, want /api/v1/projects", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"projects":[]}`))
	}))
	defer server.Close()

	setUserEnv(t, server.URL)
	agentConfig := filepath.Join(t.TempDir(), "agent-config.json")
	if err := os.WriteFile(agentConfig, []byte(`{"base_url":"http://127.0.0.1:1","agent_slug":"agent-from-directory"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MISSIONBASE_AGENT_CONFIG", agentConfig)
	t.Setenv("MISSIONBASE_AGENT_SLUG", "agent-from-env")
	if err := run([]string{"projects"}); err != nil {
		t.Fatalf("run projects: %v", err)
	}
}

func TestSidebarCommandsUseUserScopedEndpointWithoutAgentHeader(t *testing.T) {
	seen := map[string]bool{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "" {
			t.Fatalf("agent slug header = %q, want empty", got)
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/sidebar_pins":
			seen["pins"] = true
		case "POST /api/v1/sidebar_pins":
			seen["pin"] = true
			var payload map[string]string
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			if payload["type"] != "project_file" || payload["id"] != "42" {
				t.Fatalf("payload = %#v", payload)
			}
		case "DELETE /api/v1/sidebar_pins":
			seen["unpin"] = true
			if r.URL.Query().Get("type") != "project_file" || r.URL.Query().Get("id") != "42" {
				t.Fatalf("query = %s", r.URL.RawQuery)
			}
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.String())
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	setUserEnv(t, server.URL)
	commands := [][]string{
		{"sidebar", "pins"},
		{"sidebar", "pin", "--type", "project_file", "--id", "42"},
		{"sidebar", "unpin", "--type", "project_file", "--id", "42"},
	}
	for _, command := range commands {
		if err := run(command); err != nil {
			t.Fatalf("run %v: %v", command, err)
		}
	}
	for _, key := range []string{"pins", "pin", "unpin"} {
		if !seen[key] {
			t.Fatalf("%s request was not seen", key)
		}
	}
}

func TestProjectsTasksBuildsQuery(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/projects/42/tasks" {
			t.Fatalf("path = %s, want /api/v1/projects/42/tasks", r.URL.Path)
		}
		query := r.URL.Query()
		for key, want := range map[string]string{
			"status":          "todo",
			"status_category": "open",
			"page":            "2",
			"per_page":        "25",
		} {
			if got := query.Get(key); got != want {
				t.Fatalf("%s query = %q, want %q", key, got, want)
			}
		}
		if query.Has("task_status_ids") {
			t.Fatalf("task_status_ids must not be sent: %s", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"tasks":[]}`))
	}))
	defer server.Close()

	setUserEnv(t, server.URL)
	if err := run([]string{"projects", "tasks", "42", "--status", "todo", "--status-category", "open", "--page", "2", "--per-page", "25"}); err != nil {
		t.Fatalf("run projects tasks: %v", err)
	}
}

func TestReadOnlyCommandDispatchRepresentativeEndpoints(t *testing.T) {
	tests := []struct {
		name string
		args []string
		path string
	}{
		{"work", []string{"work"}, "/api/v1/users/work"},
		{"projects", []string{"projects"}, "/api/v1/projects"},
		{"project show", []string{"project", "show", "4"}, "/api/v1/projects/4"},
		{"project tasks", []string{"projects", "tasks", "4"}, "/api/v1/projects/4/tasks"},
		{"project discussions", []string{"projects", "discussions", "4", "--page", "3", "--per-page", "10"}, "/api/v1/projects/4/discussions"},
		{"project statuses", []string{"projects", "statuses", "4"}, "/api/v1/projects/4/task_statuses"},
		{"project task-statuses", []string{"projects", "task-statuses", "4"}, "/api/v1/projects/4/task_statuses"},
		{"tasks assigned", []string{"tasks", "assigned", "--page", "1"}, "/api/v1/tasks/assigned"},
		{"tasks visible", []string{"tasks", "visible", "--per-page", "5"}, "/api/v1/tasks"},
		{"task show", []string{"task", "show", "99"}, "/api/v1/tasks/99"},
		{"task messages", []string{"task", "messages", "99", "--limit", "7"}, "/api/v1/tasks/99/comments"},
		{"task comments legacy alias", []string{"task", "comments", "99"}, "/api/v1/tasks/99/comments"},
		{"conversations", []string{"conversations", "--page", "2"}, "/api/v1/conversations"},
		{"discussion show", []string{"discussion", "show", "abc", "--limit", "6"}, "/api/v1/conversations/abc"},
		{"conversation show deprecated alias", []string{"conversation", "show", "abc", "--limit", "6"}, "/api/v1/conversations/abc"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != tt.path {
					t.Fatalf("path = %s, want %s", r.URL.Path, tt.path)
				}
				_, _ = w.Write([]byte(`{"ok":true}`))
			}))
			defer server.Close()
			setUserEnv(t, server.URL)
			if err := run(tt.args); err != nil {
				t.Fatalf("run %v: %v", tt.args, err)
			}
		})
	}
}

func TestNotesSearchUsesVerifiedQueryParams(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/notes/search" {
			t.Fatalf("path = %s, want /api/v1/notes/search", r.URL.Path)
		}
		query := r.URL.Query()
		if got := query.Get("query"); got != "planning" {
			t.Fatalf("query = %q, want planning", got)
		}
		if len(query) != 1 {
			t.Fatalf("query = %v, want only query", query)
		}
		if got := query.Get("q"); got != "" {
			t.Fatalf("q query = %q, want empty; Rails endpoint uses query", got)
		}
		_, _ = w.Write([]byte(`{"notes":[]}`))
	}))
	defer server.Close()

	setUserEnv(t, server.URL)
	if err := run([]string{"notes", "search", "planning"}); err != nil {
		t.Fatalf("run notes search: %v", err)
	}
}

func TestDocumentCommandsCreateShowUpdate(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		switch calls {
		case 1:
			if r.Method != http.MethodPost || r.URL.Path != "/api/v1/projects/42/documents" {
				t.Fatalf("first request = %s %s", r.Method, r.URL.Path)
			}
			var payload map[string]string
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			if payload["title"] != "Plan" || payload["body"] != "line1\nline2" {
				t.Fatalf("payload = %#v", payload)
			}
			_, _ = w.Write([]byte(`{"document":{"id":9}}`))
		case 2:
			if r.Method != http.MethodGet || r.URL.Path != "/api/v1/documents/9" {
				t.Fatalf("second request = %s %s", r.Method, r.URL.Path)
			}
			if got := r.URL.Query().Get("format"); got != "html" {
				t.Fatalf("format = %q, want html", got)
			}
			_, _ = w.Write([]byte(`{"document":{"id":9}}`))
		case 3:
			if r.Method != http.MethodPatch || r.URL.Path != "/api/v1/documents/9" {
				t.Fatalf("third request = %s %s", r.Method, r.URL.Path)
			}
			var payload map[string]string
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			if payload["title"] != "Plan v2" || payload["body"] != "updated" {
				t.Fatalf("payload = %#v", payload)
			}
			_, _ = w.Write([]byte(`{"document":{"id":9}}`))
		default:
			t.Fatalf("unexpected request %d: %s %s", calls, r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	setUserEnv(t, server.URL)
	if err := run([]string{"projects", "documents", "create", "42", "--title", "Plan", "--body", `line1\nline2`}); err != nil {
		t.Fatalf("run document create: %v", err)
	}
	if err := run([]string{"document", "show", "9", "--format", "html"}); err != nil {
		t.Fatalf("run document show: %v", err)
	}
	if err := run([]string{"document", "update", "9", "--title", "Plan v2", "--body", "updated"}); err != nil {
		t.Fatalf("run document update: %v", err)
	}
}

func TestRawWriteHelpersWarnValidateAndUseUserEndpoints(t *testing.T) {
	if err := run([]string{"post", "/tasks", "--json", `{}`}); err == nil || !strings.Contains(err.Error(), "/api/") {
		t.Fatalf("raw post path err = %v, want /api/ validation", err)
	}
	if err := run([]string{"patch", "/api/v1/tasks/1", "--json", `{bad}`}); err == nil || !strings.Contains(err.Error(), "valid JSON") {
		t.Fatalf("raw patch json err = %v, want JSON validation", err)
	}

	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "" {
			t.Fatalf("agent slug header = %q, want empty", got)
		}
		switch calls {
		case 1:
			if r.Method != http.MethodPost || r.URL.Path != "/api/v1/custom" {
				t.Fatalf("first request = %s %s", r.Method, r.URL.Path)
			}
			body, _ := io.ReadAll(r.Body)
			if string(body) != `{"ok":true}` {
				t.Fatalf("body = %s", body)
			}
		case 2:
			if r.Method != http.MethodPatch || r.URL.Path != "/api/v1/custom/1" {
				t.Fatalf("second request = %s %s", r.Method, r.URL.Path)
			}
		case 3:
			if r.Method != http.MethodDelete || r.URL.Path != "/api/v1/custom/1" {
				t.Fatalf("third request = %s %s", r.Method, r.URL.Path)
			}
		default:
			t.Fatalf("unexpected request %d", calls)
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()
	setUserEnv(t, server.URL)
	if err := run([]string{"post", "/api/v1/custom", "--json", `{"ok":true}`}); err != nil {
		t.Fatalf("run raw post: %v", err)
	}
	if err := run([]string{"patch", "/api/v1/custom/1", "--json", `{}`}); err != nil {
		t.Fatalf("run raw patch: %v", err)
	}
	if err := run([]string{"delete", "/api/v1/custom/1"}); err != nil {
		t.Fatalf("run raw delete: %v", err)
	}

	stdout := captureStdout(t, func() { _ = run([]string{"post", "/api/v1/custom", "--help"}) })
	if !strings.Contains(stdout, "signed-in Missionbase user") || !strings.Contains(stdout, "Prefer high-level commands") {
		t.Fatalf("raw help missing warning: %s", stdout)
	}
}

func TestUsersLookupSendsEmailHandleOrNothing(t *testing.T) {
	var queries []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/users/lookup" {
			t.Fatalf("path = %s, want /api/v1/users/lookup", r.URL.Path)
		}
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "" {
			t.Fatalf("agent slug header = %q, want empty", got)
		}
		queries = append(queries, r.URL.RawQuery)
		_, _ = w.Write([]byte(`{"user":{"id":42}}`))
	}))
	defer server.Close()

	setUserEnv(t, server.URL)
	for _, args := range [][]string{
		{"users", "lookup"},
		{"users", "lookup", "daniel@example.com"},
		{"users", "lookup", "@DanielLemky"},
		{"users", "lookup", "42"},
	} {
		if err := run(args); err != nil {
			t.Fatalf("run %v: %v", args, err)
		}
	}
	want := []string{"", "email=daniel%40example.com", "handle=%40DanielLemky", "handle=42"}
	if strings.Join(queries, "|") != strings.Join(want, "|") {
		t.Fatalf("queries = %#v, want %#v", queries, want)
	}
}

func TestTaskAssignNumericUserPostsAssignment(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/tasks/123/assignments" {
			t.Fatalf("path = %s, want assignment endpoint", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if payload["user_id"] != "42" {
			t.Fatalf("user_id = %q, want 42", payload["user_id"])
		}
		_, _ = w.Write([]byte(`{"assignment":{"task_id":123}}`))
	}))
	defer server.Close()

	setUserEnv(t, server.URL)
	if err := run([]string{"task", "assign", "123", "--user", "42"}); err != nil {
		t.Fatalf("run task assign: %v", err)
	}
}

func TestTaskAssignMentionResolvesThroughUsersLookup(t *testing.T) {
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.RequestURI())
		switch r.URL.Path {
		case "/api/v1/users/lookup":
			_, _ = w.Write([]byte(`{"user":{"id":42,"username":"DanielLemky","handle":"DanielLemky"}}`))
		case "/api/v1/tasks/123/assignments", "/api/v1/tasks/123/assignments/42", "/api/v1/tasks/123/participants":
			var payload map[string]string
			if r.Method == http.MethodPost {
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					t.Fatal(err)
				}
				if payload["user_id"] != "42" || len(payload) != 1 {
					t.Fatalf("payload = %#v, want only user_id 42", payload)
				}
			}
			_, _ = w.Write([]byte(`{"ok":true}`))
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()

	setUserEnv(t, server.URL)
	for _, args := range [][]string{
		{"task", "assign", "123", "--user", "@DanielLemky"},
		{"task", "unassign", "123", "--user", "@DanielLemky"},
		{"task", "participants", "add", "123", "--user", "@DanielLemky"},
	} {
		if err := run(args); err != nil {
			t.Fatalf("run %v: %v", args, err)
		}
	}
	want := []string{
		"GET /api/v1/users/lookup?handle=%40DanielLemky",
		"POST /api/v1/tasks/123/assignments",
		"GET /api/v1/users/lookup?handle=%40DanielLemky",
		"DELETE /api/v1/tasks/123/assignments/42",
		"GET /api/v1/users/lookup?handle=%40DanielLemky",
		"POST /api/v1/tasks/123/participants",
	}
	if strings.Join(requests, "\n") != strings.Join(want, "\n") {
		t.Fatalf("requests = %#v, want %#v", requests, want)
	}
}

func TestRemovedTeamAndWeekCommandsAndFlags(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("unexpected request %s %s", r.Method, r.URL.String())
	}))
	defer server.Close()
	setUserEnv(t, server.URL)

	tests := []struct {
		args []string
		want string
	}{
		{[]string{"teams"}, `unknown command "teams"`},
		{[]string{"team", "show", "1"}, `unknown command "team"`},
		{[]string{"team", "members", "1"}, `unknown command "team"`},
		{[]string{"week", "show", "--team", "1"}, `unknown command "week"`},
		{[]string{"projects", "--team", "1"}, `unknown projects option "--team"`},
		{[]string{"notes", "search", "plan", "--team", "1"}, `unknown notes search option "--team"`},
		{[]string{"users", "lookup", "@DanielLemky", "--team", "1"}, `unknown users lookup option "--team"`},
		{[]string{"task", "assign", "123", "--user", "42", "--team", "1"}, `unknown task assign option "--team"`},
		{[]string{"task", "unassign", "123", "--user", "42", "--team", "1"}, `unknown task unassign option "--team"`},
		{[]string{"task", "participants", "add", "123", "--user", "42", "--team", "1"}, `unknown task participants add option "--team"`},
		{[]string{"pi", "--team", "Quantum"}, `unknown pi option "--team"`},
	}
	for _, tt := range tests {
		err := run(tt.args)
		if err == nil || err.Error() != tt.want {
			t.Fatalf("run %v: err = %v, want %q", tt.args, err, tt.want)
		}
	}
}

func TestTaskParticipantsListAndAddUser(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		switch calls {
		case 1:
			if r.URL.Path != "/api/v1/tasks/123/participants" || r.Method != http.MethodGet {
				t.Fatalf("first request = %s %s", r.Method, r.URL.Path)
			}
			_, _ = w.Write([]byte(`{"participants":[]}`))
		case 2:
			if r.URL.Path != "/api/v1/tasks/123/participants" || r.Method != http.MethodPost {
				t.Fatalf("second request = %s %s", r.Method, r.URL.Path)
			}
			var payload map[string]string
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			if payload["user_id"] != "42" {
				t.Fatalf("user_id = %q, want 42", payload["user_id"])
			}
			_, _ = w.Write([]byte(`{"participant":{"user_id":42}}`))
		default:
			t.Fatalf("unexpected extra request %s", r.URL.Path)
		}
	}))
	defer server.Close()

	setUserEnv(t, server.URL)
	if err := run([]string{"task", "participants", "list", "123"}); err != nil {
		t.Fatalf("run participants list: %v", err)
	}
	if err := run([]string{"task", "participants", "add", "123", "--user", "42"}); err != nil {
		t.Fatalf("run participants add: %v", err)
	}
}

func TestUsageErrors(t *testing.T) {
	tests := [][]string{
		{"projects", "tasks"},
		{"projects", "tasks", "1", "--status-category", "later"},
		{"task", "messages"},
		{"conversations", "--page"},
		{"conversation", "show"},
	}
	for _, args := range tests {
		if err := run(args); err == nil {
			t.Fatalf("run %v succeeded, want error", args)
		}
	}
}

func TestProjectsFilesUserCommandsUseFileApiWithoutAgentHeader(t *testing.T) {
	var sawVersions, sawUploadVersion, sawDownloadVersion bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "" {
			t.Fatalf("agent slug header = %q, want empty", got)
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/2/files":
			if got := r.URL.Query().Get("filter"); got != "files" {
				t.Fatalf("filter = %q", got)
			}
			_, _ = w.Write([]byte(`{"files":[]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/projects/2/files":
			if err := r.ParseMultipartForm(1024 * 1024); err != nil {
				t.Fatalf("parse multipart: %v", err)
			}
			if len(r.MultipartForm.File["file"]) != 1 {
				t.Fatalf("file count = %d, want 1", len(r.MultipartForm.File["file"]))
			}
			_, _ = w.Write([]byte(`{"file":{"id":88}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/2/files/88/download":
			_, _ = w.Write([]byte("user-download"))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/2/files/88/versions":
			sawVersions = true
			_, _ = w.Write([]byte(`{"versions":[{"id":9,"version_number":1}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/projects/2/files/88/versions":
			sawUploadVersion = true
			if err := r.ParseMultipartForm(1024 * 1024); err != nil {
				t.Fatalf("parse version multipart: %v", err)
			}
			if len(r.MultipartForm.File["file"]) != 1 {
				t.Fatalf("version file count = %d, want 1", len(r.MultipartForm.File["file"]))
			}
			_, _ = w.Write([]byte(`{"version":{"id":10}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/2/files/88/versions/9/download":
			sawDownloadVersion = true
			_, _ = w.Write([]byte("user-version-download"))
		default:
			t.Fatalf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()
	setUserEnv(t, server.URL)
	upload := filepath.Join(t.TempDir(), "upload.txt")
	if err := os.WriteFile(upload, []byte("upload-body"), 0o644); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(t.TempDir(), "download.txt")

	if err := run([]string{"projects", "files", "2", "--filter", "files"}); err != nil {
		t.Fatalf("run list: %v", err)
	}
	if err := run([]string{"projects", "files", "upload", "2", "--file", upload}); err != nil {
		t.Fatalf("run upload: %v", err)
	}
	if err := run([]string{"projects", "files", "download", "2", "88", "--output", output}); err != nil {
		t.Fatalf("run download: %v", err)
	}
	if got, err := os.ReadFile(output); err != nil || string(got) != "user-download" {
		t.Fatalf("download output = %q, %v", got, err)
	}
	if err := run([]string{"projects", "files", "versions", "2", "88"}); err != nil {
		t.Fatalf("run versions: %v", err)
	}
	if err := run([]string{"projects", "files", "upload-version", "2", "88", "--file", upload}); err != nil {
		t.Fatalf("run upload-version: %v", err)
	}
	versionOutput := filepath.Join(t.TempDir(), "version.txt")
	if err := run([]string{"projects", "files", "download", "2", "88", "--output", versionOutput, "--version", "9"}); err != nil {
		t.Fatalf("run version download: %v", err)
	}
	if got, err := os.ReadFile(versionOutput); err != nil || string(got) != "user-version-download" {
		t.Fatalf("version download output = %q, %v", got, err)
	}
	if !sawVersions || !sawUploadVersion || !sawDownloadVersion {
		t.Fatalf("saw versions/uploadVersion/downloadVersion = %v/%v/%v", sawVersions, sawUploadVersion, sawDownloadVersion)
	}
}

func TestHelpShowsUserWorkflowCommands(t *testing.T) {
	stdout := captureStdout(t, func() { _ = run([]string{"--help"}) })
	for _, want := range []string{"work", "users lookup [@mention|email|user-id]", "projects tasks <project-id>", "projects documents create <project-id>", "project show <project-id>", "notes search <query>", "document show <document-id>", "tasks assigned", "task assign <task-id>", "task participants list <task-id>", "task messages <task-id>", "conversations", "discussion show <discussion-id>", "raw post/patch/delete helpers act as your signed-in Missionbase user"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("help missing %q:\n%s", want, stdout)
		}
	}
	for _, gone := range []string{"team", "week "} {
		if strings.Contains(strings.ToLower(stdout), gone) {
			t.Fatalf("help still mentions %q:\n%s", gone, stdout)
		}
	}
}

func setUserEnv(t *testing.T, baseURL string) {
	t.Helper()
	t.Setenv("MISSIONBASE_BASE_URL", baseURL)
	t.Setenv("MISSIONBASE_TOKEN", "user-token")
	t.Setenv("MISSIONBASE_CREDENTIALS", filepath.Join(t.TempDir(), "credentials"))
}

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	original := os.Stdout
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = writer
	fn()
	_ = writer.Close()
	os.Stdout = original
	body, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestTaskCreatePostsJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/tasks" {
			t.Fatalf("%s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "" {
			t.Fatalf("agent slug header = %q, want empty", got)
		}
		if got := r.Header.Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
			t.Fatalf("content type = %q", got)
		}
		body, _ := io.ReadAll(r.Body)
		for _, want := range []string{`"title":"Write"`, `"project_id":"2"`, `"body":"line1\nline2"`} {
			if !strings.Contains(string(body), want) {
				t.Fatalf("body missing %s: %s", want, body)
			}
		}
		if strings.Contains(string(body), "box") {
			t.Fatalf("body still names a box: %s", body)
		}
		_, _ = w.Write([]byte(`{"task":{"id":123}}`))
	}))
	defer server.Close()
	setUserEnv(t, server.URL)
	if err := run([]string{"task", "create", "--title", "Write", "--project", "2", "--body", `line1\nline2`}); err != nil {
		t.Fatalf("run task create: %v", err)
	}
	if err := run([]string{"task", "create", "--title", "Write", "--box", "2"}); err == nil || !strings.Contains(err.Error(), `unknown task create option "--box"`) {
		t.Fatalf("task create --box: err = %v, want unknown option", err)
	}
}

func TestTaskCompletePatchesCompleteEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "" {
			t.Fatalf("agent slug header = %q, want empty", got)
		}
		if r.Method == http.MethodGet && r.URL.Path == "/api/v1/users/me" {
			_, _ = w.Write([]byte(`{"user":{"id":44}}`))
			return
		}
		if r.Method != http.MethodPatch || r.URL.Path != "/api/v1/tasks/123/complete" {
			t.Fatalf("%s %s", r.Method, r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `"acting_as_user_id":44`) {
			t.Fatalf("body = %s", body)
		}
		_, _ = w.Write([]byte(`{"task":{"id":123,"status":"complete"}}`))
	}))
	defer server.Close()
	setUserEnv(t, server.URL)
	if err := run([]string{"task", "complete", "123"}); err != nil {
		t.Fatalf("run task complete: %v", err)
	}
}

func TestTaskMessageUsesMultipartWithAttachment(t *testing.T) {
	png := filepath.Join(t.TempDir(), "image.png")
	if err := os.WriteFile(png, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}, 0o600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/tasks/123/comments" {
			t.Fatalf("%s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Content-Type"); !strings.HasPrefix(got, "multipart/form-data") {
			t.Fatalf("content type = %q", got)
		}
		if err := r.ParseMultipartForm(6 << 20); err != nil {
			t.Fatalf("ParseMultipartForm: %v", err)
		}
		if got := r.FormValue("message"); got != "hello\nthere" {
			t.Fatalf("message = %q", got)
		}
		if got := r.FormValue("attachment_blobs[]"); got != "signed-1" {
			t.Fatalf("blob = %q", got)
		}
		if len(r.MultipartForm.File["attachments[]"]) != 1 {
			t.Fatalf("attachments = %#v", r.MultipartForm.File)
		}
		_, _ = w.Write([]byte(`{"comment":{"id":9}}`))
	}))
	defer server.Close()
	setUserEnv(t, server.URL)
	if err := run([]string{"task", "message", "123", "--body", `hello\nthere`, "--attach", png, "--attach-blob", "signed-1"}); err != nil {
		t.Fatalf("run task message: %v", err)
	}
}

func TestDiscussionConvertPostsPayload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/conversations/456/task_conversion" {
			t.Fatalf("%s %s", r.Method, r.URL.Path)
		}
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode payload: %v", err)
		}
		if payload["title"] != "Converted" || payload["deadline"] != "2026-07-15" || payload["assign_to_agent_slug"] != "missionbase-dev" {
			t.Fatalf("payload = %#v", payload)
		}
		_, _ = w.Write([]byte(`{"task":{"id":99}}`))
	}))
	defer server.Close()
	setUserEnv(t, server.URL)
	if err := run([]string{"discussion", "convert", "456", "--title", "Converted", "--deadline", "2026-07-15", "--assign-agent", "missionbase-dev"}); err != nil {
		t.Fatalf("run discussion convert: %v", err)
	}
}

func TestConversationMessagePostsJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/conversations/1/comments" {
			t.Fatalf("%s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
			t.Fatalf("content type = %q", got)
		}
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `"message":"hi"`) {
			t.Fatalf("body = %s", body)
		}
		_, _ = w.Write([]byte(`{"comment":{"id":10}}`))
	}))
	defer server.Close()
	setUserEnv(t, server.URL)
	if err := run([]string{"discussion", "message", "1", "--message", "hi"}); err != nil {
		t.Fatalf("run discussion message: %v", err)
	}
}

func TestRemovedTaskStatusIDFlagsFailBeforeSending(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s %s", r.Method, r.URL.String())
	}))
	defer server.Close()
	setUserEnv(t, server.URL)

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"projects", "tasks", "42", "--task-status-ids", "7,8"}, "--task-status-ids was removed"},
		{[]string{"task", "create", "--title", "T", "--project", "2", "--task-status-id", "9"}, "--task-status-id was removed"},
		{[]string{"task", "update", "5", "--task-status-id", "9"}, "--task-status-id was removed"},
		{[]string{"discussion", "convert", "5", "--task-status-id", "9"}, "--task-status-id was removed"},
	} {
		err := run(tc.args)
		if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "--status") {
			t.Fatalf("%v: err = %v, want %q pointing to --status", tc.args, err, tc.want)
		}
	}

	stdout := captureStdout(t, func() { printHelp() })
	if strings.Contains(stdout, "task-status-id") {
		t.Fatalf("help still mentions task status ids:\n%s", stdout)
	}
}

func TestTaskCreateAndStatusSendPlanningKey(t *testing.T) {
	var payloads []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		payloads = append(payloads, r.Method+" "+r.URL.Path+" "+string(body))
		_, _ = w.Write([]byte(`{"task":{"id":123,"status":"planning"}}`))
	}))
	defer server.Close()
	setUserEnv(t, server.URL)

	if err := run([]string{"task", "create", "--title", "Plan it", "--project", "2", "--status", "planning"}); err != nil {
		t.Fatalf("run task create: %v", err)
	}
	if err := run([]string{"task", "status", "123", "planning"}); err != nil {
		t.Fatalf("run task status: %v", err)
	}
	if len(payloads) != 2 || !strings.HasPrefix(payloads[0], "POST /api/v1/tasks ") || !strings.Contains(payloads[0], `"status":"planning"`) ||
		payloads[1] != `PATCH /api/v1/tasks/123 {"status":"planning"}` {
		t.Fatalf("requests = %q", payloads)
	}
}

func TestTaskStatusSessionSendsPlanningMode(t *testing.T) {
	var payloads []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		payloads = append(payloads, r.Method+" "+r.URL.Path+" "+string(body))
		_, _ = w.Write([]byte(`{"task":{"id":123,"status":"planning","planning_mode":"session"}}`))
	}))
	defer server.Close()
	setUserEnv(t, server.URL)

	if err := run([]string{"task", "status", "123", "planning", "--session"}); err != nil {
		t.Fatalf("run task status: %v", err)
	}
	if len(payloads) != 1 || payloads[0] != `PATCH /api/v1/tasks/123 {"planning_mode":"session","status":"planning"}` {
		t.Fatalf("requests = %q", payloads)
	}
}

func TestTaskCommandsRefuseNeedsAttentionBeforeSending(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
	}))
	defer server.Close()
	setUserEnv(t, server.URL)

	for _, args := range [][]string{
		{"task", "status", "123", "needs_attention"},
		{"task", "create", "--title", "Plan it", "--status", "needs_attention"},
		{"task", "update", "123", "--status", "needs_attention"},
	} {
		if err := run(args); err == nil || !strings.Contains(err.Error(), "needs_attention is no longer a status") {
			t.Fatalf("%v: err = %v", args, err)
		}
	}
}

func TestTaskCommandsRefuseCompleteBeforeSending(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
	}))
	defer server.Close()
	setUserEnv(t, server.URL)

	for _, args := range [][]string{
		{"task", "status", "123", "complete"},
		{"task", "create", "--title", "Born done", "--status", "complete"},
		{"task", "update", "123", "--status", "complete"},
	} {
		if err := run(args); err == nil || err.Error() != "complete is no longer a status: use done" {
			t.Fatalf("%v: err = %v", args, err)
		}
	}
}

func TestTaskStatusDonePatchesCompleteEndpointAndOthersPatchTheTask(t *testing.T) {
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/api/v1/users/me" {
			_, _ = w.Write([]byte(`{"user":{"id":44}}`))
			return
		}
		body, _ := io.ReadAll(r.Body)
		requests = append(requests, r.Method+" "+r.URL.Path+" "+string(body))
		_, _ = w.Write([]byte(`{"task":{"id":123}}`))
	}))
	defer server.Close()
	setUserEnv(t, server.URL)

	if err := run([]string{"task", "status", "123", "done"}); err != nil {
		t.Fatalf("task status done: %v", err)
	}
	if err := run([]string{"task", "status", "123", "ready_to_deploy"}); err != nil {
		t.Fatalf("task status ready_to_deploy: %v", err)
	}
	want := []string{
		`PATCH /api/v1/tasks/123/complete {"acting_as_user_id":44}`,
		`PATCH /api/v1/tasks/123 {"status":"ready_to_deploy"}`,
	}
	if len(requests) != len(want) {
		t.Fatalf("requests = %q, want %q", requests, want)
	}
	for i := range want {
		if strings.TrimSpace(requests[i]) != want[i] {
			t.Fatalf("request %d = %q, want %q", i, requests[i], want[i])
		}
	}
}

func TestTaskStatusHelpListsKeysAndTheFlow(t *testing.T) {
	out := captureStdout(t, func() {
		if err := run([]string{"task", "status", "--help"}); err != nil {
			t.Fatal(err)
		}
	})
	for _, want := range []string{"triage, backlog, todo, blocked, planning, in_progress, review, ready_to_deploy, deployed,\n  done, not_doing", "project flow decides", "missionbase projects task-statuses <project-id>"} {
		if !strings.Contains(out, want) {
			t.Fatalf("task status --help missing %q:\n%s", want, out)
		}
	}
}

func TestTaskUpdateProjectSendsOnlyProjectID(t *testing.T) {
	var payloads []map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/api/v1/tasks/5" {
			t.Fatalf("%s %s", r.Method, r.URL.Path)
		}
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		payloads = append(payloads, payload)
		_, _ = w.Write([]byte(`{"task":{"id":5}}`))
	}))
	defer server.Close()
	setUserEnv(t, server.URL)

	if err := run([]string{"task", "update", "5", "--project", "9"}); err != nil {
		t.Fatalf("run task update --project: %v", err)
	}
	if len(payloads) != 1 || len(payloads[0]) != 1 || payloads[0]["project_id"] != "9" {
		t.Fatalf("payloads = %#v, want only project_id 9", payloads)
	}
	if err := run([]string{"task", "update", "5", "--box", "9"}); err == nil || !strings.Contains(err.Error(), `unknown task update option "--box"`) {
		t.Fatalf("task update --box: err = %v, want unknown option", err)
	}
	if len(payloads) != 1 {
		t.Fatalf("task update --box sent a request")
	}
}

// Boxes are projects with no old names left: the box commands are unknown.
func TestBoxCommandsAreGone(t *testing.T) {
	setUserEnv(t, "http://127.0.0.1:1")
	for _, args := range [][]string{{"boxes"}, {"boxes", "tasks", "4"}, {"box", "show", "4"}} {
		if err := run(args); err == nil || !strings.Contains(err.Error(), `unknown command "`+args[0]+`"`) {
			t.Fatalf("run %v: err = %v, want unknown command", args, err)
		}
	}
}

// Start dates (Missionbase #352): a Backlog task's start_on, the day it moves to To Do.
func TestTaskStartOnFlagsSendStartOn(t *testing.T) {
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests = append(requests, r.Method+" "+r.URL.Path+" "+string(body))
		_, _ = w.Write([]byte(`{"task":{"id":5,"status":"backlog","start_on":"2026-11-26"}}`))
	}))
	defer server.Close()
	setUserEnv(t, server.URL)

	if err := run([]string{"task", "create", "--title", "Later", "--project", "2", "--start-on", "2026-11-26", "--status", "backlog"}); err != nil {
		t.Fatalf("task create --start-on: %v", err)
	}
	if err := run([]string{"task", "update", "5", "--status", "backlog", "--start-on", "2026-11-26"}); err != nil {
		t.Fatalf("task update --start-on: %v", err)
	}
	if err := run([]string{"task", "update", "5", "--no-start-on"}); err != nil {
		t.Fatalf("task update --no-start-on: %v", err)
	}

	if len(requests) != 3 {
		t.Fatalf("requests = %q", requests)
	}
	for _, want := range []string{`"start_on":"2026-11-26"`, `"status":"backlog"`, `"title":"Later"`} {
		if !strings.Contains(requests[0], want) {
			t.Fatalf("create request missing %s: %s", want, requests[0])
		}
	}
	if requests[1] != `PATCH /api/v1/tasks/5 {"start_on":"2026-11-26","status":"backlog"}` {
		t.Fatalf("update request = %s", requests[1])
	}
	if requests[2] != `PATCH /api/v1/tasks/5 {"start_on":null}` {
		t.Fatalf("clear request = %s", requests[2])
	}
}

func TestTaskStartOnFlagsRefuseBadInputBeforeSending(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
	}))
	defer server.Close()
	setUserEnv(t, server.URL)

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"task", "create", "--title", "T", "--project", "2", "--start-on", "tomorrow"}, "start_on must be a valid date in YYYY-MM-DD format"},
		{[]string{"task", "create", "--title", "T", "--project", "2", "--start-on", "2026-11-26", "--status", "in_progress"}, "--start-on is for Backlog tasks"},
		{[]string{"task", "update", "5", "--start-on", "2026-02-30"}, "start_on must be a valid date in YYYY-MM-DD format"},
		{[]string{"task", "update", "5", "--start-on"}, "--start-on requires a value"},
		{[]string{"task", "update", "5", "--start-on", "2026-11-26", "--no-start-on"}, "use only one of --start-on or --no-start-on"},
	} {
		err := run(tc.args)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v: err = %v, want %q", tc.args, err, tc.want)
		}
	}
}
