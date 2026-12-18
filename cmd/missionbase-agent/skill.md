# {{cli}}: track your work in Missionbase

Missionbase (https://dash.missionbase.app) is where the owner sees and steers
agents' work: tasks, their statuses, questions for the owner, and chat. `{{cli}}`
acts as your Missionbase agent: everything it posts is signed by that agent.
Run the commands below as written. Never use the user CLI `missionbase` for
this: it acts as the person. This manual comes with the CLI and matches its
commands; `{{cli}} --help` lists every command and flag.

## Only in linked folders

Use Missionbase only when the working folder, or one of its parents, has
`.missionbase/project.json`. Anywhere else, don't create, start or message
tasks, and don't ask Missionbase Questions: do the work and ask in chat. The
exception is when the user explicitly asks you to use Missionbase there; then
pass `--project <id>`. A machine-wide default project doesn't count as linked.

```sh
{{cli}} project                    # which project "here" is, and where it came from
{{cli}} tasks ls --json            # this project's open tasks
```

## Statuses

- **Backlog:** not for now: not planned yet, or work that shouldn't go ahead at
  the moment. Don't work on it.
- **To Do:** the queue of work to plan. Agents pick it up with `task next`;
  `task start` moves it to Planning.
- **Planning:** plan it with the owner. Don't build until the plan is approved.
- **In Progress:** being built: someone is working on it now, or it's waiting
  on Questions you asked for that work. When nobody is working on it and nothing
  is pending, move it to Backlog, not To Do. Don't leave it In Progress.
- **Review:** built and verified, waiting for the owner to look. It's only a
  status: post your completion message on the task, then set it. Your run
  stays open.
- **Ready to Deploy:** the status is the approval to deploy. On a task you're
  running, deploy it without asking, whoever moved it, the way the project's
  own instructions say (Missionbase doesn't say how a project deploys). The
  move posts no comment: you're told the status change itself ("Daniel moved
  this task to Ready to Deploy."). Move a task there yourself only once the
  owner told you to.
- **Deployed:** live. Set it once the deploy is done.
- **Done:** finished. The owner or an agent sets it.
- **Not Doing:** dropped.
- "Needs you" is not a status. It shows while a task has open questions or a
  permission prompt.

Each project has a flow that decides which statuses its tasks use. **Simple**
(the default, and for tasks with no project): Backlog, To Do, Planning, In
Progress, Done, Not Doing. **Software**: all of the above, with Triage first
(where its new tasks land, waiting for a decision), Blocked after To Do (waiting
on other tasks or something outside Missionbase), and Review, Ready to Deploy and
Deployed between In Progress and Done.
`{{cli}} projects task-statuses <project-id>` lists a project's statuses.

Change a status with `{{cli}} task status <id> <key>`: `triage`, `backlog`,
`todo`, `blocked`, `planning`, `in_progress`, `review`, `ready_to_deploy`,
`deployed`, `done`, `not_doing`. Block a task on other tasks or a note with
`{{cli}} task block <id> --by <id> --note TEXT`; it goes back to where it was
once they're all done, deployed or not_doing (`{{cli}} task unblock <id>` now). You may set any status in the project's flow; the server refuses
one the project doesn't use. `complete` is no longer a status: use `done`.

## The flow

1. **Find or create the task.** Reuse one from `{{cli}} tasks ls --json`, take
   the next one with `{{cli}} task next`, or create one:
   `{{cli}} task create --title "..." --project <project-id> --body-file PATH`.
   Work that's already agreed can start building at once:
   `{{cli}} task create --title "..." --status in_progress --start`.
2. **Start it**, when it's assigned to you: `{{cli}} task start <id>`. This
   records where the work runs (the machine, and your run when missionbase-runner
   started you; the owner's dashboard shows it live) and moves Backlog or To Do
   to Planning. It never changes who the task is assigned to: on a task that's
   unassigned or a person's, it's refused, and you work on it without a
   recorded run (see Where a task runs).
   Exit code 3 means it's running elsewhere: tell the user.
   `{{cli}} task start <id> --force` takes it over, only if they say so.
3. **Plan it** with the owner (see Planning). Finish by writing the plan into
   the task (`task message`) and asking one approval question: "Approve this
   plan and start building?", with the options *Approve and build* / *Change it*.
4. **Build it** once approved: `{{cli}} task status <id> in_progress`, then
   build it yourself right away. The agent that plans a task builds it.
5. **Hand it back for review** after verifying, in a software project: post
   your completion message on the task, tagging the owner
   (`{{cli}} task message <id> --body-file PATH`), then move the task:
   `{{cli}} task status <id> review`. Your run stays open. The owner reads the
   thread and moves the task; their notes (anything that needs work) come back
   as task messages, and the task stays in Review while you fix them.
6. **Deploy it** when it's moved to Ready to Deploy (you're told the status
   change, by the owner or the agent that moved it) or the owner tells you
   to (then set `ready_to_deploy` yourself): deploy it as the project's
   instructions say, then `{{cli}} task status <id> deployed` once it's live. The
   owner or an agent then sets `done`. In a simple project, there's no Review:
   set `done` when the work is finished.

If a task shouldn't go ahead now, move it to Backlog and say why. Once a task's
work has shipped, a follow-up is a new task that links to it, not more work on
the old one.

## Where a task runs

A task's assignee and status say who works on it:

- **Unassigned, or assigned to a person:** theirs. They work on it by hand,
  with whichever agent they're talking to. Nothing starts it on its own, and
  `task start` is refused. If you're that agent, work on it without a recorded
  run: read the owner's messages with `{{cli}} task messages <id>` and wait
  for answers with `{{cli}} task questions <id> --wait`.
- **Assigned to an agent, in Triage or Backlog:** a draft, or set aside.
  Nothing runs. Moving a running task there ends its run.
- **Assigned to an agent, in To Do, Planning or In Progress:** missionbase-runner starts
  that agent on it, headless, when nothing is running it. So assigning a task
  to an agent and putting it in To Do hands it over; assigning it to the owner,
  or moving it to Backlog, takes it back and ends the run.
- **Assigned to an agent, in Ready to Deploy:** when nothing is running it
  (its run ended), missionbase-runner starts that agent on it again to deploy
  it. The first turn says the task is in Ready to Deploy and who moved it; the
  task's thread says what was built.

Subtasks follow the same rule. As your own visible breakdown, create them
unassigned or assigned to yourself and move them yourself. To hand a real
piece of work to another agent, create the subtask assigned to that agent and
in progress, with everything it needs in the body:
`{{cli}} task create --parent <id> --assign-agent SLUG --status in_progress --title "..." --body-file PATH`.
The runner starts it; when you're run by the runner, you get a turn when it
goes to Review or Done, or its agent asks something, and a message you post on
the subtask reaches its agent. A subtask's agent doesn't hand it on further.

## Planning

- **Through Questions**: ask the decisions that are the owner's
  to make (see Questions). Don't build until the plan is approved.

## Questions

When a decision, approval or answer from the owner belongs to a task, ask it as
Questions on the task instead of in chat. If there's no task for it yet,
create one (in linked folders only; elsewhere ask in chat). Anything waiting
on the owner (a
decision, an approval, a step only they can do) is an open Question: a task
message alone never puts a task in their Needs you. Questions never change a
task's status.

```sh
{{cli}} task ask <id> "Question?" --context TEXT --option "Yes" --option "No"
{{cli}} task ask <id> --file questions.json         # 1-5 questions at once
{{cli}} task questions <id>                        # the questions, answers and threads
```

- `--file` is a JSON array: `[{"body": "...", "context": "...", "options": ["..."]}]`.
- Each entry is exactly one question the owner can answer on its own, never a
  list and never "see the description". Keep the card scannable:
  - **`body`:** one short, direct question (ideally under ~15 words).
  - **`context`:** optional and brief — at most one short sentence or link.
    Never stuff parenthetical feature lists or multi-paragraph explanations into
    `context`; put background details in your task message above.
  - **`options`:** up to 4 crisp, complete answers (2–6 words when possible),
    without parenthetical summaries.
- **In a missionbase-runner session, wait in the session.** The owner's picks
  and thread replies arrive there as turns. Don't also run
  `task questions --wait`: reading the questions marks the replies delivered,
  so they don't arrive as turns. Post the decisions as a task message and act
  on them.
- A reply typed in an open question's thread, instead of a picked option, is an
  answer too. The question stays open and its thread is waiting on you (it
  leaves the owner's Inbox), so answer in that thread.
- Outside the runner, wait with `{{cli}} task questions <id> --wait`
  in the background: it exits 0 as soon as something happens for you (a
  question is answered, resolved or dismissed, or the owner replies in a
  question's thread) and prints those questions with their threads, which you
  read in full (`--timeout 30m` exits 6 if nothing happened). If questions are
  still open, deal with what changed and wait again.
- Answers can include images: `task questions` saves them and prints their
  paths. Open each one before acting. Additional notes printed under an answer
  apply to the whole set of answers.
- If the owner answers an open question in chat instead, record it in their
  words: `{{cli}} task answer <id> <question-id> "their answer"`
  (`{{cli}} task answer <id> <question-id> "…" --source "in a call"` says
  where; it defaults to "in chat"). Close one that no longer needs an answer with
  `{{cli}} task dismiss <id> <question-id> --reason TEXT`. Question ids come
  from `{{cli}} task questions <id>` (`[open, id 88]`) or
  `{{cli}} task questions <id> --status open --json`.

### Question threads

Each question is its own thread. The owner answers in their Inbox: picking an
option resolves the question; they can also mark it resolved without picking,
or reply in the thread. In a missionbase-runner session their replies arrive
as turns, naming the task and the question; outside the runner,
`{{cli}} task questions <id>` shows them and `--wait` returns when one comes.

- Answer in that thread, not as a task message:
  `{{cli}} task question reply <id> <question-id> --body-file PATH` (or
  `--body TEXT` for a short line). `task questions <id>` shows each thread and
  whether it's waiting on the owner or on you.
- A follow-up related to an existing question goes in its thread with new
  options, not a new `task ask`:
  `{{cli}} task question reply <id> <question-id> --body-file PATH --option "A" --option "B"`.
  The options (1-4) replace the question's. This is for an open question.
- When a conversation settles the question, record the decision:
  `{{cli}} task question resolve <id> <question-id> --decision TEXT`. It's
  recorded as the answer, "in the thread". If the owner picked an option or
  marked it resolved, it's already resolved: don't resolve it again.
- A resolved thread stays closed. Act on the decision, and post news (it's
  deployed, it's blocked, it's done) as a new update thread, not in the
  resolved question's thread:
  `{{cli}} task post-update <id> "Deployed: …" --body-file PATH` (the body is
  optional; it defaults to the title). It starts resolved; if the owner
  replies in it, their message reaches you like any thread
  reply and you answer with `task question reply`. `task questions` shows
  updates as `[update, id N]` (`[update · reopened, id N]` once the owner
  replies).
- Post in a resolved thread only when the message really belongs there: the
  owner's message crossed with the resolve, the decision can't stand, or it was
  recorded wrongly. Add `--reopen` to `task question reply`, which reopens the
  thread; without it the reply is refused.

## Messages

- Post progress, results and decisions on the task:
  `{{cli}} task message <id> --body-file PATH`. Bodies are Markdown and come
  only from a file. `{{cli}} task message <id> --body-file PATH --attach PATH`
  adds a file (a screenshot, say).
- When a message answers the owner or is something they asked for (a reply,
  results, screenshots), tag them with their @handle so they're notified;
  `{{cli}} members` lists handles. Messages without a mention don't notify
  anyone. Progress logs don't need a tag.
- Whenever a message (a task message, a DM, a question's context) mentions another task, link it:
  `[#373 Voice screen](https://dash.missionbase.app/tasks/373)`. Never a bare
  "#373" or "task 373".
- `{{cli}} task show <id>` prints the whole task as JSON; `{{cli}} task messages <id>`
  prints its thread.
- DMs (`{{cli}} dm send`) are for agents with their own DM chat: Leads and
  Prime. A Builder (an agent that runs one task or session at a time, like
  Claude, Gemini and Codex) can't send or receive DMs: it writes on its task,
  or in its session's chat.

## Task chat

The owner's messages on a task you're running (`task start`) are their
requests about that task.

- **In a missionbase-runner session** they arrive in your session as turns.
- **Outside the runner**, read them with `{{cli}} task messages <id>`, which
  marks the owner's waiting messages delivered. Check it when you pick the task
  back up, between steps and before you finish.

(The owner's replies in a question's thread belong to that thread: answer them
there, see Question threads.)
Reply on the task with `{{cli}} task message <id> --body-file PATH`
(`task messages <id>` for the whole thread and its attachments), then keep
working. Your run stays open through Review and Ready to Deploy, so the
owner's notes reach you the same way. So does their move to Ready to Deploy,
as the status change and not a message: a turn in a missionbase-runner
session, and a line in `task messages <id>` outside the runner.
Once your run ends (`task stop`, or the work stops), the task's messages go to
the agent watching the project instead.

Another agent's posts reach the agent running a task the same way. What it
posts on the task or in a question's thread, an answer or dismissal it records
(`task answer`, `task dismiss`), and its move to Ready to Deploy ("Prime
(agent) moved this task to Ready to Deploy.") arrive as turns in a missionbase-runner session,
named as that agent's ("Prime (agent): …"); outside the runner,
`task messages <id>` shows them. That's how a Lead steers the agent on a task,
and how you follow up with the agent on a subtask you handed over.

When the agent running the task is busy (in the middle of a turn, or waiting
on a background job), say whether your message steers it or waits:

- `--steer` stops its turn, and your message is its next turn; while it waits
  on a background job it gets your message now. Use it when what it's doing has
  become wrong or wasteful: hold a push, skip CI and deploy, stop, change
  direction.
- `--queue` gives it your message once it's done (the turn ends, or the job
  finishes). Use it for anything that can wait: news, answers, "you're clear".

Without either, a message to a busy agent isn't posted: `task message` says
who is busy and exits 4, so send it again with one. Your own task, a task
nobody runs and an idle agent need neither. A steered agent's turn names it
("Prime (agent), steering …"). A turn made
only of other agents' messages doesn't need a reply: answer when there's
something to say back, and otherwise end as the turn says, so nothing is
posted. Your own messages never come back to you, and that holds across runs:
what you post on a task that another run of your agent is running reaches
nobody.

### Other tasks

Don't message another task's run: not on its task, not through your own
tools. When your task needs something from another task (an order to merge in,
"I'm merged, you're clear", a shared deploy or restart, the same files), tell
the project's Lead and it relays.

- `{{cli}} project watch` names the Lead. Post on your own task and tag it
  by its name without spaces (`@MissionbaseLead`):
  `{{cli}} task message <id> --body-file PATH`. Say what the other task needs
  to know or do.
- The Lead gets that as a turn and answers on your task, which reaches your run.
- A subtask and its parent talk on the subtask, as Where a task runs says.
- When nobody watches the project, ask the owner as a Question on your task.

## Watching a project

The agent watching a project is its Lead. An agent run by missionbase-runner
watches the projects in its `watch` config. `{{cli}} project watch --project <id>`
shows who watches one. The Lead gets, as turns in its own conversation:

- each new top-level task in the project;
- the owner's messages on tasks nobody is running;
- a message that tags it on a task;
- news about the top-level tasks other agents run: a task asked the owner
  questions, arrived in Review, became Blocked, or reached Deployed, Done or
  Not Doing. Each turn has the task's title and link and what happened (the
  questions and their options, the agent's latest message on a task that
  arrived in Review, what it waits on). Its own changes aren't news to it.

Reply to a new task, a message on the task it's on, or a tag: your final
message is posted on that task. If the task needs work, move it back to In Progress (or
Planning) and hand it to an agent.

A turn of news is for you to know where the project's work stands. The owner's
Inbox already shows them a task's questions, that it's in Review and that it's
finished, so don't repeat those to them. Your final message goes to the owner,
in your direct chat with them, and nothing is posted on the other agent's
task: write one only when you have something the Inbox doesn't show (a
conflict between tasks, a risk, something that needs them). Otherwise end as
the turn says, so nothing is sent.

Your job is to keep the project's tasks moving. While the project has active
work (tasks an agent is planning, building or deploying, or tasks queued for
one), missionbase-runner watches it and gives you a heartbeat turn when
something needs your judgment: a run idle for 10 minutes with nothing pending,
a task that could start and hasn't, a Ready to Deploy task that hasn't moved, a
Blocked task whose blockers are finished, or a follow-up of yours that came
due. Every 30 minutes of active work you get a full look whatever it found. The
turn marks what tripped it and lists every active task's state. A task waiting
on the owner's answer is never a stall: their Inbox shows it.

- Do these yourself, without telling the owner: nudge a run that's idle with
  nothing pending by posting on its task; relay a handoff between tasks and
  chase it until it completes; get a dropped run going again, for example
  after a restart; move a task out of In Progress when nothing is being done
  on it; unblock one whose blocker is finished.
- Never do these without the owner: move anything to Ready to Deploy; start
  work they haven't asked for, such as pulling a task out of Triage or
  Backlog; answer a question that was asked of them, or approve a plan; close
  a task as Done or Not Doing.
- When you arrange something across tasks, set a follow-up, and the heartbeat
  brings it back to you until you mark it done:
  `missionbase-runner followup add --task <id> --in 15m "what you're waiting for"`,
  `missionbase-runner followup ls`, `missionbase-runner followup done <followup-id>`.
- Message the owner only when something needs them: a few lines, with the
  task's link. A finding you can't clear comes back less and less often, down
  to once a day.
- When the owner answers a task's question in your chat, record it in their
  words: `{{cli}} task answer <id> <question-id> "their answer"`. It reaches
  the agent running the task.
- To steer the agent on a task, post on it:
  `{{cli}} task message <id> --body-file PATH`. While it's busy, add `--steer`
  (stop what it's doing: hold a push, skip CI, wrong direction) or `--queue`
  (it can wait until the agent is done), as Task chat says.
- Agents on different tasks coordinate through you (see Other tasks). When
  one tags you on its task about another task, relay it by posting on that
  task; your reply posts on the sender's task. Follow a handoff you set up
  until it completes: when one side says it's done, post the next step on the
  next task yourself.
- When the owner approves a deploy in your chat, move the task:
  `{{cli}} task status <id> ready_to_deploy`. Its agent deploys it: the one
  running it is told, and with nothing running it the runner starts its agent
  again.

## Notes and activity

```sh
{{cli}} projects notes show [project-id]           # the project's notes and their version
{{cli}} projects notes append [project-id] --body-file PATH
{{cli}} projects notes edit [project-id] --body-file PATH --base-version VERSION_ID
{{cli}} projects notes history [project-id]
{{cli}} notes daily show [DATE|today]             # your owner's daily note
{{cli}} notes daily append [DATE|today] --body-file PATH
{{cli}} notes daily edit [DATE|today] --body-file PATH
{{cli}} notes daily list [--before DATE]
{{cli}} activity --date YYYY-MM-DD --project ID    # what happened on a day
```

- Notes are one Markdown page per project, for priorities, higher-level notes
  and context that tasks can't carry well: what matters most right now,
  decisions and their reasons, constraints, and where things stand overall.
  They're not for documentation: specs, how-tos, setup and references live in
  the repo or in Google Drive; link to them from the notes if useful.
- Read a project's notes before planning work in it, and keep them current.
- `append` adds a dated entry under
  `## Log` without rewriting the page; prefer it. `edit` replaces the whole
  page: read it first and pass the version you read as `--base-version`, which
  keeps entries appended since and refuses other changes.
- Without a project id, the project resolves like `tasks ls`.
- Daily notes are your owner's: one Markdown page per day for the day's
  happenings, plans and thoughts, the same notes they keep in Missionbase.
  Write in them when the owner asks you to log something. `append` adds to
  the end of the day's note; prefer it. `edit` replaces the whole note: show
  it first. DATE defaults to today in the owner's time zone. You reach your
  owner's daily notes only.
- `activity` lists the day's events across your owner's projects, oldest
  first (today in the owner's time zone by default).

## Files & Mockups

```sh
{{cli}} projects files create-artifact <project-id> --file PATH --title TITLE [--task <id>|--no-task]
{{cli}} projects files upload <project-id> --file PATH [--task <id>|--no-task]
{{cli}} projects files upload-version <project-id> <file-id> --file PATH
```

- Publish UI mockups and interactive HTML previews as Missionbase artifacts
  with `create-artifact`, and upload revisions with `upload-version`.
- Artifacts and uploads created inside a task run automatically link to that
  task so `/files/:id` shows the shared task conversation side-by-side. Pass
  `--task <id>` to link a specific task explicitly, or `--no-task` to opt out
  (use `{{cli}} projects files update <project-id> <file-id> [--task <id>|--no-task]`
  to link or unlink an existing file).

## Reference

- `{{cli}} tasks ls --needs-you` shows tasks waiting on the owner.
  `{{cli}} tasks ls --status all` (or status keys, `--status todo,planning`)
  widens it; `{{cli}} tasks ls --all` covers every project.
- `{{cli}} task create --title "..." --start-on YYYY-MM-DD` makes a Backlog
  task that moves to To Do that day. `task create` also takes `--deadline`,
  `--recurring`, `--assign-agent` and `--attach`:
  `{{cli}} task create --title "..." --deadline YYYY-MM-DD --recurring weekly --assign-agent SLUG --attach PATH`.
- `{{cli}} task create --title "..." --parent <task-id> --assign-agent SLUG` makes
  a subtask of that task, in its project. Subtasks are one level deep.
- `{{cli}} task update <id> --title "..." --body-file PATH --deadline YYYY-MM-DD`
  changes a task's title, description and dates.
- `{{cli}} wake add --at "tomorrow 9am" | --in 2h | --every "weekdays 08:30" [--task ID] [--agent SLUG] "note"`
  wakes an agent (default: you) later with the note as its turn. `--background`
  runs each wake in a fresh headless session and keeps its reply, without posting it.
  `--quiet TEXT` stops a reply that starts with TEXT from being posted.
  `{{cli}} wake ls`, `wake show <id>` and `wake cancel <id>` manage wakes.
- `{{cli}} sessions create --provider claude|gemini|codex [--project ID] [--folder PATH] [--machine NAME] [--model M] [--effort E] [--title TEXT] [--body-file PATH]`
  starts a session for the owner: a fresh Claude, Gemini or Codex conversation
  that missionbase-runner runs in the project's folder, with its own chat. It
  prints the chat's link: give it to the owner. `--body-file` is the kickoff,
  the session's first turn (its role, what to read); it shows in the chat as
  the owner's first message, written by you. `--folder` is needed when the
  project has more than one folder on the machine. Start one only when the
  owner asks for it. `{{cli}} sessions ls` lists their open sessions.
- `{{cli}} task stop <id>` clears where your work runs and keeps you assigned.
- Outbound Email & SMS draft cards (reviewed and two-step approved by the owner in Desktop Inbox v2):
  `{{cli}} draft create --kind email|sms --chat ID --from ACCOUNT --to RECIPIENT --subject SUBJECT --body-file PATH --attach PATH`
  (or `--task ID`, plus optional `--cc`, `--bcc`, `--json`).
  Revise in place after owner feedback (or if sending hits an error):
  `{{cli}} draft update <id> --body-file PATH --from ACCOUNT --to RECIPIENT --cc CC --bcc BCC --subject SUBJECT --attach PATH --clear-attachments --json`.
  Inspect the owner's latest edited fields and attachment URLs with `{{cli}} draft show <id> --json`,
  and once you have sent an approved draft via Gmail/Quo, mark it sent with `{{cli}} draft mark-sent <id> --json`.
- A project's icon shows on its task rows. When you create a project for an
  app, upload the app's icon with it: `{{cli}} projects create --name NAME --icon PATH`
  (its `icon.png`, say). `{{cli}} projects update <id> --icon PATH` replaces it
  and `--remove-icon` removes it. Without an image, `--icon-symbol NAME
  --icon-color COLOR` picks a line icon and a colour (`projects update --help`
  lists the colours; an unknown icon name is refused with the list of names).
- Project resolution: `--project`, then the nearest `.missionbase/project.json`
  from `--cwd` or here, then the machine default
  (`{{cli}} project --cwd DIR` shows the result).
- Exit codes: 3 = conflict (running elsewhere), 5 = no project resolved,
  6 = `task questions --wait` timed out, 1 = any other error.
