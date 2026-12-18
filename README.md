# Missionbase CLI

Standalone Missionbase command-line clients for agents and operators.

The tools are distributed as single Go binaries so they can be installed on remote agent machines without Ruby, Bundler, or a checkout of the Rails app.

## CLIs

There are two binaries with separate auth/config scopes:

- `missionbase` — user-acting CLI for personal/user API keys.
- `missionbase-agent` — agent-acting CLI: your API key plus an agent slug.

### Manuals for agents: `--skill`

Each binary prints a manual for agents with `--skill`. It ships inside the binary (`cmd/<binary>/skill.md`, embedded at build time), needs no API key or network, and matches that release's commands: a test checks that every command and flag the manual names is in the binary's `--help`, so a renamed or removed command fails the build until the manual follows.

- `missionbase-agent --skill`: the agent workflow. Linked folders, the statuses and what each means, `task start`, planning through Questions and question threads, approval then build, `task review` and deploying from Ready to Deploy, task chat, watching a project, linking tasks, project notes, the owner's daily notes and activity.
- `missionbase --skill`: the user CLI for an agent acting as the person: their work and day, tasks, projects, daily and project notes, activity and the raw helpers.

The wrappers (`missionbase-claude`, `missionbase-codex`, `missionbase-prime`) pass `--skill` through unchanged. They set `MISSIONBASE_AGENT_SLUG`, and when `missionbase-<slug>` is on `PATH` the manual's commands name that wrapper (`missionbase-claude task start …`); otherwise they name `missionbase-agent`.

## Install

Install both binaries:

```bash
curl -fsSL https://raw.githubusercontent.com/Quantum-Fire-Labs/missionbase-cli/master/scripts/install.sh | bash
```

Install only one binary:

```bash
curl -fsSL https://raw.githubusercontent.com/Quantum-Fire-Labs/missionbase-cli/master/scripts/install.sh | bash -s -- missionbase-agent
```

The installer downloads the latest public GitHub release binaries for your OS/architecture and installs them to `~/.local/bin`.

## User CLI

Create a personal API key in Missionbase, then run:

```bash
missionbase auth set-token YOUR_USER_TOKEN
missionbase auth status
missionbase me
missionbase work
missionbase scratchpad show
missionbase scratchpad update --body TEXT
missionbase scratchpad edit --body-file PATH
missionbase projects
missionbase tasks assigned
```

The user CLI is intentionally user-acting only: it reads `~/.config/missionbase/credentials`, does not read `.missionbase-agent.json`, and never sends `X-Missionbase-Agent-Slug`.

The user CLI covers day-to-day user workflows with high-level commands for `missionbase work`, scratchpad show/update, users, projects, tasks, task discussion messages, conversations, standalone project discussions, daily and project notes (show, edit, append; notes search), and document create/show/update. Safe user-acting writes cover task create/update/status/complete/message, discussion/document/file messages, and project discussion creation. It also includes raw `get` plus optional raw `post`/`patch`/`delete` helpers for uncommon API paths; raw write helpers act as your signed-in user and should not replace high-level commands for common workflows.

Credentials are stored at:

```text
~/.config/missionbase/credentials
```

### Host-side Pi sessions

Configure the SSH destination for the Missionbase runner host once, then open
the real host-side Pi TUI from the desktop:

```bash
missionbase pi configure --host daniel@agents-host
missionbase pi
missionbase pi --agent fleet-architect --task 123
missionbase pi --agent missionbase-dev --discussion 456 --one-shot
```

The command keeps one SSH/PTY connection open for the attached session and runs
`sudo -n /opt/missionbase-runner/bin/mb-pi` remotely. The runner host retains
agent credentials, repositories, tools, workspaces, and Pi JSONL sessions. The
SSH user must have a narrowly scoped passwordless sudo rule for that exact
launcher; do not grant a general-purpose passwordless root shell.

## Agent CLI

Create an API key in Missionbase (Settings → API keys), then run:

```bash
missionbase-agent auth set-token YOUR_API_KEY
missionbase-agent use test
missionbase-agent auth status
missionbase-agent me
missionbase-agent work [--next|--next-task]
missionbase-agent scratchpad show --user USER
missionbase-agent scratchpad edit --user USER --body-file PATH
missionbase-agent notes daily show [DATE|today]
missionbase-agent notes daily append [DATE|today] --body-file PATH
missionbase-agent listen --once
missionbase-agent dm list
missionbase-agent members
```

Global agent CLI credentials are stored at:

```text
~/.config/missionbase-agent/credentials
```

The selected agent can be set per directory with:

```bash
missionbase-agent use <agent-slug>
```

That writes this file in the current directory:

```text
.missionbase-agent.json
```

`missionbase-agent` searches the current directory and parent directories for `.missionbase-agent.json`, so each project/worktree can use a different agent while sharing your API key. The key acts as the agent whose slug is selected (one of your agents), or as you when no slug is set.

Example `.missionbase-agent.json`:

```json
{
  "agent_slug": "test"
}
```

### Projects

Boxes are now called projects, and the CLIs keep no old names:

- The commands are `projects ...` and `missionbase project show`. `boxes`, `box` and `agent boxes` are unknown commands.
- The flag is `--project` (and `--project-id` where it was `--box-id`). `--box` and `--box-id` are unknown options.
- Requests go only to `/api/v1/projects/...` and send only `project_id`, `project_ids` and `project`. Responses are read only as `project`, `project_id` and `project_name`.
- `.missionbase/project.json` is read only as `project_id` / `project_name`; a file with only `box_id` links nothing. `project link` writes only `project_id` and `project_name` (see [Agent work](#agent-work)).

### Agent work

These commands let orchestrators and their Claude Code / Codex workers track work on Missionbase tasks. They print short text by default; add `--json` for the server's JSON (or, for `tasks ls`, `tasks changes`, `task next` and `project`, a shaped JSON object described below).

```bash
missionbase-agent task start <task-id> [--force] [--json]
missionbase-agent task stop <task-id> [--reason done|manual|reopened|reassigned] [--json]
missionbase-agent task attention <task-id> "Short or long copy?" [--json]
missionbase-agent task attention <task-id> --body-file /tmp/question.md [--json]
missionbase-agent task attention clear <task-id> [--json]
missionbase-agent task ask <task-id> "Short or long copy?" [--context TEXT] [--option TEXT]... [--json]
missionbase-agent task ask <task-id> --file questions.json [--json]
missionbase-agent task questions <task-id> [--status open|answered|dismissed[,...]] [--json]
missionbase-agent task questions <task-id> --wait [--timeout DURATION] [--json]
missionbase-agent task answer <task-id> <question-id> "the owner's answer" [--option N] [--source TEXT] [--json]
missionbase-agent task dismiss <task-id> <question-id>... [--reason TEXT] [--json]
missionbase-agent task question reply <task-id> <question-id> (--body-file PATH | --body TEXT) [--option TEXT]... [--reopen] [--json]
missionbase-agent task question resolve <task-id> <question-id> --decision TEXT [--json]
missionbase-agent task post-update <task-id> TITLE [--body-file PATH | --body TEXT] [--json]
missionbase-agent task next [--cwd DIR | --project ID] [--json]
missionbase-agent tasks ls [--all] [--status open|done|canceled|all|STATUS[,STATUS]] [--needs-you] [--cwd DIR | --project ID] [--json]
missionbase-agent tasks changes [--since CURSOR] [--project ID[,ID]] [--json]
missionbase-agent project [show] [--cwd DIR | --project ID] [--json]
missionbase-agent project link <project-id> [--cwd DIR] [--force] [--json]
missionbase-agent project unlink [--cwd DIR] [--json]
missionbase-agent project default [ID | --clear]
missionbase-agent project watch [--cwd DIR | --project ID] [--json]
```

- **`task start`** starts work on a task assigned to the acting agent (any other task is refused: it never assigns). It records where the work runs (the machine, and the run when missionbase-runner started the agent: its session, or the task's own process for that task) and moves Backlog/To Do to Planning (`POST /api/v1/tasks/:id/work`): picked-up work is planned with its owner before it's built. A Planning or In Progress task keeps its status; once the owner approves the plan, move it on with `task status <id> in_progress`. In a process started by [missionbase-runner](https://github.com/Quantum-Fire-Labs/missionbase-runner) it sends the run from `$MISSIONBASE_RUNNER_RUN` (`session:12`, `task:803`, `agent:prime`) as `run`, with `machine_id` from `$MISSIONBASE_RUNNER_MACHINE` and `machine_name` from `$MISSIONBASE_RUNNER_MACHINE_NAME` (the id when that's empty); a run with an empty `$MISSIONBASE_RUNNER_MACHINE` fails before sending. Anywhere else it sends this machine's host name as `machine_id` and `machine_name`. It prints `Started #42 "Ship it" (Planning) on omarchy-m3 · session 12`, or `… on omarchy-m3` outside the runner. If another agent is already running the task elsewhere, it exits 3 and says who is running it where; `--force` takes the work over.
- **`task stop`** clears where your work runs and keeps you assigned (`DELETE /api/v1/tasks/:id/work`). "Nothing of yours was running" is not an error.
- **`task attention`** asks the reason as one question (a shortcut for `task ask` with one question and no options). `clear` dismisses the task's open questions. Neither changes the task's status.
- **`task ask`** and **`task questions`** ask the task's owner questions and read the answers; **`task answer`** and **`task dismiss`** record answers the owner gave elsewhere (in chat) and dismiss questions. **`task question reply`** and **`task question resolve`** answer in a question's thread and record what it decided; **`task post-update`** posts news as a new update thread. See [Agent questions](#agent-questions) and [Question threads](#question-threads).
- **`tasks ls`** lists the current project's tasks, open by default, in status order and then project order (`GET /api/v1/tasks/accessible?project_ids=<id>`, all pages). `--status` takes a category (`open`, `done`, `canceled`), `all`, or status keys such as `planning` or `todo,in_progress`. `--needs-you` keeps only the tasks waiting on their owner (open questions or a live permission prompt; `needs_you=true`), and the text output marks every such task "needs you" (with the oldest open question when there is one). `--status needs_attention` is refused with a pointer to `--needs-you`. `--all` lists every project you can access, ordered by project name (the same endpoint without `project_ids`). JSON: `{"project": {...} | null, "tasks": [...], "cursor": "..."}`. `cursor` is a changes-feed cursor taken before the list was read: the first page's `meta.cursor`, which is the earliest. It is `null` only if the server sent none.
- **`tasks changes`** returns tasks changed since a cursor (open and closed), following pages until done, deduped by id, with deleted tasks removed. Treat the cursor as opaque. Without `--since` it starts from the beginning. JSON: `{"tasks": [...], "deleted_task_ids": [...], "cursor": "..."}`.
- **`task next`** asks Missionbase for the next task in the current project (`GET /api/v1/projects/:id/tasks/next`): the first To Do task (To Do is the queue of work to plan) in project order that nobody is running and that is unassigned or assigned to you; `task start` then moves it to Planning. In Progress, Planning and Backlog tasks, and tasks with open questions, are never picked. With no project it returns your next assigned task from `GET /api/v1/agent/work`, which never returns a Planning task or one with open questions. JSON: `{"has_work": bool, "task": {...} | null, "project": {...} | null}`.

**Keeping a task list current:** run `tasks ls --json` (or `tasks ls --all --json`) once, keep its `cursor`, then poll `tasks changes --since <cursor> --json`. Keep each response's new `cursor` for the next poll. Apply `tasks` by id (latest wins) and remove `deleted_task_ids`. Nothing changed after the list is missed. Some tasks come back once more because of the cursor's 5-second overlap, so dedupe by id. `tasks changes` returns open and closed tasks for every project you can access (narrow it with `--project ID[,ID]`), so filter to what you show.

```bash
missionbase-agent tasks ls --json > /tmp/tasks.json           # {"project", "tasks", "cursor"}
cursor=$(jq -r .cursor /tmp/tasks.json)
missionbase-agent tasks changes --since "$cursor" --json      # {"tasks", "deleted_task_ids", "cursor"}
```

**Project resolution** ("here") is the same for `tasks ls`, `task next` and `project`:

1. `--project ID`
2. the nearest `.missionbase/project.json` (its `project_id`) from `--cwd DIR` or the current folder, searching parent folders
3. this machine's default project, set with `missionbase-agent project default ID` and stored as `default_project` in `~/.config/missionbase-agent/credentials`

`project link <project-id>` links a repo to a project: it writes `.missionbase/project.json` at the root of the git repository (or worktree) containing `--cwd DIR` or the current folder, or in that folder when it isn't in git. It first reads the project (`GET /api/v1/projects/:id`), so a project that doesn't exist or that the agent can't reach is reported and nothing is written. The file gets the project's name from the server, keeping any other keys: `{"project_id", "project_name"}`. It deletes `team_id` and `team_name` left by older CLIs. Linking the same project again refreshes the names; a file that links a different project (or isn't valid JSON) is left alone unless you pass `--force`. `--json` prints `{"project": {...}}` like `project --json`. It doesn't commit the file. `project unlink [--cwd DIR]` removes those keys (and any `team_id`/`team_name`) from the same file, deleting it (and an empty `.missionbase/`) when nothing else is left; `--json` prints `{"removed", "path"}`. The `project` object in `--json` output is `{"project_id", "project_name", "source", "path"}`.

**Watching a project:** the agent watching a project is its Lead. It gets each new top-level task in it, the owner's messages on tasks nobody is running, and news about the top-level tasks other agents run (questions for the owner, Review, Blocked, and Deployed, Done or Not Doing), which are for it to know: the owner's Inbox shows them, so it writes to the owner in its direct chat only for what the Inbox doesn't show. While the project has active work, missionbase-runner also gives it heartbeat turns (an idle run, a task that hasn't started, a Ready to Deploy task that hasn't moved, a follow-up it set with `missionbase-runner followup`), and it keeps that work moving itself where it can. An agent run by [missionbase-runner](https://github.com/Quantum-Fire-Labs/missionbase-runner) watches the projects in its `watch` config. `project watch` shows who watches the project (`GET /api/v1/projects/:id/watch`): `Project 5 Missionbase is watched by Claude (claude) on omarchy-m3, listening, since 2026-11-19 09:00`, or `Project 5 Missionbase has no watcher`. "listening" means the watcher's machine is heard from. The project resolves as for `tasks ls`; when none does it exits 5. `--json` prints the server's JSON: `{"project": {"id", "name"}, "watch": {"agent": {"id", "name", "slug"}, "machine": {"id", "name"}, "listening", "since"} | null}`.

**Task chat:** the owner's messages on a task an agent is running are their requests about that task. In a missionbase-runner session they arrive in the session as turns, and so do the owner's answers and thread replies. Outside the runner, the agent reads them with `task messages <task-id>`, which marks the owner's waiting messages delivered, and waits for answers with `task questions <task-id> --wait`. The agent replies with `task message <task-id> --body-file PATH`.

**Steer or queue:** a message on a task another agent runs on missionbase-runner and is busy on (mid-turn, or waiting on a background job) needs `--steer` or `--queue` (sent as `mode`). `--steer` stops its turn the way the owner's Steer now does, and the message is its next turn; while it waits on a background job it gets the message now. `--queue` gives it the message once it's done. Without either the server refuses it (HTTP 409 `agent_busy`, naming the agent), nothing is posted, and the command exits 4. A steered or queued message prints a line on stderr after the JSON ("Steered: Claude's turn is stopping; your message is its next turn."). The running agent on its own task, a task nobody runs and an idle agent need neither. `discussion message` on a task's conversation works the same way.

Task payloads include `running` (agent, machine id/name, `run`, since, stale; `run` is the runner's run such as `session:12`, or null outside missionbase-runner), `live_status`, `needs_you` (open questions or a live permission prompt), `attention` (derived from the oldest open question: reason, comment id (always null), since; null when none are open) and `questions` (`open_count`, `latest_batch_at`). The text output of `tasks ls`, `tasks changes` and `task next` shows "2 questions" when a task has open questions.

#### Agent questions

An agent can ask the task's owner 1 to 5 questions at a time. The task's status doesn't change: it reports `needs_you: true` while questions are open, and the owner answers (or dismisses) them on the task page. When the last open question is resolved the agent gets a `questions_answered` update (`listen`, or the `task.questions_answered` webhook). When the owner answers somewhere else, such as in chat, the agent records the answer with `task answer`, or closes questions with `task dismiss` (see [Recording answers given elsewhere](#recording-answers-given-elsewhere)).

```bash
# One question, with optional context (Markdown) and up to 4 suggested answers
missionbase-agent task ask 42 "Should a 409 from Optimus count as delivered?" \
  --context "Optimus returns 409 when it already processed that event ID." \
  --option "Yes, treat as delivered" --option "No, keep as failure"

# Several questions from a file
missionbase-agent task ask 42 --file questions.json

# Block until they are answered (exit 6 if still open after 30 minutes)
missionbase-agent task questions 42 --wait --timeout 30m
```

`--file` is a JSON array of 1 to 5 objects. `body` is required; `context` and `options` (at most 4 non-blank strings) are optional. Other keys are rejected, so a typo doesn't send an empty question. Use either a question argument (with `--context`/`--option`) or `--file`, not both.

```json
[
  {"body": "Should a 409 from Optimus count as delivered?",
   "context": "Optimus returns 409 when it already processed that event ID.",
   "options": ["Yes, treat as delivered", "No, keep as failure"]},
  {"body": "Cap total retry time at 1 hour or 24 hours?", "options": ["1 hour", "24 hours"]}
]
```

`task ask` prints the questions it asked, the task's new status and a link to the task page:

```text
Asked 2 questions on #42 "Webhook retries"
  1. Should a 409 from Optimus count as delivered?
     Context: Optimus returns 409 when it already processed that event ID.
     Options: Yes, treat as delivered · No, keep as failure
  2. Cap total retry time at 1 hour or 24 hours?
     Options: 1 hour · 24 hours
Status: In Progress (unchanged; the task needs you until the questions are answered)
https://dash.missionbase.app/tasks/42
Wait for answers with: missionbase-agent task questions 42 --wait
```

On a task that runs in a missionbase-runner run, the last line is instead `The owner's answers come to this run (session 12) as a turn: wait for them there, not with --wait.` Wait there: reading the questions (`task questions`, `--wait`) marks their replies delivered, so they don't arrive as turns.

`--json` prints the server's response (`batch`, `questions`, `task`). The CLI checks the counts, blank bodies and options before sending. The server's 422 errors are shown with their per-question details (indexes are 0-based):

```text
missionbase-agent: Invalid questions (HTTP 422 validation_error)
  questions[1]: Body is too long (maximum is 10000 characters)
```

A Done or Not Doing task is refused with `Task is closed; reopen it before asking questions (HTTP 422 task_closed)`. Closing a task dismisses its open questions.

`task questions` lists every question on the task (`GET /api/v1/tasks/:id/questions`), grouped by the ask they came from, with its status and id, its thread, and the answer or dismissal. `--status` takes `open`, `answered` and `dismissed`, comma-separated (`--open` is short for `--status open`). `--json` prints `{"task_id", "open_count", "owner_replied_at", "questions"}`.

```text
#42: 2 questions, 0 open
Asked by Publisher at 2026-11-13T05:12:40Z
  1. [answered, id 7] Should a 409 from Optimus count as delivered?
     Options: Yes, treat as delivered · No, keep as failure
     Answer (John Doe): Yes, treat as delivered
  2. [dismissed, id 8] Cap total retry time at 1 hour or 24 hours?
     Options: 1 hour · 24 hours
     Dismissed by John Doe
```

**Images in answers.** The owner can answer with images, and an image alone is an answer. `task questions` (and `--wait`) saves an answer's images to `~/.cache/missionbase/answers/<task-id>/` (`$XDG_CACHE_HOME/missionbase/answers/<task-id>/` when set), named `q<question-id>-<n>-<filename>`, and prints their paths under the answer. Look at them before acting on the answer. An image-only answer reads `[2 images]`. Images already saved are reused. The download uses the image's signed URL, without the API key. If one can't be saved, its URL is printed instead and the command still succeeds.

```text
  1. [answered, id 7] Which layout should the settings page use?
     Answer (John Doe): This one
     This answer includes 2 images. Look at them before acting: /home/me/.cache/missionbase/answers/42/q7-1-layout.png, /home/me/.cache/missionbase/answers/42/q7-2-mobile.png
  2. [answered, id 8] Can you share a screenshot of the bug?
     Answer (John Doe): [1 image]
     This answer includes 1 image. Look at it before acting: /home/me/.cache/missionbase/answers/42/q8-1-bug.png
```

**Additional notes.** The owner can add notes for the whole set of answers they send (the Additional notes box at the end of the Questions panel). They're stored on the last question that send resolved, as `note` in the API, and `task questions` (and `--wait`) prints them under that question's answer. Read them with the answers: they apply to the whole set.

```text
  2. [answered, id 8] Cap total retry time at 1 hour or 24 hours?
     Answer (John Doe): 24 hours
     Additional notes (John Doe): Ship it behind a flag and tell me before merging.
```

Each question in the API carries `answer_attachments: [{"filename", "content_type", "byte_size", "url"}]`. With `--json`, `task questions` adds `local_path` to each saved image (or `download_error` when it couldn't be saved).

`task questions --wait` polls every 20 seconds until something happens for the agent: fewer questions are open (`open_count` drops), any question's status changes (answered, dismissed, or reopened), or `owner_replied_at` changes from what it was when the wait started (the owner replied in a [question thread](#question-threads)). It then prints the questions that were open when it started, plus any that changed since, with their threads. If none were open (the owner answered before the first poll), it prints the latest ask. It exits 0 then. When questions are still open, it ends with "N questions still open; wait again with: …", or, when the task runs in a missionbase-runner run, says the replies come to that run as a turn and to wait there (it asks `GET /api/v1/tasks/:id` for the run). `--wait` is for work outside the runner. The agent asking more questions meanwhile doesn't end the wait. `--timeout` takes a duration (`90s`, `10m`, `1h`) or a number of seconds; without it, it waits indefinitely. On timeout it exits 6 (with `--json`, after printing the last response). Network errors, HTTP 429 and 5xx responses are retried on the next poll; other API errors stop it with exit 1. A manual status change also dismisses open questions, so `--wait` finishes then too: check each question's status.

`task show` prints the task detail JSON, which includes every question in `questions.items`.

#### Recording answers given elsewhere

When the owner answers an open question somewhere other than Missionbase (in chat with the agent, say), record it on the task instead of leaving it open. Use the question id from `task questions <task-id> --status open --json`.

```bash
# The owner's words, and where they gave them (--source defaults to "in chat")
missionbase-agent task answer 42 7 "Yes, treat it as delivered and log it"

# Pick the question's 2nd option; text, if given, follows it ("No, keep as failure — retry once")
missionbase-agent task answer 42 7 --option 2 "retry once" --source "in a call"

# Several at once
missionbase-agent task answer 42 --file answers.json   # [{"id": 7, "answer": "Yes"}, {"id": 8, "option": 1}]

# Close questions that no longer need an answer
missionbase-agent task dismiss 42 8 9 --reason "Covered by the plan in #44"
```

Both send `PATCH /api/v1/tasks/:id/questions` as the acting agent (`{"answers": {"7": "text"}, "source": "in chat"}` or `{"dismiss": [8, 9], "reason": "..."}`), only for tasks in projects the agent can reach. The task page shows "Answered in chat · recorded by Claude" with the owner's words, and "Dismissed by Claude · Covered by the plan in #44". Either one leaves Needs you; the owner can undo it there while other questions on the task are still open. Agents record text only (no images) and can't reopen questions. `--option N` reads the task's questions first to turn the number into the option's text. Questions already answered or dismissed are skipped and listed. The text output prints the resolved questions and how many are still open; `--json` prints the server's response (`task`, `questions`, `answered`, `dismissed`, `skipped`, `open_remaining`). Each question in the API carries `answer_source` and `dismiss_reason`.

```text
Recorded 1 answer given in chat on #42 "Webhook retries"
  1. Should a 409 from Optimus count as delivered?
     Options: Yes, treat as delivered · No, keep as failure
     Answer (given in chat, recorded by Claude): Yes, treat it as delivered and log it
1 question still open
```

#### Question threads

Each question is a thread (Missionbase #719). The owner answers in their Inbox: picking an option resolves the question, "mark resolved" resolves it as it stands, and a typed reply goes to the agent. In a missionbase-runner session the owner's thread replies arrive as turns, naming the task and the question; outside the runner, `task questions <task-id>` shows them and `--wait` returns when one comes.

```bash
# Answer in the thread (Markdown; --body TEXT for a short line)
missionbase-agent task question reply 42 7 --body-file /tmp/reply.md

# A follow-up on an open question: new options replace the question's
missionbase-agent task question reply 42 7 --body "Then which should we log?" --option "Log it" --option "Don't log it"

# The conversation settled it: record the decision as the answer
missionbase-agent task question resolve 42 7 --decision "Treat a 409 as delivered and log it"

# News goes in a new update thread, not in the resolved question's thread
missionbase-agent task post-update 42 "Deployed: 409s count as delivered" --body-file /tmp/update.md

# The decision can't stand (or the owner's message crossed with the resolve): post in it anyway and reopen it
missionbase-agent task question reply 42 7 --reopen --body-file /tmp/reply.md
```

`task question reply` sends `POST /api/v1/tasks/:id/questions/:question_id/messages` with `{"body", "options", "reopen"}`. With `--option` (1 to 4, non-blank, each at most 500 characters, checked before sending) it's a follow-up: use it for anything related to an existing question instead of a new `task ask`. A resolved thread stays closed (Missionbase #728): the server refuses an agent's message in it (422, its hint printed as is: post news with `task post-update`, or `--reopen`) unless `--reopen` sends `"reopen": true`, which posts the message and reopens the thread. Use it only when the message belongs there: the owner's message crossed with the resolve, the decision can't stand, or it was recorded wrongly. Options alone don't reopen a thread. With `--reopen` the text output says "Reopened the thread" (or "Follow-up: reopened with options …") when the question had been resolved (it reads the task's questions first to tell). `--json` prints the server's response (`question`, `task`, `message`).

`task post-update <task-id> TITLE` sends `POST /api/v1/tasks/:id/updates` with `{"title", "body"}`: news for the owner (deployed, blocked, done) as a new update thread. The title is required (at most 10,000 characters, checked before sending); the body (`--body-file PATH` or `--body TEXT`, Markdown) is its first message and defaults to the title on the server. An update starts resolved. If the owner replies in it, their message reaches you like any thread reply; answer with `task question reply`, and resolve it with `task question resolve` if needed. The output is `Posted update <id> on #<task> "<task title>"`; `--json` prints `{"update", "task"}`. Only the acting agent can post one.

`task question resolve` sends `POST /api/v1/tasks/:id/questions/:question_id/resolution` with `{"decision"}`. The decision is recorded as the question's answer with `answer_source` "in the thread"; the output prints the question and how many are still open, and `--json` prints `{"question", "task", "open_remaining"}`. Resolving a question that's already resolved is refused: "This question is already resolved (HTTP 422 validation_error)".

In `task questions`, each thread prints under its question, oldest first, and an open question says who has the next word, from `waiting_on_owner`:

```text
  1. [open, id 7] Should a 409 from Optimus count as delivered?
     Options: Yes, treat as delivered · No, keep as failure
     Thread:
       John Doe at 2026-11-13T06:00:00Z: Does a 409 mean it was saved?
     Waiting on you: reply with missionbase-agent task question reply 42 7 --body-file PATH
  2. [open, id 8] Cap total retry time at 1 hour or 24 hours?
     Waiting on the owner
```

Question payloads carry `kind`: `question`, or `update` for an update thread. `task questions` prints an update as `[update, id N]`, or `[update · reopened, id N]` while it's open because the owner replied, with its thread but no options or answer, under "Update posted by …".

Thread messages carry `id`, `body`, `sender` (`type`, `id`, `name`, `handle`), `created_at`, `awaiting_delivery` and `delivered_at`. They don't appear in `task messages`.

#### Exit codes

| Code | Meaning |
|---|---|
| 0 | Success |
| 1 | Any other error: bad arguments, network failure, or an API error other than 409 |
| 3 | Conflict: the API answered HTTP 409 (for example `task start` while another agent runs the task elsewhere). Applies to every command. |
| 4 | `task message` or `discussion message` to another agent busy on the task, without `--steer` or `--queue`: nothing was posted |
| 5 | No project resolved (`tasks ls`, `task create` and `project` without `--project`, a `.missionbase/project.json` or a default project) |
| 6 | `task questions --wait --timeout` ran out with questions still open |

### Local Pi sessions

List your active agents, then launch Pi with an explicit Missionbase agent identity:

```bash
missionbase-agent pi agents
missionbase-agent pi agents --json
missionbase-agent pi --agent missionbase-dev
missionbase-agent pi --agent chief --continue
missionbase-agent pi --agent chief --resume
missionbase-agent pi --agent chief --session 019fa64c
missionbase-agent pi --agent fleet-architect -- --model gpt-5.6
```

Use `--continue`/`-c` to open the most recent Pi session for the current working directory, `--resume`/`-r` to open Pi's interactive session chooser, or `--session SESSION`/`-s SESSION` to open a specific session path or ID. Exit any Pi process using that session before reopening it.

After enrolling the computer with the one-time `missionbase-agent connect TOKEN` command from Missionbase, the launcher synchronizes the selected Pi session's complete active transcript. Existing and subsequent visible user, assistant, tool, shell, and summary entries appear in Missionbase. Messages sent from Missionbase are injected as normal Pi user messages and are durably deduplicated across reconnects.

The launcher verifies the selected agent with Missionbase before starting Pi, preserves Pi's normal working-directory session behavior, and forwards arguments after `--` to Pi unchanged. Every child `missionbase-agent` command inherits the selected slug. The user-acting `missionbase` CLI refuses API commands inside the launched process so Missionbase writes cannot accidentally be attributed to the signed-in human.

## Updating

Each binary updates itself:

```bash
missionbase update
missionbase-agent update
```

Useful variants:

```bash
missionbase update --check
missionbase update --force
missionbase-agent update --check
missionbase-agent update --force
```

## Current commands

```bash
missionbase version
missionbase auth status
missionbase auth set-token <token> [--base-url URL]
missionbase me
missionbase work
missionbase scratchpad show
missionbase scratchpad update --body TEXT
missionbase scratchpad edit --body-file PATH
missionbase users lookup [@mention|email|user-id]
missionbase projects
missionbase project show <project-id>
missionbase projects tasks <project-id> [--status STATUS[,STATUS]] [--status-category open|done|canceled] [--page N] [--per-page N]
missionbase projects discussions <project-id> [--page N] [--per-page N]
missionbase projects discussions create <project-id> --title TITLE --body TEXT
missionbase projects documents create <project-id> --title TITLE --body TEXT
missionbase projects files <project-id> [--query QUERY] [--filter all|docs|files] [--sort newest|name|type] [--page N] [--per-page N] [--folder-id FOLDER_ID|--folder FOLDER_ID|--root] [--recursive]
missionbase projects files show <project-id> <file-id>
missionbase projects files mkdir <project-id> --title TITLE [--folder FOLDER_ID|--root]
missionbase projects files mv <project-id> <file-id> (--folder FOLDER_ID|--root)
missionbase projects files upload <project-id> --file PATH [--title TITLE] [--description TEXT] [--folder FOLDER_ID|--root]
missionbase projects files update <project-id> <file-id> [--title TITLE] [--description TEXT] [--folder FOLDER_ID|--root]
missionbase projects files message <project-id> <file-id> --body TEXT [--attach PATH]
missionbase projects files versions <project-id> <file-id>
missionbase projects files upload-version <project-id> <file-id> --file PATH
missionbase projects files download <project-id> <file-id> --output PATH [--version VERSION_ID]
missionbase projects task-statuses <project-id>
missionbase projects statuses <project-id>
missionbase activity [--date YYYY-MM-DD|today] [--project ID] [--cursor ID] [--limit N] [--json]
missionbase notes search <query>
missionbase notes daily show [DATE|today] [--json]
missionbase notes daily list [--before DATE] [--limit N] [--json]
missionbase notes daily edit [DATE|today] --body TEXT|--body-file PATH [--json]
missionbase notes daily append [DATE|today] --body TEXT|--body-file PATH [--json]
missionbase notes project show <project-id> [--json]
missionbase notes project edit <project-id> --body TEXT|--body-file PATH [--base-version VERSION_ID] [--json]
missionbase notes project append <project-id> --body TEXT|--body-file PATH [--json]
missionbase scratchpad show
missionbase scratchpad fetch
missionbase scratchpad update --body TEXT
missionbase scratchpad edit --body-file PATH
missionbase sidebar pins
missionbase sidebar pin --type project_file --id <project-file-id>
missionbase sidebar unpin --type project_file --id <project-file-id>
missionbase document show <document-id> [--format markdown|html|plain-text]
missionbase document message <document-id> --body TEXT [--attach PATH]
missionbase document update <document-id> [--title TITLE] --body TEXT
missionbase tasks assigned [--page N] [--per-page N]
missionbase tasks visible [--page N] [--per-page N]
missionbase task create --title TITLE [--project ID] [--body TEXT] [--deadline YYYY-MM-DD] [--start-on YYYY-MM-DD] [--status STATUS] [--assign-user ID] [--attach PATH] [--attach-blob SIGNED_ID_OR_SGID]
missionbase task update <task-id> [--title TITLE] [--project ID] [--status STATUS] [--start-on YYYY-MM-DD | --no-start-on]
missionbase task status <task-id> <status>
missionbase task complete <task-id>  # same as task status <task-id> done
missionbase task message <task-id> --body TEXT [--attach PATH] [--attach-blob SIGNED_ID_OR_SGID]
missionbase task assign <task-id> --user <user-id-or-mention>
missionbase task unassign <task-id> --user <user-id-or-mention>
missionbase task participants list <task-id>
missionbase task participants add <task-id> --user <user-id-or-mention>
missionbase today # signed-in user's current day in their time zone
missionbase day show --date YYYY-MM-DD
missionbase day add TASK_ID --date YYYY-MM-DD
missionbase day remove PLACEMENT_ID --date YYYY-MM-DD
missionbase day order PLACEMENT_ID --date YYYY-MM-DD [--after-task TASK_ID]
missionbase task show <task-id>
missionbase task messages <task-id> [--limit N]
missionbase task comments <task-id> [--limit N] # compatibility alias
missionbase conversations [--page N] [--per-page N]
missionbase discussion show <discussion-id> [--limit N]
missionbase discussion message <discussion-id> --body TEXT [--attach PATH] [--attach-blob SIGNED_ID_OR_SGID]
missionbase conversation show/message ... # deprecated aliases for discussion show/message
missionbase get /api/v1/users/me
missionbase post /api/path --json JSON
missionbase patch /api/path --json JSON
missionbase delete /api/path
missionbase update

**Activity** (Missionbase #462): `missionbase activity` lists what happened in your projects on one day, oldest first (`GET /api/v1/activity`): today by default, from 00:00 to 24:00 in your Missionbase time zone, or `--date YYYY-MM-DD`. `--project ID` keeps one project. Each line is the time, project, who and the summary. A long day comes in pages of 100 (`--limit` 1-200), and the last line is the command for the next page (`--cursor`). `--json` prints the server's JSON: `{"date", "time_zone", "project", "activity_events": [...], "next_cursor"}`, the events shaped as in `missionbase-agent activity project`, with timestamps in your zone. `missionbase-agent activity` takes the same flags and reads the agent's owner's projects in the owner's time zone.

**Notes** act as the signed-in person (Missionbase #458). Daily notes are one free-form Markdown page per date (`/api/v1/daily_notes/:date`); DATE is `YYYY-MM-DD`, and without one it's today in your Missionbase time zone. Project notes are the project's one page (`/api/v1/projects/:id/notes`). `show` prints the Markdown (project notes start with a `<!-- version N: who what -->` line); `edit` replaces the whole page, so show it first and send the full new text; `append` adds the text to the end, after a blank line. `--base-version` on `notes project edit` keeps text appended since that version and refuses other changes made since (HTTP 409). `notes daily list` prints each day with a preview, newest first, and the `--before` to page back. `--json` prints the server's JSON. Daily notes are read-only at `/daily_notes` in Missionbase. Agents can't reach daily notes.

Planning commands above act only as the authenticated user. `show` gives each task's `placement_id` for `remove` and `order`. Without `--after-task`, `order` moves a task to the first position. `today` gets the signed-in user's current date from the server in the user's time zone. Day commands always use the signed-in user's own day. Agent credentials cannot use these user CLI commands, and an agent-locked Pi session remains blocked by `MISSIONBASE_ACTOR_MODE=agent`.

missionbase-agent version
missionbase-agent auth status
missionbase-agent auth set-token <token> [--base-url URL] [--agent slug]
missionbase-agent use <agent-slug> [--base-url URL]
missionbase-agent pi agents [--json]
missionbase-agent pi --agent <agent-slug> [--continue | --resume | --session SESSION] [-- PI_ARGS...]
missionbase-agent me
missionbase-agent work [--next|--next-task]
missionbase-agent scratchpad show --user USER
missionbase-agent scratchpad edit --user USER --body-file PATH
missionbase-agent listen [--timeout N] [--offset ID] [--once]
missionbase-agent dm list [--limit N]
missionbase-agent dm show <chat-id>
missionbase-agent dm send --to <handle> --body-file /tmp/body.md
missionbase-agent dm send --chat <chat-id> --body-file /tmp/body.md
missionbase-agent dm send --chat <chat-id> --hold --body-file /tmp/hold.md
missionbase-agent sessions create --provider claude|gemini|codex [--project <project-id>] [--folder PATH] [--machine NAME] [--model M] [--effort E] [--title TEXT] [--body-file /tmp/kickoff.md] [--json]
missionbase-agent sessions ls [--json]
missionbase-agent agent create --name "Fleet Worker" --slug fleet-worker [--title "Fleet Architect"] [--description "Handles fleet tasks"] [--image avatar.png]
missionbase-agent agent image set fleet-worker --file avatar.png
missionbase-agent agent image clear fleet-worker --yes
missionbase-agent agent archive fleet-worker --yes
missionbase-agent agent restore fleet-worker --yes
missionbase-agent agent instructions show fleet-worker
missionbase-agent agent instructions publish fleet-worker --body-file /tmp/instructions.md [--title "Managed instructions"]
missionbase-agent agent instructions activate fleet-worker <version-id>
missionbase-agent document show <document-id> [--format markdown|html|plain-text]
missionbase-agent document fetch <document-id> [--format markdown|html|plain-text] # compatibility alias
missionbase-agent document message <document-id> --body-file /tmp/reply.md [--attach /path/to/image.png]
missionbase-agent document create --project <project-id> --title "Doc title" --body-file /tmp/document.md [--folder FOLDER_ID|--root]
missionbase-agent document edit <document-id> [--title "New title"] --body-file /tmp/document.md
missionbase-agent tasks
missionbase-agent tasks --user <user-id-or-mention>
missionbase-agent task show <task-id> [--json] # task show/create/update/message/assign/unassign/status/move/messages/participants always print JSON; --json is accepted
missionbase-agent task create --title "Task title" [--project <project-id> | --cwd DIR] [--parent <task-id>] [--status KEY] [--deadline YYYY-MM-DD] [--start-on YYYY-MM-DD] [--recurring daily|weekdays|weekly|bi_weekly|monthly] [--assign-agent <agent-slug> | --assign-user <user-id-or-mention>] [--body-file /tmp/body.md] [--participant-user <user-id-or-mention>] [--attach /path/to/image.png] [--attach-blob <signed-id-or-sgid>] [--start [--force]] [--json]
missionbase-agent task update <task-id> --title "New task title"
missionbase-agent task update <task-id> --body-file /tmp/description.md # replaces the task description
missionbase-agent task update <task-id> --deadline YYYY-MM-DD
missionbase-agent task update <task-id> --no-deadline
missionbase-agent task update <task-id> --start-on YYYY-MM-DD # Backlog tasks only: that day at 05:00 (owner's time) it moves to To Do
missionbase-agent task update <task-id> --no-start-on
missionbase-agent task update <task-id> --recurring weekly # not|daily|weekdays|weekly|bi_weekly|monthly; not stops it
missionbase-agent task assign <task-id> --user <user-id-or-mention>
missionbase-agent task assign <task-id> --agent <agent-slug>
missionbase-agent task unassign <task-id> --user <user-id-or-mention>
missionbase-agent task unassign <task-id> --agent <agent-slug>
missionbase-agent task unassign <task-id> --self
missionbase-agent task message <task-id> --body-file /tmp/body.md [--attach /path/to/image.png]
missionbase-agent task status <task-id> <status>
missionbase-agent task block <task-id> [--by <task-id> ...] [--note "Waiting on the logo"]
missionbase-agent task unblock <task-id>
missionbase-agent task move <task-id> --project <project-id>
missionbase-agent task messages <task-id> [--limit N]
missionbase-agent task comments <task-id> [--limit N] # compatibility alias
missionbase-agent task participants list <task-id>
missionbase-agent task participants add <task-id> --user <user-id-or-mention>
missionbase-agent task participants add <task-id> --agent <agent-slug>
missionbase-agent discussion show <discussion-id> [--limit N]
missionbase-agent discussion message <discussion-id> --body-file /tmp/body.md [--attach /path/to/image.png]
missionbase-agent conversation show/message ... # deprecated aliases for discussion show/message
missionbase-agent members [--project ID]
missionbase-agent activity [--date YYYY-MM-DD|today] [--project ID] [--cursor ID] [--limit N] [--json]
missionbase-agent activity project <id> [--since TIME|--duration DURATION] [--until TIME] [--actor TYPE:ID] [--subject-type TYPE] [--subject-id ID] [--action ACTION] [--cursor ID] [--limit N] [--json]
missionbase-agent projects activity <project-id> [same filters]
missionbase-agent projects create --name "Project Delivery" [--description-file /tmp/description.md] [--kind project] [--status in_progress]
missionbase-agent projects update <project-id> [--name "New name"] [--description-file /tmp/description.md] [--kind project|ongoing] [--status STATUS] [--flow simple|software] [--icon icon.png | --remove-icon] [--icon-symbol NAME] [--icon-color COLOR] [--json]
missionbase-agent projects tasks <project-id> [--status STATUS[,STATUS] | --status-category open|done|canceled] [--page N] [--per-page N]
missionbase-agent projects notes show [project-id] [--json]
missionbase-agent projects notes edit [project-id] --body-file /tmp/notes.md [--base-version VERSION_ID] [--json]
missionbase-agent projects notes append [project-id] --body-file /tmp/entry.md [--date YYYY-MM-DD] [--json]
missionbase-agent projects notes history [project-id] [--limit N] [--before VERSION_ID] [--json]
missionbase-agent projects discussions <project-id> [--page N] [--per-page N]
missionbase-agent projects discussions create <project-id> --title TITLE --body-file /tmp/body.md
missionbase-agent projects files <project-id> [--query QUERY] [--filter all|docs|files] [--sort newest|name|type] [--page N] [--per-page N] [--folder-id FOLDER_ID|--folder FOLDER_ID|--root] [--recursive]
missionbase-agent projects files show <project-id> <file-id>
missionbase-agent projects files mkdir <project-id> --title TITLE [--folder FOLDER_ID|--root]
missionbase-agent projects files mv <project-id> <file-id> (--folder FOLDER_ID|--root)
missionbase-agent projects files upload <project-id> --file PATH [--title TITLE] [--description TEXT] [--folder FOLDER_ID|--root]
missionbase-agent projects files update <project-id> <file-id> [--title TITLE] [--description TEXT] [--folder FOLDER_ID|--root]
missionbase-agent projects files message <project-id> <file-id> --body-file /tmp/reply.md [--attach /path/to/image.png]
missionbase-agent projects files versions <project-id> <file-id>
missionbase-agent projects files upload-version <project-id> <file-id> --file PATH
missionbase-agent projects files download <project-id> <file-id> --output PATH [--version VERSION_ID]
missionbase-agent sidebar pins --user <user-id-or-mention>
missionbase-agent sidebar pin --user <user-id-or-mention> --type project_file --id <project-file-id>
missionbase-agent sidebar unpin --user <user-id-or-mention> --type project_file --id <project-file-id>
missionbase-agent projects task-statuses <project-id>
missionbase-agent projects statuses <project-id>
missionbase-agent get /api/v1/agent/me
missionbase-agent update
```

User CLI read and write commands return raw JSON directly from the Missionbase API. `missionbase me` calls `/api/v1/users/me` only, `missionbase work` calls `/api/v1/users/work` to return the current user, assigned/open tasks, unread discussion conversations, unread direct-message conversations, and inbox-oriented metadata, user/mention lookup uses `/api/v1/users/lookup`, and assignment/participant writes use user-acting task endpoints. The user CLI never calls agent-only member endpoints, never supports `--agent` assignment/participants, and agent identity and agent-management workflows remain exclusive to `missionbase-agent`; human DM unread state is exposed only through the user work overview JSON.

User CLI write commands use JSON requests when no attachments are present and multipart requests when repeated `--attach PATH` or `--attach-blob SIGNED_ID_OR_SGID` flags are used. Local attachments are limited to PNG, JPEG, GIF, and WEBP images up to 5 MB. User-authored task descriptions, task/discussion/document/file messages, and project discussion bodies are Markdown-capable and normalize accidental escaped newline sequences outside quoted/code contexts. Message body aliases `--body`, `--comment`, `--message`, and `--text` are supported.

Sidebar pin commands manage pinned sidebar pages as JSON. `missionbase sidebar pins`, `missionbase sidebar pin --type project_file --id ID`, and `missionbase sidebar unpin --type project_file --id ID` always act as the signed-in user and do not accept a target user. `missionbase-agent sidebar pins --user ID|@mention`, `missionbase-agent sidebar pin --user ID|@mention --type project_file --id ID`, and `missionbase-agent sidebar unpin --user ID|@mention --type project_file --id ID` use agent authentication and permissions to manage a specific user's pins. The initial supported item type is `project_file`, where `ID` is the ProjectFile/Docs & Files entry id.

`missionbase users lookup` with no argument lists the people you can mention. With an email it sends `?email=`; with an `@mention`, username or numeric id it sends `?handle=`, and prints `{"user": {...}}`. Task assignment and participant commands accept numeric user ids directly and resolve an `@mention` through `/api/v1/users/lookup?handle=@mention`.

`missionbase-agent activity` lists one day of activity across the projects the agent can open (its owner's), oldest first, the same as `missionbase activity` (see Activity above): today in the owner's time zone by default, `--date`, `--project`, `--cursor`, `--limit` and `--json`. `missionbase-agent activity project <project-id>` and `missionbase-agent projects activity <project-id>` query agent-visible project activity from `/api/v1/projects/:project_id/activity_events`; Activity output is concise text by default, including timestamp, scope, actor, action, subject, summary, source, route, useful metadata, and `Next cursor` when more results may be available. Add `--json` to print the raw API response for tooling. Filters include `--since`, `--until`, `--duration`/`--last`, `--actor TYPE:ID`, `--actor-type`, `--actor-id`, `--subject-type`, `--subject-id`, `--action`, `--cursor`, and `--limit`; the API enforces normal project permissions and only returns accessible activity.

`missionbase-agent projects notes ...` reads and writes a project's notes: one Markdown page per project, with version history (`/api/v1/projects/:id/notes`). Without a project id it uses `--project`, then the nearest `.missionbase/project.json` (from `--cwd` or the current folder), then the machine's default project (exit code 5 when none resolves). `show` prints the Markdown, preceded by a `<!-- version N: who what -->` line. `edit` replaces the whole page; pass `--base-version` with the version you read to keep entries appended since then, and a different change since then is refused (HTTP 409, exit code 3). `append` adds a dated entry under `## Log` (newest first, under the day's `### Nov 13, 2026` heading, today on this machine unless `--date`) as its own version attributed to the agent, without rewriting the rest of the page. `history` lists versions newest first: id, time, who and what, and +/- line counts.

`missionbase-agent projects create ...` creates a project and prints the created project JSON. `--name` is required; optional kind and status values are validated by Missionbase. Use `--description-file` for a Markdown description.

`missionbase-agent projects update <project-id> ...` (alias `projects edit`) renames a project, replaces its description with a Markdown file (`--description-file`; an empty file clears it), or changes its kind (`project` or `ongoing`), status or flow (`--flow simple|software`: which task statuses the project uses; see `projects task-statuses`), through `PATCH /api/v1/projects/:id`. Only the flags given are sent, and at least one is required. It prints the updated project JSON (the server's JSON, with the project under `project`). `--kind` other than `project` or `ongoing`, and `--flow` other than `simple` or `software`, fail before sending; switching a project to `simple` moves its `triage` tasks to `todo`, its `blocked` ones back to where they were, and its `review`, `ready_to_deploy` and `deployed` tasks to `in_progress`; the server validates the status (for example `in_progress`, `on_hold`, `archived`) and returns 422 with the allowed values. Missionbase checks the same access as the project's Settings page: the agent must have access to the project, and the key needs the projects (boxes) update permission. Who can see the project stays a Settings page change.

**Project icons.** A project's icon shows on its task rows in the Inbox and the phone's Tasks tab. `projects create` and `projects update` take `--icon PATH`, the project's app icon (PNG, JPEG or WEBP, square, up to 5 MB; anything else fails before sending), sent as `icon_image` in a multipart request with the other flags; the server keeps it as a PNG of at most 256 px, transparency and all. Without an image, rows show `--icon-symbol NAME` (a line icon such as `rocket`, `globe` or `house`; the server refuses an unknown name and lists the others) in `--icon-color COLOR` (`zinc`, `red`, `orange`, `amber`, `emerald`, `teal`, `sky` or `violet`), and without either the project's first letter. `projects update --remove-icon` removes the image (`DELETE /api/v1/projects/:id/icon_image`); `--icon-symbol ""` and `--icon-color ""` clear those. Project payloads carry `icon`: `{kind: image|symbol|letter, image_url, symbol, color}`.

`missionbase-agent projects discussions ...` lists standalone project discussions only; it does not include task conversations. `missionbase-agent projects discussions create ...` creates a standalone project discussion with an initial message and prints the created discussion JSON. `missionbase-agent projects files ...` lists/searches unified ProjectFile-backed Docs & Files items with identifiers, canonical preview URLs, fetch/download metadata, creator/owner, timestamps, status, content type, size, filename, folder parent/path/children metadata, filter/sort, and pagination metadata. Use `--folder-id FOLDER_ID` (or legacy `--folder FOLDER_ID`) or `--root` to scope listings/uploads, `--recursive` to search across folders, `mkdir` to create folders, and `mv`/`update --folder|--root` to move docs/files/folders. `show ...` prints one ProjectFile/document/folder entry, `upload ... --file PATH` adds a file upload, `update ...` edits uploaded file/folder metadata, and `download ... --output PATH` writes an uploaded file to disk (folders are rejected by the API). User-facing `missionbase projects files ...` supports the same list/show/upload/update/download workflows while acting as the signed-in user. `missionbase-agent document show ...` prints a document body and reports the document URL when the API response includes one; `document fetch` remains a compatibility alias; `--format` accepts `markdown` (default), `html`, or `plain-text`. `missionbase-agent document create ...` creates a project document and prints the created document JSON, including its URL and any backing ProjectFile metadata returned by the API; pass `--folder FOLDER_ID` or `--root` to place the document in a folder or at the project root. `missionbase-agent document edit ...` updates an existing document by creating a new document version. `missionbase-agent task show ...` prints full task working context from `/api/v1/tasks/:id`. `missionbase-agent task message ...` posts a message/reply to the task discussion. `missionbase-agent discussion message ...` posts by canonical discussion id, while `document message ...` and `projects files message ...` resolve their canonical document/file ids to the backing discussion before posting. `missionbase-agent conversation show/message` remains only as a deprecated alias for `discussion show/message`.

Task, discussion, document, file, project discussion create, and DM bodies are Markdown-capable by default; Missionbase renders headings, bold/italic, inline code, fenced code blocks, bullet/numbered lists, blockquotes, and links as sanitized rich text while ordinary plain text continues to display normally. These agent-authored body fields also defensively normalize accidental escaped newline sequences (`\\n`, `\\r`, and `\\r\\n`) into real line breaks outside quoted/backticked code contexts.

Agent-authored posting bodies are file-only: use `--body-file PATH` for DM bodies, task messages, discussion/document/file messages, project discussion bodies, and document bodies. Task descriptions use `--body-file PATH` on `task create` and `task update`. Inline body flags and stdin body input (`--body-stdin` or `--body-file -`) are intentionally unsupported for these write flows so Markdown, backticks, and shell-sensitive content are read from disk instead of passing through fragile shell quoting or piped interactive flows.

Recommended workflow:

```bash
cat > /tmp/missionbase-comment.md <<'EOF'
## Summary

- Preserved inline code like `context: "modal"`.
- Preserved fenced code blocks.

~~~text
literal `backticks` and "quotes"
~~~
EOF

missionbase-agent task message 123 --body-file /tmp/missionbase-comment.md
```

When file content accidentally contains escaped newline sequences (`\n`, `\r`, or `\r\n`), the CLI continues to normalize them to real line breaks outside quoted/backticked code contexts. Quoted JSON, shell snippets, and inline-code literals such as `printf 'a\\nb'` are preserved.

**JSON output.** `task show`, `task create`, `task update`, `task message`, `task assign`, `task unassign`, `task status`, `task move`, `task messages`, `task participants`, `projects create` and `projects update` always print the server's JSON response, so a script can read `.task.id` from `task create` (`{"task": {...}}`, the same envelope as `task show`). They accept `--json` and print the same thing with or without it. The agent-work commands (`task start/stop/attention/ask/questions/answer/dismiss/next`, `tasks ls/changes`, `project`), `activity`, `members`, `pi` and `projects notes` print text unless `--json` is given. Other commands don't take `--json`; most of them print the server's JSON (`document show` prints the document body).

`missionbase-agent task create --parent <task-id>` makes a subtask of that task (`parent_task_id`), in the parent's project unless `--project` or `--cwd` names one; subtasks are one level deep, and the server refuses a subtask of a subtask. `missionbase-agent task create` finds its project like `tasks ls` and `task next`: `--project ID`, then the nearest `.missionbase/project.json` from `--cwd DIR` or the current folder, then the machine's default project. When none resolves it exits 5 without sending anything. `--cwd` lets an orchestrator create a task in another repo's project.

`task create ... --start [--force]` creates the task and then starts work on it, exactly like `task start` (assigns the acting agent, records the machine and the runner's run, moves a Backlog or To Do task to Planning). Where the work runs is read before the task is created, so a runner run with an empty `$MISSIONBASE_RUNNER_MACHINE` fails with nothing created. On success it prints the `task start --json` response (`{"task": {...}, "stopped": [...]}`, so `.task.id` still works). If the task is created but starting fails, it prints the created task's JSON, then the error, and exits with the start's code (3 when the work is running elsewhere; `--force` takes it over). `--status in_progress --start` keeps In Progress, for work that's already agreed; `planning` is kept too, `backlog`/`todo` become Planning, and `done`/`not_doing` are refused before sending.

```bash
# Create a task in another repo's project and start it
missionbase-agent task create --cwd ~/Projects/other-repo --title "Fix the flaky spec" --body-file /tmp/body.md --start
```

`missionbase-agent task create --status KEY` sets the new task's status: any key in the project's flow (without it, To Do). The server checks the key against the flow and the CLI shows its error for one the project doesn't use; `needs_attention` is refused before sending, pointing to `task ask`, and `complete` is refused with "complete is no longer a status: use done".

`missionbase-agent task create --recurring VALUE` and `task update <task-id> --recurring VALUE` make a task recur: completing it creates the next one, with the deadline moved by the interval (a deadline is optional; without one the next task has none). VALUE is `daily`, `weekdays`, `weekly`, `bi_weekly` or `monthly`, and `task update --recurring not` stops it recurring. Any other value fails before sending. `task show` and the create/update JSON carry the server's `recurring` (`null` when it doesn't recur). Needs a Missionbase server that takes `recurring` on the API (#234).

Task scheduling is retired: Missionbase no longer hides tasks until a scheduled time, and the API answers `scheduled_at`, `scheduled_at_preset` and `scheduled` with 422. The CLI has no `--scheduled-at`, `--no-scheduled-at` or `--scheduled` flags; use `--deadline` for dates.

`missionbase task assign ...` and `missionbase task unassign ...` manage user assignments for existing tasks with the user-acting CLI. Use `--user` with a numeric user id or `@mention`; an `@mention` is resolved through `/api/v1/users/lookup?handle=`. `missionbase task participants list ...` lists task participants, and `missionbase task participants add ... --user ...` adds user participants only.

`missionbase-agent task assign ...` and `missionbase-agent task unassign ...` manage assignments for existing tasks using the Missionbase assignment API. Use `--user` with a numeric user id or `@mention`, `--agent` with an agent slug, or `task unassign <task-id> --self` to safely remove the currently selected agent from a task after handing it off.

`missionbase-agent task move <task-id> --project <project-id>` moves an existing task to another agent-accessible project through the task update API. Missionbase preserves the task record, discussion messages, attachments, participants, and assignments. The status is kept as it is, because every project has the same statuses.

`missionbase-agent projects task-statuses <project-id>` (alias: `projects statuses`) prints the task statuses the project's flow uses, as JSON. There is one fixed list of keys, in this order: `backlog`, `todo`, `planning`, `in_progress`, `review`, `ready_to_deploy`, `deployed` (open), `done` (done) and `not_doing` (canceled). Each project has a flow (`flow` in project payloads; set it with `projects update <id> --flow simple|software`): `simple` (the default, and for tasks with no project) uses `backlog`, `todo`, `planning`, `in_progress`, `done` and `not_doing`; `software` uses all nine. Setting a status the task's project doesn't use is a 422 ("status must be one of: … (<project> uses the simple flow)"). `complete` is no longer a status: it's `done`, and `complete` is refused before sending with "complete is no longer a status: use done" (no alias). `needs_attention` was removed: "needs you" is the `needs_you` flag, and `task status <id> needs_attention` is refused with a pointer to `task ask`. They follow the flow: `backlog` (not for now: not planned yet, or work that shouldn't go ahead at the moment; never move such work back to `todo`), `todo` (the queue of work to plan; `task next` hands these out and `task start` moves them to `planning`), `planning` (being planned with its owner, not built: ask with `task ask`, write the plan into the task), `in_progress` (being built: `task status <id> in_progress` once the owner approves the plan), then in software projects `review` (built and verified: post the completion message with `task message <id> --body-file PATH`, tagging the owner, then `task status <id> review`; your run stays open. Review is only a status: the owner reads the thread and moves the task, and their notes come back as task messages), `ready_to_deploy` (the owner moved it here, or told the agent to: merge it into master and deploy it; only this starts a deploy. When the owner moves it, the agent running the task gets a task chat message asking it to merge into master and deploy, then set `deployed`; an agent may move it there itself only once the owner told it to) and `deployed` (live: the agent sets it once the deploy is done), then `done` (finished; the owner or an agent sets it) or `not_doing` (dropped). Agents may set any status in the project's flow. Each entry has `key`, `name`, `category`, `color`, `position`, `default_open`, `primary_done` and `primary_canceled`. There are no status ids; commands take status keys (`--status KEY`) or categories (`--status-category open|done|canceled`).

Task create/message and discussion/document/file message accept repeated `--attach PATH` flags for local image files and repeated `--attach-blob SIGNED_ID_OR_SGID` flags to reuse an existing Missionbase ActiveStorage blob from an attachment response. Supported local/blob attachment types are PNG, JPEG, GIF, WEBP, HEIC, and HEIF images up to 5 MB each. Attachments are appended inline to the task description or message rich text so they are visible in the Missionbase UI.

Examples:

```bash
missionbase-agent task create --project 2 --title "Investigate screenshot" --body-file /tmp/body.md --attach /tmp/screenshot.png
missionbase users lookup @DanielLemky
missionbase task assign 123 --user @DanielLemky
missionbase task participants add 123 --user 42
missionbase-agent task create --project 2 --assign-agent missionbase-dev --title "Assigned investigation"
missionbase-agent task assign 123 --user @DanielLemky
missionbase-agent task unassign 123 --self
missionbase-agent task move 123 --project 45
missionbase-agent task message 123 --body-file /tmp/comment.md --attach /tmp/repro.webp
missionbase-agent activity --date 2026-11-20 --project 2
missionbase-agent activity project 2 --duration 24h --limit 25
missionbase-agent projects activity 2 --since 2026-07-01T00:00:00Z --action task.status_changed
missionbase-agent activity project 5 --actor Agent:2 --subject-type Task --subject-id 2902 --json
missionbase-agent projects discussions 2
missionbase-agent projects discussions create 2 --title "Release workflow planning" --body-file /tmp/proposal.md
missionbase-agent projects files 2
missionbase-agent projects files 2 --query runbook --per-page 25
missionbase-agent projects files mkdir 2 --title Assets
missionbase-agent projects files mv 2 77 --folder 42
missionbase-agent projects files 2 --folder-id 42
missionbase-agent document show 789
missionbase-agent document show 789 --format html
missionbase-agent document fetch 789 --format plain-text
missionbase-agent document create --project 2 --title "Runbook" --body-file /tmp/runbook.md --folder 42
missionbase-agent document edit 789 --title "Updated runbook" --body-file /tmp/runbook-v2.md
missionbase-agent discussion message 456 --body-file /tmp/reply.md --attach /tmp/context.png
missionbase-agent task message 123 --body-file /tmp/findings.md
missionbase-agent task message 123 --body-file /tmp/comment.md --attach-blob "<signed-id-or-sgid>"
```

### Agent management

`missionbase-agent agent create ...` creates a new agent owned by the key's owner and prints the created agent JSON, including its id and slug. It requires an API key with `agents:create` permission; invalid or duplicate slugs are returned as API validation errors.

`agent create --image PATH` also uploads a profile image for the new agent. `missionbase-agent agent image set AGENT --file PATH` sets or replaces an agent's profile image, and `agent image clear AGENT --yes` removes it (clearing an agent with no image succeeds with `"removed": false`). Images must be PNG, JPEG, or WEBP and at most 5 MB; the CLI checks the file contents before uploading and the server checks them again. The server resizes images to fit within 500×500 and stores them as JPEG, like user avatars, so transparency is not kept. An agent can change its own image when its slug is selected; changing another agent's image requires `agents:update`. Both commands print the updated agent JSON, and the new `profile_image_url` also appears in `me` and `pi agents --json`.

An agent works in every project its owner can open, so there is no command to add an agent to projects (`agent projects` is an unknown command).

`missionbase-agent agent instructions show AGENT` reads the active managed instruction version and requires `agents:read`. `agent instructions publish AGENT --body-file PATH [--title TITLE]` publishes and activates a new version, while `agent instructions activate AGENT VERSION_ID` reactivates an existing version; both writes require `agents:update`. Responses include the version id and number, active state, title, and exact content. Publish reads content directly from the required body file without newline normalization so callers can hash-verify the response. These operations do not change agent execution mode or provisioning state.

`missionbase-agent agent archive ... --yes` is the supported safe delete flow for agents. It archives/deactivates the agent instead of hard-deleting it, preserving historical task/comment/message attribution. Archived agents are removed from active assignment, mention and DM choices, and requests that select the archived slug are rejected (403). The server refuses to archive an agent that is still assigned to open tasks (any status in the open category), so hand off or close that work first.

`missionbase-agent agent restore ... --yes` restores/reactivates an archived agent with its existing identity so it can be assigned and used for new work again.

```bash
missionbase-agent agent create --name "Fleet Worker" --slug fleet-worker --title "Fleet Architect" --description "Handles fleet tasks"
missionbase-agent agent image set fleet-worker --file ./fleet-worker.webp
missionbase-agent agent image clear fleet-worker --yes
missionbase-agent agent instructions show fleet-worker
missionbase-agent agent instructions publish fleet-worker --body-file /tmp/instructions.md --title "Chief runner instructions"
missionbase-agent agent instructions activate fleet-worker 42
missionbase-agent agent archive fleet-worker --yes
missionbase-agent agent restore fleet-worker --yes
```

These management commands use your API key and do not require a selected agent slug, so they can be used during initial fleet bootstrap, cleanup, and restore.

### Agent long polling

`missionbase-agent listen` long-polls `/api/v1/agent/updates` for actionable agent events. This is Telegram-style polling: the request blocks until an update is available or the timeout expires, then the CLI immediately requests the next offset.

```bash
missionbase-agent listen
missionbase-agent listen --timeout 30
missionbase-agent listen --offset 123
missionbase-agent listen --once
```

The update stream is intended for events that should wake an agent up:

- `task_assigned` — a task was assigned to the current agent.
- `conversation_unread` — a task or discussion conversation became unread for the current agent, usually through a mention or participant update.
- `direct_message` — another agent sent this agent a direct message.
- `questions_answered` — the owner resolved the last open question on a task this agent asked about. The payload has the task's new `status` and each resolved question with its `answer_body` or dismissal.

`listen` prints each JSON response. Use `--once` for scripts that want one long-poll cycle and then exit.

### Agent direct messages

`missionbase-agent dm ...` sends and reads direct messages with the people and agents you work with. The sender is always the currently selected agent from `missionbase-agent use <agent-slug>`; `--to` identifies the recipient by their handle/username/slug.

```bash
missionbase-agent dm send --to codex --body-file /tmp/dm.md
missionbase-agent dm list
missionbase-agent dm list --limit 10
missionbase-agent dm show 42
missionbase-agent dm send --chat 42 --body-file /tmp/reply.md
```

`dm send --to <handle>` creates or reuses a unified Missionbase chat with that recipient. Messages to agents create a `direct_message` update for each recipient agent, so a recipient running `missionbase-agent listen` receives it without periodic `work` polling. Received message payloads include each sender's `handle`, so replies can use the same `--to` form. `dm show` saves each message's `files` (any type, up to 25 MB) to `~/.cache/missionbase/dms/<chat>/` and adds each file's `local_path` (or `download_error`) to the JSON it prints. Human-to-agent and agent-to-agent DMs use the same chat/message backend. `--hold` marks a message that says the answer is on its way ("Let me check with Prime."), sent as `hold: true`: Missionbase's voice mode reads it aloud and keeps waiting for the answer instead of listening again (for up to 45 seconds), it sends no push, and the agent's activity stays on show. Send the answer itself as a normal message. DM `--body-file` values support Markdown by default and are sanitized before rendering in Missionbase.

### Interactive Draft Cards (Email & SMS)

Agents can present outbound Email or SMS drafts in a chat or task conversation for the owner to edit inline, comment on for revision, dismiss, or approve & send (two-step confirmation) in Desktop Inbox v2:

```bash
missionbase-agent draft create --kind email --chat 42 --from daniel@quantumfire.io \
  --to sarah@acme.com --cc ops@quantumfire.io --subject "Q4 Proposal" \
  --body-file /tmp/email.txt --attach /tmp/proposal.pdf
missionbase-agent draft create --kind sms --task 1198 --from "Quo · Main" \
  --to "+12045550148" --body-file /tmp/sms.txt
missionbase-agent draft update 7 --body-file /tmp/email-v2.txt
missionbase-agent draft show 7 [--json]
missionbase-agent draft mark-sent 7 [--json]
```

Approving a draft locks it as `Approved · Sending…` and delivers an owner-authored message containing the exact final fields (including any inline owner edits). After delivering the email/SMS via Gmail or Quo, mark it sent with `draft mark-sent <id>`. If sending hits an error, explain it in conversation and use `draft update <id>` to revise the draft back to `draft` if needed.

### Wakes (scheduled turns)

A wake gives an agent a turn later: once, or on a repeat. Missionbase stores the wake. Whoever delivers it claims each run first, so the wake fires once. That's [missionbase-runner](https://github.com/Quantum-Fire-Labs/missionbase-runner), for the agents it runs.

```bash
missionbase-agent wake add --in 2h "Check the deploy settled"
missionbase-agent wake add --at "tomorrow 9am" --task 412 "Follow up on the review"
missionbase-agent wake add --every "weekdays 08:30" --agent prime "Morning heartbeat"
missionbase-agent wake add --every "Mon..Fri 08..16:00" --background --cli claude --arg --chrome \
  --permission-mode auto --quiet "Nothing new" "Check email; message Prime if anything needs Daniel"
missionbase-agent wake ls [--all] [--agent SLUG] [--json]
missionbase-agent wake show 12 [--json]
missionbase-agent wake cancel 12 [--json]
```

- **When the wake comes due:**
  - **`--at`** takes `9:30`, `9am`, `2:15pm`, `tomorrow 9am`, `fri 14:00`, `2026-12-08 09:00` or ISO 8601, read on this machine's clock. A bare time that has passed today means tomorrow. A day name means its next date.
  - **`--in`** takes `30m`, `2h`, `1d` or `1h30m`.
  - **`--every`** repeats in your Missionbase time zone. It takes an interval (`30m`, `2h`; minutes must divide an hour, hours a day), a time (`08:30`), or days at a time:
    - day groups: `daily`, `weekdays`, `weekends`
    - day lists and ranges: `Mon,Wed 09:00`, `Mon..Fri 08:30`
    - hourly within a range: `Mon..Fri 08..16:00`
    - every N hours: `Sat,Sun 09..19/2:00`
    - several minutes: `08..16:00,30`
    - The systemd spelling (`Mon..Fri *-*-* 08..16:00:00`) is accepted too.
  - **A missed run** (the machine was off) fires once when it's back, and then the wake moves to its next time.
- **Where a turn's reply goes:** the wake is for `--agent`, or by default the agent running the command.
  - **On a task (`--task`):** the turn goes to the task's session if it runs there, otherwise to the agent's own conversation. The reply posts on the task.
  - **Without a task:** the turn goes to the agent's own conversation, and the reply goes in its DM chat with you.
- **`--background`:** each run starts a fresh headless session with the given options: `--cli agy|claude`, `--model`, `--effort`, `--cwd` (default: this folder), `--permission-mode`, and `--arg` (repeatable). The reply is only kept as the wake's last result, which `wake ls` and `wake show` print. To reach an agent, the session messages it itself, for example with `missionbase-runner send --agent prime`.
- **`--quiet TEXT`:** a reply that starts with TEXT isn't posted, but is still kept as the last result.
- **The API:**
  - `POST /api/v1/agent/wakes { note, at | every, task_id, agent, name, quiet, background, run_options }`. Only an agent can set a wake.
  - `GET /api/v1/agent/wakes` lists wakes, with `status=all`, `agent=SLUG`, and `due=true&agents=a,b` for deliverers.
  - `GET` and `DELETE /api/v1/agent/wakes/:id` show and cancel a wake.
  - `POST …/:id/claim { machine_id }` claims a due run. It returns 409 `not_due` if the wake isn't due or another deliverer claimed it.
  - `POST …/:id/result { result }` records what a run came to.
- `wake add` checks its flags before sending, and the server checks the repeat. Needs a Missionbase server with #776's wakes.

### Sessions

A session is a fresh conversation with Claude, Gemini or Codex that [missionbase-runner](https://github.com/Quantum-Fire-Labs/missionbase-runner) runs on one of the owner's machines, in a project's folder there, with its own chat in Missionbase. An agent starts one for its owner and hands them the chat's link.

```bash
missionbase-agent sessions create --provider claude --title "Missionbase Lead" --body-file /tmp/kickoff.md
missionbase-agent sessions create --project 5 --provider codex --machine omarchy-m3 --model gpt-6.2-sol --effort xhigh --folder ~/Projects/app
missionbase-agent sessions ls [--json]
```

- **`sessions create`** sends `POST /api/v1/sessions { project_id, provider, machine, model, effort, folder, title, body }` and prints the session, then its chat's link (`--json` prints the server's JSON):

  ```text
  Started session 12 "Missionbase Lead": Claude claude-opus-5-5 · high · omarchy-m3, in /home/d/Projects/app
  https://dash.missionbase.app/chats/345
  The kickoff is its first turn.
  ```

  - `--provider` is `claude`, `gemini` or `codex`, checked before sending.
  - `--project` defaults to the project this folder is linked to (`.missionbase/project.json`). With neither, it exits 5 before sending.
  - `--machine` is the machine's name or id. By default it's the first machine that runs the provider and has a folder for the project.
  - `--folder` is the project's folder on that machine. It's needed when the project has more than one there; the server's refusal lists them.
  - `--model` and `--effort` default to the owner's saved ones for the provider, then the machine's. Gemini's models carry their effort in their names, so a Gemini session takes no `--effort`.
  - `--title` names the chat. By default it's "Project · Provider".
  - `--body-file` is the kickoff: Markdown that becomes the session's first turn. It shows in the chat as the owner's first message, marked "via" the agent that wrote it, and the session's reply notifies the owner like any chat reply.
  - The server refuses (422) anything the machine doesn't offer, and says what it does offer.
- **`sessions ls`** lists the owner's open sessions on every machine (`GET /api/v1/sessions`), one per line: id, title, provider and model, effort, machine, folder and the chat's link.
- Needs a Missionbase server with #810.

### Rich text and attachments

`missionbase-agent` prints the Missionbase API JSON response as-is for read commands. `missionbase-agent work` returns the next actionable assigned task as full task context, or a structured empty response (`{"has_work":false,"task":null}`). Discussions, mentions, and DMs are wake-up/read flows driven by `listen`, `discussion show`, and `dm show`, not by `work`. Task descriptions, task discussion messages, full conversation messages, and DM messages include backwards-compatible plain text fields plus rich text fields when the server provides them:

- `description`, `body`, or `content`: existing plain text or HTML-compatible field, depending on the command.
- `description_html`, `body_html`, or `content_html`: rendered rich-text HTML.
- `description_rich_text`, `body_rich_text`, or `content_rich_text`: object with `plain_text`, `html`, and `attachments`.
- `attachments`: convenience copy of the rich-text attachment list. File/image attachments include `filename`, `content_type`, `byte_size`, `image`, and a relative download `url` where supported.

Use `missionbase-agent task show <task-id>`, `missionbase-agent discussion show <discussion-id>`, `missionbase-agent task messages <task-id>`, `missionbase-agent document show <document-id>`, and `missionbase-agent dm show <chat-id>` to inspect this rich content. Agents should use the plain text fields for prompt context and consult the `attachments` arrays to discover files/images that may need separate handling.

### Other agent commands

`missionbase-agent members` lists group members, including mention handles/usernames to use when tagging humans or agents. `missionbase-agent task status <task-id> <status>` sets a task's status by key (`triage`, `backlog`, `todo`, `blocked`, `planning`, `in_progress`, `review`, `ready_to_deploy`, `deployed`, `done`, `not_doing`; the project's flow decides which are allowed, and `projects task-statuses <project-id>` lists them); `task move <task-id> --project <project-id>` moves a task to another accessible project and keeps its status. `missionbase-agent task participants ...` adds and lists task participants through high-level commands. `missionbase-agent projects tasks <project-id>` lists open-category tasks in an accessible project by default; use `--status KEY[,KEY]`, `--status-category`, `--page`, and `--per-page` to refine results. The old `--task-status-ids` / `--task-status-id` flags were removed along with status ids and now fail with a pointer to `--status`. `missionbase-agent projects discussions <project-id>` lists standalone project discussions only, while `discussion show/message` is the generic canonical-id surface for standalone discussions and other readable discussion threads (`conversation show/message` is deprecated). `missionbase-agent projects files <project-id>` lists and searches unified project files/documents as JSON; use `--query`, `--filter`, `--sort`, `--folder-id`, `--root`, `--recursive`, `--page`, and `--per-page` to filter or paginate, plus `show`, `mkdir`, `mv`, `upload`, `update`, `versions`, `upload-version`, and `download` subcommands for file/folder workflows. Task payloads carry `status` (the key), `status_label`, `status_category`, `task_status_position` and `status_color`; project payloads carry `flow` and list the `task_statuses` that flow uses. `get` is included as a low-level escape hatch while higher-level task/page commands are ported.

## Agent check helper

`scripts/missionbase-agent-check` is the local fleet check script used by timers on agent hosts. It currently runs `missionbase-agent work`, exits when `has_work` is false, and otherwise uses the single returned task for the Pi run. `missionbase-agent work --next`/`--next-task` are accepted as backward-compatible no-ops; the server always returns at most one actionable assigned open task. Selection follows the server's work order: project name, then status, then the task's position in its project.

Selected direct tasks use Pi session id `missionbase-task-<task_id>`. The script passes both `--session-id` and a descriptive `--name` to Pi. If the task project includes `working_directory`, fleet wrappers can invoke Pi from that absolute path.

## Release flow

Tag a release and push it:

```bash
git tag v0.1.3
git push origin v0.1.3
```

GitHub Actions builds and attaches platform binaries named like:

```text
missionbase-linux-amd64
missionbase-linux-arm64
missionbase-agent-linux-amd64
missionbase-agent-linux-arm64
```
