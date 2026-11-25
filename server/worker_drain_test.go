package server

import (
	"context"
	"iter"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/intercept"
	"github.com/Autumn-27/norma/llm"
)

// c-1d3e0a: a delete on the control node waits for every live worker node to
// acknowledge the 'deleting' fence (its runs of the task have stopped), and for
// at most the bound when a registered worker node never answers.

// lingerProvider holds the first run of the test task until its context ends
// and then keeps "writing" for linger before it returns: a slow worker node
// that a fixed drain delay would have outrun.
type lingerProvider struct {
	taskID   string
	linger   time.Duration
	held     atomic.Bool
	started  chan struct{}
	returned atomic.Int64 // unix nanos when the held run returned
}

func (p *lingerProvider) Stream(ctx context.Context, _ llm.CompletionRequest) iter.Seq2[llm.StreamEvent, error] {
	scope, _ := intercept.TargetScopeFromContext(ctx)
	if scope.TaskID == p.taskID && p.held.CompareAndSwap(false, true) {
		close(p.started)
		<-ctx.Done()
		time.Sleep(p.linger)
		p.returned.Store(time.Now().UnixNano())
		return func(yield func(llm.StreamEvent, error) bool) { yield(llm.StreamEvent{}, context.Cause(ctx)) }
	}
	return func(yield func(llm.StreamEvent, error) bool) {
		for _, ev := range []llm.StreamEvent{{Type: llm.SETextDelta, Text: "done"}, {Type: llm.SEMessageDelta, StopReason: "end_turn"}} {
			if !yield(ev, nil) {
				return
			}
		}
	}
}

func (p *lingerProvider) Complete(ctx context.Context, req llm.CompletionRequest) (llm.Message, string, llm.Usage, error) {
	return accumulateStreamForTest(ctx, p.Stream, req)
}

func TestDeleteDrainWaitsForWorkerAck(t *testing.T) {
	skipWithoutDSN(t)
	control, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = control.Close() })
	pg := control.pg
	if _, err := pg.Exec(`DELETE FROM worker_nodes`); err != nil {
		t.Fatal(err)
	}
	if err := publishBudgets(pg); err != nil {
		t.Fatal(err)
	}
	keepControlLive(t, pg)
	ce := NewEngine(control)
	ce.node = NodeConfig{Role: RoleControl, NodeID: "ctl", Workers: 0}
	ce.drainAckBound = 30 * time.Second // the ack, not the bound, must end this drain
	cs := &Server{m: control, engine: ce, ctx: context.Background(), node: ce.node, chatBusy: map[string]bool{},
		chatCancel: map[string]context.CancelCauseFunc{}, taskAgents: map[string]*taskAgentBundle{}}
	newTask := func(name string) *Task {
		created, err := control.CreateTaskWithOptions(name, "c-1d3e0a drain", db.TaskCreateOptions{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = control.DeleteTask(created.ID, DeleteTaskOptions{}) })
		task, _ := control.Task(created.ID)
		return task
	}

	// 1. A worker node is mid-intent and slow to unwind: the drain ends only
	// after its run returned and it acknowledged, well past the old fixed delay.
	task := newTask("e7 drain ack")
	const linger = 2*distributedPoll + 3*time.Second // longer than the old 2 polls + 1 s
	p := &lingerProvider{taskID: task.ID, linger: linger, started: make(chan struct{})}
	startTestWorkerNode(t, "node-ack", p)
	if _, err := task.Store.AddIntent(map[string]any{"summary": "held"}, 1, nil, "planner"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-p.started:
	case <-time.After(30 * time.Second):
		t.Fatal("node-ack never started the intent")
	}
	begin := time.Now()
	if !ce.BeginDelete(task.ID) {
		t.Fatal("BeginDelete refused")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	if err := cs.waitTaskQuiescent(ctx, task.ID); err != nil {
		t.Fatalf("drain: %v", err)
	}
	drained := time.Now()
	ret := p.returned.Load()
	if ret == 0 || drained.UnixNano() < ret {
		t.Fatalf("drain ended before the worker node's run returned (returned=%d drained=%d)", ret, drained.UnixNano())
	}
	if d := drained.Sub(begin); d < linger || d >= ce.drainAckBound {
		t.Fatalf("drain took %s, want between the run's %s unwind and the %s bound", d, linger, ce.drainAckBound)
	}
	n, _ := taskNumericID(task.ID)
	var acks int
	if err := pg.QueryRow(`SELECT count(*) FROM task_drain_acks WHERE task_id=$1 AND node_id='node-ack'`, n).Scan(&acks); err != nil || acks != 1 {
		t.Fatalf("node-ack acknowledgement rows = %d (%v), want 1", acks, err)
	}

	// 2. A worker node that is registered but gone (its process died, its row
	// is still within the TTL) never acknowledges: the drain goes on at the bound.
	ghost := db.WorkerNode{NodeID: "node-ghost", Role: string(RoleWorker), Host: "ghost"}
	if err := pg.HeartbeatNode(ghost, true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.RemoveNode(ghost.NodeID) })
	ce.drainAckBound = 3 * time.Second
	task2 := newTask("e7 drain bound")
	begin = time.Now()
	if !ce.BeginDelete(task2.ID) {
		t.Fatal("BeginDelete refused")
	}
	if err := cs.waitTaskQuiescent(ctx, task2.ID); err != nil {
		t.Fatalf("drain with a silent node: %v", err)
	}
	if d := time.Since(begin); d < ce.drainAckBound || d > ce.drainAckBound+3*time.Second {
		t.Fatalf("drain with a silent worker node took %s, want about the %s bound", d, ce.drainAckBound)
	}
	n2, _ := taskNumericID(task2.ID)
	if pending, err := pg.PendingDrainAcks(n2); err != nil || len(pending) != 1 || pending[0] != "node-ghost" {
		t.Fatalf("pending acknowledgements = %v (%v), want only node-ghost", pending, err)
	}

	// 3. Once the gone node's row is stale it is not waited for at all, and a
	// lifted fence makes the node acknowledge a new one afresh.
	if _, err := pg.Exec(`UPDATE worker_nodes SET last_seen_at = now() - interval '1 hour' WHERE node_id='node-ghost'`); err != nil {
		t.Fatal(err)
	}
	ce.AbortDelete(task2.ID, false)
	if err := pg.SetTaskDispatchClosed(n2, ""); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * distributedPoll) // node-ack sees the fence lifted
	ce.drainAckBound = 30 * time.Second
	begin = time.Now()
	if !ce.BeginDelete(task2.ID) {
		t.Fatal("second BeginDelete refused")
	}
	if pending, _ := pg.PendingDrainAcks(n2); len(pending) != 1 || pending[0] != "node-ack" {
		t.Fatalf("pending right after a new fence = %v, want node-ack (old acks cleared)", pending)
	}
	if err := cs.waitTaskQuiescent(ctx, task2.ID); err != nil {
		t.Fatalf("drain after the ghost went stale: %v", err)
	}
	if d := time.Since(begin); d > 3*distributedPoll+2*time.Second {
		t.Fatalf("drain with only node-ack live took %s, want about one poll", d)
	}
}
