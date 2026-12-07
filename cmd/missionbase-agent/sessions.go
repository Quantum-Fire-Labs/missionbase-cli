package main

// Sessions (Missionbase #791, #810): a fresh conversation with Claude, Gemini
// or Codex that missionbase-runner runs on one of the owner's machines, in a
// project's folder, with its own chat. An agent starts one for its owner and
// hands them the chat's link. See README "Sessions".

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

const sessionsPath = "/api/v1/sessions"

const sessionsUsage = `usage: missionbase-agent sessions <create|ls> [options]

  create --provider claude|gemini|codex [--project ID] [--folder PATH] [--machine NAME]
         [--model M] [--effort E] [--title TEXT] [--body-file PATH] [--json]
      Start a session for your owner and print its chat's link.
        --project    The project (default: the one this folder is linked to).
        --folder     The project's folder on the machine. Needed when it has more than one there.
        --machine    The machine's name or id (default: the first that runs the provider
                     and has the project's folder).
        --model, --effort
                     Default: your owner's saved ones for the provider, then the machine's.
        --title      The chat's name (default: "Project · Provider").
        --body-file  The kickoff: the session's first turn. It shows in the chat as your
                     owner's first message, written by you.
  ls [--json]        Your owner's open sessions, on every machine.`

var sessionProviders = []string{"claude", "gemini", "codex"}

type agentSession struct {
	ID     int64  `json:"id"`
	ChatID int64  `json:"chat_id"`
	Title  string `json:"title"`
	URL    string `json:"url"`
	Model  string `json:"model"`
	Effort string `json:"effort"`
	Folder string `json:"folder"`
	Agent  struct {
		Name string `json:"name"`
	} `json:"agent"`
	Machine struct {
		Name string `json:"name"`
	} `json:"machine"`
}

func sessionsCommand(args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		fmt.Println(sessionsUsage)
		return nil
	}
	switch args[0] {
	case "create":
		return sessionsCreate(args[1:])
	case "ls", "list":
		return sessionsList(args[1:])
	default:
		return fmt.Errorf("unknown sessions command %q\n%s", args[0], sessionsUsage)
	}
}

func sessionsCreate(args []string) error {
	payload := map[string]any{}
	project, bodyFile, jsonOut := "", "", false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--provider", "--project", "--folder", "--machine", "--model", "--effort", "--title", "--body-file":
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" {
				return fmt.Errorf("%s requires a value\n%s", arg, sessionsUsage)
			}
			value := strings.TrimSpace(args[i+1])
			i++
			switch arg {
			case "--project":
				project = value
			case "--body-file":
				bodyFile = value
			default:
				payload[strings.TrimPrefix(arg, "--")] = value
			}
		case "--body", "--message", "--body-stdin":
			return fmt.Errorf("%s is not supported; use --body-file PATH", arg)
		case "--json":
			jsonOut = true
		case "--help", "-h":
			fmt.Println(sessionsUsage)
			return nil
		default:
			return fmt.Errorf("unknown sessions create option %q\n%s", arg, sessionsUsage)
		}
	}

	provider, _ := payload["provider"].(string)
	provider = strings.ToLower(provider)
	if !containsString(sessionProviders, provider) {
		if provider == "" {
			return fmt.Errorf("--provider is required: %s\n%s", strings.Join(sessionProviders, ", "), sessionsUsage)
		}
		return fmt.Errorf("--provider must be one of %s, got %q", strings.Join(sessionProviders, ", "), provider)
	}
	payload["provider"] = provider

	projectID, err := sessionProjectID(project)
	if err != nil {
		return err
	}
	payload["project_id"] = projectID

	if bodyFile != "" {
		kickoff, err := readBodyFile(bodyFile)
		if err != nil {
			return err
		}
		kickoff = normalizeAgentAuthoredBody(kickoff)
		if strings.TrimSpace(kickoff) == "" {
			return fmt.Errorf("the kickoff in %s is empty", bodyFile)
		}
		payload["body"] = kickoff
	}

	body, err := agentDo(http.MethodPost, sessionsPath, payload)
	if err != nil {
		return err
	}
	if jsonOut {
		fmt.Println(strings.TrimSpace(string(body)))
		return nil
	}
	var response struct {
		Session agentSession `json:"session"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return fmt.Errorf("unexpected session response: %w", err)
	}
	s := response.Session
	fmt.Printf("Started session %d %q: %s, in %s\n%s\n", s.ID, s.Title, sessionSummary(s), s.Folder, s.URL)
	if bodyFile != "" {
		fmt.Println("The kickoff is its first turn.")
	}
	return nil
}

// sessionProjectID is --project, or the project this folder is linked to. A
// session runs in a project's folder, so the machine's default project is no
// stand-in for one that wasn't named.
func sessionProjectID(flag string) (int64, error) {
	resolved, ok, err := resolveProject(flag, "")
	if err != nil {
		return 0, err
	}
	if !ok || resolved.Source == "default" {
		return 0, withExitCode(exitProjectUnresolved, fmt.Errorf("no project here: pass --project ID, or run it in a folder linked to one (%s)", projectFileName))
	}
	return strconv.ParseInt(resolved.ID, 10, 64)
}

func sessionsList(args []string) error {
	jsonOut := false
	for _, arg := range args {
		switch arg {
		case "--json":
			jsonOut = true
		case "--help", "-h":
			fmt.Println(sessionsUsage)
			return nil
		default:
			return fmt.Errorf("unknown sessions ls option %q\n%s", arg, sessionsUsage)
		}
	}
	body, err := agentDo(http.MethodGet, sessionsPath, nil)
	if err != nil {
		return err
	}
	if jsonOut {
		fmt.Println(strings.TrimSpace(string(body)))
		return nil
	}
	var response struct {
		Sessions []agentSession `json:"sessions"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return fmt.Errorf("unexpected sessions response: %w", err)
	}
	if len(response.Sessions) == 0 {
		fmt.Println("No open sessions")
		return nil
	}
	for _, s := range response.Sessions {
		fmt.Printf("%d  %s  %s  %s  %s\n", s.ID, s.Title, sessionSummary(s), s.Folder, s.URL)
	}
	return nil
}

// "Claude claude-opus-5-5 · high · omarchy-m3"; Gemini's sessions have no effort.
func sessionSummary(s agentSession) string {
	parts := []string{strings.TrimSpace(s.Agent.Name + " " + s.Model)}
	for _, part := range []string{s.Effort, s.Machine.Name} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, " · ")
}
