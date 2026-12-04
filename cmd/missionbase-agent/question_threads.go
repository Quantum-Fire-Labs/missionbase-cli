package main

// Question threads (Missionbase #719): every question is a thread. The owner
// picks an option (which resolves it), marks it resolved, or replies in it;
// their replies are typed into the agent's terminal by the Herdr bridge. The
// agent answers with task question reply (with --option for a follow-up that
// gives new options) and records what a conversation decided with task
// question resolve. A resolved thread stays closed (#728): news goes in a new
// update thread (task post-update), and task question reply --reopen posts in
// a resolved thread anyway and reopens it. See README "Question threads".

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	maxQuestionOptionLength = 500
	maxUpdateTitleLength    = 10000
)

const taskQuestionUsage = `usage: missionbase-agent task question reply <task-id> <question-id> (--body-file PATH | --body TEXT) [--option TEXT]... [--reopen] [--json]
       missionbase-agent task question resolve <task-id> <question-id> --decision TEXT [--json]`

const taskQuestionReplyUsage = `usage: missionbase-agent task question reply <task-id> <question-id> (--body-file PATH | --body TEXT) [--option TEXT]... [--reopen] [--json]
  Replies in the question's thread (Markdown). --option is repeatable (1 to 4, each at most 500 characters):
  it makes the reply a follow-up whose options replace the question's.
  A resolved thread stays closed: post news as a new update thread (missionbase-agent task post-update).
  --reopen posts in a resolved thread anyway and reopens it: only when the message belongs there (the
  owner's message crossed with the resolve, the decision can't stand, or it was recorded wrongly).`

const taskQuestionResolveUsage = `usage: missionbase-agent task question resolve <task-id> <question-id> --decision TEXT [--json]
  Resolves the question's thread with what the conversation decided; the decision is recorded as its
  answer ("in the thread").`

const taskPostUpdateUsage = `usage: missionbase-agent task post-update <task-id> TITLE [--body-file PATH | --body TEXT] [--json]
  Posts news for the owner (deployed, blocked, done) as a new update thread on the task, instead of in a
  resolved question's thread. TITLE is its headline (at most 10,000 characters); the body (Markdown) is
  its first message and defaults to the title. It starts resolved; if the owner replies in it, their
  message is typed into your terminal and you answer with task question reply.`

// threadMessage is one message in a question's thread, oldest first.
type threadMessage struct {
	ID               int64           `json:"id"`
	Body             string          `json:"body"`
	Sender           *questionPerson `json:"sender"`
	CreatedAt        string          `json:"created_at"`
	AwaitingDelivery bool            `json:"awaiting_delivery"`
	DeliveredAt      *string         `json:"delivered_at"`
}

func taskQuestionCommand(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("%s", taskQuestionUsage)
	}
	switch args[0] {
	case "reply", "message":
		return taskQuestionReply(args[1:])
	case "resolve":
		return taskQuestionResolve(args[1:])
	case "--help", "-h", "help":
		fmt.Println(taskQuestionUsage)
		return nil
	default:
		return fmt.Errorf("unknown task question command %q\n%s", args[0], taskQuestionUsage)
	}
}

// questionThreadPath checks both ids and builds /api/v1/tasks/:id/questions/:qid<suffix>.
func questionThreadPath(positional []string, usage, suffix string) (path string, taskID string, qid int64, err error) {
	if len(positional) < 2 {
		return "", "", 0, fmt.Errorf("a task id and a question id are required\n%s", usage)
	}
	if len(positional) > 2 {
		return "", "", 0, fmt.Errorf("unexpected argument %q\n%s", positional[2], usage)
	}
	base, err := taskPath(positional[0], "/questions/")
	if err != nil {
		return "", "", 0, err
	}
	if qid, err = questionID(positional[1]); err != nil {
		return "", "", 0, err
	}
	return base + strconv.FormatInt(qid, 10) + suffix, strings.TrimSpace(positional[0]), qid, nil
}

func taskQuestionReply(args []string) error {
	var positional, options []string
	var body *string
	bodyFrom, jsonOut, reopen := "", false, false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--body-file", "--body", "--option":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a value\n%s", args[i], taskQuestionReplyUsage)
			}
			flag, value := args[i], args[i+1]
			i++
			switch flag {
			case "--option":
				options = append(options, value)
			default:
				if body != nil {
					if bodyFrom != flag {
						return fmt.Errorf("use either --body-file or --body, not both")
					}
					return fmt.Errorf("%s can be given only once", flag)
				}
				if flag == "--body-file" {
					text, err := readBodyFile(value)
					if err != nil {
						return err
					}
					value = text
				}
				body, bodyFrom = &value, flag
			}
		case "--reopen":
			reopen = true
		case "--json":
			jsonOut = true
		case "--help", "-h":
			fmt.Println(taskQuestionReplyUsage)
			return nil
		default:
			if strings.HasPrefix(args[i], "-") {
				return fmt.Errorf("unknown task question reply option %q\n%s", args[i], taskQuestionReplyUsage)
			}
			positional = append(positional, args[i])
		}
	}
	path, taskID, qid, err := questionThreadPath(positional, taskQuestionReplyUsage, "/messages")
	if err != nil {
		return err
	}
	text := ""
	if body != nil {
		text = strings.TrimSpace(normalizeAgentAuthoredBody(*body))
	}
	if text == "" {
		if body == nil {
			return fmt.Errorf("a message is required: --body-file PATH or --body TEXT\n%s", taskQuestionReplyUsage)
		}
		return fmt.Errorf("the message can't be blank")
	}
	if err := checkFollowUpOptions(options); err != nil {
		return err
	}

	payload := map[string]any{"body": text}
	if len(options) > 0 {
		payload["options"] = options
	}
	if reopen {
		payload["reopen"] = true
	}
	wasResolved := false
	if reopen {
		// Only to say whether --reopen reopened the question; the reply goes out either way.
		listPath, _ := taskPath(taskID, "/questions")
		if _, listed, err := fetchQuestions(listPath); err == nil {
			for _, q := range listed.Questions {
				if q.ID == qid {
					wasResolved = q.Status != "open"
				}
			}
		}
	}
	response, err := agentDo(http.MethodPost, path, payload)
	if err != nil {
		return err
	}
	if jsonOut {
		fmt.Println(string(response))
		return nil
	}
	var result struct {
		Question taskQuestion `json:"question"`
		Task     workTask     `json:"task"`
	}
	if err := json.Unmarshal(response, &result); err != nil {
		return fmt.Errorf("unexpected task question reply response: %w", err)
	}
	fmt.Printf("Replied in the thread of question %d on #%d %q\n", qid, result.Task.ID, result.Task.Title)
	reopened := wasResolved && result.Question.Status == "open"
	if len(options) > 0 {
		label := "Follow-up: options are now "
		if reopened {
			label = "Follow-up: reopened with options "
		}
		fmt.Println(label + strings.Join(result.Question.Options, " · "))
	} else if reopened {
		fmt.Println("Reopened the thread")
	}
	if result.Question.Status == "open" {
		fmt.Printf("Wait for the owner with: missionbase-agent task questions %s --wait\n", taskID)
	} else {
		fmt.Printf("The question stays %s\n", result.Question.Status)
	}
	return nil
}

// checkFollowUpOptions applies the server's limits to --option: 1 to 4
// non-blank options, each at most 500 characters. It trims them in place.
func checkFollowUpOptions(options []string) error {
	if len(options) > maxQuestionOptions {
		return fmt.Errorf("at most %d options (got %d)", maxQuestionOptions, len(options))
	}
	for i := range options {
		options[i] = strings.TrimSpace(options[i])
		if options[i] == "" {
			return fmt.Errorf("option %d is blank", i+1)
		}
		if n := utf8.RuneCountInString(options[i]); n > maxQuestionOptionLength {
			return fmt.Errorf("option %d is %d characters; at most %d", i+1, n, maxQuestionOptionLength)
		}
	}
	return nil
}

func taskQuestionResolve(args []string) error {
	var positional []string
	var decision *string
	jsonOut := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--decision":
			if i+1 >= len(args) {
				return fmt.Errorf("--decision requires a value\n%s", taskQuestionResolveUsage)
			}
			if decision != nil {
				return fmt.Errorf("--decision can be given only once")
			}
			value := args[i+1]
			decision = &value
			i++
		case "--json":
			jsonOut = true
		case "--help", "-h":
			fmt.Println(taskQuestionResolveUsage)
			return nil
		default:
			if strings.HasPrefix(args[i], "-") {
				return fmt.Errorf("unknown task question resolve option %q\n%s", args[i], taskQuestionResolveUsage)
			}
			positional = append(positional, args[i])
		}
	}
	path, _, qid, err := questionThreadPath(positional, taskQuestionResolveUsage, "/resolution")
	if err != nil {
		return err
	}
	if decision == nil {
		return fmt.Errorf("--decision is required: say what the conversation decided\n%s", taskQuestionResolveUsage)
	}
	text := strings.TrimSpace(normalizeAgentAuthoredBody(*decision))
	if text == "" {
		return fmt.Errorf("--decision can't be blank: say what the conversation decided")
	}

	response, err := agentDo(http.MethodPost, path, map[string]any{"decision": text})
	if err != nil {
		return err
	}
	if jsonOut {
		fmt.Println(string(response))
		return nil
	}
	var result struct {
		Question      taskQuestion `json:"question"`
		Task          workTask     `json:"task"`
		OpenRemaining int          `json:"open_remaining"`
	}
	if err := json.Unmarshal(response, &result); err != nil {
		return fmt.Errorf("unexpected task question resolve response: %w", err)
	}
	fmt.Printf("Resolved question %d on #%d %q\n", qid, result.Task.ID, result.Task.Title)
	printQuestion(result.Question, "  ", false)
	if result.OpenRemaining == 0 {
		fmt.Println("No questions left open")
	} else {
		fmt.Printf("%s still open\n", plural(result.OpenRemaining, "question"))
	}
	return nil
}

// taskPostUpdate posts an update thread (#728): news for the owner that
// starts resolved, so it doesn't reopen a question that was settled.
func taskPostUpdate(args []string) error {
	var positional []string
	var body *string
	bodyFrom, jsonOut := "", false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--body-file", "--body":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a value\n%s", args[i], taskPostUpdateUsage)
			}
			flag, value := args[i], args[i+1]
			i++
			if body != nil {
				if bodyFrom != flag {
					return fmt.Errorf("use either --body-file or --body, not both")
				}
				return fmt.Errorf("%s can be given only once", flag)
			}
			if flag == "--body-file" {
				text, err := readBodyFile(value)
				if err != nil {
					return err
				}
				value = text
			}
			body, bodyFrom = &value, flag
		case "--json":
			jsonOut = true
		case "--help", "-h":
			fmt.Println(taskPostUpdateUsage)
			return nil
		default:
			if strings.HasPrefix(args[i], "-") {
				return fmt.Errorf("unknown task post-update option %q\n%s", args[i], taskPostUpdateUsage)
			}
			positional = append(positional, args[i])
		}
	}
	if len(positional) == 0 {
		return fmt.Errorf("%s", taskPostUpdateUsage)
	}
	if len(positional) == 1 {
		return fmt.Errorf("a title is required\n%s", taskPostUpdateUsage)
	}
	if len(positional) > 2 {
		return fmt.Errorf("unexpected argument %q (quote the title)\n%s", positional[2], taskPostUpdateUsage)
	}
	path, err := taskPath(positional[0], "/updates")
	if err != nil {
		return err
	}
	title := strings.TrimSpace(normalizeAgentAuthoredBody(positional[1]))
	if title == "" {
		return fmt.Errorf("the title can't be blank")
	}
	if n := utf8.RuneCountInString(title); n > maxUpdateTitleLength {
		return fmt.Errorf("the title is %d characters; at most %d", n, maxUpdateTitleLength)
	}
	payload := map[string]any{"title": title}
	if body != nil {
		text := strings.TrimSpace(normalizeAgentAuthoredBody(*body))
		if text == "" {
			return fmt.Errorf("the body can't be blank (leave it out to use the title)")
		}
		payload["body"] = text
	}

	response, err := agentDo(http.MethodPost, path, payload)
	if err != nil {
		return err
	}
	if jsonOut {
		fmt.Println(string(response))
		return nil
	}
	var result struct {
		Update taskQuestion `json:"update"`
		Task   workTask     `json:"task"`
	}
	if err := json.Unmarshal(response, &result); err != nil {
		return fmt.Errorf("unexpected task post-update response: %w", err)
	}
	fmt.Printf("Posted update %d on #%d %q\n", result.Update.ID, result.Task.ID, result.Task.Title)
	return nil
}

// printThread prints a question's thread under it, one message per sender
// and time, and for an open question who has the next word.
func printThread(q taskQuestion, inner string, showStatus bool) {
	if len(q.Thread) > 0 {
		fmt.Println(inner + "Thread:")
		for _, m := range q.Thread {
			who := m.Sender.display()
			if who == "" {
				who = "Someone"
			}
			head := inner + "  " + who
			if m.CreatedAt != "" {
				head += " at " + m.CreatedAt
			}
			fmt.Println(head + ": " + indentBlock(m.Body, inner+"    "))
		}
	}
	if !showStatus || q.Status != "open" || q.WaitingOnOwner == nil {
		return
	}
	if *q.WaitingOnOwner {
		fmt.Println(inner + "Waiting on the owner")
		return
	}
	taskID := "<task-id>"
	if q.TaskID > 0 {
		taskID = strconv.FormatInt(q.TaskID, 10)
	}
	fmt.Printf("%sWaiting on you: reply with missionbase-agent task question reply %s %d --body-file PATH\n", inner, taskID, q.ID)
}

// questionsWaitStart is what task questions --wait saw on its first poll; it
// returns as soon as anything new happens for the agent.
type questionsWaitStart struct {
	openCount      int
	ownerRepliedAt string
	statuses       map[int64]string
	threadLengths  map[int64]int
}

func newQuestionsWaitStart(response questionsResponse) questionsWaitStart {
	start := questionsWaitStart{
		openCount:      response.OpenCount,
		ownerRepliedAt: stringValue(response.OwnerRepliedAt),
		statuses:       map[int64]string{},
		threadLengths:  map[int64]int{},
	}
	for _, q := range response.Questions {
		start.statuses[q.ID] = q.Status
		start.threadLengths[q.ID] = len(q.Thread)
	}
	return start
}

// changed reports whether the owner did something since the wait started:
// fewer questions open, a question's status changed, or a newer reply from
// the owner in any thread.
func (s questionsWaitStart) changed(response questionsResponse) bool {
	if response.OpenCount < s.openCount || stringValue(response.OwnerRepliedAt) != s.ownerRepliedAt {
		return true
	}
	for _, q := range response.Questions {
		if before, ok := s.statuses[q.ID]; ok && before != q.Status {
			return true
		}
	}
	return false
}

// touched reports whether this question changed since the wait started.
func (s questionsWaitStart) touched(q taskQuestion) bool {
	before, ok := s.statuses[q.ID]
	return ok && (before != q.Status || len(q.Thread) > s.threadLengths[q.ID])
}
