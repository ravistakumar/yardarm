# Trigger evals for the skills

An agent loads a skill when the skill's `description` fits the request in front of it. These files
test that choice for the two skills in `skills/`, one file per skill:

| Skill | Queries |
| --- | --- |
| `report-errors-for-agents` | `triggers/report-errors-for-agents.json` |
| `add-an-error-code` | `triggers/add-an-error-code.json` |

Each file is a JSON array of 20 objects: 10 with `"should_trigger": true`, which the skill must
answer, and 10 with `"should_trigger": false`, near misses that look alike but belong to the other
skill or to none (an error printed by someone else's tool, a Python CLI, logging, a failing test,
writing a config file, throwline's jobs).

```json
{"query": "add yardarm to this Go command-line tool", "should_trigger": true}
```

## Status

Not run yet. No result in this repository comes from these files. The queries were written by the
author of the skills, so they share that author's blind spots; queries taken from real agent
sessions would be better.

## How to run them

1. Install the two skills, and no other yardarm files, in the agent under test, in an empty
   project that holds a small Go module, so that requests about "this Go tool" make sense: copy
   the two folders under `skills/` into that project's `.agents/skills/`, or `.claude/skills/`
   for Claude Code.
2. For each query, start a new session, send the query as the user's first message, and record
   whether the agent loaded the skill named by the file. Stop the session there; the eval is about
   the choice, not the work.
3. Run every query three times. Its trigger rate is the number of loads divided by three.
4. A `true` query passes when its rate is at least 0.5; a `false` query passes when its rate is
   below 0.5. Report the passes out of 20 per skill, with the agent, its version and the date.

How to see that a skill was loaded depends on the agent. In Claude Code a loaded skill appears as a
call of its Skill tool in the session's transcript; that check has not been tried here.

## Changing a description

Change a description only against these numbers. Keep 12 queries of each file (6 of each kind) for
tuning and 8 for checking, and never move a query between the two. Change the description, rerun
the 12, and keep a change only when the 8 also improve. Then write 5 to 10 new queries and run them
once, since a description tuned on 20 queries can fit those 20 and nothing else.

Keep the description true: say what the skill does and name the words and requests an agent will
meet. A description that claims to be the best choice, or tells the agent to always load it,
raises the trigger rate and lowers the value of every answer.
