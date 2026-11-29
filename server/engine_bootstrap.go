package server

// Bootstrap barrier (c-cea6ac).
//
// A freshly admitted task runs round-0 goal decomposition (startTaskEngine →
// createGoals) before Engine.Run starts its planner and worker loops, so the
// planner never sees a task without its goals. Any other path that calls Run
// during that window — a main-agent add_intent/set_goals revive
// (reviveTask → admitTask "resume"), POST /api/active, a rerun — would start
// the loops early. The planner's goalless branch then settles the task as
// `done` as soon as the frontier drains, before the decomposer has written a
// single goal (seen live in c-4c8fd6, task 2).
//
// While a task is bootstrapping, Run is a no-op and resume admissions only
// confirm the task's status: the work they added stays open and the loops
// started by startTaskEngine claim it once the goals exist.

// beginBootstrap marks a task as running its round-0 decomposition. It reports
// false when a bootstrap is already in flight for the task.
func (e *Engine) beginBootstrap(taskID string) bool {
	_, loaded := e.bootstrapping.LoadOrStore(taskID, true)
	return !loaded
}

// endBootstrap clears the marker. Idempotent.
func (e *Engine) endBootstrap(taskID string) {
	e.bootstrapping.Delete(taskID)
}

// Bootstrapping reports whether a task's round-0 decomposition is still running,
// so its engine loops must not start yet.
func (e *Engine) Bootstrapping(taskID string) bool {
	_, ok := e.bootstrapping.Load(taskID)
	return ok
}
