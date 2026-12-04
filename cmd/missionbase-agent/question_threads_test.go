package main

import (
	"net/http"
	"strings"
	"testing"
)

const (
	testThreadOwnerMsg = `{"id":70,"body":"Does a 409 mean\nit was saved?","sender":` + testOwner + `,"created_at":"2026-11-13T06:00:00Z","awaiting_delivery":false,"delivered_at":"2026-11-13T06:00:05Z"}`
	testThreadAgentMsg = `{"id":71,"body":"Yes, Optimus saved it the first time.","sender":` + testAskedBy + `,"created_at":"2026-11-13T06:02:00Z","awaiting_delivery":false,"delivered_at":null}`
	testTaskJSON       = `{"id":42,"title":"Ship it","status":"planning","status_label":"Planning"}`
)

// withThread adds a thread and waiting_on_owner to a question fixture.
func withThread(question string, waitingOnOwner bool, messages ...string) string {
	waiting := "false"
	if waitingOnOwner {
		waiting = "true"
	}
	return strings.TrimSuffix(question, "}") + `,"waiting_on_owner":` + waiting + `,"thread":[` + strings.Join(messages, ",") + `]}`
}

func questionsListReplied(openCount int, repliedAt string, questions ...string) string {
	replied := "null"
	if repliedAt != "" {
		replied = `"` + repliedAt + `"`
	}
	return strings.Replace(questionsList(openCount, questions...), `"questions":`, `"owner_replied_at":`+replied+`,"questions":`, 1)
}

// ---- task question reply ----

func TestTaskQuestionReplySendsTheMessage(t *testing.T) {
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"POST /api/v1/tasks/42/questions/2/messages": fixed(201, `{"question":`+withThread(testQuestionQ1Open, true, testThreadOwnerMsg, testThreadAgentMsg)+`,"task":`+testTaskJSON+`,"message":`+testThreadAgentMsg+`}`),
	})
	setAgentEnv(t, server.URL)
	file := writeTextFile(t, "reply.md", "  Yes, Optimus saved it the first time.\n")

	out, err := runCapture(t, "task", "question", "reply", "42", "#2", "--body-file", file)
	if err != nil {
		t.Fatal(err)
	}
	if len(*requests) != 1 {
		t.Fatalf("requests = %#v", *requests)
	}
	req := (*requests)[0]
	if req.method != "POST" || req.slug != "missionbase-dev" {
		t.Fatalf("request = %#v", req)
	}
	if got := canonicalJSON(t, req.payload); got != `{"body":"Yes, Optimus saved it the first time."}` {
		t.Fatalf("payload = %s", got)
	}
	want := "Replied in the thread of question 2 on #42 \"Ship it\"\nWait for the owner with: missionbase-agent task questions 42 --wait\n"
	if out != want {
		t.Fatalf("output:\n%s\nwant:\n%s", out, want)
	}
}

func TestTaskQuestionReplyAcknowledgementLeavesItResolved(t *testing.T) {
	server, _ := recordServer(t, map[string]func(*http.Request) (int, string){
		"POST /api/v1/tasks/42/questions/2/messages": fixed(201, `{"question":`+testQuestionQ1Done+`,"task":`+testTaskJSON+`,"message":`+testThreadAgentMsg+`}`),
	})
	setAgentEnv(t, server.URL)
	out, err := runCapture(t, "task", "question", "reply", "42", "2", "--body", "Thanks, done.")
	if err != nil {
		t.Fatal(err)
	}
	assertContainsAll(t, out, "Replied in the thread of question 2 on #42 \"Ship it\"\n", "The question stays answered\n")
}

func TestTaskQuestionReplyWithOptionsIsAFollowUpThatReopens(t *testing.T) {
	reopened := strings.Replace(testQuestionQ1Open, `"options":["Yes","No"]`, `"options":["UTC","Winnipeg time"]`, 1)
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"GET /api/v1/tasks/42/questions":             fixed(200, questionsList(0, testQuestionQ1Done)),
		"POST /api/v1/tasks/42/questions/2/messages": fixed(201, `{"question":`+reopened+`,"task":`+testTaskJSON+`,"message":`+testThreadAgentMsg+`}`),
	})
	setAgentEnv(t, server.URL)

	out, err := runCapture(t, "task", "question", "reply", "42", "2", "--body", "Which time zone?", "--option", " UTC ", "--option", "Winnipeg time", "--reopen")
	if err != nil {
		t.Fatal(err)
	}
	post := (*requests)[len(*requests)-1]
	if post.method != "POST" || post.path != "/api/v1/tasks/42/questions/2/messages" {
		t.Fatalf("last request = %#v", post)
	}
	if got := canonicalJSON(t, post.payload); got != `{"body":"Which time zone?","options":["UTC","Winnipeg time"],"reopen":true}` {
		t.Fatalf("payload = %s", got)
	}
	assertContainsAll(t, out, "Follow-up: reopened with options UTC · Winnipeg time\n", "missionbase-agent task questions 42 --wait")
}

func TestTaskQuestionReplyWithOptionsOnAnOpenQuestion(t *testing.T) {
	server, _ := recordServer(t, map[string]func(*http.Request) (int, string){
		"GET /api/v1/tasks/42/questions":             fixed(200, questionsList(1, testQuestionQ1Open)),
		"POST /api/v1/tasks/42/questions/2/messages": fixed(201, `{"question":`+testQuestionQ1Open+`,"task":`+testTaskJSON+`,"message":`+testThreadAgentMsg+`}`),
	})
	setAgentEnv(t, server.URL)
	out, err := runCapture(t, "task", "question", "reply", "42", "2", "--body", "Narrowed it down.", "--option", "Yes", "--option", "No")
	if err != nil {
		t.Fatal(err)
	}
	assertContainsAll(t, out, "Follow-up: options are now Yes · No\n")
}

func TestTaskQuestionReplyWithOptionsDoesNotSendReopen(t *testing.T) {
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"POST /api/v1/tasks/42/questions/2/messages": fixed(201, `{"question":`+testQuestionQ1Open+`,"task":`+testTaskJSON+`,"message":`+testThreadAgentMsg+`}`),
	})
	setAgentEnv(t, server.URL)
	if _, err := runCapture(t, "task", "question", "reply", "42", "2", "--body", "Narrowed it down.", "--option", "Yes", "--option", "No"); err != nil {
		t.Fatal(err)
	}
	if len(*requests) != 1 {
		t.Fatalf("requests = %#v", *requests)
	}
	if got := canonicalJSON(t, (*requests)[0].payload); got != `{"body":"Narrowed it down.","options":["Yes","No"]}` {
		t.Fatalf("payload = %s", got)
	}
}

func TestTaskQuestionReplyReopenReopensAResolvedThread(t *testing.T) {
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"GET /api/v1/tasks/42/questions":             fixed(200, questionsList(0, testQuestionQ1Done)),
		"POST /api/v1/tasks/42/questions/2/messages": fixed(201, `{"question":`+testQuestionQ1Open+`,"task":`+testTaskJSON+`,"message":`+testThreadAgentMsg+`}`),
	})
	setAgentEnv(t, server.URL)
	out, err := runCapture(t, "task", "question", "reply", "42", "2", "--reopen", "--body", "Our messages crossed: UTC breaks the digest.")
	if err != nil {
		t.Fatal(err)
	}
	post := (*requests)[len(*requests)-1]
	if got := canonicalJSON(t, post.payload); got != `{"body":"Our messages crossed: UTC breaks the digest.","reopen":true}` {
		t.Fatalf("payload = %s", got)
	}
	want := "Replied in the thread of question 2 on #42 \"Ship it\"\nReopened the thread\nWait for the owner with: missionbase-agent task questions 42 --wait\n"
	if out != want {
		t.Fatalf("output:\n%s\nwant:\n%s", out, want)
	}
}

func TestTaskQuestionReplyInAResolvedThreadShowsTheServersHint(t *testing.T) {
	hint := "This thread is resolved. For news, post an update thread (task post-update). If this message really belongs here (the decision can't stand, or the owner's message crossed with the resolve), reopen it (--reopen)."
	server, _ := recordServer(t, map[string]func(*http.Request) (int, string){
		"POST /api/v1/tasks/42/questions/2/messages": fixed(422, `{"error":{"code":"validation_error","message":"`+hint+`"}}`),
	})
	setAgentEnv(t, server.URL)
	_, err := runCapture(t, "task", "question", "reply", "42", "2", "--body", "Deployed.")
	if err == nil || err.Error() != hint+" (HTTP 422 validation_error)" || exitCodeFor(err) != 1 {
		t.Fatalf("err = %v (exit %d)", err, exitCodeFor(err))
	}
}

func TestTaskQuestionReplyJSONIsRaw(t *testing.T) {
	response := `{"question":` + testQuestionQ1Open + `,"task":` + testTaskJSON + `,"message":` + testThreadAgentMsg + `}`
	server, _ := recordServer(t, map[string]func(*http.Request) (int, string){
		"POST /api/v1/tasks/42/questions/2/messages": fixed(201, response),
	})
	setAgentEnv(t, server.URL)
	out, err := runCapture(t, "task", "question", "reply", "42", "2", "--body", "Hi", "--json")
	if err != nil || strings.TrimSpace(out) != response {
		t.Fatalf("out = %q, err = %v", out, err)
	}
}

func TestTaskQuestionReplyValidatesBeforeSending(t *testing.T) {
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){})
	setAgentEnv(t, server.URL)
	blank := writeTextFile(t, "blank.md", " \n")
	long := strings.Repeat("é", 501)
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"task", "question"}, "usage: missionbase-agent task question reply"},
		{[]string{"task", "question", "ask"}, `unknown task question command "ask"`},
		{[]string{"task", "question", "reply"}, "a task id and a question id are required"},
		{[]string{"task", "question", "reply", "42"}, "a task id and a question id are required"},
		{[]string{"task", "question", "reply", "42", "2", "3", "--body", "x"}, `unexpected argument "3"`},
		{[]string{"task", "question", "reply", "x", "2", "--body", "x"}, `task id must be a number, got "x"`},
		{[]string{"task", "question", "reply", "42", "q2", "--body", "x"}, `question id must be a number, got "q2"`},
		{[]string{"task", "question", "reply", "42", "2"}, "a message is required: --body-file PATH or --body TEXT"},
		{[]string{"task", "question", "reply", "42", "2", "--body", "  "}, "the message can't be blank"},
		{[]string{"task", "question", "reply", "42", "2", "--body-file", blank}, "the message can't be blank"},
		{[]string{"task", "question", "reply", "42", "2", "--body-file", "/nonexistent/reply.md"}, "read body file"},
		{[]string{"task", "question", "reply", "42", "2", "--body", "x", "--body-file", blank}, "use either --body-file or --body, not both"},
		{[]string{"task", "question", "reply", "42", "2", "--body", "x", "--body", "y"}, "--body can be given only once"},
		{[]string{"task", "question", "reply", "42", "2", "--body"}, "--body requires a value"},
		{[]string{"task", "question", "reply", "42", "2", "--body", "x", "--option"}, "--option requires a value"},
		{[]string{"task", "question", "reply", "42", "2", "--body", "x", "--option", " "}, "option 1 is blank"},
		{[]string{"task", "question", "reply", "42", "2", "--body", "x", "--option", "a", "--option", long}, "option 2 is 501 characters; at most 500"},
		{[]string{"task", "question", "reply", "42", "2", "--body", "x", "--option", "a", "--option", "b", "--option", "c", "--option", "d", "--option", "e"}, "at most 4 options (got 5)"},
		{[]string{"task", "question", "reply", "42", "2", "--body", "x", "--context", "c"}, `unknown task question reply option "--context"`},
		{[]string{"task", "question", "reply", "42", "2", "--reopen"}, "a message is required: --body-file PATH or --body TEXT"},
	}
	for _, tc := range cases {
		_, err := runCapture(t, tc.args...)
		if err == nil || !strings.Contains(err.Error(), tc.want) || exitCodeFor(err) != 1 {
			t.Fatalf("%q: err = %v (exit %d), want %q", tc.args, err, exitCodeFor(err), tc.want)
		}
	}
	if len(*requests) != 0 {
		t.Fatalf("invalid input sent requests: %#v", *requests)
	}
}

func TestTaskQuestionReplyShowsServerErrors(t *testing.T) {
	server, _ := recordServer(t, map[string]func(*http.Request) (int, string){
		"POST /api/v1/tasks/42/questions/2/messages": fixed(422, `{"error":{"code":"validation_error","message":"This task is closed","details":{}}}`),
		"POST /api/v1/tasks/42/questions/9/messages": fixed(404, `{"error":{"code":"not_found","message":"Question not found"}}`),
	})
	setAgentEnv(t, server.URL)
	_, err := runCapture(t, "task", "question", "reply", "42", "2", "--body", "x")
	if err == nil || err.Error() != "This task is closed (HTTP 422 validation_error)" || exitCodeFor(err) != 1 {
		t.Fatalf("err = %v (exit %d)", err, exitCodeFor(err))
	}
	_, err = runCapture(t, "task", "question", "reply", "42", "9", "--body", "x")
	if err == nil || err.Error() != "Question not found (HTTP 404 not_found)" || exitCodeFor(err) != 1 {
		t.Fatalf("err = %v (exit %d)", err, exitCodeFor(err))
	}
}

// ---- task question resolve ----

func TestTaskQuestionResolveRecordsTheDecision(t *testing.T) {
	resolved := strings.Replace(testQuestionQ1Done, `"answer_body":"Yes, treat as delivered\nand log it."`, `"answer_body":"Treat a 409 as delivered.","answer_source":"in the thread"`, 1)
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"POST /api/v1/tasks/42/questions/2/resolution": fixed(200, `{"question":`+resolved+`,"task":`+testTaskJSON+`,"open_remaining":1}`),
	})
	setAgentEnv(t, server.URL)

	out, err := runCapture(t, "task", "question", "resolve", "42", "2", "--decision", " Treat a 409 as delivered. ")
	if err != nil {
		t.Fatal(err)
	}
	req := (*requests)[0]
	if req.method != "POST" || req.path != "/api/v1/tasks/42/questions/2/resolution" || req.slug != "missionbase-dev" {
		t.Fatalf("request = %#v", req)
	}
	if got := canonicalJSON(t, req.payload); got != `{"decision":"Treat a 409 as delivered."}` {
		t.Fatalf("payload = %s", got)
	}
	want := `Resolved question 2 on #42 "Ship it"
  1. Should a 409 count as delivered?
     Options: Yes · No
     Answer (given in the thread, recorded by John Doe): Treat a 409 as delivered.
1 question still open
`
	if out != want {
		t.Fatalf("output:\n%s\nwant:\n%s", out, want)
	}
}

func TestTaskQuestionResolveValidatesAndShowsServerErrors(t *testing.T) {
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"POST /api/v1/tasks/42/questions/2/resolution": fixed(422, `{"error":{"code":"validation_error","message":"This question is already resolved"}}`),
	})
	setAgentEnv(t, server.URL)
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"task", "question", "resolve", "42"}, "a task id and a question id are required"},
		{[]string{"task", "question", "resolve", "42", "2"}, "--decision is required"},
		{[]string{"task", "question", "resolve", "42", "2", "--decision", " "}, "--decision can't be blank"},
		{[]string{"task", "question", "resolve", "42", "2", "--decision"}, "--decision requires a value"},
		{[]string{"task", "question", "resolve", "42", "2", "--decision", "a", "--decision", "b"}, "--decision can be given only once"},
		{[]string{"task", "question", "resolve", "42", "2", "--reason", "a"}, `unknown task question resolve option "--reason"`},
	}
	for _, tc := range cases {
		_, err := runCapture(t, tc.args...)
		if err == nil || !strings.Contains(err.Error(), tc.want) || exitCodeFor(err) != 1 {
			t.Fatalf("%q: err = %v (exit %d), want %q", tc.args, err, exitCodeFor(err), tc.want)
		}
	}
	if len(*requests) != 0 {
		t.Fatalf("invalid input sent requests: %#v", *requests)
	}
	_, err := runCapture(t, "task", "question", "resolve", "42", "2", "--decision", "x")
	if err == nil || err.Error() != "This question is already resolved (HTTP 422 validation_error)" {
		t.Fatalf("err = %v", err)
	}
}

func TestTaskQuestionHelp(t *testing.T) {
	for _, args := range [][]string{{"task", "question", "reply", "--help"}, {"task", "question", "resolve", "-h"}, {"task", "question", "--help"}} {
		out, err := runCapture(t, args...)
		if err != nil || !strings.HasPrefix(out, "usage: missionbase-agent task question ") {
			t.Fatalf("%q: out = %q, err = %v", args, out, err)
		}
	}
}

// ---- threads in task questions ----

func TestTaskQuestionsShowsThreadsAndWhoIsWaiting(t *testing.T) {
	server, _ := recordServer(t, map[string]func(*http.Request) (int, string){
		"GET /api/v1/tasks/42/questions": fixed(200, questionsListReplied(2, "2026-11-13T06:00:00Z",
			withThread(testQuestionQ1Open, false, testThreadOwnerMsg),
			withThread(testQuestionQ2Open, true))),
	})
	setAgentEnv(t, server.URL)

	out, err := runCapture(t, "task", "questions", "42")
	if err != nil {
		t.Fatal(err)
	}
	want := `#42: 2 questions, 2 open
Asked by Publisher at 2026-11-13T05:12:40Z
  1. [open, id 2] Should a 409 count as delivered?
     Context: Optimus returns 409
       for duplicates.
     Options: Yes · No
     Thread:
       John Doe at 2026-11-13T06:00:00Z: Does a 409 mean
         it was saved?
     Waiting on you: reply with missionbase-agent task question reply 42 2 --body-file PATH
  2. [open, id 3] Cap retries at 1h or 24h?
     Waiting on the owner
`
	if out != want {
		t.Fatalf("output:\n%s\nwant:\n%s", out, want)
	}
}

// ---- task questions --wait with threads ----

func TestTaskQuestionsWaitReturnsWhenTheOwnerRepliesInAThread(t *testing.T) {
	shortPolls(t)
	polls := 0
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"GET /api/v1/tasks/42": taskNotRunning,
		"GET /api/v1/tasks/42/questions": func(*http.Request) (int, string) {
			polls++
			switch polls {
			case 1, 2:
				return 200, questionsListReplied(2, "2026-11-12T09:00:00Z", testQuestionQ0, withThread(testQuestionQ1Open, true), withThread(testQuestionQ2Open, true))
			default:
				return 200, questionsListReplied(2, "2026-11-13T06:00:00Z", testQuestionQ0, withThread(testQuestionQ1Open, false, testThreadOwnerMsg), withThread(testQuestionQ2Open, true))
			}
		},
	})
	setAgentEnv(t, server.URL)

	out, err := runCapture(t, "task", "questions", "42", "--wait", "--timeout", "10s")
	if err != nil {
		t.Fatal(err)
	}
	if len(*requests) != 4 { // 3 polls, then the task, for the still-open hint
		t.Fatalf("requests = %d, want 4", len(*requests))
	}
	assertContainsAll(t, out,
		"#42: 2 questions, 2 open\n",
		"       John Doe at 2026-11-13T06:00:00Z: Does a 409 mean\n",
		"     Waiting on you: reply with missionbase-agent task question reply 42 2 --body-file PATH\n",
		"  2. [open, id 3] Cap retries at 1h or 24h?\n     Waiting on the owner\n",
		"2 questions still open; wait again with: missionbase-agent task questions 42 --wait\n",
	)
	if strings.Contains(out, "Old question") {
		t.Fatalf("showed a question it didn't wait on:\n%s", out)
	}
}

func TestTaskQuestionsWaitReturnsWhenOneOfSeveralIsAnswered(t *testing.T) {
	shortPolls(t)
	polls := 0
	server, _ := recordServer(t, map[string]func(*http.Request) (int, string){
		"GET /api/v1/tasks/42": taskNotRunning,
		"GET /api/v1/tasks/42/questions": func(*http.Request) (int, string) {
			polls++
			if polls == 1 {
				return 200, questionsList(2, testQuestionQ1Open, testQuestionQ2Open)
			}
			return 200, questionsList(1, testQuestionQ1Done, testQuestionQ2Open)
		},
	})
	setAgentEnv(t, server.URL)

	out, err := runCapture(t, "task", "questions", "42", "--wait", "--timeout", "10s")
	if err != nil || polls != 2 {
		t.Fatalf("polls = %d, err = %v", polls, err)
	}
	assertContainsAll(t, out, "#42: 2 questions, 1 open\n", "[answered, id 2]", "[open, id 3]", "1 question still open; wait again with")
}

// The still-open hint (#758): a task whose run records a terminal gets its replies typed there, and
// reading them with --wait takes them from it, so the hint says to wait there instead.
func TestTaskQuestionsWaitPointsToTheRunsTerminalWhileQuestionsStayOpen(t *testing.T) {
	shortPolls(t)
	polls := 0
	server, _ := recordServer(t, map[string]func(*http.Request) (int, string){
		"GET /api/v1/tasks/42": func(*http.Request) (int, string) {
			return 200, `{"id":42,"running":{"agent":{"slug":"claude"},"machine_id":"m","machine_name":"omarchy-m3","terminal":"t1yx","since":"2026-12-04T06:10:12Z","stale":false}}`
		},
		"GET /api/v1/tasks/42/questions": func(*http.Request) (int, string) {
			polls++
			if polls == 1 {
				return 200, questionsList(2, testQuestionQ1Open, testQuestionQ2Open)
			}
			return 200, questionsList(1, testQuestionQ1Done, testQuestionQ2Open)
		},
	})
	setAgentEnv(t, server.URL)

	out, err := runCapture(t, "task", "questions", "42", "--wait", "--timeout", "10s")
	if err != nil {
		t.Fatal(err)
	}
	assertContainsAll(t, out, "1 question still open. The owner's replies are typed into t1yx, the terminal this task's run records: wait for them there, not with --wait")
	if strings.Contains(out, "wait again with") {
		t.Fatalf("told an agent with a terminal to wait again:\n%s", out)
	}
}

func taskNotRunning(*http.Request) (int, string) { return 200, `{"id":42,"running":null}` }

// A follow-up the owner reopens (answered → open) is a status change, even
// though more questions are open than before.
func TestTaskQuestionsWaitReturnsWhenAResolvedQuestionReopens(t *testing.T) {
	shortPolls(t)
	polls := 0
	server, _ := recordServer(t, map[string]func(*http.Request) (int, string){
		"GET /api/v1/tasks/42": taskNotRunning,
		"GET /api/v1/tasks/42/questions": func(*http.Request) (int, string) {
			polls++
			if polls == 1 {
				return 200, questionsList(1, testQuestionQ0, testQuestionQ2Open)
			}
			reopened := strings.Replace(testQuestionQ0, `"status":"answered"`, `"status":"open"`, 1)
			return 200, questionsList(2, reopened, testQuestionQ2Open)
		},
	})
	setAgentEnv(t, server.URL)

	out, err := runCapture(t, "task", "questions", "42", "--wait", "--timeout", "10s")
	if err != nil || polls != 2 {
		t.Fatalf("polls = %d, err = %v", polls, err)
	}
	assertContainsAll(t, out, "[open, id 1] Old question?", "[open, id 3] Cap retries")
}

func TestTaskQuestionsWaitIgnoresChangesThatAreNotTheOwners(t *testing.T) {
	shortPolls(t)
	// The agent asking another question raises open_count; that alone doesn't end the wait.
	polls := 0
	server, _ := recordServer(t, map[string]func(*http.Request) (int, string){
		"GET /api/v1/tasks/42/questions": func(*http.Request) (int, string) {
			polls++
			if polls == 1 {
				return 200, questionsListReplied(1, "", testQuestionQ1Open)
			}
			return 200, questionsListReplied(2, "", testQuestionQ1Open, testQuestionQ2Open)
		},
	})
	setAgentEnv(t, server.URL)

	_, err := runCapture(t, "task", "questions", "42", "--wait", "--timeout", "40ms")
	if exitCodeFor(err) != exitWaitTimeout || polls < 2 {
		t.Fatalf("err = %v (exit %d), polls = %d", err, exitCodeFor(err), polls)
	}
}

func TestQuestionsWaitStartChanged(t *testing.T) {
	replied := "2026-11-13T06:00:00Z"
	start := newQuestionsWaitStart(questionsResponse{OpenCount: 2, Questions: []taskQuestion{{ID: 1, Status: "open"}, {ID: 2, Status: "open"}}})
	cases := []struct {
		name     string
		response questionsResponse
		want     bool
	}{
		{"nothing new", questionsResponse{OpenCount: 2, Questions: []taskQuestion{{ID: 1, Status: "open"}, {ID: 2, Status: "open"}}}, false},
		{"open count drops", questionsResponse{OpenCount: 1, Questions: []taskQuestion{{ID: 1, Status: "open"}, {ID: 2, Status: "open"}}}, true},
		{"status changes", questionsResponse{OpenCount: 2, Questions: []taskQuestion{{ID: 1, Status: "dismissed"}, {ID: 2, Status: "open"}, {ID: 3, Status: "open"}}}, true},
		{"owner replied", questionsResponse{OpenCount: 2, OwnerRepliedAt: &replied, Questions: []taskQuestion{{ID: 1, Status: "open"}, {ID: 2, Status: "open"}}}, true},
		{"a new question", questionsResponse{OpenCount: 3, Questions: []taskQuestion{{ID: 1, Status: "open"}, {ID: 2, Status: "open"}, {ID: 3, Status: "open"}}}, false},
	}
	for _, tc := range cases {
		if got := start.changed(tc.response); got != tc.want {
			t.Fatalf("%s: changed = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// ---- task post-update ----

const testUpdateDone = `{"id":1490,"task_id":42,"kind":"update","batch":"u1","position":1,"body":"Deployed: retries capped at 24h","context":null,"options":[],"status":"answered","asked_by":` + testAskedBy + `,"asked_at":"2026-11-14T08:00:00Z","answer_body":null,"answered_by":null,"answered_at":null,"dismissed_by":null,"dismissed_at":null}`

func TestTaskPostUpdatePostsTheUpdate(t *testing.T) {
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"POST /api/v1/tasks/42/updates": fixed(201, `{"update":`+testUpdateDone+`,"task":`+testTaskJSON+`}`),
	})
	setAgentEnv(t, server.URL)
	file := writeTextFile(t, "update.md", "  Live on 337e9902.\n")

	out, err := runCapture(t, "task", "post-update", "42", " Deployed: retries capped at 24h ", "--body-file", file)
	if err != nil {
		t.Fatal(err)
	}
	if len(*requests) != 1 {
		t.Fatalf("requests = %#v", *requests)
	}
	req := (*requests)[0]
	if req.method != "POST" || req.path != "/api/v1/tasks/42/updates" || req.slug != "missionbase-dev" {
		t.Fatalf("request = %#v", req)
	}
	if got := canonicalJSON(t, req.payload); got != `{"body":"Live on 337e9902.","title":"Deployed: retries capped at 24h"}` {
		t.Fatalf("payload = %s", got)
	}
	if want := "Posted update 1490 on #42 \"Ship it\"\n"; out != want {
		t.Fatalf("output:\n%s\nwant:\n%s", out, want)
	}
}

func TestTaskPostUpdateWithoutABodySendsOnlyTheTitle(t *testing.T) {
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){
		"POST /api/v1/tasks/42/updates": fixed(201, `{"update":`+testUpdateDone+`,"task":`+testTaskJSON+`}`),
	})
	setAgentEnv(t, server.URL)
	if _, err := runCapture(t, "task", "post-update", "42", "Deployed"); err != nil {
		t.Fatal(err)
	}
	if got := canonicalJSON(t, (*requests)[0].payload); got != `{"title":"Deployed"}` {
		t.Fatalf("payload = %s", got)
	}
}

func TestTaskPostUpdateJSONIsRaw(t *testing.T) {
	response := `{"update":` + testUpdateDone + `,"task":` + testTaskJSON + `}`
	server, _ := recordServer(t, map[string]func(*http.Request) (int, string){
		"POST /api/v1/tasks/42/updates": fixed(201, response),
	})
	setAgentEnv(t, server.URL)
	out, err := runCapture(t, "task", "post-update", "42", "Deployed", "--body", "Live.", "--json")
	if err != nil || strings.TrimSpace(out) != response {
		t.Fatalf("out = %q, err = %v", out, err)
	}
}

func TestTaskPostUpdateValidatesBeforeSending(t *testing.T) {
	server, requests := recordServer(t, map[string]func(*http.Request) (int, string){})
	setAgentEnv(t, server.URL)
	blank := writeTextFile(t, "blank.md", " \n")
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"task", "post-update"}, "usage: missionbase-agent task post-update <task-id> TITLE"},
		{[]string{"task", "post-update", "42"}, "a title is required"},
		{[]string{"task", "post-update", "42", "Deployed", "now"}, `unexpected argument "now" (quote the title)`},
		{[]string{"task", "post-update", "x", "Deployed"}, `task id must be a number, got "x"`},
		{[]string{"task", "post-update", "42", "  "}, "the title can't be blank"},
		{[]string{"task", "post-update", "42", strings.Repeat("a", 10001)}, "the title is 10001 characters; at most 10000"},
		{[]string{"task", "post-update", "42", "Deployed", "--body", " "}, "the body can't be blank"},
		{[]string{"task", "post-update", "42", "Deployed", "--body-file", blank}, "the body can't be blank"},
		{[]string{"task", "post-update", "42", "Deployed", "--body-file", "/nonexistent/update.md"}, "read body file"},
		{[]string{"task", "post-update", "42", "Deployed", "--body", "x", "--body-file", blank}, "use either --body-file or --body, not both"},
		{[]string{"task", "post-update", "42", "Deployed", "--body"}, "--body requires a value"},
		{[]string{"task", "post-update", "42", "Deployed", "--option", "x"}, `unknown task post-update option "--option"`},
	}
	for _, tc := range cases {
		_, err := runCapture(t, tc.args...)
		if err == nil || !strings.Contains(err.Error(), tc.want) || exitCodeFor(err) != 1 {
			t.Fatalf("%q: err = %v (exit %d), want %q", tc.args, err, exitCodeFor(err), tc.want)
		}
	}
	if len(*requests) != 0 {
		t.Fatalf("invalid input sent requests: %#v", *requests)
	}
}

func TestTaskPostUpdateShowsServerErrors(t *testing.T) {
	server, _ := recordServer(t, map[string]func(*http.Request) (int, string){
		"POST /api/v1/tasks/42/updates": fixed(403, `{"error":{"code":"forbidden","message":"Only the agent running this task can post updates"}}`),
	})
	setAgentEnv(t, server.URL)
	_, err := runCapture(t, "task", "post-update", "42", "Deployed")
	if err == nil || err.Error() != "Only the agent running this task can post updates (HTTP 403 forbidden)" {
		t.Fatalf("err = %v", err)
	}
}

func TestTaskQuestionsShowsUpdatesWithoutOptionsOrAnswer(t *testing.T) {
	reopened := strings.Replace(strings.Replace(testUpdateDone, `"id":1490`, `"id":1491`, 1), `"status":"answered"`, `"status":"open"`, 1)
	server, _ := recordServer(t, map[string]func(*http.Request) (int, string){
		"GET /api/v1/tasks/42/questions": fixed(200, questionsList(1,
			withThread(testUpdateDone, false, testThreadAgentMsg),
			withThread(reopened, false, testThreadOwnerMsg))),
	})
	setAgentEnv(t, server.URL)

	out, err := runCapture(t, "task", "questions", "42")
	if err != nil {
		t.Fatal(err)
	}
	want := `#42: 2 questions, 1 open
Update posted by Publisher at 2026-11-14T08:00:00Z
  1. [update, id 1490] Deployed: retries capped at 24h
     Thread:
       Publisher at 2026-11-13T06:02:00Z: Yes, Optimus saved it the first time.
  1. [update · reopened, id 1491] Deployed: retries capped at 24h
     Thread:
       John Doe at 2026-11-13T06:00:00Z: Does a 409 mean
         it was saved?
     Waiting on you: reply with missionbase-agent task question reply 42 1491 --body-file PATH
`
	if out != want {
		t.Fatalf("output:\n%s\nwant:\n%s", out, want)
	}
}
