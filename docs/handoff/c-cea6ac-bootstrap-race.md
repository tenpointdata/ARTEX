# c-cea6ac: task `done` while round-0 decomposition ran

Replayed from the c-4c8fd6 session's logs and `llm_usage` (the stack is gone). Task 2 was made with
`POST /api/tasks` and **no** seed intent, then `POST /api/chat?task=2` told the main agent to `add_intent`.
Sequence (UTC): 22:02:57 task created, round-0 decomposition starts (`startTaskEngine` → `createGoals`; its
first `goals` call returns 22:05:17 after 140 s) · 22:03:37–41 two `main` calls; `add_intent` →
`resumeTask` → `reviveTask` → `admitTask("resume")`. The task was not `Started` yet, so admission took the
normal path and `startAdmittedTask("resume")` called **`engine.Run`** · 22:03:41 worker claims intent #4,
deadline stamped ("first run") · 22:05:04 intent #4 done → planner wakes, **`HasOpenGoal` is false**
(no goal written yet) → goalless branch (`engine.go`) → `SetTaskStatusGuarded(done)`. That is the
persisted status, not a derived one · afterwards the decomposer writes goal node #6, left `open` in a
done task; `startTaskEngine`'s own `Run` is a no-op (already started) and the planner's terminal gate
swallows the nudge · the decomposer kept going until 22:52 (c-7361b4/c-83ae7b fixed that part).
`seedFirstIntent` was not involved. The same early start happens through `POST /api/active` and the rerun
routes. At the concurrency limit, the revive instead **queued and paused** the task, cancelling its
decomposition. **Fix:** an Engine bootstrap barrier (`server/engine_bootstrap.go`). `startAdmittedTask`
marks the task bootstrapping, `Engine.Run` is a no-op while it is, `admitTaskWhen` only confirms the
status of a bootstrapping task, and `startTaskEngine` clears the mark right before its own `Run`. Work
added meanwhile stays open and is claimed once the goals exist. Test:
`TestRevivalDuringBootstrapDoesNotStartEngine` (free-slot and at-capacity cases; both fail without the
fix). `scripts/verify.sh` passes except the known macOS `127.0.0.2` SOCKS5 test. Not checked: a live
rerun of the c-4c8fd6 sequence.

