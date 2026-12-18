package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestScratchpadCommandsUseUserContext(t *testing.T) {
	bodyFile := filepath.Join(t.TempDir(), "scratchpad.md")
	if err := os.WriteFile(bodyFile, []byte("# Agent file\\n\\n- Item"), 0o600); err != nil {
		t.Fatal(err)
	}

	seen := map[string]bool{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "missionbase-dev" {
			t.Fatalf("agent slug header = %q, want missionbase-dev", got)
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/scratchpad":
			seen["show"] = true
			if got := r.URL.Query().Get("user_id"); got != "@DanielLemky" {
				t.Fatalf("user_id query = %q, want @DanielLemky", got)
			}
		case "PATCH /api/v1/scratchpad":
			seen["edit"] = true
			var payload map[string]string
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			if payload["user_id"] != "@DanielLemky" || payload["scratchpad"] != "# Agent file\n\n- Item" {
				t.Fatalf("payload = %#v", payload)
			}
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.String())
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"scratchpad":{"plain_text":"ok"}}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"scratchpad", "show", "--user", "@DanielLemky"}); err != nil {
		t.Fatalf("run scratchpad show: %v", err)
	}
	if err := run([]string{"scratchpad", "edit", "--user", "@DanielLemky", "--body-file", bodyFile}); err != nil {
		t.Fatalf("run scratchpad edit: %v", err)
	}
	for _, key := range []string{"show", "edit"} {
		if !seen[key] {
			t.Fatalf("%s request was not seen", key)
		}
	}
}

func TestScratchpadAgentRejectsInlineBody(t *testing.T) {
	if err := run([]string{"scratchpad", "edit", "--user", "1", "--body", "hello"}); err == nil || !strings.Contains(err.Error(), "use --body-file PATH") {
		t.Fatalf("err = %v, want body-file rejection", err)
	}
}

func TestTasksUserDueBuildsTaskListQuery(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != "/api/v1/tasks" {
			t.Fatalf("path = %s, want /api/v1/tasks", r.URL.Path)
		}
		query := r.URL.Query()
		if got := query.Get("user"); got != "@DanielLemky" {
			t.Fatalf("user query = %q, want @DanielLemky", got)
		}
		if got := query.Get("due"); got != "today" {
			t.Fatalf("due query = %q, want today", got)
		}
		if got := query.Get("project"); got != "2" || query.Has("box") {
			t.Fatalf("project query = %q (box %q), want only project 2", got, query.Get("box"))
		}
		if got := query.Get("status_category"); got != "open" {
			t.Fatalf("status_category query = %q, want open", got)
		}
		if got := query.Get("include_closed"); got != "true" {
			t.Fatalf("include_closed query = %q, want true", got)
		}
		if query.Has("scheduled") {
			t.Fatalf("query still sends scheduled: %s", r.URL.RawQuery)
		}
		if got := query.Get("page"); got != "2" {
			t.Fatalf("page query = %q, want 2", got)
		}
		if got := query.Get("per_page"); got != "25" {
			t.Fatalf("per_page query = %q, want 25", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tasks":[],"meta":{"total":0}}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"tasks", "--user", "@DanielLemky", "--due", "today", "--project", "2", "--status-category", "open", "--include-closed", "--page", "2", "--per-page", "25", "--json"}); err != nil {
		t.Fatalf("run tasks: %v", err)
	}
}

func TestTasksDueShortcutRequiresUser(t *testing.T) {
	if err := run([]string{"tasks", "today"}); err == nil || !strings.Contains(err.Error(), "--user is required") {
		t.Fatalf("err = %v, want --user required", err)
	}
}

func TestTasksWithoutFiltersUsesAssignedAgentEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/agent/tasks" {
			t.Fatalf("path = %s, want /api/v1/agent/tasks", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tasks":[],"meta":{"total":0}}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"tasks"}); err != nil {
		t.Fatalf("run tasks: %v", err)
	}
}

func TestWorkNextGetsSelectedTaskEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != "/api/v1/agent/work" {
			t.Fatalf("path = %s, want /api/v1/agent/work", r.URL.Path)
		}
		if got := r.URL.RawQuery; got != "" {
			t.Fatalf("query = %q, want empty", got)
		}
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "missionbase-dev" {
			t.Fatalf("agent slug header = %q, want missionbase-dev", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"has_work":true,"task":{"id":2420,"project":{"id":2,"name":"Missionbase","working_directory":"/workspace/missionbase"}}}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"work", "--next"}); err != nil {
		t.Fatalf("run work --next: %v", err)
	}
}

func TestWorkNextTaskAliasGetsSelectedTaskEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/agent/work" {
			t.Fatalf("path = %s, want /api/v1/agent/work", r.URL.Path)
		}
		if got := r.URL.RawQuery; got != "" {
			t.Fatalf("query = %q, want empty", got)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"has_work":false,"task":null}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"work", "--next-task"}); err != nil {
		t.Fatalf("run work --next-task: %v", err)
	}
}

func TestWorkRejectsUnknownOption(t *testing.T) {
	if err := run([]string{"work", "--all"}); err == nil || !strings.Contains(err.Error(), "unknown work option") {
		t.Fatalf("err = %v, want unknown work option", err)
	}
}

func TestAgentCreatePostsAgentPayloadWithoutSelectedAgent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/api/v1/agents" {
			t.Fatalf("path = %s, want /api/v1/agents", r.URL.Path)
		}
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "" {
			t.Fatalf("agent slug header = %q, want empty", got)
		}

		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if payload["name"] != "Fleet Worker" || payload["slug"] != "fleet-worker" || payload["title"] != "Fleet Architect" || payload["description"] != "Bootstrapper" {
			t.Fatalf("payload = %#v", payload)
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"agent":{"id":42,"slug":"fleet-worker"}}`))
	}))
	defer server.Close()

	setAgentEnvNoSlug(t, server.URL)
	if err := run([]string{"agent", "create", "--name", "Fleet Worker", "--slug", "fleet-worker", "--title", "Fleet Architect", "--description", "Bootstrapper"}); err != nil {
		t.Fatalf("run agent create: %v", err)
	}
}

func TestAgentCreateRequiresNameAndSlug(t *testing.T) {
	if err := run([]string{"agent", "create", "--name", "Only Name"}); err == nil || !strings.Contains(err.Error(), "--slug is required") {
		t.Fatalf("err = %v, want slug required", err)
	}
	if err := run([]string{"agent", "create", "--slug", "only-slug"}); err == nil || !strings.Contains(err.Error(), "--name is required") {
		t.Fatalf("err = %v, want name required", err)
	}
}

func writeTestPNG(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "avatar.png")
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89")
	if err := os.WriteFile(path, png, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAgentImageSetUploadsProfileImageWithSelectedAgent(t *testing.T) {
	imagePath := writeTestPNG(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch {
			t.Fatalf("method = %s, want PATCH", r.Method)
		}
		if r.URL.Path != "/api/v1/agents/missionbase-dev/profile_image" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "missionbase-dev" {
			t.Fatalf("agent slug header = %q, want missionbase-dev", got)
		}
		file, header, err := r.FormFile("profile_image")
		if err != nil {
			t.Fatalf("profile_image form file: %v", err)
		}
		defer file.Close()
		if header.Filename != "avatar.png" || header.Header.Get("Content-Type") != "image/png" {
			t.Fatalf("file header = %q %q", header.Filename, header.Header.Get("Content-Type"))
		}
		_, _ = w.Write([]byte(`{"operation":"set_profile_image","agent":{"slug":"missionbase-dev","profile_image_url":"https://example.test/a.png"}}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"agent", "image", "set", "missionbase-dev", "--file", imagePath}); err != nil {
		t.Fatalf("run agent image set: %v", err)
	}
}

func TestAgentImageSetRejectsUnsupportedTypesBeforeUpload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "avatar.gif")
	if err := os.WriteFile(path, []byte("GIF89a\x01\x00\x01\x00"), 0o600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	err := run([]string{"agent", "image", "set", "missionbase-dev", "--file", path})
	if err == nil || !strings.Contains(err.Error(), `unsupported profile image type "image/gif"`) {
		t.Fatalf("err = %v, want unsupported type", err)
	}
	if err := run([]string{"agent", "image", "set", "missionbase-dev"}); err == nil || !strings.Contains(err.Error(), "--file is required") {
		t.Fatalf("err = %v, want --file required", err)
	}
}

func TestAgentImageClearDeletesWhenConfirmed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/api/v1/agents/fleet-worker/profile_image" {
			t.Fatalf("request = %s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"operation":"clear_profile_image","removed":true,"agent":{"slug":"fleet-worker","profile_image_url":null}}`))
	}))
	defer server.Close()

	setAgentEnvNoSlug(t, server.URL)
	if err := run([]string{"agent", "image", "clear", "fleet-worker"}); err == nil || !strings.Contains(err.Error(), "--yes is required") {
		t.Fatalf("err = %v, want --yes required", err)
	}
	if err := run([]string{"agent", "image", "clear", "fleet-worker", "--yes"}); err != nil {
		t.Fatalf("run agent image clear: %v", err)
	}
}

func TestAgentCreateWithImageSendsMultipart(t *testing.T) {
	imagePath := writeTestPNG(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/agents" {
			t.Fatalf("request = %s %s", r.Method, r.URL.Path)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatalf("parse multipart: %v", err)
		}
		if r.FormValue("name") != "Fleet Worker" || r.FormValue("slug") != "fleet-worker" {
			t.Fatalf("form = %#v", r.MultipartForm.Value)
		}
		if _, _, err := r.FormFile("profile_image"); err != nil {
			t.Fatalf("profile_image form file: %v", err)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"agent":{"id":42,"slug":"fleet-worker"}}`))
	}))
	defer server.Close()

	setAgentEnvNoSlug(t, server.URL)
	if err := run([]string{"agent", "create", "--name", "Fleet Worker", "--slug", "fleet-worker", "--image", imagePath}); err != nil {
		t.Fatalf("run agent create --image: %v", err)
	}
}

func TestAgentArchiveDeletesWithoutSelectedAgentWhenConfirmed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Fatalf("method = %s, want DELETE", r.Method)
		}
		if r.URL.Path != "/api/v1/agents/fleet-worker" {
			t.Fatalf("path = %s, want /api/v1/agents/fleet-worker", r.URL.Path)
		}
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "" {
			t.Fatalf("agent slug header = %q, want empty", got)
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"archived":true,"operation":"archive","agent":{"slug":"fleet-worker","status":"archived"}}`))
	}))
	defer server.Close()

	setAgentEnvNoSlug(t, server.URL)
	if err := run([]string{"agent", "archive", "fleet-worker", "--yes"}); err != nil {
		t.Fatalf("run agent archive: %v", err)
	}
}

func TestAgentArchiveRequiresConfirmation(t *testing.T) {
	if err := run([]string{"agent", "archive", "fleet-worker"}); err == nil || !strings.Contains(err.Error(), "--yes is required") {
		t.Fatalf("err = %v, want --yes required", err)
	}
}

func TestAgentRestorePatchesWithoutSelectedAgentWhenConfirmed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch {
			t.Fatalf("method = %s, want PATCH", r.Method)
		}
		if r.URL.Path != "/api/v1/agents/fleet-worker/restore" {
			t.Fatalf("path = %s, want /api/v1/agents/fleet-worker/restore", r.URL.Path)
		}
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "" {
			t.Fatalf("agent slug header = %q, want empty", got)
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"restored":true,"operation":"restore","agent":{"slug":"fleet-worker","status":"active"}}`))
	}))
	defer server.Close()

	setAgentEnvNoSlug(t, server.URL)
	if err := run([]string{"agent", "restore", "fleet-worker", "--yes"}); err != nil {
		t.Fatalf("run agent restore: %v", err)
	}
}

func TestAgentRestoreRequiresConfirmation(t *testing.T) {
	if err := run([]string{"agent", "restore", "fleet-worker"}); err == nil || !strings.Contains(err.Error(), "--yes is required") {
		t.Fatalf("err = %v, want --yes required", err)
	}
}

// Agents reach every project their owner can open, so there's no command to
// add an agent to projects.
func TestAgentProjectsIsUnknown(t *testing.T) {
	setAgentEnvNoSlug(t, "http://127.0.0.1:1") // nothing listens: any request would fail differently
	_, err := runCapture(t, "agent", "projects", "add", "fleet-worker", "--project", "2")
	if err == nil || err.Error() != `unknown agent command "projects"` {
		t.Fatalf("err = %v, want unknown agent command \"projects\"", err)
	}
}

func TestAuthSetTokenSavesTheKey(t *testing.T) {
	credentials := filepath.Join(t.TempDir(), "credentials")
	t.Setenv("MISSIONBASE_AGENT_CREDENTIALS", credentials)
	t.Setenv("MISSIONBASE_TOKEN", "")
	t.Setenv("MISSIONBASE_BASE_URL", "")
	t.Setenv("MISSIONBASE_AGENT_SLUG", "")
	t.Setenv("MISSIONBASE_AGENT_CONFIG", "")
	t.Chdir(t.TempDir())

	out, err := runCapture(t, "auth", "set-token", "mb_key", "--base-url", "https://example.test", "--agent", "claude")
	if err != nil {
		t.Fatalf("auth set-token: %v", err)
	}
	if want := "Saved credentials to " + credentials + "\n"; out != want {
		t.Fatalf("output = %q, want %q", out, want)
	}
	var saved map[string]any
	data, err := os.ReadFile(credentials)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatalf("credentials = %s: %v", data, err)
	}
	if saved["token"] != "mb_key" || saved["base_url"] != "https://example.test" || saved["agent_slug"] != "claude" {
		t.Fatalf("credentials = %s", data)
	}

	_, err = runCapture(t, "auth", "set-token")
	if err == nil || err.Error() != "usage: missionbase-agent auth set-token <token> [--base-url URL] [--agent slug]" {
		t.Fatalf("err = %v, want usage naming <token>", err)
	}
}

func TestHelpDoesNotMentionTeamsOrWeeks(t *testing.T) {
	out, err := runCapture(t, "help")
	if err != nil {
		t.Fatal(err)
	}
	for _, phrase := range []string{"team", "Team", "week show", "visibility"} {
		if strings.Contains(out, phrase) {
			t.Fatalf("help still says %q", phrase)
		}
	}
	if !strings.Contains(out, "auth set-token <token> [--base-url URL] [--agent slug]") || !strings.Contains(out, "Save your API key") {
		t.Fatalf("help is missing the set-token line:\n%s", out)
	}
}

// The members list comes only from agent/members. A failure is returned as is,
// with no fallback to agent/me or a team's members.
func TestMembersCallsOnlyAgentMembers(t *testing.T) {
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"GET /api/v1/agent/members": fixed(200, `{"members":[{"id":1,"name":"Dana"}]}`),
	})
	setAgentEnv(t, server.URL)

	out, err := runCapture(t, "members")
	if err != nil {
		t.Fatalf("members: %v", err)
	}
	if !strings.Contains(out, `"name":"Dana"`) {
		t.Fatalf("output = %q", out)
	}
	if _, err := runCapture(t, "members", "--project", "7"); err != nil {
		t.Fatalf("members --project: %v", err)
	}
	reqs := *requests
	if len(reqs) != 2 || reqs[0].query != "" || reqs[1].query != "project_id=7" || reqs[0].slug != "missionbase-dev" {
		t.Fatalf("requests = %#v", reqs)
	}
}

func TestMembersReturnsTheErrorWithoutFallback(t *testing.T) {
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"GET /api/v1/agent/members": fixed(404, `{"error":{"code":"not_found","message":"Not Found"}}`),
	})
	setAgentEnv(t, server.URL)

	if _, err := runCapture(t, "members"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("err = %v, want the 404", err)
	}
	if len(*requests) != 1 {
		t.Fatalf("requests = %#v, want only agent/members", *requests)
	}
}

func TestAgentInstructionsShowGetsActiveVersionWithoutSelectedAgent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != "/api/v1/agents/fleet-worker/instruction_versions/active" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "" {
			t.Fatalf("agent slug header = %q, want empty", got)
		}
		_, _ = w.Write([]byte(`{"instruction_version":{"id":12,"version_number":3,"active":true,"title":"Managed","content":"exact\\nbody\\n"}}`))
	}))
	defer server.Close()

	setAgentEnvNoSlug(t, server.URL)
	if err := run([]string{"agent", "instructions", "show", "fleet-worker"}); err != nil {
		t.Fatalf("run agent instructions show: %v", err)
	}
}

func TestAgentInstructionsPublishPostsExactBodyFile(t *testing.T) {
	content := "# Managed\r\n\r\nExact trailing spaces.  \r\n"
	bodyFile := filepath.Join(t.TempDir(), "instructions.md")
	if err := os.WriteFile(bodyFile, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/api/v1/agents/fleet-worker/instruction_versions" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "" {
			t.Fatalf("agent slug header = %q, want empty", got)
		}
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if payload["title"] != "Chief runner instructions" || payload["content"] != content {
			t.Fatalf("payload = %#v", payload)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"instruction_version":{"id":12,"version_number":3,"active":true}}`))
	}))
	defer server.Close()

	setAgentEnvNoSlug(t, server.URL)
	if err := run([]string{"agent", "instructions", "publish", "fleet-worker", "--body-file", bodyFile, "--title", "Chief runner instructions"}); err != nil {
		t.Fatalf("run agent instructions publish: %v", err)
	}
}

func TestAgentInstructionsPublishRequiresBodyFile(t *testing.T) {
	if err := run([]string{"agent", "instructions", "publish", "fleet-worker"}); err == nil || !strings.Contains(err.Error(), "--body-file is required") {
		t.Fatalf("err = %v, want body file required", err)
	}
	if err := run([]string{"agent", "instructions", "publish", "fleet-worker", "--body", "inline"}); err == nil || !strings.Contains(err.Error(), "not supported") {
		t.Fatalf("err = %v, want inline body rejected", err)
	}
}

func TestAgentInstructionsActivatePatchesVersionWithoutSelectedAgent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch {
			t.Fatalf("method = %s, want PATCH", r.Method)
		}
		if r.URL.Path != "/api/v1/agents/fleet-worker/instruction_versions/12/activate" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "" {
			t.Fatalf("agent slug header = %q, want empty", got)
		}
		_, _ = w.Write([]byte(`{"instruction_version":{"id":12,"version_number":3,"active":true}}`))
	}))
	defer server.Close()

	setAgentEnvNoSlug(t, server.URL)
	if err := run([]string{"agent", "instructions", "activate", "fleet-worker", "12"}); err != nil {
		t.Fatalf("run agent instructions activate: %v", err)
	}
}

func TestProjectsTaskStatusesGetsProjectTaskStatuses(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != "/api/v1/projects/2/task_statuses" {
			t.Fatalf("path = %s, want /api/v1/projects/2/task_statuses", r.URL.Path)
		}
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "missionbase-dev" {
			t.Fatalf("agent slug header = %q, want missionbase-dev", got)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"task_statuses":[{"key":"todo","name":"To Do","category":"open","color":"amber","position":2,"default_open":true,"primary_done":false,"primary_canceled":false}]}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"projects", "task-statuses", "2"}); err != nil {
		t.Fatalf("run projects task-statuses: %v", err)
	}
}

func TestProjectsDiscussionsGetsStandaloneDiscussions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != "/api/v1/projects/2/discussions" {
			t.Fatalf("path = %s, want /api/v1/projects/2/discussions", r.URL.Path)
		}
		if got := r.URL.Query().Get("per_page"); got != "10" {
			t.Fatalf("per_page = %q, want 10", got)
		}
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "missionbase-dev" {
			t.Fatalf("agent slug header = %q, want missionbase-dev", got)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"discussions":[{"id":7,"title":"Standalone"}],"meta":{"total":1}}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"projects", "discussions", "2", "--per-page", "10"}); err != nil {
		t.Fatalf("run projects discussions: %v", err)
	}
}

func TestProjectsFilesGetsListAndSearchesDocuments(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != "/api/v1/projects/2/files" {
			t.Fatalf("path = %s, want /api/v1/projects/2/files", r.URL.Path)
		}
		if got := r.URL.Query().Get("query"); got != "runbook" {
			t.Fatalf("query = %q, want runbook", got)
		}
		if got := r.URL.Query().Get("page"); got != "2" {
			t.Fatalf("page = %q, want 2", got)
		}
		if got := r.URL.Query().Get("per_page"); got != "25" {
			t.Fatalf("per_page = %q, want 25", got)
		}
		if got := r.URL.Query().Get("folder_id"); got != "67" {
			t.Fatalf("folder_id = %q, want 67", got)
		}
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "missionbase-dev" {
			t.Fatalf("agent slug header = %q, want missionbase-dev", got)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"files":[{"id":77,"title":"Runbook","type":"document","kind":"document","url":"https://dash.missionbase.app/projects/2/files/77","fetch_id":77,"fetch_type":"document"}],"meta":{"total":1,"page":2,"per_page":25,"query":"runbook"}}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"projects", "files", "2", "--query", "runbook", "--page", "2", "--per-page", "25", "--folder-id", "67"}); err != nil {
		t.Fatalf("run projects files: %v", err)
	}
}

func TestProjectsFilesListWithoutFolderIDIsUnchanged(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != "/api/v1/projects/2/files" {
			t.Fatalf("path = %s, want /api/v1/projects/2/files", r.URL.Path)
		}
		if got := r.URL.Query().Get("folder_id"); got != "" {
			t.Fatalf("folder_id = %q, want empty", got)
		}
		_, _ = w.Write([]byte(`{"files":[],"meta":{"total":0}}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"projects", "files", "2"}); err != nil {
		t.Fatalf("run projects files: %v", err)
	}
}

func TestProjectsFilesShowUploadUpdateAndDownload(t *testing.T) {
	var sawUpload, sawUpdate, sawDownload, sawVersions, sawUploadVersion, sawDownloadVersion bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "missionbase-dev" {
			t.Fatalf("agent slug header = %q, want missionbase-dev", got)
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/2/files/77":
			_, _ = w.Write([]byte(`{"file":{"id":77,"type":"file"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/projects/2/files":
			sawUpload = true
			if err := r.ParseMultipartForm(1024 * 1024); err != nil {
				t.Fatalf("parse multipart: %v", err)
			}
			if got := r.MultipartForm.Value["title"][0]; got != "Upload" {
				t.Fatalf("title = %q", got)
			}
			if got := r.MultipartForm.Value["folder_id"][0]; got != "67" {
				t.Fatalf("folder_id = %q, want 67", got)
			}
			if len(r.MultipartForm.File["file"]) != 1 {
				t.Fatalf("file count = %d, want 1", len(r.MultipartForm.File["file"]))
			}
			_, _ = w.Write([]byte(`{"file":{"id":78}}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/api/v1/projects/2/files/78":
			sawUpdate = true
			var payload map[string]string
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatalf("decode update: %v", err)
			}
			if payload["description"] != "Changed" {
				t.Fatalf("description = %q", payload["description"])
			}
			_, _ = w.Write([]byte(`{"file":{"id":78}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/2/files/78/download":
			sawDownload = true
			_, _ = w.Write([]byte("download-body"))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/2/files/78/versions":
			sawVersions = true
			_, _ = w.Write([]byte(`{"versions":[{"id":5,"version_number":1}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/projects/2/files/78/versions":
			sawUploadVersion = true
			if err := r.ParseMultipartForm(1024 * 1024); err != nil {
				t.Fatalf("parse version multipart: %v", err)
			}
			if len(r.MultipartForm.File["file"]) != 1 {
				t.Fatalf("version file count = %d, want 1", len(r.MultipartForm.File["file"]))
			}
			_, _ = w.Write([]byte(`{"version":{"id":6}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/2/files/78/versions/5/download":
			sawDownloadVersion = true
			_, _ = w.Write([]byte("old-version-body"))
		default:
			t.Fatalf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()
	setAgentEnv(t, server.URL)
	file := writeTextFile(t, "upload.txt", "upload-body")
	output := filepath.Join(t.TempDir(), "download.txt")

	if err := run([]string{"projects", "files", "show", "2", "77"}); err != nil {
		t.Fatalf("run show: %v", err)
	}
	if err := run([]string{"projects", "files", "upload", "2", "--file", file, "--title", "Upload", "--folder", "67"}); err != nil {
		t.Fatalf("run upload: %v", err)
	}
	if err := run([]string{"projects", "files", "update", "2", "78", "--description", "Changed"}); err != nil {
		t.Fatalf("run update: %v", err)
	}
	if err := run([]string{"projects", "files", "download", "2", "78", "--output", output}); err != nil {
		t.Fatalf("run download: %v", err)
	}
	if got, err := os.ReadFile(output); err != nil || string(got) != "download-body" {
		t.Fatalf("download output = %q, %v", got, err)
	}
	if err := run([]string{"projects", "files", "versions", "2", "78"}); err != nil {
		t.Fatalf("run versions: %v", err)
	}
	if err := run([]string{"projects", "files", "upload-version", "2", "78", "--file", file}); err != nil {
		t.Fatalf("run upload-version: %v", err)
	}
	versionOutput := filepath.Join(t.TempDir(), "version.txt")
	if err := run([]string{"projects", "files", "download", "2", "78", "--version", "5", "--output", versionOutput}); err != nil {
		t.Fatalf("run version download: %v", err)
	}
	if got, err := os.ReadFile(versionOutput); err != nil || string(got) != "old-version-body" {
		t.Fatalf("version download output = %q, %v", got, err)
	}
	if !sawUpload || !sawUpdate || !sawDownload || !sawVersions || !sawUploadVersion || !sawDownloadVersion {
		t.Fatalf("saw upload/update/download/versions/uploadVersion/downloadVersion = %v/%v/%v/%v/%v/%v", sawUpload, sawUpdate, sawDownload, sawVersions, sawUploadVersion, sawDownloadVersion)
	}
}

func TestProjectsFilesCreateArtifact(t *testing.T) {
	var sawArtifact bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/projects/2/files" {
			t.Fatalf("unexpected %s %s", r.Method, r.URL.Path)
		}
		sawArtifact = true
		if err := r.ParseMultipartForm(1024 * 1024); err != nil {
			t.Fatalf("parse artifact multipart: %v", err)
		}
		if got := r.MultipartForm.Value["file_type"][0]; got != "missionbase_artifact" {
			t.Fatalf("file_type = %q", got)
		}
		if got := r.MultipartForm.Value["title"][0]; got != "Counter" {
			t.Fatalf("title = %q", got)
		}
		if got := r.MultipartForm.Value["folder_id"][0]; got != "root" {
			t.Fatalf("folder_id = %q", got)
		}
		files := r.MultipartForm.File["file"]
		if len(files) != 1 {
			t.Fatalf("artifact file count = %d, want 1", len(files))
		}
		if got := files[0].Header.Get("Content-Type"); got != "text/html; charset=utf-8" {
			t.Fatalf("artifact content type = %q", got)
		}
		opened, err := files[0].Open()
		if err != nil {
			t.Fatalf("open artifact upload: %v", err)
		}
		defer opened.Close()
		body, _ := io.ReadAll(opened)
		if !strings.Contains(string(body), "saveState") {
			t.Fatalf("artifact body missing saveState: %q", body)
		}
		_, _ = w.Write([]byte(`{"file":{"id":99,"kind":"missionbase_artifact"}}`))
	}))
	defer server.Close()
	setAgentEnv(t, server.URL)
	file := writeTextFile(t, "artifact.html", "<button onclick=\"saveState({count:1})\">Save</button>")

	if err := run([]string{"projects", "files", "create-artifact", "2", "--file", file, "--title", "Counter", "--root"}); err != nil {
		t.Fatalf("run create-artifact: %v", err)
	}
	if !sawArtifact {
		t.Fatal("server did not see artifact create")
	}
}

func TestProjectsFilesUploadAndArtifactTaskLinking(t *testing.T) {
	type capturedRequest struct {
		taskID     string
		hasTaskID  bool
		autoTaskID string
		hasAuto    bool
		fileType   string
	}
	var got capturedRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/projects/2/files" {
			t.Fatalf("unexpected %s %s", r.Method, r.URL.Path)
		}
		if err := r.ParseMultipartForm(1024 * 1024); err != nil {
			t.Fatalf("parse multipart: %v", err)
		}
		got = capturedRequest{}
		if v, ok := r.MultipartForm.Value["task_id"]; ok && len(v) > 0 {
			got.taskID = v[0]
			got.hasTaskID = true
		}
		if v, ok := r.MultipartForm.Value["auto_task_id"]; ok && len(v) > 0 {
			got.autoTaskID = v[0]
			got.hasAuto = true
		}
		if v, ok := r.MultipartForm.Value["file_type"]; ok && len(v) > 0 {
			got.fileType = v[0]
		}
		_, _ = w.Write([]byte(`{"file":{"id":101}}`))
	}))
	defer server.Close()

	txtFile := writeTextFile(t, "notes.txt", "hello")
	htmlFile := writeTextFile(t, "mockup.html", "<div>Mockup</div>")

	cases := []struct {
		name           string
		runnerRun      string
		args           []string
		wantTaskID     string
		wantHasTaskID  bool
		wantAutoTaskID string
		wantHasAuto    bool
	}{
		{
			name:          "upload explicit --task 1202",
			args:          []string{"projects", "files", "upload", "2", "--file", txtFile, "--task", "1202"},
			wantTaskID:    "1202",
			wantHasTaskID: true,
		},
		{
			name:          "upload explicit --task #1202 overrides runner env",
			runnerRun:     "task:999",
			args:          []string{"projects", "files", "upload", "2", "--file", txtFile, "--task", "#1202"},
			wantTaskID:    "1202",
			wantHasTaskID: true,
		},
		{
			name:          "create-artifact explicit --task 1202",
			args:          []string{"projects", "files", "create-artifact", "2", "--file", htmlFile, "--title", "Mockup", "--task", "1202"},
			wantTaskID:    "1202",
			wantHasTaskID: true,
		},
		{
			name:          "create-artifact explicit --task #1202 overrides runner env",
			runnerRun:     "task:999",
			args:          []string{"projects", "files", "create-artifact", "2", "--file", htmlFile, "--title", "Mockup", "--task", "#1202"},
			wantTaskID:    "1202",
			wantHasTaskID: true,
		},
		{
			name:           "upload auto-links from MISSIONBASE_RUNNER_RUN=task:1202",
			runnerRun:      "task:1202",
			args:           []string{"projects", "files", "upload", "2", "--file", txtFile},
			wantAutoTaskID: "1202",
			wantHasAuto:    true,
		},
		{
			name:           "create-artifact auto-links from MISSIONBASE_RUNNER_RUN=task:1202",
			runnerRun:      "task:1202",
			args:           []string{"projects", "files", "create-artifact", "2", "--file", htmlFile, "--title", "Mockup"},
			wantAutoTaskID: "1202",
			wantHasAuto:    true,
		},
		{
			name:      "upload --no-task suppresses auto-linking",
			runnerRun: "task:1202",
			args:      []string{"projects", "files", "upload", "2", "--file", txtFile, "--no-task"},
		},
		{
			name:      "create-artifact --no-task suppresses auto-linking",
			runnerRun: "task:1202",
			args:      []string{"projects", "files", "create-artifact", "2", "--file", htmlFile, "--title", "Mockup", "--no-task"},
		},
		{
			name:      "upload ignores non-task runner ref",
			runnerRun: "session:12",
			args:      []string{"projects", "files", "upload", "2", "--file", txtFile},
		},
		{
			name:      "create-artifact ignores non-numeric task runner ref",
			runnerRun: "task:abc",
			args:      []string{"projects", "files", "create-artifact", "2", "--file", htmlFile, "--title", "Mockup"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setAgentEnv(t, server.URL)
			if tc.runnerRun != "" {
				t.Setenv(envRunnerRun, tc.runnerRun)
			}
			if err := run(tc.args); err != nil {
				t.Fatalf("run(%v): %v", tc.args, err)
			}
			if got.hasTaskID != tc.wantHasTaskID || got.taskID != tc.wantTaskID {
				t.Fatalf("task_id = (%v, %q), want (%v, %q)", got.hasTaskID, got.taskID, tc.wantHasTaskID, tc.wantTaskID)
			}
			if got.hasAuto != tc.wantHasAuto || got.autoTaskID != tc.wantAutoTaskID {
				t.Fatalf("auto_task_id = (%v, %q), want (%v, %q)", got.hasAuto, got.autoTaskID, tc.wantHasAuto, tc.wantAutoTaskID)
			}
		})
	}
}

func TestProjectsFilesUpdateTaskLinking(t *testing.T) {
	var rawBody []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/api/v1/projects/2/files/78" {
			t.Fatalf("unexpected %s %s", r.Method, r.URL.Path)
		}
		var err error
		rawBody, err = io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		_, _ = w.Write([]byte(`{"file":{"id":78}}`))
	}))
	defer server.Close()

	t.Run("link with --task 1202", func(t *testing.T) {
		setAgentEnv(t, server.URL)
		if err := run([]string{"projects", "files", "update", "2", "78", "--task", "1202"}); err != nil {
			t.Fatalf("run update --task: %v", err)
		}
		var payload map[string]any
		if err := json.Unmarshal(rawBody, &payload); err != nil {
			t.Fatalf("unmarshal %q: %v", rawBody, err)
		}
		if len(payload) != 1 || payload["task_id"] != float64(1202) {
			t.Fatalf("payload = %#v, want task_id=1202", payload)
		}
	})

	t.Run("link with --task #1202 and --title", func(t *testing.T) {
		setAgentEnv(t, server.URL)
		if err := run([]string{"projects", "files", "update", "2", "78", "--title", "Mockup v2", "--task", "#1202"}); err != nil {
			t.Fatalf("run update --task #: %v", err)
		}
		var payload map[string]any
		if err := json.Unmarshal(rawBody, &payload); err != nil {
			t.Fatalf("unmarshal %q: %v", rawBody, err)
		}
		if payload["title"] != "Mockup v2" || payload["task_id"] != float64(1202) {
			t.Fatalf("payload = %#v, want title and task_id=1202", payload)
		}
	})

	t.Run("unlink with --no-task sends explicit null", func(t *testing.T) {
		setAgentEnv(t, server.URL)
		if err := run([]string{"projects", "files", "update", "2", "78", "--no-task"}); err != nil {
			t.Fatalf("run update --no-task: %v", err)
		}
		var payload map[string]any
		if err := json.Unmarshal(rawBody, &payload); err != nil {
			t.Fatalf("unmarshal %q: %v", rawBody, err)
		}
		val, exists := payload["task_id"]
		if !exists || val != nil {
			t.Fatalf("payload = %#v (raw %s), want task_id: null", payload, rawBody)
		}
	})

	t.Run("update does not auto-link from MISSIONBASE_RUNNER_RUN", func(t *testing.T) {
		setAgentEnv(t, server.URL)
		t.Setenv(envRunnerRun, "task:1202")
		if err := run([]string{"projects", "files", "update", "2", "78", "--title", "Renamed"}); err != nil {
			t.Fatalf("run update --title: %v", err)
		}
		var payload map[string]any
		if err := json.Unmarshal(rawBody, &payload); err != nil {
			t.Fatalf("unmarshal %q: %v", rawBody, err)
		}
		if _, exists := payload["task_id"]; exists {
			t.Fatalf("payload unexpectedly set task_id: %#v", payload)
		}
		if _, exists := payload["auto_task_id"]; exists {
			t.Fatalf("payload unexpectedly set auto_task_id: %#v", payload)
		}
	})
}

func TestProjectsFilesTaskFlagValidation(t *testing.T) {
	txtFile := writeTextFile(t, "notes.txt", "hello")
	htmlFile := writeTextFile(t, "mockup.html", "<div>Mockup</div>")

	cases := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{
			name:    "upload rejects --task and --no-task together",
			args:    []string{"projects", "files", "upload", "2", "--file", txtFile, "--task", "1202", "--no-task"},
			wantErr: "--task and --no-task cannot be used together",
		},
		{
			name:    "create-artifact rejects --task and --no-task together",
			args:    []string{"projects", "files", "create-artifact", "2", "--file", htmlFile, "--title", "Mockup", "--no-task", "--task", "1202"},
			wantErr: "--task and --no-task cannot be used together",
		},
		{
			name:    "update rejects --task and --no-task together",
			args:    []string{"projects", "files", "update", "2", "78", "--task", "1202", "--no-task"},
			wantErr: "--task and --no-task cannot be used together",
		},
		{
			name:    "upload rejects invalid --task abc",
			args:    []string{"projects", "files", "upload", "2", "--file", txtFile, "--task", "abc"},
			wantErr: "numeric task id",
		},
		{
			name:    "create-artifact rejects invalid --task abc",
			args:    []string{"projects", "files", "create-artifact", "2", "--file", htmlFile, "--title", "Mockup", "--task", "abc"},
			wantErr: "numeric task id",
		},
		{
			name:    "update rejects invalid --task abc",
			args:    []string{"projects", "files", "update", "2", "78", "--task", "abc"},
			wantErr: "numeric task id",
		},
		{
			name:    "upload rejects --task +12",
			args:    []string{"projects", "files", "upload", "2", "--file", txtFile, "--task", "+12"},
			wantErr: "numeric task id",
		},
		{
			name:    "upload rejects --task 0",
			args:    []string{"projects", "files", "upload", "2", "--file", txtFile, "--task", "0"},
			wantErr: "numeric task id",
		},
		{
			name:    "upload rejects --task missing value",
			args:    []string{"projects", "files", "upload", "2", "--file", txtFile, "--task"},
			wantErr: "--task requires a value",
		},
		{
			name:    "create-artifact rejects --task missing value",
			args:    []string{"projects", "files", "create-artifact", "2", "--file", htmlFile, "--title", "Mockup", "--task"},
			wantErr: "--task requires a value",
		},
		{
			name:    "update rejects --task missing value",
			args:    []string{"projects", "files", "update", "2", "78", "--task"},
			wantErr: "--task requires a value",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := run(tc.args)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("run(%v) err = %v, want substring %q", tc.args, err, tc.wantErr)
			}
		})
	}
}

func TestProjectsFilesHelpDocumentsFolderPlacement(t *testing.T) {
	stdout := captureStdout(t, func() {
		printHelp()
	})
	for _, want := range []string{
		"[--folder-id FOLDER_ID|--folder FOLDER_ID|--root] [--recursive]",
		"projects files upload <project-id> --file PATH [--title TITLE] [--description TEXT] [--folder FOLDER_ID|--root] [--task ID|--no-task]",
		"projects files create-artifact <project-id> (--file PATH|--stdin) --title TITLE [--description TEXT] [--folder FOLDER_ID|--root] [--task ID|--no-task]",
		"sandboxed interactive HTML with persisted JSON state",
		"projects files mkdir <project-id> --title TITLE [--folder FOLDER_ID|--root]",
		"projects files mv <project-id> <file-id> (--folder FOLDER_ID|--root)",
		"projects files update <project-id> <file-id> [--title TITLE] [--description TEXT]",
		"[--folder FOLDER_ID|--root] [--task ID|--no-task]",
		"projects files versions <project-id> <file-id>",
		"projects files upload-version <project-id> <file-id> --file PATH",
		"projects files download <project-id> <file-id> --output PATH [--version VERSION_ID]",
	} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("top-level help missing %q in:\n%s", want, stdout)
		}
	}

	stdout = captureStdout(t, func() {
		if err := run([]string{"projects", "files", "--help"}); err != nil {
			t.Fatalf("run projects files --help: %v", err)
		}
	})
	for _, want := range []string{
		"missionbase-agent projects files upload <project-id> --file PATH [--title TITLE] [--description TEXT] [--folder FOLDER_ID|--root] [--task ID|--no-task]",
		"missionbase-agent projects files create-artifact <project-id> (--file PATH|--stdin) --title TITLE [--description TEXT] [--folder FOLDER_ID|--root] [--task ID|--no-task]",
		"loadState()/saveState(data)",
		"missionbase-agent projects files update <project-id> <file-id> [--title TITLE] [--description TEXT] [--folder FOLDER_ID|--root] [--task ID|--no-task]",
		"missionbase-agent projects files upload-version <project-id> <file-id> --file PATH",
	} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("projects files help missing %q in:\n%s", want, stdout)
		}
	}

	stdout = captureStdout(t, func() {
		if err := run([]string{"projects", "files", "upload", "--help"}); err != nil {
			t.Fatalf("run upload --help: %v", err)
		}
	})
	if want := "missionbase-agent projects files upload <project-id> --file PATH [--title TITLE] [--description TEXT] [--folder FOLDER_ID|--root] [--task ID|--no-task]"; !strings.Contains(stdout, want) {
		t.Fatalf("upload help missing %q in:\n%s", want, stdout)
	}

	stdout = captureStdout(t, func() {
		if err := run([]string{"projects", "files", "update", "--help"}); err != nil {
			t.Fatalf("run update --help: %v", err)
		}
	})
	if want := "missionbase-agent projects files update <project-id> <file-id> [--title TITLE] [--description TEXT] [--folder FOLDER_ID|--root] [--task ID|--no-task]"; !strings.Contains(stdout, want) {
		t.Fatalf("update help missing %q in:\n%s", want, stdout)
	}

	stdout = captureStdout(t, func() {
		if err := run([]string{"projects", "files", "upload-version", "--help"}); err != nil {
			t.Fatalf("run upload-version --help: %v", err)
		}
	})
	if want := "missionbase-agent projects files upload-version <project-id> <file-id> --file PATH"; !strings.Contains(stdout, want) {
		t.Fatalf("upload-version help missing %q in:\n%s", want, stdout)
	}

	stdout = captureStdout(t, func() {
		if err := run([]string{"projects", "files", "create-artifact", "--help"}); err != nil {
			t.Fatalf("run create-artifact --help: %v", err)
		}
	})
	for _, want := range []string{"missionbase-agent projects files create-artifact <project-id> (--file PATH|--stdin) --title TITLE", "sandboxed interactive HTML", "loadState()", "Static .html uploads remain static previews"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("create-artifact help missing %q in:\n%s", want, stdout)
		}
	}

	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"show", []string{"projects", "files", "show", "--help"}, "missionbase-agent projects files show <project-id> <file-id>"},
		{"mkdir", []string{"projects", "files", "mkdir", "--help"}, "missionbase-agent projects files mkdir <project-id> --title TITLE [--folder FOLDER_ID|--root]"},
		{"mv", []string{"projects", "files", "mv", "--help"}, "missionbase-agent projects files mv <project-id> <file-id> (--folder FOLDER_ID|--root)"},
		{"versions", []string{"projects", "files", "versions", "--help"}, "missionbase-agent projects files versions <project-id> <file-id>"},
		{"download", []string{"projects", "files", "download", "--help"}, "missionbase-agent projects files download <project-id> <file-id> --output PATH [--version VERSION_ID]"},
	} {
		stdout := captureStdout(t, func() {
			if err := run(tc.args); err != nil {
				t.Fatalf("run %s --help: %v", tc.name, err)
			}
		})
		if !strings.Contains(stdout, tc.want) {
			t.Fatalf("%s help missing %q in:\n%s", tc.name, tc.want, stdout)
		}
	}
}

func TestProjectsCreateHelp(t *testing.T) {
	stdout := captureStdout(t, func() {
		if err := run([]string{"projects", "create", "--help"}); err != nil {
			t.Fatalf("run projects create --help: %v", err)
		}
	})
	if !strings.Contains(stdout, "missionbase-agent projects create --name NAME [--description-file PATH]") {
		t.Fatalf("help missing projects create usage:\n%s", stdout)
	}
}

func TestProjectsFilesRequiresProjectIDAndOptionValues(t *testing.T) {
	if err := run([]string{"projects", "files"}); err == nil || !strings.Contains(err.Error(), "usage: missionbase-agent projects files <project-id>") {
		t.Fatalf("err = %v, want usage error", err)
	}
	if err := run([]string{"projects", "files", "2", "--query"}); err == nil || !strings.Contains(err.Error(), "--query requires a value") {
		t.Fatalf("err = %v, want query value error", err)
	}
	if err := run([]string{"projects", "files", "2", "--folder-id"}); err == nil || !strings.Contains(err.Error(), "--folder-id requires a value") {
		t.Fatalf("err = %v, want folder-id value error", err)
	}
}

func TestProjectsCreatePostsOnlyProjectFields(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/api/v1/projects" {
			t.Fatalf("path = %s, want /api/v1/projects", r.URL.Path)
		}
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "missionbase-dev" {
			t.Fatalf("agent slug header = %q, want missionbase-dev", got)
		}
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		want := map[string]string{
			"name": "Delivery", "description": "Line 1\nLine 2", "kind": "project", "status": "in_progress",
		}
		if !reflect.DeepEqual(payload, want) {
			t.Fatalf("payload = %#v, want %#v (no ownership or visibility)", payload, want)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"project":{"id":8,"name":"Delivery"}}`))
	}))
	defer server.Close()

	descriptionFile := writeTextFile(t, "description.md", `Line 1\nLine 2`)
	setAgentEnv(t, server.URL)
	if err := run([]string{"projects", "create", "--name", "Delivery", "--description-file", descriptionFile, "--kind", "project", "--status", "in_progress"}); err != nil {
		t.Fatalf("run projects create: %v", err)
	}
}

func TestProjectsCreateValidatesRequiredOptions(t *testing.T) {
	if err := run([]string{"projects", "create", "--kind", "project"}); err == nil || !strings.Contains(err.Error(), "--name is required") {
		t.Fatalf("err = %v, want name required", err)
	}
	if err := run([]string{"projects", "create", "--name", "Delivery", "--description", "inline"}); err == nil || !strings.Contains(err.Error(), "use --description-file PATH") {
		t.Fatalf("err = %v, want description-file guidance", err)
	}
}

func TestProjectsDiscussionsRequiresProjectID(t *testing.T) {
	if err := run([]string{"projects", "discussions"}); err == nil || !strings.Contains(err.Error(), "usage: missionbase-agent projects discussions <project-id>") {
		t.Fatalf("err = %v, want usage error", err)
	}
}

func TestProjectsDiscussionsCreatePostsDiscussion(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/api/v1/projects/2/discussions" {
			t.Fatalf("path = %s, want /api/v1/projects/2/discussions", r.URL.Path)
		}
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "missionbase-dev" {
			t.Fatalf("agent slug header = %q, want missionbase-dev", got)
		}
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if got := payload["title"]; got != "Planning" {
			t.Fatalf("title = %q, want Planning", got)
		}
		if got := payload["body"]; got != "Line 1\nLine 2" {
			t.Fatalf("body = %q, want real multiline body", got)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"discussion":{"id":8,"title":"Planning","project_id":2}}`))
	}))
	defer server.Close()

	bodyFile := writeTextFile(t, "discussion.md", `Line 1\nLine 2`)
	setAgentEnv(t, server.URL)
	if err := run([]string{"projects", "discussions", "create", "2", "--title", "Planning", "--body-file", bodyFile}); err != nil {
		t.Fatalf("run projects discussions create: %v", err)
	}
}

func TestProjectsDiscussionsCreateRequiresTitleAndBody(t *testing.T) {
	bodyFile := writeTextFile(t, "discussion.md", "Body")
	if err := run([]string{"projects", "discussions", "create", "2", "--body-file", bodyFile}); err == nil || !strings.Contains(err.Error(), "--title is required") {
		t.Fatalf("err = %v, want title required", err)
	}
	if err := run([]string{"projects", "discussions", "create", "2", "--title", "Title"}); err == nil || !strings.Contains(err.Error(), "--body is required") {
		t.Fatalf("err = %v, want body required", err)
	}
}

func TestProjectsStatusesAliasGetsProjectTaskStatuses(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/projects/project-2/task_statuses" {
			t.Fatalf("path = %s, want /api/v1/projects/project-2/task_statuses", r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"task_statuses":[]}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"projects", "statuses", "project-2"}); err != nil {
		t.Fatalf("run projects statuses: %v", err)
	}
}

func TestProjectsTaskStatusesRequiresProjectID(t *testing.T) {
	if err := run([]string{"projects", "task-statuses"}); err == nil || !strings.Contains(err.Error(), "usage: missionbase-agent projects task-statuses <project-id>") {
		t.Fatalf("err = %v, want usage error", err)
	}
}

func TestTaskShowGetsFullTaskEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != "/api/v1/tasks/123" {
			t.Fatalf("path = %s, want /api/v1/tasks/123", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"task":{"id":123,"description_rich_text":{"plain_text":"full context"}}}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"task", "show", "123"}); err != nil {
		t.Fatalf("run task show: %v", err)
	}
}

func TestTaskAssignPostsUserAssignment(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/api/v1/tasks/123/assignments" {
			t.Fatalf("path = %s, want /api/v1/tasks/123/assignments", r.URL.Path)
		}
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if payload["user_id"] != "42" {
			t.Fatalf("user_id = %q, want 42", payload["user_id"])
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"assignment":{"task_id":123}}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"task", "assign", "123", "--user", "42"}); err != nil {
		t.Fatalf("run task assign user: %v", err)
	}
}

func TestTaskAssignPostsAgentAssignment(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if payload["agent_slug"] != "alden" {
			t.Fatalf("agent_slug = %q, want alden", payload["agent_slug"])
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"assignment":{"task_id":123}}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"task", "assign", "123", "--agent", "alden"}); err != nil {
		t.Fatalf("run task assign agent: %v", err)
	}
}

func TestTaskUnassignDeletesUserAssignment(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Fatalf("method = %s, want DELETE", r.Method)
		}
		if r.URL.Path != "/api/v1/tasks/123/assignments/42" {
			t.Fatalf("path = %s, want /api/v1/tasks/123/assignments/42", r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"message":"Assignment removed successfully"}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"task", "unassign", "123", "--user", "42"}); err != nil {
		t.Fatalf("run task unassign user: %v", err)
	}
}

func TestTaskUnassignSelfDeletesCurrentAgentAssignment(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Fatalf("method = %s, want DELETE", r.Method)
		}
		if r.URL.Path != "/api/v1/tasks/123/assignments/agent" {
			t.Fatalf("path = %s, want /api/v1/tasks/123/assignments/agent", r.URL.Path)
		}
		if got := r.URL.Query().Get("agent_slug"); got != "missionbase-dev" {
			t.Fatalf("agent_slug query = %q, want missionbase-dev", got)
		}
		if got := r.URL.Query().Get("assignee_type"); got != "Agent" {
			t.Fatalf("assignee_type query = %q, want Agent", got)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"message":"Assignment removed successfully"}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"task", "unassign", "123", "--self"}); err != nil {
		t.Fatalf("run task unassign self: %v", err)
	}
}

func TestTaskAssignAndUnassignValidateOptions(t *testing.T) {
	if err := run([]string{"task", "assign", "123", "--bogus", "42"}); err == nil || !strings.Contains(err.Error(), "unknown task assign option") {
		t.Fatalf("err = %v, want unknown assign option", err)
	}
	if err := run([]string{"task", "unassign", "123", "--self", "extra"}); err == nil || !strings.Contains(err.Error(), "usage:") {
		t.Fatalf("err = %v, want self usage error", err)
	}
}

func TestNormalizeAgentAuthoredBodyConvertsEscapedNewlinesOutsideCode(t *testing.T) {
	body := `Here's the summary:\n\n- first\n- use ` + "`printf 'a\\nb'`" + `\n- shell 'a\nb'\n- JSON {"text":"a\nb"}`
	want := "Here's the summary:\n\n- first\n- use `printf 'a\\nb'`\n- shell 'a\\nb'\n- JSON {\"text\":\"a\\nb\"}"
	if got := normalizeAgentAuthoredBody(body); got != want {
		t.Fatalf("normalized body = %q, want %q", got, want)
	}
}

func TestNormalizeAgentAuthoredBodyConvertsEscapedNewlinesInFencedCode(t *testing.T) {
	body := "Summary:\\n\\n```text\\nssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAACAQ user@host\\n```\\n\\nNext `printf 'a\\\\nb'`."
	want := "Summary:\n\n```text\nssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAACAQ user@host\n```\n\nNext `printf 'a\\\\nb'`."
	if got := normalizeAgentAuthoredBody(body); got != want {
		t.Fatalf("normalized body = %q, want %q", got, want)
	}
}

func TestDirectMessageSendNormalizesEscapedNewlines(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/api/v1/agent/direct_messages" {
			t.Fatalf("path = %s, want /api/v1/agent/direct_messages", r.URL.Path)
		}

		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if payload["body"] != "Line one\nLine two" {
			t.Fatalf("body payload = %q, want normalized newline", payload["body"])
		}

		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"message":{"id":321}}`))
	}))
	defer server.Close()

	bodyFile := writeTextFile(t, "dm.md", `Line one\nLine two`)
	setAgentEnv(t, server.URL)
	if err := run([]string{"dm", "send", "--to", "missionbase-lead", "--body-file", bodyFile}); err != nil {
		t.Fatalf("run dm send: %v", err)
	}
}

// --hold (Missionbase #1013): the message says the answer is on its way, sent as hold: true; without it, no hold.
func TestDirectMessageSendHold(t *testing.T) {
	var payloads []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/agent/direct_messages" {
			t.Fatalf("request = %s %s, want POST /api/v1/agent/direct_messages", r.Method, r.URL.Path)
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		payloads = append(payloads, payload)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"message":{"id":321,"hold":true}}`))
	}))
	defer server.Close()

	bodyFile := writeTextFile(t, "dm.md", "Let me check with Prime.")
	setAgentEnv(t, server.URL)
	if err := run([]string{"dm", "send", "--chat", "42", "--hold", "--body-file", bodyFile}); err != nil {
		t.Fatalf("run dm send --hold: %v", err)
	}
	if err := run([]string{"dm", "send", "--to", "daniel", "--body-file", bodyFile}); err != nil {
		t.Fatalf("run dm send: %v", err)
	}

	if len(payloads) != 2 {
		t.Fatalf("requests = %d, want 2", len(payloads))
	}
	held := payloads[0]
	if held["hold"] != true || held["chat_id"] != "42" || held["body"] != "Let me check with Prime." {
		t.Fatalf("--hold payload = %v, want hold true, chat_id 42 and the body", held)
	}
	if _, ok := payloads[1]["hold"]; ok {
		t.Fatalf("payload without --hold = %v, want no hold", payloads[1])
	}
	if payloads[1]["to"] != "daniel" {
		t.Fatalf("payload to = %v, want daniel", payloads[1]["to"])
	}
}

// A Builder can't be messaged directly or send DMs (Missionbase #874): the server's refusal is what the agent reads.
func TestDirectMessageSendShowsRefusal(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"error":{"code":"validation_error","message":"Claude is a Builder: it can't send DMs. Post on your task and tag the Lead instead.","details":{}}}`))
	}))
	defer server.Close()

	bodyFile := writeTextFile(t, "dm.md", "Merge order?")
	setAgentEnv(t, server.URL)
	err := run([]string{"dm", "send", "--to", "missionbase-lead", "--body-file", bodyFile})
	if err == nil {
		t.Fatal("dm send succeeded, want the refusal")
	}
	want := "Claude is a Builder: it can't send DMs. Post on your task and tag the Lead instead. (HTTP 422 validation_error)"
	if err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
	if code := exitCodeFor(err); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
}

func TestConversationCommentPostsComment(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/api/v1/conversations/456/comments" {
			t.Fatalf("path = %s, want /api/v1/conversations/456/comments", r.URL.Path)
		}
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "missionbase-dev" {
			t.Fatalf("agent slug header = %q, want missionbase-dev", got)
		}

		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if payload["message"] != "General conversation reply" {
			t.Fatalf("message payload = %q, want General conversation reply", payload["message"])
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"comment":{"id":654,"body":"General conversation reply"}}`))
	}))
	defer server.Close()

	bodyFile := writeTextFile(t, "discussion.md", "General conversation reply")
	setAgentEnv(t, server.URL)
	if err := run([]string{"discussion", "message", "456", "--body-file", bodyFile}); err != nil {
		t.Fatalf("run discussion message: %v", err)
	}
}

func TestDiscussionConvertPostsPayload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/conversations/456/task_conversion" {
			t.Fatalf("%s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "missionbase-dev" {
			t.Fatalf("agent slug header = %q, want missionbase-dev", got)
		}
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode payload: %v", err)
		}
		if payload["title"] != "Converted" || payload["description"] != "Body" || payload["assign_to_agent_slug"] != "missionbase-dev" {
			t.Fatalf("payload = %#v", payload)
		}
		_, _ = w.Write([]byte(`{"task":{"id":99}}`))
	}))
	defer server.Close()

	bodyFile := writeTextFile(t, "description.md", "Body")
	setAgentEnv(t, server.URL)
	if err := run([]string{"discussion", "convert", "456", "--title", "Converted", "--description-file", bodyFile, "--assign-agent", "missionbase-dev"}); err != nil {
		t.Fatalf("run discussion convert: %v", err)
	}
}

func TestConversationCommentRejectsBlankBody(t *testing.T) {
	bodyFile := writeTextFile(t, "blank.md", "   ")
	if err := run([]string{"discussion", "message", "456", "--body-file", bodyFile}); err == nil || !strings.Contains(err.Error(), "--body or at least one attachment") {
		t.Fatalf("err = %v, want blank body error", err)
	}
}

func TestConversationCommentPostsMultipartAttachment(t *testing.T) {
	attachment := writePNG(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/conversations/456/comments" {
			t.Fatalf("path = %s, want /api/v1/conversations/456/comments", r.URL.Path)
		}
		if got := r.Header.Get("Content-Type"); !strings.HasPrefix(got, "multipart/form-data;") {
			t.Fatalf("content-type = %q, want multipart/form-data", got)
		}
		if err := r.ParseMultipartForm(6 * 1024 * 1024); err != nil {
			t.Fatalf("parse multipart: %v", err)
		}
		if got := r.FormValue("message"); got != "See attached" {
			t.Fatalf("message = %q, want See attached", got)
		}
		if len(r.MultipartForm.File["attachments[]"]) != 1 {
			t.Fatalf("attachments count = %d, want 1", len(r.MultipartForm.File["attachments[]"]))
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"comment":{"id":655}}`))
	}))
	defer server.Close()

	bodyFile := writeTextFile(t, "discussion.md", "See attached")
	setAgentEnv(t, server.URL)
	if err := run([]string{"discussion", "reply", "456", "--body-file", bodyFile, "--attach", attachment}); err != nil {
		t.Fatalf("run discussion reply with attachment: %v", err)
	}
}

func TestTaskCommentPostsComment(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/api/v1/tasks/123/comments" {
			t.Fatalf("path = %s, want /api/v1/tasks/123/comments", r.URL.Path)
		}
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "missionbase-dev" {
			t.Fatalf("agent slug header = %q, want missionbase-dev", got)
		}

		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if payload["message"] != "Done and documented" {
			t.Fatalf("message payload = %q, want Done and documented", payload["message"])
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"comment":{"id":321,"content":"Done and documented"}}`))
	}))
	defer server.Close()

	bodyFile := writeTextFile(t, "comment.md", "Done and documented")
	setAgentEnv(t, server.URL)
	if err := run([]string{"task", "message", "123", "--body-file", bodyFile}); err != nil {
		t.Fatalf("run task message: %v", err)
	}
}

func TestTaskCommentNormalizesEscapedNewlines(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if payload["message"] != "Done\n\n- documented" {
			t.Fatalf("message payload = %q, want normalized newlines", payload["message"])
		}

		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"comment":{"id":324}}`))
	}))
	defer server.Close()

	bodyFile := writeTextFile(t, "comment.md", `Done\n\n- documented`)
	setAgentEnv(t, server.URL)
	if err := run([]string{"task", "message", "123", "--body-file", bodyFile}); err != nil {
		t.Fatalf("run task message: %v", err)
	}
}

func TestTaskCommentPreservesMarkdownInlineAndFencedCode(t *testing.T) {
	body := "Findings:\\n\\n- Run `git pull --ff-only`, `xcodebuild`, `xcrun simctl`, and `./scripts/ios_build`.\\n- User is `iosagent`.\\n\\n```text\\nssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAACAQ user@host\\n```"
	want := "Findings:\n\n- Run `git pull --ff-only`, `xcodebuild`, `xcrun simctl`, and `./scripts/ios_build`.\n- User is `iosagent`.\n\n```text\nssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAACAQ user@host\n```"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if payload["message"] != want {
			t.Fatalf("message payload = %q, want %q", payload["message"], want)
		}

		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"comment":{"id":327}}`))
	}))
	defer server.Close()

	bodyFile := writeTextFile(t, "comment.md", body)
	setAgentEnv(t, server.URL)
	if err := run([]string{"task", "message", "123", "--body-file", bodyFile}); err != nil {
		t.Fatalf("run task message: %v", err)
	}
}

func TestTaskCommentReadsMarkdownBodyFile(t *testing.T) {
	want := "## Findings\n\n- Preserved `context: \"modal\"`\n\n```text\nquoted \"value\" and `ticks`\n```\n"
	bodyFile := filepath.Join(t.TempDir(), "comment.md")
	if err := os.WriteFile(bodyFile, []byte(want), 0o600); err != nil {
		t.Fatalf("write body file: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if payload["message"] != want {
			t.Fatalf("message payload = %q, want %q", payload["message"], want)
		}

		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"comment":{"id":325}}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"task", "message", "123", "--body-file", bodyFile}); err != nil {
		t.Fatalf("run task message with body file: %v", err)
	}
}

func TestConversationCommentRejectsBodyStdin(t *testing.T) {
	err := run([]string{"discussion", "message", "456", "--body-stdin"})
	if err == nil || !strings.Contains(err.Error(), "--body-stdin is not supported") {
		t.Fatalf("err = %v, want body stdin unsupported", err)
	}
}

func TestBodyFileDashRejectsStdinAlias(t *testing.T) {
	err := run([]string{"task", "message", "123", "--body-file", "-"})
	if err == nil || !strings.Contains(err.Error(), "stdin body input is not supported") {
		t.Fatalf("err = %v, want stdin body input unsupported", err)
	}
}

func TestTaskCommentSupportsAliasAndMessageFlag(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/api/v1/tasks/task-123/comments" {
			t.Fatalf("path = %s, want /api/v1/tasks/task-123/comments", r.URL.Path)
		}

		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if payload["message"] != "Alias body" {
			t.Fatalf("message payload = %q, want Alias body", payload["message"])
		}

		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"comment":{"id":322}}`))
	}))
	defer server.Close()

	bodyFile := writeTextFile(t, "comment.md", "Alias body")
	setAgentEnv(t, server.URL)
	if err := run([]string{"task", "create-comment", "task-123", "--message-file", bodyFile}); err != nil {
		t.Fatalf("run task create-comment: %v", err)
	}
}

func TestTaskCommentRejectsBlankBody(t *testing.T) {
	bodyFile := writeTextFile(t, "blank.md", "   ")
	if err := run([]string{"task", "message", "123", "--body-file", bodyFile}); err == nil {
		t.Fatal("expected blank comment body error")
	}
}

func TestTaskCommentRejectsInlineBody(t *testing.T) {
	err := run([]string{"task", "message", "123", "--body", "inline"})
	if err == nil || !strings.Contains(err.Error(), "--body is not supported") {
		t.Fatalf("err = %v, want inline body unsupported", err)
	}
}

func TestTaskCommentPostsMultipartAttachment(t *testing.T) {
	attachment := writePNG(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Content-Type"); !strings.HasPrefix(got, "multipart/form-data;") {
			t.Fatalf("content-type = %q, want multipart/form-data", got)
		}
		if err := r.ParseMultipartForm(6 * 1024 * 1024); err != nil {
			t.Fatalf("parse multipart: %v", err)
		}
		if got := r.FormValue("message"); got != "See screenshot" {
			t.Fatalf("message = %q, want See screenshot", got)
		}
		files := r.MultipartForm.File["attachments[]"]
		if len(files) != 1 {
			t.Fatalf("attachments count = %d, want 1", len(files))
		}
		if files[0].Filename != filepath.Base(attachment) {
			t.Fatalf("filename = %q", files[0].Filename)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"comment":{"id":323}}`))
	}))
	defer server.Close()

	bodyFile := writeTextFile(t, "comment.md", "See screenshot")
	setAgentEnv(t, server.URL)
	if err := run([]string{"task", "message", "123", "--body-file", bodyFile, "--attach", attachment}); err != nil {
		t.Fatalf("run task message with attachment: %v", err)
	}
}

func TestTaskCreateReadsMarkdownBodyFile(t *testing.T) {
	want := "## Details\n\n- Preserved `context: \"modal\"`\n\n```text\nliteral `ticks` and \"quotes\"\n```\n"
	bodyFile := writeTextFile(t, "body.md", want)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/tasks" {
			t.Fatalf("path = %s, want /api/v1/tasks", r.URL.Path)
		}
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if payload["body"] != want {
			t.Fatalf("body = %q, want %q", payload["body"], want)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"task":{"id":986}}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"task", "create", "--title", "With body", "--project", "2", "--assign-agent", "missionbase-dev", "--body-file", bodyFile}); err != nil {
		t.Fatalf("run task create with body file: %v", err)
	}
}

func TestTaskCreateWithoutAssigneePostsUnassignedPayload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/tasks" {
			t.Fatalf("path = %s, want /api/v1/tasks", r.URL.Path)
		}
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if payload["title"] != "Unassigned" {
			t.Fatalf("title = %q, want Unassigned", payload["title"])
		}
		if payload["project_id"] != "2" {
			t.Fatalf("project_id = %q, want 2", payload["project_id"])
		}
		if _, ok := payload["box_id"]; ok {
			t.Fatalf("box_id unexpectedly present in payload: %#v", payload)
		}
		if _, ok := payload["assign_to_agent_slug"]; ok {
			t.Fatalf("assign_to_agent_slug unexpectedly present in payload: %#v", payload)
		}
		if _, ok := payload["assign_to_user_id"]; ok {
			t.Fatalf("assign_to_user_id unexpectedly present in payload: %#v", payload)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"task":{"id":989,"assignees":[]}}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"task", "create", "--title", "Unassigned", "--project", "2"}); err != nil {
		t.Fatalf("run task create without assignee: %v", err)
	}
}

func TestTaskCreateWithDeadlinePostsDeadline(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if payload["deadline"] != "2026-07-15" {
			t.Fatalf("deadline = %q, want 2026-07-15", payload["deadline"])
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"task":{"id":991,"deadline":"2026-07-15"}}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"task", "create", "--title", "With deadline", "--project", "2", "--deadline", "2026-07-15"}); err != nil {
		t.Fatalf("run task create with deadline: %v", err)
	}
}

func TestTaskCreateRejectsInvalidDeadline(t *testing.T) {
	if err := run([]string{"task", "create", "--title", "Bad deadline", "--project", "2", "--deadline", "2026-99-99"}); err == nil || !strings.Contains(err.Error(), "deadline must be a valid date in YYYY-MM-DD format") {
		t.Fatalf("err = %v, want invalid deadline error", err)
	}
}

func TestTaskUpdateTitlePatchesTitleWithoutOtherChanges(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/api/v1/tasks/123" {
			t.Fatalf("request = %s %s, want PATCH /api/v1/tasks/123", r.Method, r.URL.Path)
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if len(payload) != 1 || payload["title"] != "New title" {
			t.Fatalf("payload = %#v, want title only", payload)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"task":{"id":123,"title":"New title"}}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"task", "update", "123", "--title", "New title"}); err != nil {
		t.Fatalf("run task update title: %v", err)
	}
}

func TestTaskUpdateRejectsBlankTitle(t *testing.T) {
	if err := run([]string{"task", "update", "123", "--title", "  "}); err == nil || !strings.Contains(err.Error(), "--title requires a non-empty value") {
		t.Fatalf("err = %v, want non-empty title error", err)
	}
}

func TestTaskUpdateDeadlinePatchesDeadline(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch {
			t.Fatalf("method = %s, want PATCH", r.Method)
		}
		if r.URL.Path != "/api/v1/tasks/123" {
			t.Fatalf("path = %s, want /api/v1/tasks/123", r.URL.Path)
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if payload["deadline"] != "2026-07-15" {
			t.Fatalf("deadline = %#v, want 2026-07-15", payload["deadline"])
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"task":{"id":123,"deadline":"2026-07-15"}}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"task", "update", "123", "--deadline", "2026-07-15"}); err != nil {
		t.Fatalf("run task update deadline: %v", err)
	}
}

func TestTaskUpdateNoDeadlinePatchesNullDeadline(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		value, ok := payload["deadline"]
		if !ok {
			t.Fatalf("deadline key missing from payload: %#v", payload)
		}
		if value != nil {
			t.Fatalf("deadline = %#v, want nil", value)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"task":{"id":123,"deadline":null}}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"task", "update", "123", "--no-deadline"}); err != nil {
		t.Fatalf("run task update --no-deadline: %v", err)
	}
}

func TestTaskUpdateRejectsInvalidDeadline(t *testing.T) {
	if err := run([]string{"task", "update", "123", "--deadline", "not-a-date"}); err == nil || !strings.Contains(err.Error(), "deadline must be a valid date in YYYY-MM-DD format") {
		t.Fatalf("err = %v, want invalid deadline error", err)
	}
}

func TestTaskUpdateRejectsDeadlineAndNoDeadline(t *testing.T) {
	if err := run([]string{"task", "update", "123", "--deadline", "2026-07-15", "--no-deadline"}); err == nil || !strings.Contains(err.Error(), "use only one of --deadline or --no-deadline") {
		t.Fatalf("err = %v, want mutually exclusive deadline error", err)
	}
}

func TestTaskHelpDocumentsDeadlineOptions(t *testing.T) {
	stdout := captureStdout(t, func() {
		printHelp()
	})
	for _, want := range []string{"--body-file PATH", "Update task title, description, deadline, start date or recurrence", "--title TITLE", "--deadline YYYY-MM-DD", "--no-deadline", "--start-on YYYY-MM-DD | --no-start-on"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("help missing %q in:\n%s", want, stdout)
		}
	}
	if strings.Contains(strings.ToLower(stdout), "schedul") {
		t.Fatalf("help still mentions task scheduling:\n%s", stdout)
	}
}

// Task scheduling is retired (the API answers its params with 422): the flags are unknown and
// nothing is sent.
func TestSchedulingFlagsAreRejectedBeforeSending(t *testing.T) {
	setAgentEnv(t, "http://127.0.0.1:1") // nothing listens: any request would fail differently
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"task", "create", "--title", "T", "--project", "2", "--scheduled-at", "2026-07-15T09:30:00Z"}, `"--scheduled-at"`},
		{[]string{"task", "update", "123", "--scheduled-at", "2026-07-15 09:30"}, `unknown task update option "--scheduled-at"`},
		{[]string{"task", "update", "123", "--no-scheduled-at"}, `unknown task update option "--no-scheduled-at"`},
		{[]string{"task", "update", "123", "--clear-scheduled-at"}, `unknown task update option "--clear-scheduled-at"`},
		{[]string{"tasks", "--user", "@DanielLemky", "--scheduled", "future"}, `unknown tasks option "--scheduled"`},
		{[]string{"projects", "tasks", "2", "--scheduled", "all"}, `"--scheduled"`},
	} {
		err := run(tc.args)
		if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "127.0.0.1") {
			t.Fatalf("%v: err = %v, want %s rejected before sending", tc.args, err, tc.want)
		}
	}
}

func TestTaskCreatePreservesAssignedAgentPayload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if payload["assign_to_agent_slug"] != "missionbase-dev" {
			t.Fatalf("assign_to_agent_slug = %q, want missionbase-dev", payload["assign_to_agent_slug"])
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"task":{"id":990}}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"task", "create", "--title", "Assigned", "--project", "2", "--assign-agent", "missionbase-dev"}); err != nil {
		t.Fatalf("run assigned task create: %v", err)
	}
}

func TestTaskCreateRejectsBothAgentAndUserAssignment(t *testing.T) {
	if err := run([]string{"task", "create", "--title", "Both", "--project", "2", "--assign-agent", "missionbase-dev", "--assign-user", "42"}); err == nil || !strings.Contains(err.Error(), "use only one of --assign-agent or --assign-user") {
		t.Fatalf("err = %v, want mutually exclusive assignment error", err)
	}
}

func TestTaskCreateRejectsInlineBodyAndStdin(t *testing.T) {
	if err := run([]string{"task", "create", "--title", "Inline", "--project", "2", "--assign-agent", "missionbase-dev", "--body", "inline"}); err == nil || !strings.Contains(err.Error(), "--body is not supported") {
		t.Fatalf("err = %v, want inline body unsupported", err)
	}
	if err := run([]string{"task", "create", "--title", "Stdin", "--project", "2", "--assign-agent", "missionbase-dev", "--body-stdin"}); err == nil || !strings.Contains(err.Error(), "--body-stdin is not supported") {
		t.Fatalf("err = %v, want body stdin unsupported", err)
	}
}

func TestTaskCreatePostsMultipartAttachmentAndBlob(t *testing.T) {
	attachment := writePNG(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/tasks" {
			t.Fatalf("path = %s, want /api/v1/tasks", r.URL.Path)
		}
		if err := r.ParseMultipartForm(6 * 1024 * 1024); err != nil {
			t.Fatalf("parse multipart: %v", err)
		}
		if got := r.FormValue("title"); got != "With attachment" {
			t.Fatalf("title = %q", got)
		}
		if got := r.MultipartForm.Value["attachment_blobs[]"]; len(got) != 1 || got[0] != "signed123" {
			t.Fatalf("attachment_blobs = %#v", got)
		}
		if len(r.MultipartForm.File["attachments[]"]) != 1 {
			t.Fatalf("attachments count = %d, want 1", len(r.MultipartForm.File["attachments[]"]))
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"task":{"id":987}}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"task", "create", "--title", "With attachment", "--project", "2", "--assign-agent", "missionbase-dev", "--attach", attachment, "--attach-blob", "signed123"}); err != nil {
		t.Fatalf("run task create with attachment: %v", err)
	}
}

func TestTaskCreatePostsHEICMultipartAttachment(t *testing.T) {
	attachment := writeHEIC(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(6 * 1024 * 1024); err != nil {
			t.Fatalf("parse multipart: %v", err)
		}
		files := r.MultipartForm.File["attachments[]"]
		if len(files) != 1 {
			t.Fatalf("attachments count = %d, want 1", len(files))
		}
		if got := files[0].Header.Get("Content-Type"); got != "image/heic" {
			t.Fatalf("attachment content type = %q, want image/heic", got)
		}
		if files[0].Filename != filepath.Base(attachment) {
			t.Fatalf("filename = %q", files[0].Filename)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"task":{"id":988}}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"task", "create", "--title", "With HEIC attachment", "--project", "2", "--assign-agent", "missionbase-dev", "--attach", attachment}); err != nil {
		t.Fatalf("run task create with HEIC attachment: %v", err)
	}
}

func TestDocumentShowGetsMarkdownByDefault(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != "/api/v1/documents/77" {
			t.Fatalf("path = %s, want /api/v1/documents/77", r.URL.Path)
		}
		if got := r.URL.Query().Get("format"); got != "markdown" {
			t.Fatalf("format = %q, want markdown", got)
		}
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "missionbase-dev" {
			t.Fatalf("agent slug header = %q, want missionbase-dev", got)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"document":{"id":77,"format":"markdown","url":"https://dash.missionbase.app/projects/2/files/77","body":"# Heading\n\nBody"}}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	var stderr string
	stdout := captureStdout(t, func() {
		stderr = captureStderr(t, func() {
			if err := run([]string{"document", "show", "77"}); err != nil {
				t.Fatalf("run document show: %v", err)
			}
		})
	})
	if stdout != "# Heading\n\nBody\n" {
		t.Fatalf("stdout = %q", stdout)
	}
	if !strings.Contains(stderr, "Document URL: https://dash.missionbase.app/projects/2/files/77") {
		t.Fatalf("stderr = %q, want document URL", stderr)
	}
}

func TestDocumentSubcommandHelpDoesNotCallAPI(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"show", []string{"document", "show", "--help"}, "missionbase-agent document show <document-id> [--format markdown|html|plain-text]"},
		{"fetch", []string{"document", "fetch", "--help"}, "missionbase-agent document fetch <document-id> [--format markdown|html|plain-text]"},
		{"edit", []string{"document", "edit", "--help"}, "missionbase-agent document edit <document-id> [--title TITLE] --body-file PATH"},
	} {
		stdout := captureStdout(t, func() {
			if err := run(tc.args); err != nil {
				t.Fatalf("run %s --help: %v", tc.name, err)
			}
		})
		if !strings.Contains(stdout, tc.want) {
			t.Fatalf("%s help missing %q in:\n%s", tc.name, tc.want, stdout)
		}
	}
}

func TestDocumentShowSupportsFormats(t *testing.T) {
	formats := []string{"markdown", "html", "plain-text"}
	for _, format := range formats {
		t.Run(format, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if got := r.URL.Query().Get("format"); got != format {
					t.Fatalf("format = %q, want %s", got, format)
				}
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"document":{"id":77,"body":"ok"}}`))
			}))
			defer server.Close()

			setAgentEnv(t, server.URL)
			if err := run([]string{"document", "show", "77", "--format", format}); err != nil {
				t.Fatalf("run document show --format %s: %v", format, err)
			}
		})
	}
}

func TestDocumentFetchRemainsCompatibilityAlias(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/documents/77" {
			t.Fatalf("path = %s, want /api/v1/documents/77", r.URL.Path)
		}
		if got := r.URL.Query().Get("format"); got != "plain-text" {
			t.Fatalf("format = %q, want plain-text", got)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"document":{"id":77,"body":"ok"}}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"document", "fetch", "77", "--format", "plain-text"}); err != nil {
		t.Fatalf("run document fetch alias: %v", err)
	}
}

func TestDocumentFetchRejectsInvalidFormat(t *testing.T) {
	if err := run([]string{"document", "fetch", "77", "--format", "json"}); err == nil || !strings.Contains(err.Error(), "invalid document format") {
		t.Fatalf("err = %v, want invalid format", err)
	}
}

func TestDocumentCreatePostsFileBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/api/v1/projects/2/documents" {
			t.Fatalf("path = %s, want /api/v1/projects/2/documents", r.URL.Path)
		}
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "missionbase-dev" {
			t.Fatalf("agent slug header = %q, want missionbase-dev", got)
		}
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if payload["title"] != "Runbook" {
			t.Fatalf("title = %q, want Runbook", payload["title"])
		}
		if payload["body"] != "# Heading\n\nLine 2" {
			t.Fatalf("body = %q", payload["body"])
		}
		if payload["folder_id"] != "67" {
			t.Fatalf("folder_id = %q, want 67", payload["folder_id"])
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"document":{"id":77,"title":"Runbook","url":"https://dash.missionbase.app/projects/2/files/77","project_file_id":88,"parent_folder_id":67,"version_count":1}}`))
	}))
	defer server.Close()

	bodyFile := writeTextFile(t, "document.md", "# Heading\n\nLine 2")
	setAgentEnv(t, server.URL)
	stdout := captureStdout(t, func() {
		if err := run([]string{"document", "create", "--project", "2", "--title", "Runbook", "--body-file", bodyFile, "--folder", "67"}); err != nil {
			t.Fatalf("run document create: %v", err)
		}
	})
	if !strings.Contains(stdout, `"url":"https://dash.missionbase.app/projects/2/files/77"`) {
		t.Fatalf("stdout = %q, want document url", stdout)
	}
	if !strings.Contains(stdout, `"project_file_id":88`) || !strings.Contains(stdout, `"parent_folder_id":67`) {
		t.Fatalf("stdout = %q, want backing ProjectFile metadata", stdout)
	}
}

func TestDocumentCreateRootPlacement(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if payload["folder_id"] != "root" {
			t.Fatalf("folder_id = %q, want root", payload["folder_id"])
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"document":{"id":77,"title":"Runbook","project_file_id":88}}`))
	}))
	defer server.Close()

	bodyFile := writeTextFile(t, "document.md", "Body")
	setAgentEnv(t, server.URL)
	if err := run([]string{"document", "create", "--project", "2", "--title", "Runbook", "--body-file", bodyFile, "--root"}); err != nil {
		t.Fatalf("run document create: %v", err)
	}
}

func TestDocumentCreateRejectsFolderAndRootTogether(t *testing.T) {
	bodyFile := writeTextFile(t, "document.md", "Body")
	if err := run([]string{"document", "create", "--project", "2", "--title", "Runbook", "--body-file", bodyFile, "--folder", "67", "--root"}); err == nil || !strings.Contains(err.Error(), "use only one of --folder or --root") {
		t.Fatalf("err = %v, want mutually exclusive folder/root", err)
	}
}

func TestDocumentEditPatchesFileBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch {
			t.Fatalf("method = %s, want PATCH", r.Method)
		}
		if r.URL.Path != "/api/v1/documents/77" {
			t.Fatalf("path = %s, want /api/v1/documents/77", r.URL.Path)
		}
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if payload["title"] != "Updated" || payload["body"] != "Updated body" {
			t.Fatalf("payload = %#v", payload)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"document":{"id":77,"title":"Updated","version_count":2}}`))
	}))
	defer server.Close()

	bodyFile := writeTextFile(t, "document.md", "Updated body")
	setAgentEnv(t, server.URL)
	if err := run([]string{"document", "edit", "77", "--title", "Updated", "--body-file", bodyFile}); err != nil {
		t.Fatalf("run document edit: %v", err)
	}
}

func TestTaskMovePatchesProjectID(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch {
			t.Fatalf("method = %s, want PATCH", r.Method)
		}
		if r.URL.Path != "/api/v1/tasks/123" {
			t.Fatalf("path = %s, want /api/v1/tasks/123", r.URL.Path)
		}
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if len(payload) != 1 || payload["project_id"] != "42" {
			t.Fatalf("payload = %#v, want only project_id 42", payload)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"task":{"id":123,"project":{"id":42}}}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"task", "move", "123", "--project", "42"}); err != nil {
		t.Fatalf("run task move: %v", err)
	}
	if err := run([]string{"task", "move", "123", "--project-id", "42"}); err != nil {
		t.Fatalf("run task move --project-id: %v", err)
	}
}

func TestTaskMoveRequiresProject(t *testing.T) {
	if err := run([]string{"task", "move", "123"}); err == nil || !strings.Contains(err.Error(), "task move <task-id> --project PROJECT_ID") {
		t.Fatalf("err = %v, want usage error", err)
	}
	if err := run([]string{"task", "move", "123", "--status", "todo"}); err == nil || !strings.Contains(err.Error(), "unknown task move option") {
		t.Fatalf("err = %v, want unknown option error", err)
	}
}

func TestDocumentCommandsRequireFileBody(t *testing.T) {
	bodyFile := writeTextFile(t, "document.md", "Body")
	if err := run([]string{"document", "create", "--project", "2", "--title", "Runbook", "--body", "Body"}); err == nil || !strings.Contains(err.Error(), "use --body-file PATH") {
		t.Fatalf("err = %v, want body-file error", err)
	}
	if err := run([]string{"document", "create", "--project", "2", "--title", "Runbook"}); err == nil || !strings.Contains(err.Error(), "--body is required") {
		t.Fatalf("err = %v, want body required", err)
	}
	if err := run([]string{"document", "create", "--title", "Runbook", "--body-file", bodyFile}); err == nil || !strings.Contains(err.Error(), "--project is required") {
		t.Fatalf("err = %v, want project required", err)
	}
	if err := run([]string{"document", "edit", "77", "--body-file", "-"}); err == nil || !strings.Contains(err.Error(), "stdin body input is not supported") {
		t.Fatalf("err = %v, want stdin unsupported", err)
	}
}

func TestAttachmentRejectsUnsupportedType(t *testing.T) {
	path := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(path, []byte("plain text"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"task", "message", "123", "--attach", path}); err == nil || !strings.Contains(err.Error(), "unsupported attachment type") {
		t.Fatalf("err = %v, want unsupported attachment type", err)
	}
}

func TestSidebarSubcommandHelpDoesNotResolveUser(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"pins", []string{"sidebar", "pins", "--help"}, "missionbase-agent sidebar pins --user ID|@mention"},
		{"pin", []string{"sidebar", "pin", "--help"}, "missionbase-agent sidebar pin --user ID|@mention --type project_file --id ID"},
		{"unpin", []string{"sidebar", "unpin", "--help"}, "missionbase-agent sidebar unpin --user ID|@mention --type project_file --id ID"},
	} {
		stdout := captureStdout(t, func() {
			if err := run(tc.args); err != nil {
				t.Fatalf("run %s --help: %v", tc.name, err)
			}
		})
		if !strings.Contains(stdout, tc.want) {
			t.Fatalf("%s help missing %q in:\n%s", tc.name, tc.want, stdout)
		}
	}
}

func TestSidebarCommandsUseAgentEndpointWithTargetUser(t *testing.T) {
	seen := map[string]bool{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "missionbase-dev" {
			t.Fatalf("agent slug header = %q, want missionbase-dev", got)
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/sidebar_pins":
			seen["pins"] = true
			if r.URL.Query().Get("user_id") != "7" {
				t.Fatalf("query = %s", r.URL.RawQuery)
			}
		case "POST /api/v1/sidebar_pins":
			seen["pin"] = true
			var payload map[string]string
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			if payload["user_id"] != "7" || payload["type"] != "project_file" || payload["id"] != "42" {
				t.Fatalf("payload = %#v", payload)
			}
		case "DELETE /api/v1/sidebar_pins":
			seen["unpin"] = true
			query := r.URL.Query()
			if query.Get("user_id") != "7" || query.Get("type") != "project_file" || query.Get("id") != "42" {
				t.Fatalf("query = %s", r.URL.RawQuery)
			}
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.String())
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	commands := [][]string{
		{"sidebar", "pins", "--user", "7"},
		{"sidebar", "pin", "--user", "7", "--type", "project_file", "--id", "42"},
		{"sidebar", "unpin", "--user", "7", "--type", "project_file", "--id", "42"},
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

func TestActivityCommandBuildsProjectQueryAndPrintsSummary(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-Missionbase-Agent-Slug"); got != "missionbase-dev" {
			t.Fatalf("agent slug header = %q, want missionbase-dev", got)
		}
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/projects/2/activity_events" {
			t.Fatalf("request = %s %s", r.Method, r.URL.String())
		}
		query := r.URL.Query()
		wants := map[string]string{
			"since":        "2026-07-01T00:00:00Z",
			"until":        "2026-07-02T00:00:00Z",
			"actor":        "Agent:2",
			"subject_type": "Task",
			"subject_id":   "2902",
			"action":       "task.updated",
			"cursor":       "99",
			"limit":        "5",
		}
		for key, want := range wants {
			if got := query.Get(key); got != want {
				t.Fatalf("query %s = %q, want %q (raw %s)", key, got, want, r.URL.RawQuery)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"activity_events":[{"id":100,"actor":{"type":"Agent","id":2,"name":"MissionbaseDev"},"scope":{"project":{"type":"Box","id":2,"name":"Missionbase"}},"subject":{"type":"Task","id":2902,"name":"Expose activity logging"},"action":"task.updated","timestamp":"2026-07-02T17:00:00Z","summary":"MissionbaseDev updated task 2902","source":"agent","metadata":{"field":"status"},"route":{"url":"https://dash.missionbase.app/tasks/2902"}}],"next_cursor":100}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	stdout := captureStdout(t, func() {
		if err := run([]string{"activity", "project", "2", "--since", "2026-07-01T00:00:00Z", "--until", "2026-07-02T00:00:00Z", "--actor", "Agent:2", "--subject-type", "Task", "--subject-id", "2902", "--action", "task.updated", "--cursor", "99", "--limit", "5"}); err != nil {
			t.Fatalf("run activity project: %v", err)
		}
	})
	for _, want := range []string{"2026-07-02T17:00:00Z", "Box #2 Missionbase", "Agent #2 MissionbaseDev", "task.updated", "Task #2902 Expose activity logging", "MissionbaseDev updated task 2902", "metadata:", "Next cursor: 100"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("stdout missing %q in:\n%s", want, stdout)
		}
	}
}

func TestProjectsActivityAliasAndJSONOutput(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/projects/2/activity_events" {
			t.Fatalf("request = %s %s", r.Method, r.URL.String())
		}
		if got := r.URL.Query().Get("limit"); got != "1" {
			t.Fatalf("limit = %q, want 1", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"activity_events":[],"next_cursor":null}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	stdout := captureStdout(t, func() {
		if err := run([]string{"projects", "activity", "2", "--limit", "1", "--json"}); err != nil {
			t.Fatalf("run projects activity: %v", err)
		}
	})
	if !strings.Contains(stdout, `"activity_events":[]`) {
		t.Fatalf("stdout = %s", stdout)
	}
}

func TestActivityProjectDurationBuildsProjectEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/projects/7/activity_events" {
			t.Fatalf("request = %s %s", r.Method, r.URL.String())
		}
		if r.URL.Query().Get("since") == "" {
			t.Fatalf("since missing from duration query: %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"activity_events":[],"next_cursor":null}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	stdout := captureStdout(t, func() {
		if err := run([]string{"activity", "project", "7", "--duration", "24h"}); err != nil {
			t.Fatalf("run activity project: %v", err)
		}
	})
	if !strings.Contains(stdout, "No activity events found.") {
		t.Fatalf("stdout = %s", stdout)
	}
}

func TestRemovedTeamAndWeekAgentCommandsAndFlags(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("unexpected request %s %s", r.Method, r.URL.String())
	}))
	defer server.Close()
	setAgentEnv(t, server.URL)

	tests := []struct {
		args []string
		want string
	}{
		{[]string{"week", "show"}, `unknown command "week"`},
		{[]string{"activity", "team", "7"}, `unknown activity scope "team"`},
		{[]string{"activity", "teams", "7"}, `unknown activity scope "teams"`},
		{[]string{"projects", "create", "--name", "Delivery", "--team", "42"}, `unknown projects create option "--team"`},
		{[]string{"projects", "create", "--name", "Delivery", "--team-id", "42"}, `unknown projects create option "--team-id"`},
		{[]string{"projects", "create", "--name", "Delivery", "--visibility", "team"}, `unknown projects create option "--visibility"`},
	}
	for _, tt := range tests {
		err := run(tt.args)
		if err == nil || err.Error() != tt.want {
			t.Fatalf("run %v: err = %v, want %q", tt.args, err, tt.want)
		}
	}
}

func TestActivityHelpMentionsJSONAndFilters(t *testing.T) {
	stdout := captureStdout(t, func() {
		if err := run([]string{"activity", "--help"}); err != nil {
			t.Fatalf("run activity help: %v", err)
		}
	})
	for _, want := range []string{"missionbase-agent activity project <id>", "--since TIME", "--cursor ID", "--json"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("help missing %q in:\n%s", want, stdout)
		}
	}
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

func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	original := os.Stderr
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = writer
	fn()
	_ = writer.Close()
	os.Stderr = original
	body, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func writeTextFile(t *testing.T, name, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func writePNG(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "screenshot.png")
	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0, 'I', 'E', 'N', 'D'}
	if err := os.WriteFile(path, png, 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, file)
	_ = file.Close()
	return path
}

func writeHEIC(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "iphone-screenshot.heic")
	heic := []byte{0, 0, 0, 24, 'f', 't', 'y', 'p', 'h', 'e', 'i', 'c', 0, 0, 0, 0, 'm', 'i', 'f', '1'}
	if err := os.WriteFile(path, heic, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func setAgentEnv(t *testing.T, baseURL string) {
	t.Helper()
	setAgentEnvNoSlug(t, baseURL)
	t.Setenv("MISSIONBASE_AGENT_SLUG", "missionbase-dev")
}

func setAgentEnvNoSlug(t *testing.T, baseURL string) {
	t.Helper()
	t.Setenv("MISSIONBASE_BASE_URL", baseURL)
	t.Setenv("MISSIONBASE_TOKEN", "test-token")
	t.Setenv("MISSIONBASE_AGENT_SLUG", "")
	// The tests may run inside a missionbase-runner run.
	t.Setenv(envRunnerRun, "")
	t.Setenv(envRunnerMachine, "")
	t.Setenv(envRunnerMachineName, "")
	t.Setenv("MISSIONBASE_AGENT_CREDENTIALS", filepath.Join(t.TempDir(), "credentials"))
	configPath := filepath.Join(t.TempDir(), "agent-config.json")
	if err := os.WriteFile(configPath, []byte(`{}`), 0o600); err != nil {
		t.Fatalf("write agent config: %v", err)
	}
	t.Setenv("MISSIONBASE_AGENT_CONFIG", configPath)
}

func TestTaskUpdateBodyFilePatchesBodyLikeTaskCreate(t *testing.T) {
	want := "## Details\n\n- Preserved `context: \"modal\"`\n\n```text\nliteral `ticks`\n```\n"
	bodyFile := writeTextFile(t, "description.md", want)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/api/v1/tasks/123" {
			t.Fatalf("request = %s %s, want PATCH /api/v1/tasks/123", r.Method, r.URL.Path)
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if len(payload) != 2 || payload["body"] != want || payload["title"] != "Renamed" {
			t.Fatalf("payload = %#v, want body and title", payload)
		}
		_, _ = w.Write([]byte(`{"task":{"id":123}}`))
	}))
	defer server.Close()

	setAgentEnv(t, server.URL)
	if err := run([]string{"task", "update", "123", "--title", "Renamed", "--body-file", bodyFile}); err != nil {
		t.Fatalf("run task update body file: %v", err)
	}
}

func TestTaskUpdateBodyFileRejectsInlineStdinAndEmptyBodies(t *testing.T) {
	empty := writeTextFile(t, "empty.md", "  \n")
	cases := map[string][]string{
		"is not supported; use --body-file PATH": {"task", "update", "1", "--body", "x"},
		"stdin body input is not supported":      {"task", "update", "1", "--body-file", "-"},
		"is empty":                               {"task", "update", "1", "--body-file", empty},
		"--body-file requires a file path":       {"task", "update", "1", "--body-file"},
	}
	for want, args := range cases {
		if err := run(args); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("run %v: err = %v, want %q", args, err, want)
		}
	}
}

func TestRemovedTaskStatusIDFlagsFailBeforeSending(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s %s", r.Method, r.URL.String())
	}))
	defer server.Close()
	setAgentEnv(t, server.URL)

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"projects", "tasks", "2", "--task-status-ids", "7,8"}, "--task-status-ids was removed"},
		{[]string{"discussion", "convert", "5", "--task-status-id", "9"}, "--task-status-id was removed"},
	} {
		err := run(tc.args)
		if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "--status") {
			t.Fatalf("%v: err = %v, want %q pointing to --status", tc.args, err, tc.want)
		}
	}

	stdout := captureStdout(t, func() { printHelp() })
	if strings.Contains(stdout, "task-status-id") || strings.Contains(stdout, "box-specific statuses") {
		t.Fatalf("help still mentions task status ids or per-box statuses:\n%s", stdout)
	}
}

// Start dates (Missionbase #352): a Backlog task's start_on, the day it moves to To Do.
func TestTaskStartOnFlagsSendStartOn(t *testing.T) {
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests = append(requests, r.Method+" "+r.URL.Path+" "+string(body))
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
		}
		_, _ = w.Write([]byte(`{"task":{"id":123,"status":"backlog","start_on":"2026-11-26"}}`))
	}))
	defer server.Close()
	setAgentEnv(t, server.URL)

	if err := run([]string{"task", "create", "--title", "Later", "--project", "2", "--start-on", "2026-11-26"}); err != nil {
		t.Fatalf("task create --start-on: %v", err)
	}
	if err := run([]string{"task", "update", "123", "--start-on", "2026-11-26"}); err != nil {
		t.Fatalf("task update --start-on: %v", err)
	}
	if err := run([]string{"task", "update", "123", "--no-start-on"}); err != nil {
		t.Fatalf("task update --no-start-on: %v", err)
	}

	want := []string{
		`POST /api/v1/tasks {"project_id":"2","start_on":"2026-11-26","title":"Later"}`,
		`PATCH /api/v1/tasks/123 {"start_on":"2026-11-26"}`,
		`PATCH /api/v1/tasks/123 {"start_on":null}`,
	}
	if strings.Join(requests, "\n") != strings.Join(want, "\n") {
		t.Fatalf("requests =\n%s\nwant\n%s", strings.Join(requests, "\n"), strings.Join(want, "\n"))
	}
}

func TestTaskStartOnFlagsRefuseBadInputBeforeSending(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
	}))
	defer server.Close()
	setAgentEnv(t, server.URL)

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"task", "create", "--title", "T", "--project", "2", "--start-on", "2026-11-31"}, "start_on must be a valid date in YYYY-MM-DD format"},
		{[]string{"task", "create", "--title", "T", "--project", "2", "--start-on"}, "--start-on requires a value"},
		{[]string{"task", "create", "--title", "T", "--project", "2", "--start-on", "2026-11-26", "--status", "todo"}, "--start-on is for Backlog tasks"},
		{[]string{"task", "create", "--title", "T", "--project", "2", "--start-on", "2026-11-26", "--start"}, "can't be used with --start"},
		{[]string{"task", "update", "123", "--start-on", "26/11/2026"}, "start_on must be a valid date in YYYY-MM-DD format"},
		{[]string{"task", "update", "123", "--start-on", "2026-11-26", "--no-start-on"}, "use only one of --start-on or --no-start-on"},
	} {
		err := run(tc.args)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v: err = %v, want %q", tc.args, err, tc.want)
		}
	}
}

func TestTaskStartOnInHelp(t *testing.T) {
	out := captureStdout(t, func() {
		if err := run([]string{"task", "update", "--help"}); err != nil {
			t.Fatalf("task update --help: %v", err)
		}
	})
	if !strings.Contains(out, "[--start-on YYYY-MM-DD | --no-start-on]") {
		t.Fatalf("task update --help = %q", out)
	}
}
