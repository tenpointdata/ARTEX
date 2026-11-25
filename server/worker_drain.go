package server

import (
	"log"
	"strings"
	"sync"
	"time"
)

// Delete/archive drain across nodes (E7, docs/DISTRIBUTED.md). BeginDelete sets
// the task's 'deleting' dispatch fence (which clears its old acknowledgements)
// and revokes the remote claims. Each worker node sees the fence on its next
// dispatch poll, stops every run of the task in its process and only then
// writes a task_drain_acks row. The control node's drain waits until every live
// worker node has acknowledged, or until drainAckBound passes: a node that is
// alive but stuck is not waited for forever, and a node whose registry row went
// stale (db.NodeTTL) is gone and not waited for at all. A node cut off from the
// database cannot write either, so neither case lets a write land after the
// delete; the bound only limits how long a slow node is given.

// defaultDrainAckBound is how long a drain waits for missing acknowledgements.
// Two dispatch polls to see the fence, time for the runs to unwind, and room
// inside taskDeleteDrainTimeout for the control node's own runs.
const defaultDrainAckBound = 3*distributedPoll + time.Second

// drainAckCheckEvery spaces the acknowledgement reads of one drain (the drain
// loop itself ticks every 10 ms).
const drainAckCheckEvery = 200 * time.Millisecond

// remoteDrain returns the drain's remote condition: true once every live worker
// node acknowledged the task's 'deleting' fence or the bound passed. Outside a
// distributed deployment it is always true.
func (s *Server) remoteDrain(taskID string) func() bool {
	e := s.engine
	n, ok := taskNumericID(taskID)
	if !e.distributed() || !ok || s.m.pg == nil {
		return func() bool { return true }
	}
	if t, ok := s.m.Task(taskID); ok {
		e.revokeRemoteClaims(t) // a claim that landed after BeginDelete's revoke
	}
	bound := e.drainAckBound
	if bound <= 0 {
		bound = defaultDrainAckBound
	}
	var (
		mu      sync.Mutex
		done    bool
		checked time.Time
		pending []string
	)
	until := time.Now().Add(bound)
	return func() bool {
		mu.Lock()
		defer mu.Unlock()
		if done {
			return true
		}
		now := time.Now()
		if now.Sub(checked) >= drainAckCheckEvery {
			checked = now
			p, err := s.m.pg.PendingDrainAcks(n)
			if err != nil {
				log.Printf("[engine] task %s drain: read worker acknowledgements: %v", taskID, err)
			} else if pending = p; len(p) == 0 {
				done = true
				return true
			}
		}
		if now.After(until) {
			log.Printf("[engine] task %s drain: no acknowledgement from worker node(s) [%s] within %s; going on",
				taskID, strings.Join(pending, ", "), bound)
			done = true
		}
		return done
	}
}

// ackDeletingTasks is the worker node's side: for each task under the
// 'deleting' fence that this node has not acknowledged yet, stop its runs here
// and then acknowledge. It covers tasks this node never served too, since the
// control node waits for every live worker node.
func (s *Server) ackDeletingTasks() {
	ids, err := s.m.pg.DeletingTaskIDs()
	if err != nil {
		log.Printf("[node %s] list deleting tasks: %v", s.node.NodeID, err)
		return
	}
	w := s.engine.wnode
	fenced := make(map[string]bool, len(ids))
	var start []string
	w.mu.Lock()
	if w.acking == nil {
		w.acking = map[string]bool{}
	}
	for _, id := range ids {
		fenced[id] = true
		if !w.acking[id] {
			w.acking[id] = true
			delete(w.served, id)
			delete(w.misses, id)
			start = append(start, id)
		}
	}
	for id := range w.acking {
		if !fenced[id] {
			delete(w.acking, id) // fence lifted (delete aborted or done): a new fence is acked afresh
		}
	}
	w.mu.Unlock()
	for _, id := range start {
		// Asynchronously: one task's runs unwinding must not hold up the
		// dispatch poll of the others.
		go s.stopAndAckDrain(id)
	}
}

// stopAndAckDrain joins every run of the task in this process, then writes the
// acknowledgement. A failed write is retried on the next poll.
func (s *Server) stopAndAckDrain(id string) {
	e, w := s.engine, s.engine.wnode
	e.StopTask(id)
	s.m.forgetTaskHandle(id)
	n, ok := taskNumericID(id)
	if !ok {
		return
	}
	acked, err := s.m.pg.AckTaskDrain(n, s.node.NodeID)
	switch {
	case err != nil:
		log.Printf("[node %s] task %s: acknowledge the delete fence: %v", s.node.NodeID, id, err)
		w.mu.Lock()
		delete(w.acking, id)
		w.mu.Unlock()
	case acked:
		log.Printf("[node %s] task %s: runs stopped, delete fence acknowledged", s.node.NodeID, id)
	}
}
