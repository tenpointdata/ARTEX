package server

import (
	"testing"

	"github.com/Autumn-27/artex/db"
)

// TestRevivalDuringBootstrapDoesNotStartEngine reproduces c-cea6ac: in the
// c-4c8fd6 live run the main agent's add_intent revived task 2 while its round-0
// goal decomposition was still calling the model. The revive admission started
// the engine loops early; the planner found no goals, took the goalless branch
// and settled the task `done` as soon as the injected intent finished, and the
// decomposed goal landed afterwards as an open goal of a done task.
func TestRevivalDuringBootstrapDoesNotStartEngine(t *testing.T) {
	for _, atCapacity := range []bool{false, true} {
		t.Run(map[bool]string{false: "free slot", true: "at capacity"}[atCapacity], func(t *testing.T) {
			revivalDuringBootstrap(t, atCapacity)
		})
	}
}

// revivalDuringBootstrap: with a free slot (the c-4c8fd6 case) an early revive
// started the loops; at capacity it queued and paused the task, aborting the
// decomposition.
func revivalDuringBootstrap(t *testing.T, atCapacity bool) {
	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		db.SkipPGUnavailable(t, err)
	}
	defer m.Close()
	defer restoreConcurrencySetting(t, m)()
	if err := m.SetConcurrency(atCapacity, 1); err != nil {
		t.Fatal(err)
	}
	task, err := m.CreateTask("bootstrapping", "decompose first", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	holder, err := m.CreateTask("slot holder", "occupy the only slot", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = m.DeleteTask(task.ID, DeleteTaskOptions{})
		_, _ = m.DeleteTask(holder.ID, DeleteTaskOptions{})
	}()

	s := newAdmissionTestServer(m, nil)
	if atCapacity {
		// The other task holds the only slot; a non-bootstrap admission would
		// queue (and pause) this one, aborting its decomposition.
		s.engine.started.Store(holder.ID, true)
	}
	// startAdmittedTask(bootstrap) set this before running createGoals.
	if !s.engine.beginBootstrap(task.ID) {
		t.Fatal("first beginBootstrap must succeed")
	}
	if s.engine.beginBootstrap(task.ID) {
		t.Fatal("a second bootstrap for the same task must be refused")
	}

	// add_intent → resumeTask → reviveTask → admitTask("resume").
	s.reviveTask(task)
	if s.engine.Started(task.ID) {
		t.Fatal("revive during bootstrap started the engine loops before the goals exist")
	}
	if lc := task.lifecycleSnapshot(); lc.Queued || s.engine.IsPaused(task.ID) {
		t.Fatalf("revive during bootstrap queued or paused the task (queued=%v paused=%v)", lc.Queued, s.engine.IsPaused(task.ID))
	}
	// POST /api/active and other direct Run callers are held back too.
	s.engine.Run(s.ctx, task)
	if s.engine.Started(task.ID) {
		t.Fatal("Run during bootstrap started the engine loops")
	}

	// Decomposition finished: startTaskEngine clears the marker and runs.
	s.engine.endBootstrap(task.ID)
	s.engine.Run(s.ctx, task)
	if !s.engine.Started(task.ID) {
		t.Fatal("Run after bootstrap must start the loops")
	}
}
