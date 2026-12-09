package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Daily notes: the owner's one free-form Markdown page per date, the same
// notes they keep with `missionbase notes daily`. An agent reaches its
// owner's notes only.
//
//	missionbase-agent notes daily show [DATE|today] [--user ID|@mention] [--json]
//	missionbase-agent notes daily list [--before DATE] [--limit N] [--user ID|@mention] [--json]
//	missionbase-agent notes daily edit [DATE|today] --body-file PATH [--user ID|@mention] [--json]
//	missionbase-agent notes daily append [DATE|today] --body-file PATH [--user ID|@mention] [--json]

func dailyNotesUsage() string {
	return "usage: missionbase-agent notes daily show [DATE|today] [--user ID|@mention] [--json]\n" +
		"       missionbase-agent notes daily list [--before DATE] [--limit N] [--user ID|@mention] [--json]\n" +
		"       missionbase-agent notes daily edit [DATE|today] --body-file PATH [--user ID|@mention] [--json]\n" +
		"       missionbase-agent notes daily append [DATE|today] --body-file PATH [--user ID|@mention] [--json]\n\n" +
		"Daily notes are your owner's: one Markdown page per day for the day's happenings, plans and thoughts.\n" +
		"DATE is YYYY-MM-DD; without one it's today in your owner's time zone.\n" +
		"append adds the text to the end, after a blank line; prefer it. edit replaces the whole note: show it first and send the full new text.\n" +
		"--user names whose notes (default: your owner). It must be your owner: an agent reaches no one else's daily notes."
}

type dailyNoteOptions struct {
	date     string
	user     string
	bodyFile string
	before   string
	limit    string
	json     bool
}

type dailyNotePayload struct {
	Date    string `json:"date"`
	Body    string `json:"body"`
	Preview string `json:"preview"`
}

func notesCommand(args []string) error {
	if len(args) == 0 || isHelpArg(args[0]) {
		fmt.Println(dailyNotesUsage())
		return nil
	}
	if args[0] != "daily" {
		return fmt.Errorf("unknown notes command %q (project notes are `missionbase-agent projects notes`)\n%s", args[0], dailyNotesUsage())
	}
	return dailyNotes(args[1:])
}

func isHelpArg(arg string) bool {
	return arg == "--help" || arg == "-h" || arg == "help"
}

func dailyNotes(args []string) error {
	if len(args) == 0 || isHelpArg(args[0]) {
		fmt.Println(dailyNotesUsage())
		return nil
	}
	command := args[0]
	allowed := map[string][]string{
		"show":   {"--user", "--json"},
		"list":   {"--user", "--json", "--before", "--limit"},
		"edit":   {"--user", "--json", "--body-file"},
		"append": {"--user", "--json", "--body-file"},
	}[command]
	if allowed == nil {
		return fmt.Errorf("unknown notes daily command %q\n%s", command, dailyNotesUsage())
	}
	opts, help, err := parseDailyNoteOptions(command, args[1:], allowed)
	if err != nil {
		return err
	}
	if help {
		fmt.Println(dailyNotesUsage())
		return nil
	}

	if command == "list" {
		return dailyNotesList(opts)
	}
	path := "/api/v1/daily_notes/" + url.PathEscape(opts.date)
	switch command {
	case "show":
		values := url.Values{}
		if opts.user != "" {
			values.Set("user", opts.user)
		}
		body, err := apiGetBody(withQuery(path, values))
		if err != nil || opts.json {
			return printDailyNoteRaw(body, err)
		}
		var response struct {
			DailyNote dailyNotePayload `json:"daily_note"`
		}
		if err := json.Unmarshal(body, &response); err != nil {
			return err
		}
		if strings.TrimSpace(response.DailyNote.Body) == "" {
			fmt.Printf("(no note for %s yet)\n", response.DailyNote.Date)
			return nil
		}
		fmt.Println(response.DailyNote.Body)
		return nil
	case "edit":
		request, err := dailyNoteWriteRequest(opts, false)
		if err != nil {
			return err
		}
		body, err := apiPatchBody(path, request)
		return printDailyNoteChange(body, err, opts.json, "Saved")
	default:
		request, err := dailyNoteWriteRequest(opts, true)
		if err != nil {
			return err
		}
		body, err := apiPostBody(path+"/appends", request)
		return printDailyNoteChange(body, err, opts.json, "Added to")
	}
}

func parseDailyNoteOptions(command string, args []string, allowed []string) (dailyNoteOptions, bool, error) {
	opts := dailyNoteOptions{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if isHelpArg(arg) {
			return opts, true, nil
		}
		if !strings.HasPrefix(arg, "--") {
			if command == "list" || opts.date != "" {
				return opts, false, fmt.Errorf("unexpected argument %q\n%s", arg, dailyNotesUsage())
			}
			if err := checkDailyNoteDate("date", arg); err != nil {
				return opts, false, err
			}
			opts.date = arg
			continue
		}
		switch arg {
		case "--body", "--content", "--message", "--text", "--body-stdin":
			if containsString(allowed, "--body-file") {
				return opts, false, fmt.Errorf("%s is not supported; use --body-file PATH", arg)
			}
		}
		if !containsString(allowed, arg) {
			return opts, false, fmt.Errorf("unknown notes daily %s option %q", command, arg)
		}
		if arg == "--json" {
			opts.json = true
			continue
		}
		if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
			return opts, false, fmt.Errorf("%s requires a value", arg)
		}
		value := args[i+1]
		i++
		switch arg {
		case "--user":
			opts.user = strings.TrimSpace(value)
		case "--body-file":
			opts.bodyFile = value
		case "--before":
			if err := checkDailyNoteDate("--before", value); err != nil {
				return opts, false, err
			}
			opts.before = value
		case "--limit":
			if !isPositiveInteger(value) {
				return opts, false, fmt.Errorf("--limit must be a positive number, got %q", value)
			}
			opts.limit = value
		}
	}
	if opts.date == "" {
		opts.date = "today"
	}
	if (command == "edit" || command == "append") && strings.TrimSpace(opts.bodyFile) == "" {
		return opts, false, fmt.Errorf("--body-file is required\n%s", dailyNotesUsage())
	}
	return opts, false, nil
}

func checkDailyNoteDate(name, value string) error {
	if value == "today" {
		return nil
	}
	if _, err := time.Parse("2006-01-02", value); err != nil {
		return fmt.Errorf("%s must be YYYY-MM-DD or today, got %q", name, value)
	}
	return nil
}

func dailyNoteWriteRequest(opts dailyNoteOptions, nonBlank bool) ([]byte, error) {
	text, err := readBodyFile(opts.bodyFile)
	if err != nil {
		return nil, err
	}
	if nonBlank && strings.TrimSpace(text) == "" {
		return nil, fmt.Errorf("the body file is empty")
	}
	payload := map[string]string{"body": normalizeAgentAuthoredBody(text)}
	if opts.user != "" {
		payload["user"] = opts.user
	}
	return json.Marshal(payload)
}

func dailyNotesList(opts dailyNoteOptions) error {
	values := url.Values{}
	if opts.before != "" {
		values.Set("before", opts.before)
	}
	if opts.limit != "" {
		values.Set("limit", opts.limit)
	}
	if opts.user != "" {
		values.Set("user", opts.user)
	}
	body, err := apiGetBody(withQuery("/api/v1/daily_notes", values))
	if err != nil || opts.json {
		return printDailyNoteRaw(body, err)
	}
	var response struct {
		DailyNotes []dailyNotePayload `json:"daily_notes"`
		NextBefore *string            `json:"next_before"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return err
	}
	if len(response.DailyNotes) == 0 {
		fmt.Println("No daily notes.")
		return nil
	}
	for _, note := range response.DailyNotes {
		fmt.Printf("%s  %s\n", note.Date, note.Preview)
	}
	if response.NextBefore != nil {
		fmt.Printf("Older days: missionbase-agent notes daily list --before %s\n", *response.NextBefore)
	}
	return nil
}

func printDailyNoteChange(body []byte, err error, jsonOutput bool, verb string) error {
	if err != nil || jsonOutput {
		return printDailyNoteRaw(body, err)
	}
	var response struct {
		DailyNote dailyNotePayload `json:"daily_note"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return err
	}
	fmt.Printf("%s the daily note for %s.\n", verb, response.DailyNote.Date)
	return nil
}

func printDailyNoteRaw(body []byte, err error) error {
	if err != nil {
		return err
	}
	fmt.Println(string(body))
	return nil
}
