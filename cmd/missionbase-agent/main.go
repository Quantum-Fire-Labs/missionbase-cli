package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	activitypkg "github.com/Quantum-Fire-Labs/missionbase-cli/internal/activity"
	"github.com/Quantum-Fire-Labs/missionbase-cli/internal/config"
	"github.com/Quantum-Fire-Labs/missionbase-cli/internal/httpclient"
	"github.com/Quantum-Fire-Labs/missionbase-cli/internal/statuses"
	"github.com/Quantum-Fire-Labs/missionbase-cli/internal/textbody"
	"github.com/Quantum-Fire-Labs/missionbase-cli/internal/update"
)

var (
	Version = "dev"
	Commit  = "unknown"
	Repo    = "Quantum-Fire-Labs/missionbase-cli"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		if exitError, ok := err.(*exec.ExitError); ok {
			os.Exit(exitError.ExitCode())
		}
		fmt.Fprintf(os.Stderr, "missionbase-agent: %v\n", err)
		os.Exit(exitCodeFor(err))
	}
}

func run(args []string) error {
	if len(args) == 0 {
		printHelp()
		return nil
	}

	switch args[0] {
	case "help", "--help", "-h":
		printHelp()
	case "--skill":
		printSkill()
	case "version", "--version", "-v":
		fmt.Printf("Missionbase Agent CLI %s\nCommit: %s\n", Version, Commit)
	case "update":
		return update.Run(update.Options{CurrentVersion: Version, Repo: Repo, BinaryName: "missionbase-agent"}, args[1:])
	case "auth":
		return auth(args[1:])
	case "connect":
		return connect(args[1:])
	case "use":
		return useAgent(args[1:])
	case "pi":
		return pi(args[1:])
	case "me":
		return apiGet("/api/v1/agent/me")
	case "work":
		return work(args[1:])
	case "scratchpad":
		return scratchpad(args[1:])
	case "notes":
		return notesCommand(args[1:])
	case "listen":
		return listen(args[1:])
	case "dm":
		return directMessage(args[1:])
	case "draft", "drafts":
		return draftCommand(args[1:])
	case "wake", "wakes":
		return wakeCommand(args[1:])
	case "sessions", "session":
		return sessionsCommand(args[1:])
	case "agent":
		return agent(args[1:])
	case "document", "documents", "doc", "docs":
		return document(args[1:])
	case "tasks":
		return tasks(args[1:])
	case "project":
		return projectCommand(args[1:])
	case "task":
		return task(args[1:])
	case "discussion":
		return discussion(args[1:])
	case "conversation":
		return conversation(args[1:])
	case "workspace":
		return workspace(args[1:])
	case "members":
		return members(args[1:])
	case "sidebar":
		return sidebar(args[1:])
	case "projects":
		return projects(args[1:])
	case "activity":
		return activity(args[1:])
	case "get":
		if len(args) < 2 {
			return fmt.Errorf("usage: missionbase-agent get /api/path")
		}
		return apiGet(args[1])
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}

	return nil
}

func scratchpad(args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Println("usage: missionbase-agent scratchpad <show|fetch|update|edit> --user USER [--body-file PATH]")
		return nil
	}

	switch args[0] {
	case "show", "fetch":
		user, err := parseScratchpadUser(args[1:])
		if err != nil {
			return err
		}
		query := url.Values{}
		query.Set("user_id", user)
		return apiGet("/api/v1/scratchpad?" + query.Encode())
	case "update", "edit":
		user, body, err := parseAgentScratchpadUpdateArgs(args[1:])
		if err != nil {
			return err
		}
		return apiPatchJSON("/api/v1/scratchpad", map[string]string{"user_id": user, "scratchpad": textbody.Normalize(body)})
	default:
		return fmt.Errorf("unknown scratchpad command %q", args[0])
	}
}

func parseScratchpadUser(args []string) (string, error) {
	user := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--user", "--user-id":
			if i+1 >= len(args) {
				return "", fmt.Errorf("%s requires a value", args[i])
			}
			user = args[i+1]
			i++
		case "--help", "-h":
			return "", fmt.Errorf("usage: missionbase-agent scratchpad show --user USER")
		default:
			return "", fmt.Errorf("unknown scratchpad option %q", args[i])
		}
	}
	if user == "" {
		return "", fmt.Errorf("--user is required")
	}
	return user, nil
}

func parseAgentScratchpadUpdateArgs(args []string) (string, string, error) {
	user := ""
	body := ""
	bodySet := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--user", "--user-id":
			if i+1 >= len(args) {
				return "", "", fmt.Errorf("%s requires a value", args[i])
			}
			user = args[i+1]
			i++
		case "--body", "--content", "--message", "--text", "--body-stdin", "--content-stdin", "--message-stdin", "--text-stdin":
			return "", "", fmt.Errorf("%s is not supported; use --body-file PATH", args[i])
		case "--body-file", "--content-file", "--message-file", "--text-file", "--file":
			if i+1 >= len(args) {
				return "", "", fmt.Errorf("%s requires a value", args[i])
			}
			content, err := os.ReadFile(args[i+1])
			if err != nil {
				return "", "", fmt.Errorf("read body file %q: %w", args[i+1], err)
			}
			body = string(content)
			bodySet = true
			i++
		case "--help", "-h":
			return "", "", fmt.Errorf("usage: missionbase-agent scratchpad edit --user USER --body-file PATH")
		default:
			return "", "", fmt.Errorf("unknown scratchpad option %q", args[i])
		}
	}
	if user == "" {
		return "", "", fmt.Errorf("--user is required")
	}
	if !bodySet {
		return "", "", fmt.Errorf("--body-file is required")
	}
	return user, body, nil
}

func tasks(args []string) error {
	if len(args) == 0 {
		return apiGet("/api/v1/agent/tasks")
	}
	switch args[0] {
	case "ls", "list":
		return tasksLs(args[1:])
	case "changes":
		return tasksChanges(args[1:])
	}

	due := ""
	if isDueShortcut(args[0]) {
		due = args[0]
		args = args[1:]
	}

	query := url.Values{}
	if due != "" {
		query.Set("due", due)
	}

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--user":
			if i+1 >= len(args) {
				return fmt.Errorf("--user requires a value")
			}
			query.Set("user", args[i+1])
			i++
		case "--due":
			if i+1 >= len(args) {
				return fmt.Errorf("--due requires a value")
			}
			if !isDueFilter(args[i+1]) {
				return fmt.Errorf("--due must be one of: today, upcoming, overdue, none, all")
			}
			query.Set("due", args[i+1])
			i++
		case "--project":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a value", args[i])
			}
			query.Set("project", args[i+1])
			i++
		case "--status-category":
			if i+1 >= len(args) {
				return fmt.Errorf("--status-category requires a value")
			}
			query.Set("status_category", args[i+1])
			i++
		case "--status":
			if i+1 >= len(args) {
				return fmt.Errorf("--status requires a value")
			}
			query.Set("status", args[i+1])
			i++
		case "--include-closed", "--include-completed":
			query.Set("include_closed", "true")
		case "--page":
			if i+1 >= len(args) {
				return fmt.Errorf("--page requires a value")
			}
			query.Set("page", args[i+1])
			i++
		case "--per-page":
			if i+1 >= len(args) {
				return fmt.Errorf("--per-page requires a value")
			}
			query.Set("per_page", args[i+1])
			i++
		case "--json":
			// JSON is the default output format; accept this flag for script-friendly ergonomics.
		case "--help", "-h":
			fmt.Println("usage: missionbase-agent tasks [today|upcoming|overdue] --user ID|@handle [--due today|upcoming|overdue|none|all] [--project ID] [--status-category open|done|canceled] [--status STATUS] [--include-closed] [--page N] [--per-page N] [--json]")
			return nil
		default:
			return fmt.Errorf("unknown tasks option %q", args[i])
		}
	}

	if query.Get("due") != "" && query.Get("due") != "all" && query.Get("user") == "" {
		return fmt.Errorf("--user is required for due-date task listings")
	}

	if query.Get("user") == "" {
		return apiGet("/api/v1/agent/tasks")
	}

	path := "/api/v1/tasks"
	if encoded := query.Encode(); encoded != "" {
		path += "?" + encoded
	}
	return apiGet(path)
}

func isDueShortcut(value string) bool {
	return value == "today" || value == "upcoming" || value == "overdue"
}

func isDueFilter(value string) bool {
	return isDueShortcut(value) || value == "none" || value == "all"
}

func work(args []string) error {
	for _, arg := range args {
		switch arg {
		case "--next", "--next-task":
			// Backward-compatible no-op: work is now always task-only and returns at most one task.
		case "--help", "-h":
			fmt.Println("usage: missionbase-agent work [--next|--next-task]")
			return nil
		default:
			return fmt.Errorf("unknown work option %q", arg)
		}
	}

	return apiGet("/api/v1/agent/work")
}

func auth(args []string) error {
	if len(args) == 0 {
		fmt.Println("usage: missionbase-agent auth <status|set-token>")
		return nil
	}

	switch args[0] {
	case "status":
		cfg, err := config.LoadAgent()
		if err != nil {
			return err
		}
		if cfg.Token == "" {
			fmt.Println("Not authenticated")
			return nil
		}
		fmt.Printf("Authenticated\nBase URL: %s\n", cfg.BaseURL)
		if cfg.AgentSlug != "" {
			fmt.Printf("Agent slug: %s\n", cfg.AgentSlug)
		} else {
			fmt.Println("Agent slug: not set")
		}
		if cfg.DefaultProject != "" {
			fmt.Printf("Default project: %s\n", cfg.DefaultProject)
		}
		fmt.Printf("Credentials: %s\n", config.CredentialsPath("missionbase-agent"))
		if path, ok := config.LocalAgentConfigPath(); ok {
			fmt.Printf("Directory config: %s\n", path)
		}
	case "set-token":
		if len(args) < 2 {
			return fmt.Errorf("usage: missionbase-agent auth set-token <token> [--base-url URL] [--agent slug]")
		}
		cfg, err := config.LoadAgent()
		if err != nil {
			return err
		}
		cfg.Token = args[1]
		for i := 2; i < len(args); i++ {
			switch args[i] {
			case "--base-url":
				if i+1 >= len(args) {
					return fmt.Errorf("--base-url requires a value")
				}
				cfg.BaseURL = args[i+1]
				i++
			case "--agent":
				if i+1 >= len(args) {
					return fmt.Errorf("--agent requires a value")
				}
				cfg.AgentSlug = args[i+1]
				i++
			default:
				return fmt.Errorf("unknown auth option %q", args[i])
			}
		}
		if err := config.SaveAgent(cfg); err != nil {
			return err
		}
		fmt.Printf("Saved credentials to %s\n", config.CredentialsPath("missionbase-agent"))
	default:
		return fmt.Errorf("unknown auth command %q", args[0])
	}

	return nil
}

func listen(args []string) error {
	timeout := "30"
	offset := "0"
	once := false

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--timeout":
			if i+1 >= len(args) {
				return fmt.Errorf("--timeout requires a value")
			}
			timeout = args[i+1]
			i++
		case "--offset":
			if i+1 >= len(args) {
				return fmt.Errorf("--offset requires a value")
			}
			offset = args[i+1]
			i++
		case "--once":
			once = true
		case "--help", "-h":
			fmt.Println("usage: missionbase-agent listen [--timeout SECONDS] [--offset ID] [--once]")
			return nil
		default:
			return fmt.Errorf("unknown listen option %q", args[i])
		}
	}

	for {
		path := "/api/v1/agent/updates?timeout=" + url.QueryEscape(timeout) + "&offset=" + url.QueryEscape(offset)
		body, err := apiGetBody(path)
		if err != nil {
			return err
		}
		fmt.Println(string(body))

		var response struct {
			NextOffset int `json:"next_offset"`
		}
		if err := json.Unmarshal(body, &response); err != nil {
			return err
		}
		if response.NextOffset > 0 {
			offset = strconv.Itoa(response.NextOffset)
		}
		if once {
			return nil
		}
	}
}

func directMessage(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: missionbase-agent dm <list|show|send>")
	}

	switch args[0] {
	case "list":
		path := "/api/v1/agent/direct_messages"
		path, err := appendLimit(path, args[1:])
		if err != nil {
			return err
		}
		return apiGet(path)
	case "show":
		if len(args) != 2 {
			return fmt.Errorf("usage: missionbase-agent dm show <chat-id>")
		}
		return directMessageShow(args[1])
	case "send":
		return directMessageSend(args[1:])
	default:
		return fmt.Errorf("unknown dm command %q", args[0])
	}
}

func directMessageSend(args []string) error {
	payload := map[string]string{}
	hold := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--hold":
			hold = true
		case "--chat":
			if i+1 >= len(args) {
				return fmt.Errorf("--chat requires a value")
			}
			payload["chat_id"] = args[i+1]
			i++
		case "--to":
			if i+1 >= len(args) {
				return fmt.Errorf("--to requires a value")
			}
			payload["to"] = args[i+1]
			i++
		case "--body", "--message", "--body-stdin", "--message-stdin":
			return fmt.Errorf("%s is not supported; use --body-file PATH", args[i])
		case "--body-file", "--message-file":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a file path", args[i])
			}
			body, err := readBodyFile(args[i+1])
			if err != nil {
				return err
			}
			payload["body"] = body
			i++
		case "--help", "-h":
			fmt.Println("usage: missionbase-agent dm send (--to <handle> | --chat <chat-id>) [--hold] --body-file PATH\n\nFor Leads and Prime. A Builder (Claude, Gemini, Codex) can't send or receive DMs:\npost on your task and tag the Lead (@MissionbaseLead) instead.\n\n--hold  The message says the answer is on its way (\"Let me check with Prime.\"): voice mode\n        reads it aloud and keeps waiting for the answer instead of listening again, and\n        it sends no push. Send the answer as a normal message.")
			return nil
		default:
			return fmt.Errorf("unknown dm send option %q", args[i])
		}
	}
	if strings.TrimSpace(payload["to"]) == "" && strings.TrimSpace(payload["chat_id"]) == "" {
		return fmt.Errorf("--to or --chat is required")
	}
	payload["body"] = normalizeAgentAuthoredBody(payload["body"])
	if strings.TrimSpace(payload["body"]) == "" {
		return fmt.Errorf("--body is required")
	}

	request := map[string]any{}
	for key, value := range payload {
		request[key] = value
	}
	if hold {
		request["hold"] = true
	}
	body, err := json.Marshal(request)
	if err != nil {
		return err
	}
	// A refusal (a Builder can't be messaged or send DMs, a closed chat) shows the server's message, not the raw body.
	return readableAPIError(apiPost("/api/v1/agent/direct_messages", body))
}

func readBodyFile(path string) (string, error) {
	if path == "-" {
		return "", fmt.Errorf("stdin body input is not supported; use --body-file PATH")
	}
	body, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read body file %q: %w", path, err)
	}
	return string(body), nil
}

func normalizeAgentAuthoredBody(body string) string {
	if !strings.Contains(body, `\n`) && !strings.Contains(body, `\r`) {
		return body
	}

	var out strings.Builder
	out.Grow(len(body))
	inSingleQuote := false
	inDoubleQuote := false
	inBacktick := false
	inFence := false
	escapedInQuote := false

	for i := 0; i < len(body); i++ {
		ch := body[i]
		inProtectedContext := inSingleQuote || inDoubleQuote || inBacktick

		if ch == '`' && !inSingleQuote && !inDoubleQuote {
			runLength := 1
			for i+runLength < len(body) && body[i+runLength] == '`' {
				runLength++
			}
			if runLength >= 3 {
				inFence = !inFence
				out.WriteString(body[i : i+runLength])
				i += runLength - 1
				escapedInQuote = false
				continue
			}
		}

		if ch == '\\' && !inProtectedContext && (i == 0 || body[i-1] != '\\') && i+1 < len(body) {
			switch body[i+1] {
			case 'n':
				out.WriteByte('\n')
				i++
				continue
			case 'r':
				out.WriteByte('\n')
				i++
				if i+1 < len(body) && body[i+1] == '\\' && i+2 < len(body) && body[i+2] == 'n' {
					i += 2
				}
				continue
			}
		}

		if ch == '`' && !inSingleQuote && !inDoubleQuote && !inFence {
			inBacktick = !inBacktick
		} else if ch == '\'' && !inDoubleQuote && !inBacktick && !inFence && !escapedInQuote {
			if inSingleQuote && isSingleQuoteClosingBoundary(body, i) {
				inSingleQuote = false
			} else if !inSingleQuote && isSingleQuoteOpeningBoundary(body, i) {
				inSingleQuote = true
			}
		} else if ch == '"' && !inSingleQuote && !inBacktick && !inFence && !escapedInQuote {
			inDoubleQuote = !inDoubleQuote
		}

		out.WriteByte(ch)

		if (inSingleQuote || inDoubleQuote) && ch == '\\' && !escapedInQuote {
			escapedInQuote = true
		} else {
			escapedInQuote = false
		}
	}

	return out.String()
}

func isSingleQuoteOpeningBoundary(s string, i int) bool {
	if i+1 >= len(s) || isASCIISpace(s[i+1]) {
		return false
	}
	return i == 0 || isASCIISpace(s[i-1]) || strings.ContainsRune("([{=:", rune(s[i-1]))
}

func isSingleQuoteClosingBoundary(s string, i int) bool {
	return i+1 == len(s) || isASCIISpace(s[i+1]) || strings.ContainsRune(")]},.;:", rune(s[i+1])) || isEscapedNewlineAt(s, i+1)
}

func isEscapedNewlineAt(s string, i int) bool {
	return i+1 < len(s) && s[i] == '\\' && (s[i+1] == 'n' || s[i+1] == 'r')
}

func isASCIISpace(ch byte) bool {
	switch ch {
	case ' ', '\t', '\n', '\r', '\f', '\v':
		return true
	default:
		return false
	}
}

func agent(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: missionbase-agent agent <create|archive|restore|unarchive|delete|image|instructions>")
	}

	switch args[0] {
	case "create":
		return agentCreate(args[1:])
	case "archive", "delete", "deactivate":
		return agentArchive(args[1:])
	case "restore", "unarchive", "reactivate":
		return agentRestore(args[1:])
	case "image":
		return agentImage(args[1:])
	case "instructions":
		return agentInstructions(args[1:])
	default:
		return fmt.Errorf("unknown agent command %q", args[0])
	}
}

func agentCreate(args []string) error {
	payload := map[string]string{}
	imagePath := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--name":
			if i+1 >= len(args) {
				return fmt.Errorf("--name requires a value")
			}
			payload["name"] = args[i+1]
			i++
		case "--slug":
			if i+1 >= len(args) {
				return fmt.Errorf("--slug requires a value")
			}
			payload["slug"] = args[i+1]
			i++
		case "--title", "--role-title":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a value", args[i])
			}
			payload["title"] = args[i+1]
			i++
		case "--description":
			if i+1 >= len(args) {
				return fmt.Errorf("--description requires a value")
			}
			payload["description"] = args[i+1]
			i++
		case "--role":
			if i+1 >= len(args) {
				return fmt.Errorf("--role requires a value")
			}
			switch args[i+1] {
			case "builder":
				payload["role"] = "builder"
			case "none":
				payload["role"] = ""
			default:
				return fmt.Errorf("--role must be builder or none, got %q", args[i+1])
			}
			i++
		case "--image":
			if i+1 >= len(args) {
				return fmt.Errorf("--image requires a file path")
			}
			imagePath = args[i+1]
			i++
		case "--help", "-h":
			fmt.Println("usage: missionbase-agent agent create --name NAME --slug SLUG [--title TITLE|--role-title TITLE] [--description TEXT] [--role builder|none] [--image PATH]")
			return nil
		default:
			return fmt.Errorf("unknown agent create option %q", args[i])
		}
	}

	if strings.TrimSpace(payload["name"]) == "" {
		return fmt.Errorf("--name is required")
	}
	if strings.TrimSpace(payload["slug"]) == "" {
		return fmt.Errorf("--slug is required")
	}
	if imagePath != "" {
		return apiProfileImageMultipartAllowNoAgent(http.MethodPost, "/api/v1/agents", payload, imagePath)
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return apiPostAllowNoAgent("/api/v1/agents", body)
}

func agentArchive(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: missionbase-agent agent archive <agent-id-or-slug> --yes")
	}
	agentID := args[0]
	confirmed := false
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--yes", "-y":
			confirmed = true
		case "--help", "-h":
			fmt.Println("usage: missionbase-agent agent archive <agent-id-or-slug> --yes")
			return nil
		default:
			return fmt.Errorf("unknown agent archive option %q", args[i])
		}
	}
	if strings.TrimSpace(agentID) == "" {
		return fmt.Errorf("agent id or slug is required")
	}
	if !confirmed {
		return fmt.Errorf("--yes is required to archive an agent; archival deactivates the agent and preserves historical attribution")
	}

	return apiDeleteAllowNoAgent("/api/v1/agents/" + url.PathEscape(agentID))
}

func agentRestore(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: missionbase-agent agent restore <agent-id-or-slug> --yes")
	}
	agentID := args[0]
	confirmed := false
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--yes", "-y":
			confirmed = true
		case "--help", "-h":
			fmt.Println("usage: missionbase-agent agent restore <agent-id-or-slug> --yes")
			return nil
		default:
			return fmt.Errorf("unknown agent restore option %q", args[i])
		}
	}
	if strings.TrimSpace(agentID) == "" {
		return fmt.Errorf("agent id or slug is required")
	}
	if !confirmed {
		return fmt.Errorf("--yes is required to restore an agent; restore reactivates the agent with its existing identity")
	}

	return apiPatchAllowNoAgent("/api/v1/agents/"+url.PathEscape(agentID)+"/restore", nil)
}

func agentImage(args []string) error {
	setUsage := "usage: missionbase-agent agent image set <agent-id-or-slug> --file PATH"
	clearUsage := "usage: missionbase-agent agent image clear <agent-id-or-slug> --yes"
	if len(args) == 0 {
		return fmt.Errorf("usage: missionbase-agent agent image <set|clear> <agent-id-or-slug> ...")
	}

	switch args[0] {
	case "set":
		if len(args) < 2 || strings.HasPrefix(args[1], "-") {
			if len(args) == 2 && (args[1] == "--help" || args[1] == "-h") {
				fmt.Println(setUsage)
				return nil
			}
			return fmt.Errorf("%s", setUsage)
		}
		agentID := args[1]
		filePath := ""
		for i := 2; i < len(args); i++ {
			switch args[i] {
			case "--file", "--image":
				if i+1 >= len(args) {
					return fmt.Errorf("%s requires a file path", args[i])
				}
				filePath = args[i+1]
				i++
			case "--help", "-h":
				fmt.Println(setUsage)
				return nil
			default:
				return fmt.Errorf("unknown agent image set option %q", args[i])
			}
		}
		if strings.TrimSpace(agentID) == "" {
			return fmt.Errorf("agent id or slug is required")
		}
		if filePath == "" {
			return fmt.Errorf("--file is required")
		}
		return apiProfileImageMultipartAllowNoAgent(http.MethodPatch, "/api/v1/agents/"+url.PathEscape(agentID)+"/profile_image", nil, filePath)
	case "clear", "remove":
		if len(args) < 2 || strings.HasPrefix(args[1], "-") {
			if len(args) == 2 && (args[1] == "--help" || args[1] == "-h") {
				fmt.Println(clearUsage)
				return nil
			}
			return fmt.Errorf("%s", clearUsage)
		}
		agentID := args[1]
		confirmed := false
		for i := 2; i < len(args); i++ {
			switch args[i] {
			case "--yes", "-y":
				confirmed = true
			case "--help", "-h":
				fmt.Println(clearUsage)
				return nil
			default:
				return fmt.Errorf("unknown agent image clear option %q", args[i])
			}
		}
		if strings.TrimSpace(agentID) == "" {
			return fmt.Errorf("agent id or slug is required")
		}
		if !confirmed {
			return fmt.Errorf("--yes is required to clear an agent profile image")
		}
		return apiDeleteAllowNoAgent("/api/v1/agents/" + url.PathEscape(agentID) + "/profile_image")
	case "--help", "-h":
		fmt.Println(setUsage)
		fmt.Println(clearUsage)
		return nil
	default:
		return fmt.Errorf("unknown agent image command %q", args[0])
	}
}

func agentInstructions(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: missionbase-agent agent instructions <show|publish|activate> ...")
	}

	switch args[0] {
	case "show", "active":
		if len(args) != 2 {
			return fmt.Errorf("usage: missionbase-agent agent instructions show <agent-id-or-slug>")
		}
		return apiGetAllowNoAgent("/api/v1/agents/" + url.PathEscape(args[1]) + "/instruction_versions/active")
	case "publish":
		return agentInstructionsPublish(args[1:])
	case "activate":
		return agentInstructionsActivate(args[1:])
	default:
		return fmt.Errorf("unknown agent instructions command %q", args[0])
	}
}

func agentInstructionsPublish(args []string) error {
	usage := "usage: missionbase-agent agent instructions publish <agent-id-or-slug> --body-file PATH [--title TITLE]"
	if len(args) == 0 {
		return fmt.Errorf("%s", usage)
	}
	agentID := args[0]
	payload := map[string]string{}
	bodySet := false
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--body-file", "--content-file", "--file":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a file path", args[i])
			}
			content, err := readBodyFile(args[i+1])
			if err != nil {
				return err
			}
			payload["content"] = content
			bodySet = true
			i++
		case "--body", "--content", "--body-stdin", "--content-stdin":
			return fmt.Errorf("%s is not supported; use --body-file PATH", args[i])
		case "--title":
			if i+1 >= len(args) {
				return fmt.Errorf("--title requires a value")
			}
			payload["title"] = args[i+1]
			i++
		case "--help", "-h":
			fmt.Println(usage)
			return nil
		default:
			return fmt.Errorf("unknown agent instructions publish option %q", args[i])
		}
	}
	if strings.TrimSpace(agentID) == "" {
		return fmt.Errorf("agent id or slug is required")
	}
	if !bodySet {
		return fmt.Errorf("--body-file is required")
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return apiPostAllowNoAgent("/api/v1/agents/"+url.PathEscape(agentID)+"/instruction_versions", body)
}

func agentInstructionsActivate(args []string) error {
	usage := "usage: missionbase-agent agent instructions activate <agent-id-or-slug> <version-id>"
	if len(args) != 2 {
		return fmt.Errorf("%s", usage)
	}
	if strings.TrimSpace(args[0]) == "" || strings.TrimSpace(args[1]) == "" {
		return fmt.Errorf("agent id or slug and version id are required")
	}
	return apiPatchAllowNoAgent("/api/v1/agents/"+url.PathEscape(args[0])+"/instruction_versions/"+url.PathEscape(args[1])+"/activate", nil)
}

func discussion(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: missionbase-agent discussion <show|message> ...")
	}

	switch args[0] {
	case "show":
		if len(args) < 2 {
			return fmt.Errorf("usage: missionbase-agent discussion show <discussion-id> [--limit N]")
		}
		path := "/api/v1/conversations/" + url.PathEscape(args[1])
		path, err := appendLimit(path, args[2:])
		if err != nil {
			return err
		}
		return apiGet(path)
	case "message", "create-message", "comment", "create-comment", "reply":
		return discussionMessage(args[1:], "discussion message")
	case "convert", "convert-to-task", "task":
		return discussionConvert(args[1:])
	default:
		return fmt.Errorf("unknown discussion command %q", args[0])
	}
}

func conversation(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: missionbase-agent conversation <show|message> ... (deprecated; use discussion <show|message>)")
	}
	return discussion(args)
}

func discussionConvert(args []string) error {
	usage := "usage: missionbase-agent discussion convert <discussion-id> [--title TITLE] [--description-file PATH] [--deadline YYYY-MM-DD] [--status STATUS] [--assign-user ID] [--assign-agent ID_OR_SLUG]"
	if len(args) < 1 {
		return fmt.Errorf("%s", usage)
	}
	discussionID := args[0]
	payload := map[string]string{}
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--task-status-id":
			return statuses.RemovedIDFlag(args[i])
		case "--title", "--deadline", "--status", "--assign-user", "--assign-agent":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a value", args[i])
			}
			key := map[string]string{"--title": "title", "--deadline": "deadline", "--status": "status", "--assign-user": "assign_to_user_id", "--assign-agent": "assign_to_agent_slug"}[args[i]]
			payload[key] = args[i+1]
			i++
		case "--description-file", "--body-file":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a file path", args[i])
			}
			description, err := readBodyFile(args[i+1])
			if err != nil {
				return err
			}
			payload["description"] = description
			i++
		case "--description", "--body", "--description-stdin", "--body-stdin":
			return fmt.Errorf("%s is not supported; use --description-file PATH", args[i])
		case "--help", "-h":
			fmt.Println(usage)
			return nil
		default:
			return fmt.Errorf("unknown discussion convert option %q", args[i])
		}
	}
	if payload["deadline"] != "" {
		if _, err := time.Parse("2006-01-02", payload["deadline"]); err != nil {
			return fmt.Errorf("deadline must be a valid date in YYYY-MM-DD format")
		}
	}
	payload["description"] = textbody.Normalize(payload["description"])
	return apiPostJSON("/api/v1/conversations/"+url.PathEscape(discussionID)+"/task_conversion", payload)
}

func discussionMessage(args []string, commandName string) error {
	usage := "usage: missionbase-agent " + commandName + " <discussion-id> --body-file PATH [--steer | --queue] [--attach PATH] [--attach-blob SIGNED_ID_OR_SGID]"
	if len(args) < 1 {
		return fmt.Errorf("%s", usage)
	}
	discussionID := args[0]
	return postDiscussionMessage(discussionID, args[1:], usage, commandName)
}

func postDiscussionMessage(discussionID string, args []string, usage string, commandName string) error {
	payload := map[string]string{}
	var attaches, blobs []string

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--body", "--comment", "--message", "--text", "--body-stdin", "--comment-stdin", "--message-stdin", "--text-stdin":
			return fmt.Errorf("%s is not supported; use --body-file PATH", args[i])
		case "--body-file", "--comment-file", "--message-file", "--text-file":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a file path", args[i])
			}
			body, err := readBodyFile(args[i+1])
			if err != nil {
				return err
			}
			payload["message"] = body
			i++
		case "--attach":
			if i+1 >= len(args) {
				return fmt.Errorf("--attach requires a file path")
			}
			attaches = append(attaches, args[i+1])
			i++
		case "--attach-blob":
			if i+1 >= len(args) {
				return fmt.Errorf("--attach-blob requires a signed_id or sgid")
			}
			blobs = append(blobs, args[i+1])
			i++
		case "--steer", "--queue":
			if err := setDeliveryMode(payload, args[i]); err != nil {
				return err
			}
		case "--help", "-h":
			fmt.Println(usage)
			return nil
		default:
			return fmt.Errorf("unknown %s option %q", commandName, args[i])
		}
	}

	payload["message"] = normalizeAgentAuthoredBody(payload["message"])
	if strings.TrimSpace(payload["message"]) == "" && len(attaches) == 0 && len(blobs) == 0 {
		return fmt.Errorf("--body or at least one attachment is required")
	}
	return postAgentMessage("/api/v1/conversations/"+url.PathEscape(discussionID)+"/comments", payload, attaches, blobs)
}

func document(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: missionbase-agent document show <document-id> [--format markdown|html|plain-text]\n       missionbase-agent document message <document-id> --body-file PATH [--attach PATH]\n       missionbase-agent document create --project PROJECT_ID --title TITLE --body-file PATH [--folder FOLDER_ID|--root]\n       missionbase-agent document edit <document-id> [--title TITLE] --body-file PATH")
	}

	switch args[0] {
	case "show", "fetch", "get":
		return documentFetch(args[1:])
	case "message", "comment", "reply":
		return documentMessage(args[1:])
	case "create":
		return documentCreate(args[1:])
	case "edit", "update":
		return documentEdit(args[1:])
	case "--help", "-h":
		fmt.Println("usage: missionbase-agent document show <document-id> [--format markdown|html|plain-text]\n       missionbase-agent document message <document-id> --body-file PATH [--attach PATH]\n       missionbase-agent document create --project PROJECT_ID --title TITLE --body-file PATH [--folder FOLDER_ID|--root]\n       missionbase-agent document edit <document-id> [--title TITLE] --body-file PATH\n\nExamples:\n  missionbase-agent document show 77\n  missionbase-agent document message 77 --body-file /tmp/reply.md\n  missionbase-agent document show 77 --format markdown\n  missionbase-agent document show 77 --format html\n  missionbase-agent document show 77 --format plain-text\n  missionbase-agent document create --project 2 --title Runbook --body-file /tmp/runbook.md --folder 67")
		return nil
	default:
		return fmt.Errorf("unknown document command %q", args[0])
	}
}

func documentFetch(args []string) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println("usage: missionbase-agent document show <document-id> [--format markdown|html|plain-text]\n       missionbase-agent document fetch <document-id> [--format markdown|html|plain-text]")
		return nil
	}
	if len(args) < 1 {
		return fmt.Errorf("usage: missionbase-agent document show <document-id> [--format markdown|html|plain-text]\n       missionbase-agent document fetch <document-id> [--format markdown|html|plain-text]")
	}
	documentID := strings.TrimSpace(args[0])
	if documentID == "" {
		return fmt.Errorf("document id is required")
	}

	format := "markdown"
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--format":
			if i+1 >= len(args) {
				return fmt.Errorf("--format requires a value")
			}
			format = normalizeDocumentFetchFormat(args[i+1])
			i++
		case "--help", "-h":
			fmt.Println("usage: missionbase-agent document show <document-id> [--format markdown|html|plain-text]\n       missionbase-agent document fetch <document-id> [--format markdown|html|plain-text]")
			return nil
		default:
			return fmt.Errorf("unknown document fetch option %q", args[i])
		}
	}
	if !validDocumentFetchFormat(format) {
		return fmt.Errorf("invalid document format %q; supported formats: markdown, html, plain-text", format)
	}

	body, err := apiGetBody("/api/v1/documents/" + url.PathEscape(documentID) + "?format=" + url.QueryEscape(format))
	if err != nil {
		return err
	}
	var response struct {
		Document struct {
			Body string `json:"body"`
			URL  string `json:"url"`
		} `json:"document"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return err
	}
	fmt.Print(response.Document.Body)
	if !strings.HasSuffix(response.Document.Body, "\n") {
		fmt.Println()
	}
	if strings.TrimSpace(response.Document.URL) != "" {
		fmt.Fprintf(os.Stderr, "Document URL: %s\n", response.Document.URL)
	}
	return nil
}

func documentMessage(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: missionbase-agent document message <document-id> --body-file PATH [--attach PATH] [--attach-blob SIGNED_ID_OR_SGID]")
	}
	documentID := strings.TrimSpace(args[0])
	if documentID == "" {
		return fmt.Errorf("document id is required")
	}
	discussionID, err := documentDiscussionID(documentID)
	if err != nil {
		return err
	}
	return postDiscussionMessage(discussionID, args[1:], "usage: missionbase-agent document message <document-id> --body-file PATH [--attach PATH] [--attach-blob SIGNED_ID_OR_SGID]", "document message")
}

func documentDiscussionID(documentID string) (string, error) {
	body, err := apiGetBody("/api/v1/documents/" + url.PathEscape(documentID) + "?format=plain-text")
	if err != nil {
		return "", err
	}
	var response struct {
		Document struct {
			DiscussionID any `json:"discussion_id"`
		} `json:"document"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return "", err
	}
	discussionID := fmt.Sprint(response.Document.DiscussionID)
	if discussionID == "" || discussionID == "<nil>" {
		return "", fmt.Errorf("document %s does not have a discussion_id", documentID)
	}
	return discussionID, nil
}

func normalizeDocumentFetchFormat(format string) string {
	return strings.ReplaceAll(strings.TrimSpace(format), "_", "-")
}

func validDocumentFetchFormat(format string) bool {
	switch format {
	case "markdown", "html", "plain-text":
		return true
	default:
		return false
	}
}

func documentCreate(args []string) error {
	payload := map[string]string{}
	projectID := ""
	folderSet := false
	rootSet := false

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--project", "--project-id":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a value", args[i])
			}
			projectID = args[i+1]
			i++
		case "--title":
			if i+1 >= len(args) {
				return fmt.Errorf("--title requires a value")
			}
			payload["title"] = args[i+1]
			i++
		case "--body", "--content", "--message", "--text", "--body-stdin", "--content-stdin", "--message-stdin", "--text-stdin":
			return fmt.Errorf("%s is not supported; use --body-file PATH", args[i])
		case "--body-file", "--content-file", "--message-file", "--text-file":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a file path", args[i])
			}
			body, err := readBodyFile(args[i+1])
			if err != nil {
				return err
			}
			payload["body"] = body
			i++
		case "--folder", "--folder-id":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a value", args[i])
			}
			payload["folder_id"] = args[i+1]
			folderSet = true
			i++
		case "--root":
			payload["folder_id"] = "root"
			rootSet = true
		case "--help", "-h":
			fmt.Println("usage: missionbase-agent document create --project PROJECT_ID --title TITLE --body-file PATH [--folder FOLDER_ID|--root]")
			return nil
		default:
			return fmt.Errorf("unknown document create option %q", args[i])
		}
	}

	if strings.TrimSpace(projectID) == "" {
		return fmt.Errorf("--project is required")
	}
	if folderSet && rootSet {
		return fmt.Errorf("use only one of --folder or --root")
	}
	if folderSet && strings.TrimSpace(payload["folder_id"]) == "" {
		return fmt.Errorf("--folder requires a value")
	}
	if strings.TrimSpace(payload["title"]) == "" {
		return fmt.Errorf("--title is required")
	}
	payload["body"] = normalizeAgentAuthoredBody(payload["body"])
	if strings.TrimSpace(payload["body"]) == "" {
		return fmt.Errorf("--body is required")
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return apiPost("/api/v1/projects/"+url.PathEscape(projectID)+"/documents", body)
}

func documentEdit(args []string) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println("usage: missionbase-agent document edit <document-id> [--title TITLE] --body-file PATH")
		return nil
	}
	if len(args) < 1 {
		return fmt.Errorf("usage: missionbase-agent document edit <document-id> [--title TITLE] --body-file PATH")
	}

	documentID := strings.TrimSpace(args[0])
	if documentID == "" {
		return fmt.Errorf("document id is required")
	}

	payload := map[string]string{}
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--title":
			if i+1 >= len(args) {
				return fmt.Errorf("--title requires a value")
			}
			payload["title"] = args[i+1]
			i++
		case "--body", "--content", "--message", "--text", "--body-stdin", "--content-stdin", "--message-stdin", "--text-stdin":
			return fmt.Errorf("%s is not supported; use --body-file PATH", args[i])
		case "--body-file", "--content-file", "--message-file", "--text-file":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a file path", args[i])
			}
			body, err := readBodyFile(args[i+1])
			if err != nil {
				return err
			}
			payload["body"] = body
			i++
		case "--help", "-h":
			fmt.Println("usage: missionbase-agent document edit <document-id> [--title TITLE] --body-file PATH")
			return nil
		default:
			return fmt.Errorf("unknown document edit option %q", args[i])
		}
	}

	payload["body"] = normalizeAgentAuthoredBody(payload["body"])
	if strings.TrimSpace(payload["body"]) == "" {
		return fmt.Errorf("--body is required")
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return apiPatch("/api/v1/documents/"+url.PathEscape(documentID), body)
}

func workspace(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: missionbase-agent workspace <get|create|update> --chat-id CHAT_ID")
	}

	switch args[0] {
	case "get", "show":
		chatID, err := workspaceChatID(args[1:])
		if err != nil {
			return err
		}
		if chatID == "" {
			return nil
		}
		return apiGet("/api/v1/chats/" + url.PathEscape(chatID) + "/workspace")
	case "create":
		return workspaceCreate(args[1:])
	case "update":
		return workspaceUpdate(args[1:])
	default:
		return fmt.Errorf("unknown workspace command %q", args[0])
	}
}

func workspaceCreate(args []string) error {
	chatID := ""
	payload := map[string]string{}

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--chat-id", "--chat":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a value", args[i])
			}
			chatID = args[i+1]
			i++
		case "--title":
			if i+1 >= len(args) {
				return fmt.Errorf("--title requires a value")
			}
			payload["title"] = args[i+1]
			i++
		case "--body", "--markdown", "--content", "--text":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a value", args[i])
			}
			payload["markdown"] = args[i+1]
			i++
		case "--file", "--body-file", "--markdown-file", "--content-file", "--text-file":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a path", args[i])
			}
			content, err := os.ReadFile(args[i+1])
			if err != nil {
				return err
			}
			payload["markdown"] = string(content)
			i++
		case "--help", "-h":
			fmt.Println("usage: missionbase-agent workspace create --chat-id CHAT_ID [--title TITLE] [--file PATH|--markdown TEXT]")
			return nil
		default:
			return fmt.Errorf("unknown workspace create option %q", args[i])
		}
	}
	if strings.TrimSpace(chatID) == "" {
		return fmt.Errorf("--chat-id is required")
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return apiPost("/api/v1/chats/"+url.PathEscape(chatID)+"/workspace", body)
}

func workspaceUpdate(args []string) error {
	chatID := ""
	payload := map[string]string{}
	contentProvided := false

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--chat-id", "--chat":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a value", args[i])
			}
			chatID = args[i+1]
			i++
		case "--title":
			if i+1 >= len(args) {
				return fmt.Errorf("--title requires a value")
			}
			payload["title"] = args[i+1]
			i++
		case "--file", "--body-file", "--markdown-file", "--content-file", "--text-file":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a path", args[i])
			}
			content, err := os.ReadFile(args[i+1])
			if err != nil {
				return err
			}
			payload["markdown"] = string(content)
			contentProvided = true
			i++
		case "--body", "--markdown", "--content", "--text":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a value", args[i])
			}
			payload["markdown"] = args[i+1]
			contentProvided = true
			i++
		case "--help", "-h":
			fmt.Println("usage: missionbase-agent workspace update --chat-id CHAT_ID [--title TITLE] [--file PATH|--markdown TEXT]\n       cat draft.md | missionbase-agent workspace update --chat-id CHAT_ID")
			return nil
		default:
			return fmt.Errorf("unknown workspace update option %q", args[i])
		}
	}
	if strings.TrimSpace(chatID) == "" {
		return fmt.Errorf("--chat-id is required")
	}
	if !contentProvided {
		stdin, err := readWorkspaceStdinIfPiped()
		if err != nil {
			return err
		}
		if stdin != nil {
			payload["markdown"] = string(stdin)
			contentProvided = true
		}
	}
	if !contentProvided && strings.TrimSpace(payload["title"]) == "" {
		return fmt.Errorf("--file, --markdown, stdin, or --title is required")
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return apiPatch("/api/v1/chats/"+url.PathEscape(chatID)+"/workspace", body)
}

func workspaceChatID(args []string) (string, error) {
	chatID := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--chat-id", "--chat":
			if i+1 >= len(args) {
				return "", fmt.Errorf("%s requires a value", args[i])
			}
			chatID = args[i+1]
			i++
		case "--help", "-h":
			fmt.Println("usage: missionbase-agent workspace get --chat-id CHAT_ID")
			return "", nil
		default:
			return "", fmt.Errorf("unknown workspace option %q", args[i])
		}
	}
	if strings.TrimSpace(chatID) == "" {
		return "", fmt.Errorf("--chat-id is required")
	}
	return chatID, nil
}

func readWorkspaceStdinIfPiped() ([]byte, error) {
	info, err := os.Stdin.Stat()
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeCharDevice != 0 {
		return nil, nil
	}
	return io.ReadAll(os.Stdin)
}

func projects(args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Println("usage: missionbase-agent projects <create|update|tasks|notes|discussions|activity|files|statuses|task-statuses>")
		return nil
	}

	switch args[0] {
	case "create":
		rest, _ := withoutJSONFlag(args[1:]) // always prints the created project's JSON
		return projectCreate(rest)
	case "update", "edit":
		rest, _ := withoutJSONFlag(args[1:]) // always prints the updated project's JSON
		return projectUpdate(rest)
	case "tasks":
		return projectTasks(args[1:])
	case "notes":
		return projectNotes(args[1:])
	case "discussions":
		return projectDiscussions(args[1:])
	case "files":
		return projectFiles(args[1:])
	case "activity", "activity-events":
		return projectActivity(args[1:])
	case "statuses", "task-statuses":
		return projectTaskStatuses(args[1:])
	default:
		return fmt.Errorf("unknown projects command %q", args[0])
	}
}

const projectIconFlagsUsage = `  --icon PATH sets the project's icon: its app's icon (PNG, JPEG or WEBP, square, up to 5 MB),
  shown on its task rows. Without one, --icon-symbol NAME (a line icon, such as rocket or globe) in
  --icon-color COLOR (zinc, red, orange, amber, emerald, teal, sky or violet) shows, and without
  either, the project's first letter.`

func projectCreate(args []string) error {
	usage := "usage: missionbase-agent projects create --name NAME [--description-file PATH] [--kind KIND] [--status STATUS] [--icon PATH] [--icon-symbol NAME] [--icon-color COLOR]\n" + projectIconFlagsUsage
	payload := map[string]string{}
	iconPath := ""

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--name":
			if i+1 >= len(args) {
				return fmt.Errorf("--name requires a value")
			}
			payload["name"] = args[i+1]
			i++
		case "--description-file":
			if i+1 >= len(args) {
				return fmt.Errorf("--description-file requires a value")
			}
			description, err := readBodyFile(args[i+1])
			if err != nil {
				return err
			}
			payload["description"] = normalizeAgentAuthoredBody(description)
			i++
		case "--description":
			return fmt.Errorf("--description is not supported; use --description-file PATH")
		case "--kind", "--status", "--icon-symbol", "--icon-color":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a value", args[i])
			}
			payload[strings.ReplaceAll(strings.TrimPrefix(args[i], "--"), "-", "_")] = args[i+1]
			i++
		case "--icon":
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" {
				return fmt.Errorf("--icon requires a file path")
			}
			iconPath = args[i+1]
			i++
		case "--help", "-h":
			fmt.Println(usage)
			return nil
		default:
			return fmt.Errorf("unknown projects create option %q", args[i])
		}
	}

	if strings.TrimSpace(payload["name"]) == "" {
		return fmt.Errorf("--name is required")
	}
	if iconPath != "" {
		return apiImageMultipart(http.MethodPost, "/api/v1/projects", payload, "icon_image", iconPath, true)
	}
	return apiPostJSON("/api/v1/projects", payload)
}

const projectsUpdateUsage = `usage: missionbase-agent projects update <project-id> [--name NAME] [--description-file PATH] [--kind project|ongoing] [--status STATUS] [--flow simple|software] [--icon PATH | --remove-icon] [--icon-symbol NAME] [--icon-color COLOR] [--json]
  --flow sets which task statuses the project uses: simple (the default: backlog, todo, planning,
  in_progress, done, not_doing) or software (adds review, ready_to_deploy and deployed). Switching to
  simple moves its review, ready_to_deploy and deployed tasks to in_progress.
` + projectIconFlagsUsage + `
  --remove-icon removes the icon image. --icon-symbol "" and --icon-color "" clear those.`

// projectUpdate changes a project's name, description, kind, status or flow
// (#709). Only the flags given are sent, so the rest of the project stays as
// it is.
func projectUpdate(args []string) error {
	projectID := ""
	payload := map[string]string{}
	iconPath := ""
	removeIcon := false

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--icon-symbol", "--icon-color":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a value (\"\" clears it)", args[i])
			}
			payload[strings.ReplaceAll(strings.TrimPrefix(args[i], "--"), "-", "_")] = args[i+1]
			i++
		case "--icon":
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" {
				return fmt.Errorf("--icon requires a file path")
			}
			iconPath = args[i+1]
			i++
		case "--remove-icon":
			removeIcon = true
		case "--name", "--kind", "--status", "--flow":
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" {
				return fmt.Errorf("%s requires a value", args[i])
			}
			payload[strings.TrimPrefix(args[i], "--")] = args[i+1]
			i++
		case "--description-file":
			if i+1 >= len(args) {
				return fmt.Errorf("--description-file requires a value")
			}
			description, err := readBodyFile(args[i+1])
			if err != nil {
				return err
			}
			payload["description"] = normalizeAgentAuthoredBody(description)
			i++
		case "--description":
			return fmt.Errorf("--description is not supported; use --description-file PATH")
		case "--help", "-h":
			fmt.Println(projectsUpdateUsage)
			return nil
		default:
			if strings.HasPrefix(args[i], "-") {
				return fmt.Errorf("unknown projects update option %q", args[i])
			}
			if projectID != "" {
				return fmt.Errorf("projects update takes one project id\n%s", projectsUpdateUsage)
			}
			projectID = args[i]
		}
	}

	if projectID == "" {
		return fmt.Errorf("a project id is required\n%s", projectsUpdateUsage)
	}
	if kind, ok := payload["kind"]; ok && kind != "project" && kind != "ongoing" {
		return fmt.Errorf("--kind must be project or ongoing, not %q", kind)
	}
	if flow, ok := payload["flow"]; ok && !statuses.ValidFlow(flow) {
		return fmt.Errorf("--flow must be %s, not %q", strings.Join(statuses.Flows, " or "), flow)
	}
	if iconPath != "" && removeIcon {
		return fmt.Errorf("pass --icon or --remove-icon, not both")
	}
	if len(payload) == 0 && iconPath == "" && !removeIcon {
		return fmt.Errorf("nothing to update; pass --name, --description-file, --kind, --status, --flow, --icon, --remove-icon, --icon-symbol or --icon-color\n%s", projectsUpdateUsage)
	}

	projectPath := "/api/v1/projects/" + url.PathEscape(projectID)
	if removeIcon {
		body, err := apiDeleteBody(projectPath + "/icon_image")
		if err != nil {
			return err
		}
		if len(payload) == 0 {
			fmt.Println(string(body))
			return nil
		}
	}
	if iconPath != "" {
		return apiImageMultipart(http.MethodPatch, projectPath, payload, "icon_image", iconPath, true)
	}
	return apiPatchJSON(projectPath, payload)
}

type activityResponse struct {
	ActivityEvents []activityEvent `json:"activity_events"`
	NextCursor     any             `json:"next_cursor"`
}

type activityEvent struct {
	ID        any            `json:"id"`
	Actor     *activityRef   `json:"actor"`
	Scope     activityScope  `json:"scope"`
	Subject   *activityRef   `json:"subject"`
	Action    string         `json:"action"`
	Timestamp string         `json:"timestamp"`
	Summary   string         `json:"summary"`
	Source    string         `json:"source"`
	Metadata  map[string]any `json:"metadata"`
	Route     map[string]any `json:"route"`
}

type activityScope struct {
	Project *activityRef `json:"project"`
}

type activityRef struct {
	Type string `json:"type"`
	ID   any    `json:"id"`
	Name string `json:"name"`
}

func activity(args []string) error {
	if len(args) > 0 && (args[0] == "project" || args[0] == "projects") {
		return projectActivity(args[1:])
	}
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") && args[0] != "help" {
		return fmt.Errorf("unknown activity scope %q", args[0])
	}
	return dayActivity(args)
}

// dayActivity lists one day of activity across the projects the agent can
// open (its owner's), in its owner's time zone (#462).
func dayActivity(args []string) error {
	opts, help, err := activitypkg.Parse(args)
	if help {
		fmt.Println(activityUsage())
		return nil
	}
	if err != nil {
		return fmt.Errorf("%w\n%s", err, activityUsage())
	}
	body, err := apiGetBody(opts.Path())
	if err != nil {
		return err
	}
	return activitypkg.Print(os.Stdout, body, "missionbase-agent", opts)
}

func projectActivity(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("%s", projectActivityUsage())
	}
	if args[0] == "--help" || args[0] == "-h" {
		fmt.Println(projectActivityUsage())
		return nil
	}

	scopeID := strings.TrimSpace(args[0])
	if scopeID == "" {
		return fmt.Errorf("project id is required")
	}

	values := url.Values{}
	jsonOutput := false
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--since", "--from", "--start-time", "--occurred-after":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a value", args[i])
			}
			values.Set("since", args[i+1])
			i++
		case "--until", "--to", "--end-time", "--occurred-before":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a value", args[i])
			}
			values.Set("until", args[i+1])
			i++
		case "--duration", "--last":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a duration value", args[i])
			}
			d, err := time.ParseDuration(args[i+1])
			if err != nil {
				return fmt.Errorf("invalid duration %q: %w", args[i+1], err)
			}
			values.Set("since", time.Now().UTC().Add(-d).Format(time.RFC3339))
			i++
		case "--actor":
			if i+1 >= len(args) {
				return fmt.Errorf("--actor requires a value")
			}
			values.Set("actor", args[i+1])
			i++
		case "--actor-type":
			if i+1 >= len(args) {
				return fmt.Errorf("--actor-type requires a value")
			}
			values.Set("actor_type", args[i+1])
			i++
		case "--actor-id":
			if i+1 >= len(args) {
				return fmt.Errorf("--actor-id requires a value")
			}
			values.Set("actor_id", args[i+1])
			i++
		case "--subject-type":
			if i+1 >= len(args) {
				return fmt.Errorf("--subject-type requires a value")
			}
			values.Set("subject_type", args[i+1])
			i++
		case "--subject-id":
			if i+1 >= len(args) {
				return fmt.Errorf("--subject-id requires a value")
			}
			values.Set("subject_id", args[i+1])
			i++
		case "--action":
			if i+1 >= len(args) {
				return fmt.Errorf("--action requires a value")
			}
			values.Set("action", args[i+1])
			i++
		case "--cursor":
			if i+1 >= len(args) {
				return fmt.Errorf("--cursor requires a value")
			}
			values.Set("cursor", args[i+1])
			i++
		case "--limit", "--per-page":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a value", args[i])
			}
			values.Set("limit", args[i+1])
			i++
		case "--json":
			jsonOutput = true
		case "--help", "-h":
			fmt.Println(projectActivityUsage())
			return nil
		default:
			return fmt.Errorf("unknown activity option %q", args[i])
		}
	}

	path := withQuery("/api/v1/projects/"+url.PathEscape(scopeID)+"/activity_events", values)
	body, err := apiGetBody(path)
	if err != nil {
		return err
	}
	if jsonOutput {
		fmt.Println(string(body))
		return nil
	}
	return printActivitySummary(body)
}

func activityUsage() string {
	return activitypkg.Usage("missionbase-agent") + "\n\n" + projectActivityUsage()
}

func projectActivityUsage() string {
	return "usage: missionbase-agent activity project <id> [--since TIME|--duration DURATION] [--until TIME] [--actor TYPE:ID|--actor-type TYPE --actor-id ID] [--subject-type TYPE] [--subject-id ID] [--action ACTION] [--cursor ID] [--limit N] [--json]\n       missionbase-agent projects activity <project-id> [same filters]"
}

func printActivitySummary(body []byte) error {
	var response activityResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return err
	}
	if len(response.ActivityEvents) == 0 {
		fmt.Println("No activity events found.")
	} else {
		for _, event := range response.ActivityEvents {
			fmt.Printf("%s | %s | %s | %s | %s | %s\n", event.Timestamp, formatActivityScope(event.Scope), formatActivityRef(event.Actor), event.Action, formatActivityRef(event.Subject), event.Summary)
			if event.Source != "" {
				fmt.Printf("  source: %s\n", event.Source)
			}
			if len(event.Route) > 0 {
				fmt.Printf("  route: %s\n", compactJSON(event.Route))
			}
			if len(event.Metadata) > 0 {
				fmt.Printf("  metadata: %s\n", compactJSON(event.Metadata))
			}
		}
	}
	if response.NextCursor != nil {
		fmt.Printf("Next cursor: %v\n", response.NextCursor)
	}
	return nil
}

func formatActivityScope(scope activityScope) string {
	if scope.Project != nil {
		return formatActivityRef(scope.Project)
	}
	return "scope unknown"
}

func formatActivityRef(ref *activityRef) string {
	if ref == nil {
		return "none"
	}
	label := strings.TrimSpace(ref.Type)
	if ref.ID != nil {
		label += " #" + fmt.Sprint(ref.ID)
	}
	if strings.TrimSpace(ref.Name) != "" {
		label += " " + strings.TrimSpace(ref.Name)
	}
	return strings.TrimSpace(label)
}

func compactJSON(value any) string {
	body, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprint(value)
	}
	return string(body)
}

func projectDiscussions(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: missionbase-agent projects discussions <project-id> [--page N] [--per-page N]\n       missionbase-agent projects discussions create <project-id> --title TITLE --body-file PATH")
	}
	if args[0] == "create" {
		return projectDiscussionsCreate(args[1:])
	}

	projectID := args[0]
	values := url.Values{}
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--page":
			if i+1 >= len(args) {
				return fmt.Errorf("--page requires a value")
			}
			values.Set("page", args[i+1])
			i++
		case "--per-page":
			if i+1 >= len(args) {
				return fmt.Errorf("--per-page requires a value")
			}
			values.Set("per_page", args[i+1])
			i++
		case "--help", "-h":
			fmt.Println("usage: missionbase-agent projects discussions <project-id> [--page N] [--per-page N]\n       missionbase-agent projects discussions create <project-id> --title TITLE --body-file PATH")
			return nil
		default:
			return fmt.Errorf("unknown projects discussions option %q", args[i])
		}
	}

	path := "/api/v1/projects/" + url.PathEscape(projectID) + "/discussions"
	if encoded := values.Encode(); encoded != "" {
		path += "?" + encoded
	}
	return apiGet(path)
}

func projectDiscussionsCreate(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: missionbase-agent projects discussions create <project-id> --title TITLE --body-file PATH")
	}

	projectID := strings.TrimSpace(args[0])
	if projectID == "" {
		return fmt.Errorf("project id is required")
	}

	payload := map[string]string{}
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--title":
			if i+1 >= len(args) {
				return fmt.Errorf("--title requires a value")
			}
			payload["title"] = args[i+1]
			i++
		case "--body", "--content", "--message", "--text", "--body-stdin", "--content-stdin", "--message-stdin", "--text-stdin":
			return fmt.Errorf("%s is not supported; use --body-file PATH", args[i])
		case "--body-file", "--content-file", "--message-file", "--text-file":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a file path", args[i])
			}
			body, err := readBodyFile(args[i+1])
			if err != nil {
				return err
			}
			payload["body"] = body
			i++
		case "--help", "-h":
			fmt.Println("usage: missionbase-agent projects discussions create <project-id> --title TITLE --body-file PATH")
			return nil
		default:
			return fmt.Errorf("unknown projects discussions create option %q", args[i])
		}
	}

	if strings.TrimSpace(payload["title"]) == "" {
		return fmt.Errorf("--title is required")
	}
	payload["body"] = normalizeAgentAuthoredBody(payload["body"])
	if strings.TrimSpace(payload["body"]) == "" {
		return fmt.Errorf("--body is required")
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return apiPost("/api/v1/projects/"+url.PathEscape(projectID)+"/discussions", body)
}

func projectFiles(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("%s", projectFilesUsage())
	}
	switch args[0] {
	case "list", "search":
		return projectFilesList(args[1:])
	case "show", "get", "preview":
		return projectFileShow(args[1:])
	case "upload", "add":
		return projectFileUpload(args[1:])
	case "create-artifact", "artifact":
		return projectFileCreateArtifact(args[1:])
	case "mkdir", "folder":
		return projectFileMkdir(args[1:])
	case "mv", "move":
		return projectFileMove(args[1:])
	case "update", "edit":
		return projectFileUpdate(args[1:])
	case "versions", "version-list":
		return projectFileVersions(args[1:])
	case "upload-version", "new-version":
		return projectFileUploadVersion(args[1:])
	case "message", "comment", "reply":
		return projectFileMessage(args[1:])
	case "download", "fetch":
		return projectFileDownload(args[1:])
	case "--help", "-h":
		fmt.Println(projectFilesUsage())
		return nil
	default:
		return projectFilesList(args)
	}
}

func projectFilesUsage() string {
	return "usage: missionbase-agent projects files <project-id> [--query QUERY] [--filter all|docs|files] [--sort newest|name|type] [--page N] [--per-page N] [--folder-id FOLDER_ID|--folder FOLDER_ID|--root] [--recursive]\n" +
		"       missionbase-agent projects files show <project-id> <file-id>\n" +
		"       missionbase-agent projects files upload <project-id> --file PATH [--title TITLE] [--description TEXT] [--folder FOLDER_ID|--root] [--task ID|--no-task]\n" +
		"       missionbase-agent projects files create-artifact <project-id> (--file PATH|--stdin) --title TITLE [--description TEXT] [--folder FOLDER_ID|--root] [--task ID|--no-task]\n" +
		"       missionbase-agent projects files update <project-id> <file-id> [--title TITLE] [--description TEXT] [--folder FOLDER_ID|--root] [--task ID|--no-task]\n" +
		"       missionbase-agent projects files message <project-id> <file-id> --body-file PATH [--attach PATH]\n" +
		"       missionbase-agent projects files versions <project-id> <file-id>\n" +
		"       missionbase-agent projects files upload-version <project-id> <file-id> --file PATH\n" +
		"       missionbase-agent projects files download <project-id> <file-id> --output PATH [--version VERSION_ID]\n\n" +
		"Missionbase artifacts are sandboxed interactive HTML files. Artifact JavaScript runs outside the main Missionbase app origin and cannot access app DOM, local storage, auth tokens, or normal Missionbase APIs. Use window.MissionbaseArtifact.loadState()/saveState(data) (or loadState()/saveState(data)) for one shared persisted JSON state blob. Static .html uploads remain static previews."
}

func projectFilesList(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: missionbase-agent projects files <project-id> [--query QUERY] [--filter all|docs|files] [--sort newest|name|type] [--page N] [--per-page N] [--folder-id FOLDER_ID|--folder FOLDER_ID|--root] [--recursive]")
	}
	values := url.Values{}
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--query", "-q":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a value", args[i])
			}
			values.Set("query", args[i+1])
			i++
		case "--filter":
			if i+1 >= len(args) {
				return fmt.Errorf("--filter requires a value")
			}
			values.Set("filter", args[i+1])
			i++
		case "--sort":
			if i+1 >= len(args) {
				return fmt.Errorf("--sort requires a value")
			}
			values.Set("sort", args[i+1])
			i++
		case "--page":
			if i+1 >= len(args) {
				return fmt.Errorf("--page requires a value")
			}
			values.Set("page", args[i+1])
			i++
		case "--per-page":
			if i+1 >= len(args) {
				return fmt.Errorf("--per-page requires a value")
			}
			values.Set("per_page", args[i+1])
			i++
		case "--folder", "--folder-id":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a value", args[i])
			}
			values.Set("folder_id", args[i+1])
			i++
		case "--root":
			values.Set("folder_id", "root")
		case "--recursive", "--all-folders":
			values.Set("scope", "recursive")
		case "--help", "-h":
			fmt.Println("usage: missionbase-agent projects files <project-id> [--query QUERY] [--filter all|docs|files] [--sort newest|name|type] [--page N] [--per-page N] [--folder-id FOLDER_ID|--folder FOLDER_ID|--root] [--recursive]")
			return nil
		default:
			return fmt.Errorf("unknown projects files option %q", args[i])
		}
	}
	return apiGet(withQuery("/api/v1/projects/"+url.PathEscape(args[0])+"/files", values))
}

func projectFileShow(args []string) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println("usage: missionbase-agent projects files show <project-id> <file-id>")
		return nil
	}
	if len(args) != 2 {
		return fmt.Errorf("usage: missionbase-agent projects files show <project-id> <file-id>")
	}
	return apiGet("/api/v1/projects/" + url.PathEscape(args[0]) + "/files/" + url.PathEscape(args[1]))
}

func projectFileMessage(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: missionbase-agent projects files message <project-id> <file-id> --body-file PATH [--attach PATH] [--attach-blob SIGNED_ID_OR_SGID]")
	}
	projectID := strings.TrimSpace(args[0])
	fileID := strings.TrimSpace(args[1])
	if projectID == "" || fileID == "" {
		return fmt.Errorf("project id and file id are required")
	}
	discussionID, err := projectFileDiscussionID(projectID, fileID)
	if err != nil {
		return err
	}
	return postDiscussionMessage(discussionID, args[2:], "usage: missionbase-agent projects files message <project-id> <file-id> --body-file PATH [--attach PATH] [--attach-blob SIGNED_ID_OR_SGID]", "projects files message")
}

func projectFileDiscussionID(projectID string, fileID string) (string, error) {
	body, err := apiGetBody("/api/v1/projects/" + url.PathEscape(projectID) + "/files/" + url.PathEscape(fileID))
	if err != nil {
		return "", err
	}
	var response struct {
		File struct {
			DiscussionID any `json:"discussion_id"`
		} `json:"file"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return "", err
	}
	discussionID := fmt.Sprint(response.File.DiscussionID)
	if discussionID == "" || discussionID == "<nil>" {
		return "", fmt.Errorf("file %s does not have a discussion_id", fileID)
	}
	return discussionID, nil
}

func parseFileTaskID(value string) (int64, error) {
	trimmed := strings.TrimPrefix(strings.TrimSpace(value), "#")
	if trimmed == "" {
		return 0, fmt.Errorf("--task requires a numeric task id like 1202 or #1202, got %q", value)
	}
	for _, r := range trimmed {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("--task requires a numeric task id like 1202 or #1202, got %q", value)
		}
	}
	id, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("--task requires a numeric task id like 1202 or #1202, got %q", value)
	}
	return id, nil
}

func applyFileUploadTaskFields(fields map[string]string, hasTask bool, taskID int64, noTask bool) error {
	if hasTask && noTask {
		return fmt.Errorf("--task and --no-task cannot be used together")
	}
	if hasTask {
		fields["task_id"] = strconv.FormatInt(taskID, 10)
		return nil
	}
	if noTask {
		return nil
	}
	if autoTaskID := runnerTaskID(); autoTaskID != "" {
		fields["auto_task_id"] = autoTaskID
	}
	return nil
}

func projectFileUpload(args []string) error {
	uploadUsage := "usage: missionbase-agent projects files upload <project-id> --file PATH [--title TITLE] [--description TEXT] [--folder FOLDER_ID|--root] [--task ID|--no-task]"
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println(uploadUsage)
		return nil
	}
	if len(args) < 1 {
		return fmt.Errorf("%s", uploadUsage)
	}
	fields := map[string]string{}
	filePath := ""
	hasTask := false
	var taskID int64
	noTask := false
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--file", "--path":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a path", args[i])
			}
			filePath = args[i+1]
			i++
		case "--title":
			if i+1 >= len(args) {
				return fmt.Errorf("--title requires a value")
			}
			fields["title"] = args[i+1]
			i++
		case "--description":
			if i+1 >= len(args) {
				return fmt.Errorf("--description requires a value")
			}
			fields["description"] = args[i+1]
			i++
		case "--folder":
			if i+1 >= len(args) {
				return fmt.Errorf("--folder requires a value")
			}
			fields["folder_id"] = args[i+1]
			i++
		case "--root":
			fields["folder_id"] = "root"
		case "--task":
			if i+1 >= len(args) {
				return fmt.Errorf("--task requires a value")
			}
			parsed, err := parseFileTaskID(args[i+1])
			if err != nil {
				return err
			}
			hasTask = true
			taskID = parsed
			i++
		case "--no-task":
			noTask = true
		case "--help", "-h":
			fmt.Println(uploadUsage)
			return nil
		default:
			return fmt.Errorf("unknown projects files upload option %q", args[i])
		}
	}
	if strings.TrimSpace(args[0]) == "" {
		return fmt.Errorf("project id is required")
	}
	if strings.TrimSpace(filePath) == "" {
		return fmt.Errorf("--file is required")
	}
	if err := applyFileUploadTaskFields(fields, hasTask, taskID, noTask); err != nil {
		return err
	}
	return apiPostSingleFileMultipart("/api/v1/projects/"+url.PathEscape(args[0])+"/files", fields, "file", filePath)
}

func projectFileCreateArtifact(args []string) error {
	artifactHelp := "usage: missionbase-agent projects files create-artifact <project-id> (--file PATH|--stdin) --title TITLE [--description TEXT] [--folder FOLDER_ID|--root] [--task ID|--no-task]\n\nCreates a missionbase_artifact from HTML. Artifacts are sandboxed interactive HTML with JavaScript enabled and a persisted shared JSON state bridge: loadState() and saveState(data). Artifact JavaScript cannot access the Missionbase app origin, DOM, local storage, auth tokens, or normal Missionbase APIs. Static .html uploads remain static previews."
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println(artifactHelp)
		return nil
	}
	if len(args) < 1 {
		return fmt.Errorf("%s", artifactHelp)
	}
	fields := map[string]string{"file_type": "missionbase_artifact"}
	filePath := ""
	useStdin := false
	hasTask := false
	var taskID int64
	noTask := false
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--file", "--path":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a path", args[i])
			}
			filePath = args[i+1]
			i++
		case "--stdin":
			useStdin = true
		case "--title":
			if i+1 >= len(args) {
				return fmt.Errorf("--title requires a value")
			}
			fields["title"] = args[i+1]
			i++
		case "--description":
			if i+1 >= len(args) {
				return fmt.Errorf("--description requires a value")
			}
			fields["description"] = args[i+1]
			i++
		case "--folder":
			if i+1 >= len(args) {
				return fmt.Errorf("--folder requires a value")
			}
			fields["folder_id"] = args[i+1]
			i++
		case "--root":
			fields["folder_id"] = "root"
		case "--task":
			if i+1 >= len(args) {
				return fmt.Errorf("--task requires a value")
			}
			parsed, err := parseFileTaskID(args[i+1])
			if err != nil {
				return err
			}
			hasTask = true
			taskID = parsed
			i++
		case "--no-task":
			noTask = true
		case "--help", "-h":
			fmt.Println(artifactHelp)
			return nil
		default:
			return fmt.Errorf("unknown projects files create-artifact option %q", args[i])
		}
	}
	if strings.TrimSpace(args[0]) == "" {
		return fmt.Errorf("project id is required")
	}
	if strings.TrimSpace(fields["title"]) == "" {
		return fmt.Errorf("--title is required")
	}
	if useStdin == (strings.TrimSpace(filePath) != "") {
		return fmt.Errorf("provide exactly one of --file PATH or --stdin")
	}
	if err := applyFileUploadTaskFields(fields, hasTask, taskID, noTask); err != nil {
		return err
	}
	return apiPostArtifactMultipart("/api/v1/projects/"+url.PathEscape(args[0])+"/files", fields, filePath, useStdin)
}

func projectFileMkdir(args []string) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println("usage: missionbase-agent projects files mkdir <project-id> --title TITLE [--folder FOLDER_ID|--root]")
		return nil
	}
	if len(args) < 1 {
		return fmt.Errorf("usage: missionbase-agent projects files mkdir <project-id> --title TITLE [--folder FOLDER_ID|--root]")
	}
	payload := map[string]string{"kind": "folder"}
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--title", "--name":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a value", args[i])
			}
			payload["title"] = args[i+1]
			i++
		case "--folder":
			if i+1 >= len(args) {
				return fmt.Errorf("--folder requires a value")
			}
			payload["folder_id"] = args[i+1]
			i++
		case "--root":
			payload["folder_id"] = "root"
		case "--help", "-h":
			fmt.Println("usage: missionbase-agent projects files mkdir <project-id> --title TITLE [--folder FOLDER_ID|--root]")
			return nil
		default:
			return fmt.Errorf("unknown projects files mkdir option %q", args[i])
		}
	}
	if strings.TrimSpace(payload["title"]) == "" {
		return fmt.Errorf("--title is required")
	}
	return apiPostJSON("/api/v1/projects/"+url.PathEscape(args[0])+"/files", payload)
}

func projectFileMove(args []string) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println("usage: missionbase-agent projects files mv <project-id> <file-id> (--folder FOLDER_ID|--root)")
		return nil
	}
	if len(args) < 2 {
		return fmt.Errorf("usage: missionbase-agent projects files mv <project-id> <file-id> (--folder FOLDER_ID|--root)")
	}
	payload := map[string]string{}
	for i := 2; i < len(args); i++ {
		switch args[i] {
		case "--folder":
			if i+1 >= len(args) {
				return fmt.Errorf("--folder requires a value")
			}
			payload["parent_folder_id"] = args[i+1]
			i++
		case "--root":
			payload["parent_folder_id"] = "root"
		case "--help", "-h":
			fmt.Println("usage: missionbase-agent projects files mv <project-id> <file-id> (--folder FOLDER_ID|--root)")
			return nil
		default:
			return fmt.Errorf("unknown projects files mv option %q", args[i])
		}
	}
	if _, ok := payload["parent_folder_id"]; !ok {
		return fmt.Errorf("one of --folder or --root is required")
	}
	return apiPatchJSON("/api/v1/projects/"+url.PathEscape(args[0])+"/files/"+url.PathEscape(args[1]), payload)
}

func projectFileUpdate(args []string) error {
	updateUsage := "usage: missionbase-agent projects files update <project-id> <file-id> [--title TITLE] [--description TEXT] [--folder FOLDER_ID|--root] [--task ID|--no-task]"
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println(updateUsage)
		return nil
	}
	if len(args) < 2 {
		return fmt.Errorf("%s", updateUsage)
	}
	payload := map[string]any{}
	hasTask := false
	var taskID int64
	noTask := false
	for i := 2; i < len(args); i++ {
		switch args[i] {
		case "--title":
			if i+1 >= len(args) {
				return fmt.Errorf("--title requires a value")
			}
			payload["title"] = args[i+1]
			i++
		case "--description":
			if i+1 >= len(args) {
				return fmt.Errorf("--description requires a value")
			}
			payload["description"] = args[i+1]
			i++
		case "--folder":
			if i+1 >= len(args) {
				return fmt.Errorf("--folder requires a value")
			}
			payload["parent_folder_id"] = args[i+1]
			i++
		case "--root":
			payload["parent_folder_id"] = "root"
		case "--task":
			if i+1 >= len(args) {
				return fmt.Errorf("--task requires a value")
			}
			parsed, err := parseFileTaskID(args[i+1])
			if err != nil {
				return err
			}
			hasTask = true
			taskID = parsed
			i++
		case "--no-task":
			noTask = true
		case "--help", "-h":
			fmt.Println(updateUsage)
			return nil
		default:
			return fmt.Errorf("unknown projects files update option %q", args[i])
		}
	}
	if hasTask && noTask {
		return fmt.Errorf("--task and --no-task cannot be used together")
	}
	if hasTask {
		payload["task_id"] = taskID
	} else if noTask {
		payload["task_id"] = nil
	}
	if len(payload) == 0 {
		return fmt.Errorf("at least one of --title, --description, --folder, --root, --task, or --no-task is required")
	}
	return apiPatchJSON("/api/v1/projects/"+url.PathEscape(args[0])+"/files/"+url.PathEscape(args[1]), payload)
}

func projectFileVersions(args []string) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println("usage: missionbase-agent projects files versions <project-id> <file-id>")
		return nil
	}
	if len(args) != 2 {
		return fmt.Errorf("usage: missionbase-agent projects files versions <project-id> <file-id>")
	}
	return apiGet("/api/v1/projects/" + url.PathEscape(args[0]) + "/files/" + url.PathEscape(args[1]) + "/versions")
}

func projectFileUploadVersion(args []string) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println("usage: missionbase-agent projects files upload-version <project-id> <file-id> --file PATH")
		return nil
	}
	if len(args) < 2 {
		return fmt.Errorf("usage: missionbase-agent projects files upload-version <project-id> <file-id> --file PATH")
	}
	filePath := ""
	for i := 2; i < len(args); i++ {
		switch args[i] {
		case "--file", "--path":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a path", args[i])
			}
			filePath = args[i+1]
			i++
		case "--help", "-h":
			fmt.Println("usage: missionbase-agent projects files upload-version <project-id> <file-id> --file PATH")
			return nil
		default:
			return fmt.Errorf("unknown projects files upload-version option %q", args[i])
		}
	}
	if strings.TrimSpace(filePath) == "" {
		return fmt.Errorf("--file is required")
	}
	return apiPostSingleFileMultipart("/api/v1/projects/"+url.PathEscape(args[0])+"/files/"+url.PathEscape(args[1])+"/versions", map[string]string{}, "file", filePath)
}

func projectFileDownload(args []string) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println("usage: missionbase-agent projects files download <project-id> <file-id> --output PATH [--version VERSION_ID]")
		return nil
	}
	if len(args) < 2 {
		return fmt.Errorf("usage: missionbase-agent projects files download <project-id> <file-id> --output PATH [--version VERSION_ID]")
	}
	output := ""
	versionID := ""
	for i := 2; i < len(args); i++ {
		switch args[i] {
		case "--output", "-o":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a path", args[i])
			}
			output = args[i+1]
			i++
		case "--version":
			if i+1 >= len(args) {
				return fmt.Errorf("--version requires a value")
			}
			versionID = args[i+1]
			i++
		case "--help", "-h":
			fmt.Println("usage: missionbase-agent projects files download <project-id> <file-id> --output PATH [--version VERSION_ID]")
			return nil
		default:
			return fmt.Errorf("unknown projects files download option %q", args[i])
		}
	}
	if strings.TrimSpace(output) == "" {
		return fmt.Errorf("--output is required")
	}
	path := "/api/v1/projects/" + url.PathEscape(args[0]) + "/files/" + url.PathEscape(args[1]) + "/download"
	if strings.TrimSpace(versionID) != "" {
		path = "/api/v1/projects/" + url.PathEscape(args[0]) + "/files/" + url.PathEscape(args[1]) + "/versions/" + url.PathEscape(versionID) + "/download"
	}
	body, err := apiGetBody(path)
	if err != nil {
		return err
	}
	if err := os.WriteFile(output, body, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "Downloaded file to %s\n", output)
	return nil
}

func projectTaskStatuses(args []string) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println("usage: missionbase-agent projects task-statuses <project-id>")
		return nil
	}
	if len(args) != 1 {
		return fmt.Errorf("usage: missionbase-agent projects task-statuses <project-id>")
	}

	projectID := args[0]
	if strings.TrimSpace(projectID) == "" {
		return fmt.Errorf("project id is required")
	}
	return apiGet("/api/v1/projects/" + url.PathEscape(projectID) + "/task_statuses")
}

func projectTasks(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: missionbase-agent projects tasks <project-id> [--status STATUS[,STATUS]|--status-category open|done|canceled] [--page N] [--per-page N]")
	}

	projectID := args[0]
	values := url.Values{}
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--status":
			if i+1 >= len(args) {
				return fmt.Errorf("--status requires a value")
			}
			values.Set("status", args[i+1])
			i++
		case "--status-category":
			if i+1 >= len(args) {
				return fmt.Errorf("--status-category requires a value")
			}
			values.Set("status_category", args[i+1])
			i++
		case "--task-status-ids":
			return statuses.RemovedIDFlag(args[i])
		case "--page":
			if i+1 >= len(args) {
				return fmt.Errorf("--page requires a value")
			}
			values.Set("page", args[i+1])
			i++
		case "--per-page":
			if i+1 >= len(args) {
				return fmt.Errorf("--per-page requires a value")
			}
			values.Set("per_page", args[i+1])
			i++
		default:
			return fmt.Errorf("unknown projects tasks option %q", args[i])
		}
	}

	path := "/api/v1/projects/" + url.PathEscape(projectID) + "/tasks"
	if encoded := values.Encode(); encoded != "" {
		path += "?" + encoded
	}
	return apiGet(path)
}

func appendLimit(path string, args []string) (string, error) {
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--limit":
			if i+1 >= len(args) {
				return "", fmt.Errorf("--limit requires a value")
			}
			path += "?limit=" + args[i+1]
			i++
		case "--help", "-h":
			return "", fmt.Errorf("usage includes optional [--limit N]")
		default:
			return "", fmt.Errorf("unknown option %q", args[i])
		}
	}
	return path, nil
}

func members(args []string) error {
	path := "/api/v1/agent/members"
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--project", "--group":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a value", args[i])
			}
			path += "?" + url.Values{"project_id": {args[i+1]}}.Encode()
			i++
		case "--json":
			// JSON is the default output format; accept this flag for consistency.
		case "--help", "-h":
			fmt.Println("usage: missionbase-agent members [--project ID] [--json]")
			return nil
		default:
			return fmt.Errorf("unknown members option %q", args[i])
		}
	}

	body, err := apiGetBody(path)
	if err != nil {
		return err
	}
	fmt.Println(string(body))
	return nil
}

func task(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: missionbase-agent task show <task-id> OR missionbase-agent task create --title TITLE [--project ID | --cwd DIR] [--status KEY] [--start [--force]] [--deadline YYYY-MM-DD] [--assign-agent slug | --assign-user ID|@mention] [--body-file PATH] [--attach PATH] [--attach-blob SIGNED_ID_OR_SGID] OR missionbase-agent task update <task-id> [--title TITLE] [--body-file PATH] [--deadline YYYY-MM-DD | --no-deadline] OR missionbase-agent task assign <task-id> (--user ID|@mention | --agent slug) OR missionbase-agent task unassign <task-id> (--user ID|@mention | --agent slug | --self) OR missionbase-agent task message <task-id> --body-file PATH [--steer | --queue] [--attach PATH] [--attach-blob SIGNED_ID_OR_SGID] OR missionbase-agent task status <task-id> <status> OR missionbase-agent task move <task-id> --project PROJECT_ID OR missionbase-agent task review <task-id> --body-file PATH (--item LINE ... | --items-file PATH) OR missionbase-agent task messages <task-id> [--limit N] OR missionbase-agent task participants <list|add> <task-id> [--user ID|@mention | --agent slug]")
	}

	if alwaysJSONTaskCommands[args[0]] {
		args, _ = withoutJSONFlag(args)
	}

	switch args[0] {
	case "show", "get":
		if len(args) != 2 {
			return fmt.Errorf("usage: missionbase-agent task show <task-id> [--json]")
		}
		return apiGet("/api/v1/tasks/" + url.PathEscape(args[1]))
	case "create":
		return taskCreate(args[1:])
	case "message", "create-message", "comment", "create-comment", "reply":
		return taskMessage(args[1:])
	case "update", "edit":
		return taskUpdate(args[1:])
	case "assign":
		return taskAssign(args[1:])
	case "unassign":
		return taskUnassign(args[1:])
	case "status":
		return taskStatus(args[1:])
	case "block":
		return taskBlock(args[1:])
	case "unblock":
		return taskUnblock(args[1:])
	case "move", "project":
		return taskMove(args[1:])
	case "review":
		return fmt.Errorf("%s", taskReviewGone)
	case "complete":
		return fmt.Errorf("task complete is gone: %w (`missionbase-agent task status <task-id> done`)", statuses.ErrComplete)
	case "start":
		return taskStart(args[1:])
	case "stop":
		return taskStop(args[1:])
	case "attention":
		return taskAttention(args[1:])
	case "ask":
		return taskAsk(args[1:])
	case "questions":
		return taskQuestions(args[1:])
	case "answer":
		return taskAnswer(args[1:])
	case "dismiss":
		return taskDismiss(args[1:])
	case "question":
		return taskQuestionCommand(args[1:])
	case "post-update":
		return taskPostUpdate(args[1:])
	case "next":
		return taskNext(args[1:])
	case "messages", "comments":
		if len(args) < 2 {
			return fmt.Errorf("usage: missionbase-agent task %s <task-id> [--limit N]", args[0])
		}

		path := "/api/v1/tasks/" + url.PathEscape(args[1]) + "/comments"
		path, err := appendLimit(path, args[2:])
		if err != nil {
			return err
		}
		return apiGet(path)
	case "participants":
		if len(args) < 3 {
			return fmt.Errorf("usage: missionbase-agent task participants <list|add> <task-id> [--user ID|@mention | --agent slug]")
		}
		command := args[1]
		taskID := args[2]
		switch command {
		case "list":
			if len(args) != 3 {
				return fmt.Errorf("usage: missionbase-agent task participants list <task-id>")
			}
			return apiGet("/api/v1/tasks/" + url.PathEscape(taskID) + "/participants")
		case "add":
			return taskParticipantsAdd(taskID, args[3:])
		default:
			return fmt.Errorf("unknown task participants command %q", command)
		}
	default:
		return fmt.Errorf("unknown task command %q", args[0])
	}
}

// alwaysJSONTaskCommands always print the server's JSON response, so they
// accept --json and print the same thing with or without it. The agent-work
// commands (start, stop, attention, ask, questions, next) print text unless
// --json is given, and parse it themselves.
var alwaysJSONTaskCommands = map[string]bool{
	"show": true, "get": true, "create": true,
	"message": true, "create-message": true, "comment": true, "create-comment": true, "reply": true,
	"update": true, "edit": true, "assign": true, "unassign": true, "status": true, "block": true, "unblock": true,
	"move": true, "project": true,
	"messages": true, "comments": true, "participants": true,
}

// withoutJSONFlag removes every --json from args, for commands whose output
// is always JSON. found reports whether there was one.
func withoutJSONFlag(args []string) (rest []string, found bool) {
	rest = make([]string, 0, len(args))
	for _, arg := range args {
		if arg == "--json" {
			found = true
			continue
		}
		rest = append(rest, arg)
	}
	return rest, found
}

func taskUpdate(args []string) error {
	usage := "usage: missionbase-agent task update <task-id> [--title TITLE] [--body-file PATH] [--deadline YYYY-MM-DD | --no-deadline] [--start-on YYYY-MM-DD | --no-start-on] [--recurring not|daily|weekdays|weekly|bi_weekly|monthly]"
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println(usage)
		return nil
	}
	if len(args) < 1 {
		return fmt.Errorf("%s", usage)
	}
	taskID := args[0]
	payload := map[string]any{}
	deadlineSet := false
	deadlineCleared := false
	startOnSet := false
	startOnCleared := false

	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--title":
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" {
				return fmt.Errorf("--title requires a non-empty value")
			}
			payload["title"] = args[i+1]
			i++
		case "--body", "--body-stdin":
			return fmt.Errorf("%s is not supported; use --body-file PATH", args[i])
		case "--body-file":
			if i+1 >= len(args) {
				return fmt.Errorf("--body-file requires a file path")
			}
			body, err := readBodyFile(args[i+1])
			if err != nil {
				return err
			}
			if strings.TrimSpace(body) == "" {
				return fmt.Errorf("body file %q is empty; the task description was not changed", args[i+1])
			}
			payload["body"] = body
			i++
		case "--deadline":
			if i+1 >= len(args) {
				return fmt.Errorf("--deadline requires a value in YYYY-MM-DD format")
			}
			deadline, err := validateDeadline(args[i+1])
			if err != nil {
				return err
			}
			payload["deadline"] = deadline
			deadlineSet = true
			i++
		case "--no-deadline":
			payload["deadline"] = nil
			deadlineCleared = true
		case "--start-on":
			if i+1 >= len(args) {
				return fmt.Errorf("--start-on requires a value in YYYY-MM-DD format")
			}
			startOn, err := validateStartOn(args[i+1])
			if err != nil {
				return err
			}
			payload["start_on"] = startOn
			startOnSet = true
			i++
		case "--no-start-on":
			payload["start_on"] = nil
			startOnCleared = true
		case "--recurring":
			if i+1 >= len(args) {
				return fmt.Errorf("--recurring requires a value: %s", strings.Join(recurringValues, ", "))
			}
			recurring, err := validateRecurring(args[i+1])
			if err != nil {
				return err
			}
			payload["recurring"] = recurring
			i++
		case "--help", "-h":
			fmt.Println(usage)
			return nil
		default:
			return fmt.Errorf("unknown task update option %q", args[i])
		}
	}

	if deadlineSet && deadlineCleared {
		return fmt.Errorf("use only one of --deadline or --no-deadline")
	}
	if startOnSet && startOnCleared {
		return fmt.Errorf("use only one of --start-on or --no-start-on")
	}
	if len(payload) == 0 {
		return fmt.Errorf("one of --title, --body-file, --deadline, --no-deadline, --start-on, --no-start-on or --recurring is required")
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return apiPatch("/api/v1/tasks/"+url.PathEscape(taskID), body)
}

// recurringValues are the task recurrences the API takes; "not" means no recurrence.
var recurringValues = []string{"not", "daily", "weekdays", "weekly", "bi_weekly", "monthly"}

func validateRecurring(value string) (string, error) {
	value = strings.TrimSpace(value)
	for _, v := range recurringValues {
		if value == v {
			return value, nil
		}
	}
	return "", fmt.Errorf("--recurring must be one of: %s; got %q", strings.Join(recurringValues, ", "), value)
}

// validateStartOn checks a Backlog task's start date (YYYY-MM-DD): the day it moves to To Do.
func validateStartOn(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", fmt.Errorf("--start-on requires a value in YYYY-MM-DD format")
	}
	if _, err := time.Parse("2006-01-02", value); err != nil {
		return "", fmt.Errorf("start_on must be a valid date in YYYY-MM-DD format")
	}
	return value, nil
}

func validateDeadline(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", fmt.Errorf("--deadline requires a value in YYYY-MM-DD format")
	}
	if _, err := time.Parse("2006-01-02", value); err != nil {
		return "", fmt.Errorf("deadline must be a valid date in YYYY-MM-DD format")
	}
	return value, nil
}

func taskAssign(args []string) error {
	if len(args) != 3 {
		return fmt.Errorf("usage: missionbase-agent task assign <task-id> --user ID|@mention OR --agent slug")
	}

	taskID := args[0]
	payload := map[string]string{}
	switch args[1] {
	case "--user":
		userID, err := resolveUserID(args[2])
		if err != nil {
			return err
		}
		payload["user_id"] = userID
	case "--agent":
		if strings.TrimSpace(args[2]) == "" {
			return fmt.Errorf("--agent requires a non-empty slug")
		}
		payload["agent_slug"] = args[2]
	case "--help", "-h":
		fmt.Println("usage: missionbase-agent task assign <task-id> --user ID|@mention OR --agent slug")
		return nil
	default:
		return fmt.Errorf("unknown task assign option %q", args[1])
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return apiPost("/api/v1/tasks/"+url.PathEscape(taskID)+"/assignments", body)
}

func taskUnassign(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: missionbase-agent task unassign <task-id> (--user ID|@mention | --agent slug | --self)")
	}

	taskID := args[0]
	switch args[1] {
	case "--user":
		if len(args) != 3 {
			return fmt.Errorf("usage: missionbase-agent task unassign <task-id> --user ID|@mention")
		}
		userID, err := resolveUserID(args[2])
		if err != nil {
			return err
		}
		return apiDelete("/api/v1/tasks/" + url.PathEscape(taskID) + "/assignments/" + url.PathEscape(userID))
	case "--agent":
		if len(args) != 3 {
			return fmt.Errorf("usage: missionbase-agent task unassign <task-id> --agent slug")
		}
		if strings.TrimSpace(args[2]) == "" {
			return fmt.Errorf("--agent requires a non-empty slug")
		}
		return taskUnassignAgent(taskID, args[2])
	case "--self":
		if len(args) != 2 {
			return fmt.Errorf("usage: missionbase-agent task unassign <task-id> --self")
		}
		cfg, err := config.LoadAgent()
		if err != nil {
			return err
		}
		if strings.TrimSpace(cfg.AgentSlug) == "" {
			return fmt.Errorf("agent slug is not set; run `missionbase-agent use <slug>` in this directory or set MISSIONBASE_AGENT_SLUG")
		}
		return taskUnassignAgent(taskID, cfg.AgentSlug)
	case "--help", "-h":
		fmt.Println("usage: missionbase-agent task unassign <task-id> (--user ID|@mention | --agent slug | --self)")
		return nil
	default:
		return fmt.Errorf("unknown task unassign option %q", args[1])
	}
}

func taskUnassignAgent(taskID, slug string) error {
	path := "/api/v1/tasks/" + url.PathEscape(taskID) + "/assignments/agent?assignee_type=Agent&agent_slug=" + url.QueryEscape(slug)
	return apiDelete(path)
}

const taskMessageUsage = `usage: missionbase-agent task message <task-id> --body-file PATH [--steer | --queue] [--attach PATH] [--attach-blob SIGNED_ID_OR_SGID]
  On a task another agent runs and is busy on (mid-turn, or waiting on a background job), say which:
    --steer  stop what it's doing: its turn stops and your message is its next turn (while it waits on a
             background job, it gets your message now). For course corrections: hold a push, skip CI and
             deploy, stop, wrong direction.
    --queue  it gets your message once it's done (the turn ends, or the job finishes). For anything that
             can wait: FYIs, answers, "you're clear to merge".
  Without either, a message to a busy agent isn't posted and the command exits 4. Your own task, a task nobody
  runs and an idle agent need neither.`

// setDeliveryMode sets steer or queue (#900) on a message payload; the two exclude each other.
func setDeliveryMode(payload map[string]string, flag string) error {
	mode := strings.TrimPrefix(flag, "--")
	if current, ok := payload["mode"]; ok && current != mode {
		return fmt.Errorf("--steer and --queue can't be used together")
	}
	payload["mode"] = mode
	return nil
}

// postAgentMessage posts a task or conversation message and prints the response. A message to another agent
// busy on the task without --steer or --queue (#900) is refused: the server's message says how, and it exits 4.
// A steered or queued one also says on stderr what happened.
func postAgentMessage(path string, payload map[string]string, attaches, blobs []string) error {
	var body []byte
	var err error
	if len(attaches) > 0 || len(blobs) > 0 {
		body, err = apiPostMultipartBody(path, payload, attaches, blobs)
	} else {
		var request []byte
		if request, err = json.Marshal(payload); err == nil {
			body, err = apiPostBody(path, request)
		}
	}
	if err != nil {
		err = readableAPIError(err)
		var busy *apiError
		if errors.As(err, &busy) && busy.code == "agent_busy" {
			return withExitCode(exitAgentBusy, err)
		}
		return err
	}
	fmt.Println(string(body))
	if note := deliveryNote(body); note != "" {
		fmt.Fprintln(os.Stderr, note)
	}
	return nil
}

// deliveryNote says what a steered or queued message did, from the response's comment.delivery.
func deliveryNote(body []byte) string {
	var response struct {
		Comment struct {
			Delivery *struct {
				Mode        string `json:"mode"`
				Agent       string `json:"agent"`
				StoppedTurn bool   `json:"stopped_turn"`
			} `json:"delivery"`
		} `json:"comment"`
	}
	if json.Unmarshal(body, &response) != nil || response.Comment.Delivery == nil {
		return ""
	}
	d := response.Comment.Delivery
	agent := d.Agent
	if agent == "" {
		agent = "the agent"
	}
	switch {
	case d.Mode == "steer" && d.StoppedTurn:
		return "Steered: " + agent + "'s turn is stopping; your message is its next turn."
	case d.Mode == "steer":
		return "Steered: " + agent + " gets your message now."
	case d.Mode == "queue":
		return "Queued: " + agent + " gets your message once it's done."
	}
	return ""
}

func taskMessage(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("%s", taskMessageUsage)
	}
	taskID := args[0]
	payload := map[string]string{}
	var attaches, blobs []string

	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--body", "--comment", "--message", "--text", "--body-stdin", "--comment-stdin", "--message-stdin", "--text-stdin":
			return fmt.Errorf("%s is not supported; use --body-file PATH", args[i])
		case "--body-file", "--comment-file", "--message-file", "--text-file":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a file path", args[i])
			}
			body, err := readBodyFile(args[i+1])
			if err != nil {
				return err
			}
			payload["message"] = body
			i++
		case "--attach":
			if i+1 >= len(args) {
				return fmt.Errorf("--attach requires a file path")
			}
			attaches = append(attaches, args[i+1])
			i++
		case "--attach-blob":
			if i+1 >= len(args) {
				return fmt.Errorf("--attach-blob requires a signed_id or sgid")
			}
			blobs = append(blobs, args[i+1])
			i++
		case "--steer", "--queue":
			if err := setDeliveryMode(payload, args[i]); err != nil {
				return err
			}
		case "--help", "-h":
			fmt.Println(taskMessageUsage)
			return nil
		default:
			return fmt.Errorf("unknown task message option %q", args[i])
		}
	}

	payload["message"] = normalizeAgentAuthoredBody(payload["message"])
	if strings.TrimSpace(payload["message"]) == "" && len(attaches) == 0 && len(blobs) == 0 {
		return fmt.Errorf("--body or at least one attachment is required")
	}
	return postAgentMessage("/api/v1/tasks/"+url.PathEscape(taskID)+"/comments", payload, attaches, blobs)
}

const taskStatusUsage = `usage: missionbase-agent task status <task-id> <status>
  status is a key: triage, backlog, todo, blocked, planning, in_progress, review, ready_to_deploy, deployed,
  done, not_doing. The task's project flow decides which are allowed (simple: backlog, todo, planning,
  in_progress, done, not_doing; software: all of them); ` + "`missionbase-agent projects task-statuses <project-id>`" + ` lists them.
  To block a task on other tasks or a note, use task block.`

// taskStatus sets a task's status by key. Agents may set any status in the
// project's flow (#709); the server checks it against the flow.
func taskStatus(args []string) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println(taskStatusUsage)
		return nil
	}
	taskID, payload, err := statuses.StatusArgs(args, taskStatusUsage)
	if err != nil {
		return err
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return apiPatch("/api/v1/tasks/"+url.PathEscape(taskID), body)
}

const taskBlockUsage = `usage: missionbase-agent task block <task-id> [--by TASK-ID ...] [--note TEXT]
  Blocks a task (software flow) on other tasks (--by, repeatable; 12 or #12), a note for something outside
  Missionbase (--note), or both. It goes back to where it was (todo if it hadn't started) once every task it
  waits on is done, deployed or not_doing. On a blocked task it adds tasks and replaces the note; --note ""
  clears it. task unblock <task-id> moves it back now.`

// taskBlock blocks a task on other tasks, a note, or both (#778): POST /api/v1/tasks/:id/block.
func taskBlock(args []string) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println(taskBlockUsage)
		return nil
	}
	taskID, payload, err := blockArgs(args)
	if err != nil {
		return err
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return apiPost("/api/v1/tasks/"+url.PathEscape(taskID)+"/block", body)
}

// blockArgs parses task block's arguments into the task id and the request payload: blocked_by (task ids,
// without "#") and note (sent only when --note is given, so an empty one clears it).
func blockArgs(args []string) (string, map[string]any, error) {
	var taskID string
	blockers := []string{}
	payload := map[string]any{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--by", "--note":
			if i+1 >= len(args) {
				return "", nil, fmt.Errorf("%s needs a value\n%s", arg, taskBlockUsage)
			}
			i++
			if arg == "--note" {
				payload["note"] = args[i]
				continue
			}
			for _, id := range strings.Split(args[i], ",") {
				id = strings.TrimPrefix(strings.TrimSpace(id), "#")
				if id == "" {
					continue
				}
				if _, err := strconv.ParseInt(id, 10, 64); err != nil {
					return "", nil, fmt.Errorf("--by takes task ids, like 12 or #12, not %q", args[i])
				}
				blockers = append(blockers, id)
			}
		default:
			if strings.HasPrefix(arg, "--") {
				return "", nil, fmt.Errorf("unknown task block option %q\n%s", arg, taskBlockUsage)
			}
			if taskID != "" {
				return "", nil, fmt.Errorf("%s", taskBlockUsage)
			}
			taskID = strings.TrimPrefix(arg, "#")
		}
	}
	if taskID == "" {
		return "", nil, fmt.Errorf("%s", taskBlockUsage)
	}
	if len(blockers) == 0 {
		if _, ok := payload["note"]; !ok {
			return "", nil, fmt.Errorf("say what it waits on: --by TASK-ID, --note TEXT, or both\n%s", taskBlockUsage)
		}
	} else {
		payload["blocked_by"] = blockers
	}
	return taskID, payload, nil
}

// taskUnblock moves a blocked task back now (#778): DELETE /api/v1/tasks/:id/block.
func taskUnblock(args []string) error {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		return fmt.Errorf("usage: missionbase-agent task unblock <task-id>")
	}
	return apiDelete("/api/v1/tasks/" + url.PathEscape(strings.TrimPrefix(args[0], "#")) + "/block")
}

func taskMove(args []string) error {
	if len(args) != 3 {
		return fmt.Errorf("usage: missionbase-agent task move <task-id> --project PROJECT_ID")
	}
	taskID := args[0]
	switch args[1] {
	case "--project", "--project-id":
	default:
		return fmt.Errorf("unknown task move option %q", args[1])
	}
	projectID := strings.TrimSpace(args[2])
	if projectID == "" {
		return fmt.Errorf("%s requires a project id", args[1])
	}

	body, err := json.Marshal(map[string]string{"project_id": projectID})
	if err != nil {
		return err
	}
	return apiPatch("/api/v1/tasks/"+url.PathEscape(taskID), body)
}

// taskReviewGone is what `task review` answers (Missionbase #829): Review is
// only a status, so the completion message and the move are the ordinary
// commands.
const taskReviewGone = "`task review` is gone: post your completion message with `task message <id> --body-file PATH` and move the task with `task status <id> review`"

const taskCreateUsage = `usage: missionbase-agent task create --title TITLE [--project ID | --cwd DIR] [--parent TASK-ID] [--status KEY] [--deadline YYYY-MM-DD] [--start-on YYYY-MM-DD] [--recurring daily|weekdays|weekly|bi_weekly|monthly] [--assign-agent slug | --assign-user ID|@mention] [--body-file PATH] [--participant-user ID|@mention] [--attach PATH] [--attach-blob SIGNED_ID_OR_SGID] [--json]
       missionbase-agent task create --title TITLE ... --start [--force] [--json]`

func taskCreate(args []string) error {
	payload := map[string]string{}
	var participantUsers []string
	var attaches, blobs []string
	var pf projectFlags
	start, force := false, false

	for i := 0; i < len(args); i++ {
		if handled, err := pf.parse(args, &i); handled {
			if err != nil {
				return err
			}
			continue
		}
		switch args[i] {
		case "--start":
			start = true
		case "--force":
			force = true
		case "--json":
			// task create always prints JSON.
		case "--title":
			if i+1 >= len(args) {
				return fmt.Errorf("--title requires a value")
			}
			payload["title"] = args[i+1]
			i++
		case "--body", "--body-stdin":
			return fmt.Errorf("%s is not supported; use --body-file PATH", args[i])
		case "--body-file":
			if i+1 >= len(args) {
				return fmt.Errorf("--body-file requires a file path")
			}
			body, err := readBodyFile(args[i+1])
			if err != nil {
				return err
			}
			payload["body"] = body
			i++
		case "--deadline":
			if i+1 >= len(args) {
				return fmt.Errorf("--deadline requires a value in YYYY-MM-DD format")
			}
			deadline, err := validateDeadline(args[i+1])
			if err != nil {
				return err
			}
			payload["deadline"] = deadline
			i++
		case "--start-on":
			if i+1 >= len(args) {
				return fmt.Errorf("--start-on requires a value in YYYY-MM-DD format")
			}
			startOn, err := validateStartOn(args[i+1])
			if err != nil {
				return err
			}
			payload["start_on"] = startOn
			i++
		case "--recurring":
			if i+1 >= len(args) {
				return fmt.Errorf("--recurring requires a value: %s", strings.Join(recurringValues, ", "))
			}
			recurring, err := validateRecurring(args[i+1])
			if err != nil {
				return err
			}
			payload["recurring"] = recurring
			i++
		case "--status":
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" {
				return fmt.Errorf("--status requires a status key: %s", strings.Join(statuses.Keys, ", "))
			}
			status := strings.TrimSpace(args[i+1])
			if err := statuses.RefuseSet(status); err != nil {
				return err
			}
			payload["status"] = status // the server validates the key
			i++
		case "--parent":
			// A subtask (one level deep) in its parent's project.
			if i+1 >= len(args) {
				return fmt.Errorf("--parent requires a task id")
			}
			parent := strings.TrimPrefix(strings.TrimSpace(args[i+1]), "#")
			if parent == "" || strings.Trim(parent, "0123456789") != "" {
				return fmt.Errorf("--parent must be a task id, like 412 or #412")
			}
			payload["parent_task_id"] = parent
			i++
		case "--assign-agent":
			if i+1 >= len(args) {
				return fmt.Errorf("--assign-agent requires a value")
			}
			payload["assign_to_agent_slug"] = args[i+1]
			i++
		case "--assign-user":
			if i+1 >= len(args) {
				return fmt.Errorf("--assign-user requires a value")
			}
			userID, err := resolveUserID(args[i+1])
			if err != nil {
				return err
			}
			payload["assign_to_user_id"] = userID
			i++
		case "--participant-user":
			if i+1 >= len(args) {
				return fmt.Errorf("--participant-user requires a value")
			}
			userID, err := resolveUserID(args[i+1])
			if err != nil {
				return err
			}
			participantUsers = append(participantUsers, userID)
			i++
		case "--attach":
			if i+1 >= len(args) {
				return fmt.Errorf("--attach requires a file path")
			}
			attaches = append(attaches, args[i+1])
			i++
		case "--attach-blob":
			if i+1 >= len(args) {
				return fmt.Errorf("--attach-blob requires a signed_id or sgid")
			}
			blobs = append(blobs, args[i+1])
			i++
		case "--help", "-h":
			fmt.Println(taskCreateUsage)
			return nil
		default:
			return fmt.Errorf("unknown task create option %q\n%s", args[i], taskCreateUsage)
		}
	}

	if strings.TrimSpace(payload["title"]) == "" {
		return fmt.Errorf("--title is required")
	}
	if payload["assign_to_agent_slug"] != "" && payload["assign_to_user_id"] != "" {
		return fmt.Errorf("use only one of --assign-agent or --assign-user")
	}
	if !start && force {
		return fmt.Errorf("--force only applies with --start")
	}
	if payload["start_on"] != "" {
		// A start date keeps the task in Backlog until that day (the server defaults the status to backlog).
		if start {
			return fmt.Errorf("--start-on keeps the task in Backlog until that day; it can't be used with --start")
		}
		if status := payload["status"]; status != "" && status != "backlog" {
			return fmt.Errorf("--start-on is for Backlog tasks; leave --status off or use backlog")
		}
	}
	if err := pf.validate(); err != nil {
		return err
	}
	// A subtask goes in its parent's project (the server sets it), unless --project names one.
	var err error
	if payload["parent_task_id"] == "" || pf.project != "" || pf.cwd != "" {
		project, ok, err := resolveProject(pf.project, pf.cwd)
		if err != nil {
			return err
		}
		if !ok {
			return withExitCode(exitProjectUnresolved, fmt.Errorf("no project here: pass --project ID or --cwd DIR, add %s, or set a machine default with `missionbase-agent project default ID`", projectFileName))
		}
		payload["project_id"] = project.ID
	}

	// With --start, starting work moves a Backlog or To Do task to Planning; a
	// Planning or In Progress --status (work already agreed) is kept. A closed
	// status can't be started. Where the work runs is read before anything
	// is created, so a failure there leaves no task behind.
	var place workPlace
	if start {
		if status := payload["status"]; status == "done" || status == "not_doing" {
			return fmt.Errorf("--start can't start a %s task; leave --status off or use todo, planning or in_progress", status)
		}
		// Only the agent a task is assigned to starts it, so a task created with --start is yours.
		cfg, err := config.LoadAgent()
		if err != nil {
			return err
		}
		if payload["assign_to_user_id"] != "" || (payload["assign_to_agent_slug"] != "" && payload["assign_to_agent_slug"] != cfg.AgentSlug) {
			return fmt.Errorf("--start starts your own work on the task, so it can't be assigned to someone else: leave --start off")
		}
		payload["assign_to_agent_slug"] = cfg.AgentSlug
		if place, err = resolveWorkPlace(); err != nil {
			return err
		}
	}

	var responseBody []byte
	createdID := ""
	if len(attaches) > 0 || len(blobs) > 0 {
		responseBody, err = apiPostMultipartBody("/api/v1/tasks", payload, attaches, blobs)
	} else {
		var requestBody []byte
		requestBody, err = json.Marshal(payload)
		if err != nil {
			return err
		}
		responseBody, err = apiPostBody("/api/v1/tasks", requestBody)
	}
	if err != nil {
		return err
	}

	if len(participantUsers) > 0 || start {
		var response struct {
			Task struct {
				ID int `json:"id"`
			} `json:"task"`
		}
		if err := json.Unmarshal(responseBody, &response); err != nil {
			return err
		}
		if response.Task.ID == 0 {
			return fmt.Errorf("created task response did not include task.id")
		}
		createdID = strconv.Itoa(response.Task.ID)
		for _, userID := range participantUsers {
			participantBody, err := json.Marshal(map[string]string{"user_id": userID})
			if err != nil {
				return err
			}
			if _, err := apiPostBody("/api/v1/tasks/"+strconv.Itoa(response.Task.ID)+"/participants", participantBody); err != nil {
				return err
			}
		}
	}

	if start {
		startBody, err := startWork(createdID, place, force, false)
		if err != nil {
			fmt.Println(string(responseBody)) // the task exists; show it so its id isn't lost
			return fmt.Errorf("created task #%s but did not start it: %w", createdID, err)
		}
		responseBody = startBody
	}

	fmt.Println(string(responseBody))
	return nil
}

func taskParticipantsAdd(taskID string, args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("usage: missionbase-agent task participants add <task-id> --user ID|@mention OR --agent slug")
	}

	payload := map[string]string{}
	switch args[0] {
	case "--user":
		userID, err := resolveUserID(args[1])
		if err != nil {
			return err
		}
		payload["user_id"] = userID
	case "--agent":
		payload["agent_slug"] = args[1]
	case "--help", "-h":
		fmt.Println("usage: missionbase-agent task participants add <task-id> --user ID|@mention OR --agent slug")
		return nil
	default:
		return fmt.Errorf("unknown task participants add option %q", args[0])
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return apiPost("/api/v1/tasks/"+url.PathEscape(taskID)+"/participants", body)
}

func sidebar(args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Println("usage: missionbase-agent sidebar <pins|pin|unpin> --user ID|@mention [--type project_file --id ID]")
		return nil
	}

	switch args[0] {
	case "pins", "list":
		if len(args) == 2 && (args[1] == "--help" || args[1] == "-h") {
			fmt.Println("usage: missionbase-agent sidebar pins --user ID|@mention")
			return nil
		}
		userID, err := parseSidebarUserArg(args[1:])
		if err != nil {
			return err
		}
		query := url.Values{}
		query.Set("user_id", userID)
		return apiGet("/api/v1/sidebar_pins?" + query.Encode())
	case "pin":
		if len(args) == 2 && (args[1] == "--help" || args[1] == "-h") {
			fmt.Println("usage: missionbase-agent sidebar pin --user ID|@mention --type project_file --id ID")
			return nil
		}
		userID, typeValue, idValue, err := parseAgentSidebarItemArgs(args[1:])
		if err != nil {
			return err
		}
		body, err := json.Marshal(map[string]string{"user_id": userID, "type": typeValue, "id": idValue})
		if err != nil {
			return err
		}
		return apiPost("/api/v1/sidebar_pins", body)
	case "unpin":
		if len(args) == 2 && (args[1] == "--help" || args[1] == "-h") {
			fmt.Println("usage: missionbase-agent sidebar unpin --user ID|@mention --type project_file --id ID")
			return nil
		}
		userID, typeValue, idValue, err := parseAgentSidebarItemArgs(args[1:])
		if err != nil {
			return err
		}
		query := url.Values{}
		query.Set("user_id", userID)
		query.Set("type", typeValue)
		query.Set("id", idValue)
		return apiDelete("/api/v1/sidebar_pins?" + query.Encode())
	default:
		return fmt.Errorf("unknown sidebar command %q", args[0])
	}
}

func parseSidebarUserArg(args []string) (string, error) {
	if len(args) == 0 {
		return "", fmt.Errorf("usage: missionbase-agent sidebar pins --user ID|@mention")
	}
	userValue := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--user":
			if i+1 >= len(args) {
				return "", fmt.Errorf("--user requires a value")
			}
			userValue = args[i+1]
			i++
		case "--help", "-h":
			return "", fmt.Errorf("usage: missionbase-agent sidebar pins --user ID|@mention")
		default:
			return "", fmt.Errorf("unknown sidebar option %q", args[i])
		}
	}
	if userValue == "" {
		return "", fmt.Errorf("usage: missionbase-agent sidebar pins --user ID|@mention")
	}
	return resolveUserID(userValue)
}

func parseAgentSidebarItemArgs(args []string) (string, string, string, error) {
	userValue := ""
	typeValue := ""
	idValue := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--user":
			if i+1 >= len(args) {
				return "", "", "", fmt.Errorf("--user requires a value")
			}
			userValue = args[i+1]
			i++
		case "--type":
			if i+1 >= len(args) {
				return "", "", "", fmt.Errorf("--type requires a value")
			}
			typeValue = args[i+1]
			i++
		case "--id":
			if i+1 >= len(args) {
				return "", "", "", fmt.Errorf("--id requires a value")
			}
			idValue = args[i+1]
			i++
		case "--help", "-h":
			return "", "", "", fmt.Errorf("usage: missionbase-agent sidebar <pin|unpin> --user ID|@mention --type project_file --id ID")
		default:
			return "", "", "", fmt.Errorf("unknown sidebar option %q", args[i])
		}
	}
	if userValue == "" || typeValue == "" || idValue == "" {
		return "", "", "", fmt.Errorf("usage: missionbase-agent sidebar <pin|unpin> --user ID|@mention --type project_file --id ID")
	}
	userID, err := resolveUserID(userValue)
	if err != nil {
		return "", "", "", err
	}
	return userID, typeValue, idValue, nil
}

func resolveUserID(value string) (string, error) {
	if _, err := strconv.Atoi(value); err == nil {
		return value, nil
	}
	mention := strings.TrimPrefix(value, "@")
	if mention == value || mention == "" {
		return "", fmt.Errorf("--user requires a numeric user id or @mention")
	}
	body, err := apiGetBody("/api/v1/agent/members")
	if err != nil {
		return "", err
	}
	var response struct {
		Members []struct {
			UserID  int    `json:"user_id"`
			ID      int    `json:"id"`
			Name    string `json:"name"`
			Email   string `json:"email"`
			Mention string `json:"mention"`
			Handle  string `json:"handle"`
		} `json:"members"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return "", err
	}
	normalized := normalizeMention(mention)
	var matches []string
	for _, member := range response.Members {
		id := member.UserID
		if id == 0 {
			id = member.ID
		}
		if id == 0 {
			continue
		}
		candidates := []string{member.Mention, member.Handle, member.Name, strings.Split(member.Email, "@")[0]}
		for _, candidate := range candidates {
			if normalizeMention(strings.TrimPrefix(candidate, "@")) == normalized {
				matches = append(matches, strconv.Itoa(id))
				break
			}
		}
	}
	if len(matches) == 0 {
		return "", fmt.Errorf("no member found for %s", value)
	}
	if len(matches) > 1 {
		return "", fmt.Errorf("multiple members match %s; use a numeric user id", value)
	}
	return matches[0], nil
}

func normalizeMention(value string) string {
	value = strings.ToLower(value)
	var b strings.Builder
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func useAgent(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: missionbase-agent use <agent-slug> [--base-url URL]")
	}
	cfg := config.Config{AgentSlug: args[0]}
	for i := 1; i < len(args); i++ {
		if args[i] == "--base-url" && i+1 < len(args) {
			cfg.BaseURL = args[i+1]
			i++
		} else {
			return fmt.Errorf("unknown use option %q", args[i])
		}
	}
	path, err := config.SaveLocalAgentConfig(cfg)
	if err != nil {
		return err
	}
	fmt.Printf("Saved directory agent config to %s\n", path)
	return nil
}

func apiPost(path string, requestBody []byte) error {
	body, err := apiPostBody(path, requestBody)
	if err != nil {
		return err
	}
	fmt.Println(string(body))
	return nil
}

func apiPostJSON(path string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return apiPost(path, body)
}

func apiPatchJSON(path string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return apiPatch(path, body)
}

func apiPostAllowNoAgent(path string, requestBody []byte) error {
	body, err := apiPostBodyAllowNoAgent(path, requestBody)
	if err != nil {
		return err
	}
	fmt.Println(string(body))
	return nil
}

func apiPostMultipart(path string, fields map[string]string, attaches []string, blobs []string) error {
	body, err := apiPostMultipartBody(path, fields, attaches, blobs)
	if err != nil {
		return err
	}
	fmt.Println(string(body))
	return nil
}

func apiPostArtifactMultipart(path string, fields map[string]string, filePath string, useStdin bool) error {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			return err
		}
	}

	filename := strings.TrimSpace(fields["title"])
	if filename == "" {
		filename = "missionbase-artifact"
	}
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, escapeQuotes("file"), escapeQuotes(filename)))
	header.Set("Content-Type", "text/html; charset=utf-8")
	part, err := writer.CreatePart(header)
	if err != nil {
		return err
	}
	if useStdin {
		data, err := io.ReadAll(io.LimitReader(os.Stdin, 100*1024*1024+1))
		if err != nil {
			return err
		}
		if len(data) > 100*1024*1024 {
			return fmt.Errorf("artifact stdin is too large (max 100 MB)")
		}
		if _, err := part.Write(data); err != nil {
			return err
		}
	} else {
		file, err := os.Open(filePath)
		if err != nil {
			return fmt.Errorf("open artifact file %q: %w", filePath, err)
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil {
			return fmt.Errorf("stat artifact file %q: %w", filePath, err)
		}
		if info.IsDir() {
			return fmt.Errorf("artifact file %q is a directory", filePath)
		}
		if info.Size() > 100*1024*1024 {
			return fmt.Errorf("artifact file %q is too large (max 100 MB)", filePath)
		}
		if _, err := io.Copy(part, file); err != nil {
			return err
		}
	}
	if err := writer.Close(); err != nil {
		return err
	}
	body, err := apiPostBodyWithContentType(path, buf.Bytes(), writer.FormDataContentType())
	if err != nil {
		return err
	}
	fmt.Println(string(body))
	return nil
}

func apiPostSingleFileMultipart(path string, fields map[string]string, fieldName, filePath string) error {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			return err
		}
	}
	if err := addMultipartFile(writer, fieldName, filePath); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	body, err := apiPostBodyWithContentType(path, buf.Bytes(), writer.FormDataContentType())
	if err != nil {
		return err
	}
	fmt.Println(string(body))
	return nil
}

func addMultipartFile(writer *multipart.Writer, fieldName, path string) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open file %q: %w", path, err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("stat file %q: %w", path, err)
	}
	if info.IsDir() {
		return fmt.Errorf("file %q is a directory", path)
	}
	if info.Size() > 100*1024*1024 {
		return fmt.Errorf("file %q is too large (max 100 MB)", path)
	}
	peek := make([]byte, 512)
	n, err := file.Read(peek)
	if err != nil && err != io.EOF {
		return fmt.Errorf("read file %q: %w", path, err)
	}
	contentType := http.DetectContentType(peek[:n])
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, escapeQuotes(fieldName), escapeQuotes(filepath.Base(path))))
	header.Set("Content-Type", contentType)
	part, err := writer.CreatePart(header)
	if err != nil {
		return err
	}
	_, err = io.Copy(part, file)
	return err
}

// apiProfileImageMultipartAllowNoAgent sends fields plus a validated
// profile_image file. It sends the agent header when one is configured, so an
// agent can change its own image, but does not require it.
func apiProfileImageMultipartAllowNoAgent(method, path string, fields map[string]string, imagePath string) error {
	return apiImageMultipart(method, path, fields, "profile_image", imagePath, false)
}

// apiImageMultipart sends fields plus a validated image file as the field
// named. With requireAgent, it refuses to run without an agent slug, as the
// JSON commands do.
func apiImageMultipart(method, path string, fields map[string]string, field, imagePath string, requireAgent bool) error {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			return err
		}
	}
	if err := addMultipartImage(writer, field, imagePath); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	cfg, err := config.LoadAgent()
	if err != nil {
		return err
	}
	if requireAgent && cfg.AgentSlug == "" {
		return fmt.Errorf("agent slug is not set; run `missionbase-agent use <slug>` in this directory or set MISSIONBASE_AGENT_SLUG")
	}
	client := httpclient.New(cfg)
	var body []byte
	if method == http.MethodPost {
		body, err = client.PostWithContentType(path, buf.Bytes(), writer.FormDataContentType())
	} else {
		body, err = client.PatchWithContentType(path, buf.Bytes(), writer.FormDataContentType())
	}
	if err != nil {
		return err
	}
	fmt.Println(string(body))
	return nil
}

func addMultipartImage(writer *multipart.Writer, field, path string) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open image %q: %w", path, err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("stat image %q: %w", path, err)
	}
	if info.IsDir() {
		return fmt.Errorf("image %q is a directory", path)
	}
	if info.Size() > 5*1024*1024 {
		return fmt.Errorf("image %q is too large (max 5 MB)", path)
	}
	peek := make([]byte, 512)
	n, err := file.Read(peek)
	if err != nil && err != io.EOF {
		return fmt.Errorf("read image %q: %w", path, err)
	}
	contentType := http.DetectContentType(peek[:n])
	switch contentType {
	case "image/png", "image/jpeg", "image/webp":
	default:
		return fmt.Errorf("unsupported %s type %q for %q (allowed: PNG, JPEG, WEBP)", strings.ReplaceAll(field, "_", " "), contentType, path)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, field, escapeQuotes(filepath.Base(path))))
	header.Set("Content-Type", contentType)
	part, err := writer.CreatePart(header)
	if err != nil {
		return err
	}
	_, err = io.Copy(part, file)
	return err
}

func apiPostMultipartBody(path string, fields map[string]string, attaches []string, blobs []string) ([]byte, error) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			return nil, err
		}
	}
	for _, blob := range blobs {
		if strings.TrimSpace(blob) == "" {
			return nil, fmt.Errorf("--attach-blob requires a non-empty signed_id or sgid")
		}
		if err := writer.WriteField("attachment_blobs[]", blob); err != nil {
			return nil, err
		}
	}
	for _, path := range attaches {
		if err := addMultipartAttachment(writer, path); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return apiPostBodyWithContentType(path, buf.Bytes(), writer.FormDataContentType())
}

func addMultipartAttachment(writer *multipart.Writer, path string) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open attachment %q: %w", path, err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("stat attachment %q: %w", path, err)
	}
	if info.IsDir() {
		return fmt.Errorf("attachment %q is a directory", path)
	}
	if info.Size() > 5*1024*1024 {
		return fmt.Errorf("attachment %q is too large (max 5 MB)", path)
	}
	peek := make([]byte, 512)
	n, err := file.Read(peek)
	if err != nil && err != io.EOF {
		return fmt.Errorf("read attachment %q: %w", path, err)
	}
	contentType := detectAttachmentContentType(peek[:n])
	if !allowedAttachmentContentType(contentType) {
		return fmt.Errorf("unsupported attachment type %q for %q (allowed: PNG, JPEG, GIF, WEBP, HEIC/HEIF)", contentType, path)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="attachments[]"; filename="%s"`, escapeQuotes(filepath.Base(path))))
	header.Set("Content-Type", contentType)
	part, err := writer.CreatePart(header)
	if err != nil {
		return err
	}
	_, err = io.Copy(part, file)
	return err
}

func detectAttachmentContentType(peek []byte) string {
	if contentType := detectHEIFContentType(peek); contentType != "" {
		return contentType
	}
	return http.DetectContentType(peek)
}

func detectHEIFContentType(peek []byte) string {
	if len(peek) < 12 || !bytes.Equal(peek[4:8], []byte("ftyp")) {
		return ""
	}
	brand := string(peek[8:12])
	switch brand {
	case "heic", "heix", "hevc", "hevx":
		return "image/heic"
	case "mif1", "msf1":
		return "image/heif"
	default:
		return ""
	}
}

func allowedAttachmentContentType(contentType string) bool {
	switch contentType {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "image/heic", "image/heif":
		return true
	default:
		return false
	}
}

func escapeQuotes(value string) string {
	return strings.ReplaceAll(value, `"`, `\\"`)
}

func apiPatch(path string, requestBody []byte) error {
	body, err := apiPatchBody(path, requestBody)
	if err != nil {
		return err
	}
	fmt.Println(string(body))
	return nil
}

func apiPatchAllowNoAgent(path string, requestBody []byte) error {
	body, err := apiPatchBodyAllowNoAgent(path, requestBody)
	if err != nil {
		return err
	}
	fmt.Println(string(body))
	return nil
}

func apiDelete(path string) error {
	body, err := apiDeleteBody(path)
	if err != nil {
		return err
	}
	fmt.Println(string(body))
	return nil
}

func apiDeleteAllowNoAgent(path string) error {
	body, err := apiDeleteBodyAllowNoAgent(path)
	if err != nil {
		return err
	}
	fmt.Println(string(body))
	return nil
}

func apiGet(path string) error {
	body, err := apiGetBody(path)
	if err != nil {
		return err
	}
	fmt.Println(string(body))
	return nil
}

func apiGetAllowNoAgent(path string) error {
	body, err := apiGetBodyAllowNoAgent(path)
	if err != nil {
		return err
	}
	fmt.Println(string(body))
	return nil
}

func apiPostBody(path string, requestBody []byte) ([]byte, error) {
	return apiPostBodyWithContentType(path, requestBody, "application/json")
}

func apiPostBodyAllowNoAgent(path string, requestBody []byte) ([]byte, error) {
	cfg, err := config.LoadAgent()
	if err != nil {
		return nil, err
	}
	client := httpclient.New(cfg)
	return client.Post(path, requestBody)
}

func apiPostBodyWithContentType(path string, requestBody []byte, contentType string) ([]byte, error) {
	cfg, err := config.LoadAgent()
	if err != nil {
		return nil, err
	}
	if cfg.AgentSlug == "" {
		return nil, fmt.Errorf("agent slug is not set; run `missionbase-agent use <slug>` in this directory or set MISSIONBASE_AGENT_SLUG")
	}
	client := httpclient.New(cfg)
	return client.PostWithContentType(path, requestBody, contentType)
}

func apiPatchBody(path string, requestBody []byte) ([]byte, error) {
	cfg, err := config.LoadAgent()
	if err != nil {
		return nil, err
	}
	if cfg.AgentSlug == "" {
		return nil, fmt.Errorf("agent slug is not set; run `missionbase-agent use <slug>` in this directory or set MISSIONBASE_AGENT_SLUG")
	}
	client := httpclient.New(cfg)
	return client.Patch(path, requestBody)
}

func apiPatchBodyAllowNoAgent(path string, requestBody []byte) ([]byte, error) {
	cfg, err := config.LoadAgent()
	if err != nil {
		return nil, err
	}
	client := httpclient.New(cfg)
	return client.Patch(path, requestBody)
}

func apiDeleteBody(path string) ([]byte, error) {
	cfg, err := config.LoadAgent()
	if err != nil {
		return nil, err
	}
	if cfg.AgentSlug == "" {
		return nil, fmt.Errorf("agent slug is not set; run `missionbase-agent use <slug>` in this directory or set MISSIONBASE_AGENT_SLUG")
	}
	client := httpclient.New(cfg)
	return client.Delete(path)
}

func apiDeleteBodyAllowNoAgent(path string) ([]byte, error) {
	cfg, err := config.LoadAgent()
	if err != nil {
		return nil, err
	}
	client := httpclient.New(cfg)
	return client.Delete(path)
}

func apiGetBody(path string) ([]byte, error) {
	cfg, err := config.LoadAgent()
	if err != nil {
		return nil, err
	}
	if cfg.AgentSlug == "" {
		return nil, fmt.Errorf("agent slug is not set; run `missionbase-agent use <slug>` in this directory or set MISSIONBASE_AGENT_SLUG")
	}
	client := httpclient.New(cfg)
	return client.Get(path)
}

func apiGetBodyAllowNoAgent(path string) ([]byte, error) {
	cfg, err := config.LoadAgent()
	if err != nil {
		return nil, err
	}
	client := httpclient.New(cfg)
	return client.Get(path)
}

func withQuery(path string, values url.Values) string {
	if encoded := values.Encode(); encoded != "" {
		return path + "?" + encoded
	}
	return path
}

func printHelp() {
	fmt.Println(`Missionbase Agent CLI

Agent-acting Missionbase command-line client.

Usage:
  missionbase-agent <command> [args]

Commands:
  --skill                             Print the manual for agents: how to track work in Missionbase
                                      (statuses, planning through Questions, review, chat). Read it first
  auth status                         Show auth status
  auth set-token <token> [--base-url URL] [--agent slug]
                                      Save your API key
  connect TOKEN [--base-url URL] [--name NAME]
                                      Enroll this personal computer for live Pi sessions
  use <agent-slug> [--base-url URL]   Set the agent for this directory
  pi agents [--json]                  List agents available for local Pi sessions
  pi --agent SLUG [-- PI_ARGS...]     Launch local Pi as a Missionbase agent
  me                                  Show the current agent
  work [--next|--next-task]           Show the next actionable assigned task
                                      With --next, return only the next assigned task
  scratchpad show --user USER         Show a person's scratchpad
  scratchpad edit --user USER --body-file PATH
                                      Update a person's scratchpad from a file
  notes daily show [DATE|today]       Print your owner's daily note (today in their time zone by default)
  notes daily list [--before DATE] [--limit N]
                                      List the days with notes, newest first
  notes daily append [DATE|today] --body-file PATH
                                      Add text to the end of the day's note
  notes daily edit [DATE|today] --body-file PATH
                                      Replace the day's note; show it first
                                      --user ID|@mention must name your owner (the default)
  listen [--timeout N] [--offset ID] [--once]
                                      Long-poll for agent updates
  dm list [--limit N]                 List agent direct messages
  dm show <chat-id>                   Show an agent DM chat; saves its messages' files and adds
                                      each one's local_path
  dm send --to <handle> --body-file PATH
                                      Start/send a DM to a user or agent. For Leads and Prime:
                                      a Builder (Claude, Gemini, Codex) can't send or receive DMs;
                                      it posts on its task and tags the Lead
  dm send --chat <chat-id> --body-file PATH
                                      Reply in an existing DM chat
      --hold                          The message says the answer is on its way ("Let me check
                                      with Prime."): voice mode reads it and keeps waiting for
                                      the answer instead of listening again; no push
  wake add (--at TIME | --in DURATION | --every REPEAT) [--task ID] [--agent SLUG] [--name NAME]
      [--quiet TEXT] [--background [--cli agy|claude] [--model M] [--effort E] [--cwd DIR]
      [--permission-mode MODE] [--arg ARG ...]] [--json] NOTE
                                      Wake an agent (default: yourself) later with NOTE as its turn:
                                      once, or on a repeat like "weekdays 08:30" or
                                      "Mon..Fri 08..16:00". On a task the reply posts there, else in
                                      the agent's DM chat. --background: a fresh headless session per
                                      run, reply only kept. --quiet: replies starting TEXT aren't posted
  wake ls [--all] [--agent SLUG] [--json]
                                      List upcoming wakes, next first
  wake show <id> [--json]             Show a wake and its last result
  wake cancel <id> [--json]           Cancel a wake
  sessions create --provider claude|gemini|codex [--project ID] [--folder PATH] [--machine NAME]
      [--model M] [--effort E] [--title TEXT] [--body-file PATH] [--json]
                                      Start a session for your owner (a fresh Claude, Gemini or Codex
                                      conversation that missionbase-runner runs in the project's folder)
                                      and print its chat's link. --project defaults to this folder's;
                                      --folder is needed when the project has more than one on the
                                      machine; --body-file is the kickoff, its first turn
  sessions ls [--json]                List your owner's open sessions
  agent create --name NAME --slug SLUG [--title TITLE|--role-title TITLE] [--description TEXT] [--role builder|none] [--image PATH]
                                      Create an agent you own. --role builder: it runs one task or
                                      session at a time (Claude, Gemini, Codex), so nobody DMs it
                                      With --image, also set its profile image (PNG, JPEG, WEBP; max 5 MB)
  agent archive <agent-id-or-slug> --yes
                                      Archive/deactivate an agent safely
  agent restore <agent-id-or-slug> --yes
                                      Restore/reactivate an archived agent
  agent image set <agent-id-or-slug> --file PATH
                                      Set an agent profile image (PNG, JPEG, WEBP; max 5 MB)
                                      The server resizes it to fit 500x500 and stores it as JPEG
  agent image clear <agent-id-or-slug> --yes
                                      Remove an agent profile image
  agent instructions show <agent-id-or-slug>
                                      Show the active managed instruction version
  agent instructions publish <agent-id-or-slug> --body-file PATH [--title TITLE]
                                      Publish and activate a managed instruction version
  agent instructions activate <agent-id-or-slug> <version-id>
                                      Activate an existing managed instruction version
  document show <document-id> [--format markdown|html|plain-text]
                                      Print a document body (default: markdown)
  document fetch <document-id> [--format markdown|html|plain-text]
                                      Compatibility alias for document show
  document message <document-id> --body-file PATH [--attach PATH]
                                      Post a Markdown-capable message to a document discussion
  document create --project PROJECT_ID --title TITLE --body-file PATH [--folder FOLDER_ID|--root]
                                      Create a project document from a Markdown/plain-text file
  document edit <document-id> [--title TITLE] --body-file PATH
                                      Edit a document by creating a new version from a file
  tasks                               Show assigned tasks
  tasks --user ID|@handle [--due today|upcoming|overdue|none|all]
      [--project ID] [--status-category open|done|canceled] [--include-closed]
      [--page N] [--per-page N] [--json]
                                      Show open tasks assigned to a target user
  tasks today|upcoming|overdue --user ID|@handle
                                      Convenience due-date task listings
  task show <task-id>                  Show full task working context as JSON (questions.items lists its questions)
  task create --title TITLE [--project ID | --cwd DIR] [--parent TASK-ID] [--status KEY] [--deadline YYYY-MM-DD]
      [--start-on YYYY-MM-DD] [--recurring daily|weekdays|weekly|bi_weekly|monthly] [--assign-agent slug | --assign-user ID|@mention]
      [--body-file PATH] [--participant-user ID|@mention] [--attach PATH] [--attach-blob SIGNED_ID_OR_SGID]
      [--start [--force]] [--json]
                                      Create a task and print the created task JSON. The project resolves
                                      like tasks ls (--project, then .missionbase/project.json from --cwd or
                                      here, then the machine default; exit 5 when none). --status sets the
                                      starting status (default todo; any key in the project's flow, see
                                      task status). --start assigns it to you and starts work on
                                      it like task start (in this run, or on this machine), which moves
                                      Backlog or To Do to Planning (--status in_progress builds
                                      already-agreed work), and prints the task start --json response;
                                      exit 3 if it's running elsewhere. --recurring makes completing the task create
                                      the next one; a deadline is optional (the next one's moves by the
                                      interval). --start-on creates it in Backlog until that day: at
                                      05:00 the owner's time it moves to To Do (not with --start)
  task update <task-id> [--title TITLE] [--body-file PATH] [--deadline YYYY-MM-DD | --no-deadline]
      [--start-on YYYY-MM-DD | --no-start-on] [--recurring not|daily|weekdays|weekly|bi_weekly|monthly]
                                      Update task title, description, deadline, start date or recurrence
                                      and print the updated task JSON. --recurring not stops it
                                      recurring. --start-on is for Backlog tasks (task status <id>
                                      backlog first): that day at 05:00 the owner's time it moves to
                                      To Do; --no-start-on clears it
  task assign <task-id> --user ID|@mention
                                      Assign an existing task to a user
  task assign <task-id> --agent slug  Assign an existing task to an agent
  task unassign <task-id> --user ID|@mention
                                      Remove a user assignment from a task
  task unassign <task-id> --agent slug
                                      Remove an agent assignment from a task
  task unassign <task-id> --self      Remove the current agent from a task
  task message <task-id> --body-file PATH [--steer | --queue]
      [--attach PATH] [--attach-blob SIGNED_ID_OR_SGID]
                                      Post a Markdown-capable message to a task discussion. On a task another
                                      agent runs and is busy on (mid-turn, or waiting on a background job) it's
                                      refused (exit 4) unless you pick: --steer stops its turn and your message
                                      is its next turn (now, if it's waiting on a job); --queue gives it your
                                      message once it's done
  task status <task-id> <status>      Set status by key: triage, backlog, todo, blocked, planning, in_progress,
                                      review, ready_to_deploy, deployed, done, not_doing. The project's flow
                                      decides which are allowed (simple: backlog, todo, planning, in_progress,
                                      done, not_doing; software: all); projects task-statuses <project-id> lists them.
  task block <task-id> [--by TASK-ID ...] [--note TEXT]
                                      Block a task (software flow) on other tasks, a note, or both. It goes back
                                      to where it was once every task it waits on is done, deployed or not_doing.
                                      On a blocked task it adds tasks and replaces the note (--note "" clears it)
  task unblock <task-id>              Move a blocked task back now: where it was, or todo if it hadn't started
  task move <task-id> --project PROJECT_ID
                                      Move a task to another accessible project
  task messages <task-id> [--limit N] Show task discussion messages
                                      (for a task you run outside missionbase-runner, marks the owner's
                                      waiting messages delivered)
  task comments <task-id> [--limit N] Legacy alias for task messages
  task participants list <task-id>    List task participants
  task participants add <task-id> --user ID|@mention
                                      Add a user participant to a task
  task participants add <task-id> --agent slug
                                      Add an agent participant to a task
  task show through task participants, projects create and projects update always print the server's JSON (task
  create: {"task": {...}}, read .task.id); they accept --json and print the same thing either way.

Agent work (text output by default; --json for scripts):
  task start <task-id> [--force] [--json]
                                      Start work on a task assigned to you: records where it runs: the run
                                      and machine missionbase-runner set ($MISSIONBASE_RUNNER_RUN,
                                      $MISSIONBASE_RUNNER_MACHINE), else this machine by host name. It never
                                      changes who a task is assigned to: one that isn't yours is refused
  task stop <task-id> [--reason done|manual|reopened|reassigned] [--json]
                                      Stop your running work (default reason: manual); stays assigned
  task attention <task-id> "reason" [--json]
  task attention <task-id> --body-file PATH [--json]
                                      Ask the owner the reason as one question (status unchanged;
                                      the task needs you until it's answered)
  task attention clear <task-id> [--json]
                                      Dismiss the task's open questions (status unchanged)
  task ask <task-id> "question" [--context TEXT] [--option TEXT]... [--json]
  task ask <task-id> --file PATH [--json]
                                      Ask the owner 1-5 questions (status unchanged; needs_you while open).
                                      --option is repeatable (max 4). --file is a JSON array:
                                      [{"body": "...", "context": "...", "options": ["..."]}]
  task questions <task-id> [--status open|answered|dismissed[,...]] [--json]
                                      List the task's questions with their answers and threads
  task questions <task-id> --wait [--timeout DURATION] [--json]
                                      Poll every 20s until something happens for you: a question is answered,
                                      resolved or dismissed, or the owner replies in a question's thread;
                                      then print those questions with their threads
                                      (exit 6 on timeout; DURATION like 90s, 10m, 1h or seconds).
                                      For work outside missionbase-runner: in a runner session the owner's
                                      replies arrive as turns, and reading them here takes them from it
  task answer <task-id> <question-id> "answer" [--option N] [--source TEXT] [--json]
  task answer <task-id> --file PATH [--source TEXT] [--json]
                                      Record answers the owner gave elsewhere, in their words
                                      (--source default "in chat"; shown as "recorded by" you).
                                      --file is a JSON array: [{"id": 12, "answer": "...", "option": 1}]
  task dismiss <task-id> <question-id>... [--reason TEXT] [--json]
                                      Dismiss questions that no longer need an answer
  task question reply <task-id> <question-id> (--body-file PATH | --body TEXT) [--option TEXT]... [--reopen] [--json]
                                      Reply in a question's thread (each question is a thread; the owner's
                                      replies there reach you as turns or with task questions). --option (repeatable,
                                      1-4, each up to 500 characters) makes it a follow-up: the options
                                      replace the question's. A resolved thread stays closed: post news with
                                      task post-update. --reopen posts in a resolved thread anyway and
                                      reopens it (the owner's message crossed with the resolve, or the
                                      decision can't stand or was recorded wrongly)
  task question resolve <task-id> <question-id> --decision TEXT [--json]
                                      Resolve a question's thread with what the conversation decided
                                      (recorded as its answer, "in the thread")
  task post-update <task-id> TITLE [--body-file PATH | --body TEXT] [--json]
                                      Post news (deployed, blocked, done) as a new update thread, not in a
                                      resolved question's thread. The body is its first message (default:
                                      the title). It starts resolved; the owner's replies in it reach
                                      you like any thread reply and you answer with task question reply
  task next [--cwd DIR | --project ID] [--json]
                                      Next To Do task (the queue to plan) here that is free or yours and
                                      not running; task start moves it to Planning
  tasks ls [--all] [--status open|done|canceled|all|STATUS[,STATUS]] [--needs-you] [--cwd DIR | --project ID] [--json]
                                      List this project's tasks (open by default), or every project with --all;
                                      --needs-you keeps tasks with open questions or a permission prompt
  tasks changes [--since CURSOR] [--project ID[,ID]] [--json]
                                      Tasks changed since a cursor, plus deletions and the next cursor
  project [show] [--cwd DIR | --project ID] [--json]
                                      Show which project "here" resolves to
  project link <project-id> [--cwd DIR] [--force] [--json]
                                      Link this repo to a project: write .missionbase/project.json at the git
                                      root (or the folder outside git) with project_id and project_name from
                                      the server. Refuses to replace a link to a different
                                      project unless --force. Doesn't commit
  project unlink [--cwd DIR] [--json] Remove that link (other keys in the file are kept)
  project default [ID | --clear]      Show, set or clear this machine's default project
  project watch [--cwd DIR | --project ID] [--json]
                                      Show who watches the project: its orchestrator, the agent the owner's
                                      messages go to when nobody runs a task. An agent run by missionbase-runner
                                      watches the projects in its "watch" config
  Project resolution: --project, then the nearest .missionbase/project.json (project_id)
  from --cwd or the current folder, then the machine default. Exit codes: 3 = HTTP 409
  conflict, 5 = no project resolved, 6 = task questions --wait timed out, 1 = any other
  error.

  discussion show <discussion-id> [--limit N]
                                      Show a discussion by canonical discussion id
  discussion message <discussion-id> --body-file PATH
      [--attach PATH] [--attach-blob SIGNED_ID_OR_SGID]
                                      Post a Markdown-capable reply by canonical discussion id
  conversation show/message           Deprecated aliases for discussion show/message
  workspace get --chat-id CHAT_ID     Get the chat workspace as Markdown JSON
  workspace create --chat-id CHAT_ID [--title TITLE]
      [--file PATH|--markdown TEXT]   Create/open a temporary chat workspace
  workspace update --chat-id CHAT_ID [--title TITLE]
      [--file PATH|--markdown TEXT]   Replace workspace content from Markdown or stdin
  members [--project ID] [--json]     List group members and mention handles
  activity [--date YYYY-MM-DD|today] [--project ID] [--cursor ID] [--limit N] [--json]
                                      What happened in your projects on a day, oldest first
                                      (today in your owner's time zone by default)
  activity project <id>               Query recent activity events with filters; concise text by default, --json for raw output
  projects activity <project-id>      Query recent activity events for an accessible project
  projects create --name NAME [--description-file PATH] [--kind KIND] [--status STATUS]
      [--icon PATH] [--icon-symbol NAME] [--icon-color COLOR]
                                      Create a project; --icon uploads its icon (its app's icon.png)
  projects update <project-id> [--name NAME] [--description-file PATH]
      [--kind project|ongoing] [--status STATUS] [--flow simple|software]
      [--icon PATH | --remove-icon] [--icon-symbol NAME] [--icon-color COLOR] [--json]
                                      Rename a project, replace its description, or change its kind,
                                      status, flow or icon (alias: projects edit); only the flags given change.
                                      --flow simple (the default) or software (adds review,
                                      ready_to_deploy, deployed) sets the task statuses it uses
  projects tasks <project-id>         Show open-category tasks in an accessible project by default
      [--status STATUS[,STATUS]] [--status-category open|done|canceled]
      [--page N] [--per-page N]
  projects notes show [project-id]    Print the project's notes (Markdown) and their latest version
  projects notes edit [project-id] --body-file PATH [--base-version VERSION_ID]
                                      Replace the notes; --base-version keeps entries appended since
  projects notes append [project-id] --body-file PATH [--date YYYY-MM-DD]
                                      Add a dated entry under ## Log without rewriting the page
  projects notes history [project-id] [--limit N] [--before VERSION_ID]
                                      List the notes' versions (who, what, +/- lines)
                                      Without an id: --project, .missionbase/project.json, the default
  projects discussions <project-id>   List standalone project discussions (not task conversations)
      [--page N] [--per-page N]
  projects discussions create <project-id> --title TITLE --body-file PATH
                                      Create a standalone Markdown-capable project discussion
  projects files <project-id>         List/search files and documents in an accessible project
      [--query QUERY] [--filter all|docs|files] [--sort newest|name|type] [--page N] [--per-page N]
      [--folder-id FOLDER_ID|--folder FOLDER_ID|--root] [--recursive]
  projects files show <project-id> <file-id>
                                      Show file/document metadata and preview fields
  projects files upload <project-id> --file PATH [--title TITLE] [--description TEXT] [--folder FOLDER_ID|--root] [--task ID|--no-task]
                                      Upload a file to Docs & Files (auto-links to current task run)
  projects files create-artifact <project-id> (--file PATH|--stdin) --title TITLE [--description TEXT] [--folder FOLDER_ID|--root] [--task ID|--no-task]
                                      Create sandboxed interactive HTML with persisted JSON state
  projects files mkdir <project-id> --title TITLE [--folder FOLDER_ID|--root]
                                      Create a Docs & Files folder
  projects files mv <project-id> <file-id> (--folder FOLDER_ID|--root)
                                      Move a file, document, or folder
  projects files update <project-id> <file-id> [--title TITLE] [--description TEXT]
      [--folder FOLDER_ID|--root] [--task ID|--no-task]
                                      Update uploaded file metadata, placement, or linked task
  projects files message <project-id> <file-id> --body-file PATH [--attach PATH]
                                      Post a Markdown-capable message to a file/document discussion
  projects files versions <project-id> <file-id>
                                      List uploaded file versions
  projects files upload-version <project-id> <file-id> --file PATH
                                      Upload a new version of an uploaded file
  projects files download <project-id> <file-id> --output PATH [--version VERSION_ID]
                                      Download an uploaded file
  sidebar pins --user ID|@mention
                                      List pinned sidebar pages for a user
  sidebar pin --user ID|@mention --type project_file --id ID
                                      Pin a supported page to a user's sidebar
  sidebar unpin --user ID|@mention --type project_file --id ID
                                      Unpin a supported page from a user's sidebar
  projects task-statuses <project-id>
                                      List the task statuses the project's flow uses (key, name, category,
                                      color, position) as JSON
                                      Fields: id, key, name, category, position, color,
                                      default_open, primary_done, primary_canceled, archived
  projects statuses <project-id>      Alias for projects task-statuses
  draft create --kind email|sms (--chat ID | --task ID) --from ACCOUNT --to RECIPIENT
      [--cc CC] [--bcc BCC] [--subject SUBJECT] --body-file PATH [--attach PATH ...] [--json]
                                      Create an interactive Email or SMS draft card in a chat or task
  draft update <id> [--from ACCOUNT] [--to RECIPIENT] [--cc CC] [--bcc BCC]
      [--subject SUBJECT] [--body-file PATH] [--attach PATH ...] [--clear-attachments] [--json]
                                      Revise a draft card in place (increments version; resets approved -> draft)
  draft show <id> [--json]            Show a draft card's current fields (including owner edits) and attachment URLs
  draft mark-sent <id> [--json]       Mark an approved draft card as sent after delivering via Gmail/Quo
  get /api/path                       GET an API path and print JSON
  update [--check] [--force]          Update this CLI from GitHub Releases
  version                             Show CLI version

Artifacts:
  Missionbase artifacts are sandboxed interactive HTML files. Their JavaScript runs outside the main Missionbase app origin
  and cannot access app DOM, local storage, auth tokens, or normal Missionbase APIs. Use loadState()/saveState(data) or
  window.MissionbaseArtifact.loadState()/saveState(data) for one shared persisted JSON state blob. Static .html uploads remain static previews.

Markdown:
  DM bodies, task/discussion/document/file message bodies, project discussion bodies, and document bodies are Markdown-capable
  by default. Missionbase renders headings, emphasis, links, lists, blockquotes, and fenced code blocks as
  sanitized rich text while preserving ordinary plain-text messages. Accidental escaped newline sequences
  (\\n, \\r, \\r\\n) are normalized to real line breaks outside quoted/backticked code contexts.

  Agent-authored posting bodies are read from --body-file PATH only. Stdin body input is intentionally
  unsupported so Markdown, backticks, and shell-sensitive content are never passed through fragile shell
  quoting or piped interactive flows.

Directory config:
  missionbase-agent searches the current directory and parents for
  .missionbase-agent.json. This lets each project/worktree use a different
  agent while sharing your API key in ~/.config/missionbase-agent/credentials.

Default base URL: https://dash.missionbase.app`)
}
