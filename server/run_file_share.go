package server

import (
	"context"
	"fmt"
	"log"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/filesync"
)

// Worker-node files shared through PostgreSQL (E7 follow-up c-43dbfc,
// docs/DISTRIBUTED.md "Files"). An intent run on a distributed node writes
// three things to that node's disk besides its main transcript (which
// transcript_share.go mirrors line by line): its run directory
// tasks/<task>/i<intent>, the task's command-output spills spill/tasks/<task>
// (when agent processes run as the executor) and its subagent sidechains
// transcripts/<session>/subagents/*.jsonl. When the run ends the node pushes
// them (migration 0032); the archive gathers them onto the control node's disk
// before packing, so the package holds what a single-process run's would.

// runFilePushTimeout bounds the push at the end of one intent run.
const runFilePushTimeout = 2 * time.Minute

// runFileDirs are the directories, relative to the data directory, that an
// intent run writes.
func runFileDirs(taskID, explorationID, intentID int64) []string {
	tid := strconv.FormatInt(taskID, 10)
	return []string{
		path.Join("tasks", tid, "i"+strconv.FormatInt(intentID, 10)),
		path.Join("spill", "tasks", tid),
		path.Join("transcripts", agent.WorkerSessionID(explorationID, intentID)),
	}
}

// taskFileAllowed reports whether a stored path belongs to the task's
// worker-run files, so a gather writes nothing else on the control node: an
// intent run directory (never main/), the task's spill directory, or a
// worker session's transcript directory.
func taskFileAllowed(taskID, explorationID int64) func(string) bool {
	tid := strconv.FormatInt(taskID, 10)
	spill := "spill/tasks/" + tid + "/"
	runs := "tasks/" + tid + "/"
	sessions := fmt.Sprintf("transcripts/exp%d-worker-i", explorationID)
	return func(p string) bool {
		if strings.HasPrefix(p, spill) {
			return true
		}
		if rest, ok := strings.CutPrefix(p, runs); ok {
			dir, _, nested := strings.Cut(rest, "/")
			return nested && dir != "main" && agent.IsRunDirName(dir)
		}
		if rest, ok := strings.CutPrefix(p, sessions); ok {
			id, _, nested := strings.Cut(rest, "/")
			return nested && agent.IsRunDirName("i"+id) // i<digits>
		}
		return false
	}
}

// pushRunFiles stores what this node wrote for an intent run. It runs on every
// distributed node once the run has stopped writing and before its intent
// state is settled, so a task that is quiescent has its files stored. A
// failure is logged; the run's outcome stands.
func (e *Engine) pushRunFiles(t *Task, intentID int64) {
	if e == nil || e.m == nil || e.m.pg == nil || !e.node.Distributed() {
		return
	}
	taskID, err := strconv.ParseInt(t.ID, 10, 64)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), runFilePushTimeout)
	defer cancel()
	st := e.m.pg.TaskFiles(taskID, e.node.NodeID)
	res, err := filesync.Push(ctx, st, e.m.dir, runFileDirs(taskID, t.ExpID, intentID)...)
	if err != nil {
		log.Printf("[node %s] task %s intent #%d: share run files: %v", e.node.NodeID, t.ID, intentID, err)
	}
	for _, skipped := range res.Skipped {
		log.Printf("[node %s] task %s intent #%d: run file not shared: %v", e.node.NodeID, t.ID, intentID, skipped)
	}
}

// gatherTaskFiles writes the task's files that worker nodes stored to this
// node's disk, before the archive stages them. A local file that holds the
// stored content is kept; one that differs is replaced (the store has the last
// run's files). Without stored files it does nothing. The files it could not
// write come back as warnings for the archive record: one bad file (a planted
// FIFO, a corrupt row) does not make the task unarchivable.
func (m *Manager) gatherTaskFiles(ctx context.Context, taskID, explorationID int64) (warnings []string, err error) {
	if m == nil || m.pg == nil {
		return nil, nil
	}
	res, err := filesync.Gather(ctx, m.pg.TaskFiles(taskID, m.node.NodeID), m.dir, taskFileAllowed(taskID, explorationID))
	if err != nil {
		return nil, fmt.Errorf("gather worker-node files: %w", err)
	}
	for _, skipped := range res.Skipped {
		warnings = append(warnings, "a worker-node file is not in the archive: "+skipped.Error())
	}
	return warnings, nil
}
