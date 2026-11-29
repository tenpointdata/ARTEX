package server

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/intercept"
	"github.com/Autumn-27/norma/llm"
)

// c-43dbfc done-criterion: the archive of a task whose intent ran on a worker
// node holds the files a single-process run's would: the intent's run
// directory, the task's spills and the session's subagent sidechains (and,
// through c-29ff19, its main transcript).

// commandProvider runs one Bash command on the test task's first turn, then
// ends the run.
type commandProvider struct{ taskID, command string }

func (p *commandProvider) Stream(ctx context.Context, req llm.CompletionRequest) iter.Seq2[llm.StreamEvent, error] {
	scope, _ := intercept.TargetScopeFromContext(ctx)
	if scope.TaskID == p.taskID && !hasToolResult(req) {
		input, _ := json.Marshal(map[string]string{"command": p.command})
		return streamOf([]llm.StreamEvent{
			{Type: llm.SEToolUseStart, ToolID: "call-files", ToolName: "Bash"},
			{Type: llm.SEToolInputJSON, Text: string(input)},
			{Type: llm.SEMessageDelta, StopReason: "tool_use"},
		})
	}
	return streamOf([]llm.StreamEvent{{Type: llm.SETextDelta, Text: "files written"}, {Type: llm.SEMessageDelta, StopReason: "end_turn"}})
}

func (p *commandProvider) Complete(ctx context.Context, req llm.CompletionRequest) (llm.Message, string, llm.Usage, error) {
	return accumulateStreamForTest(ctx, p.Stream, req)
}

func TestArchiveHoldsWorkerNodeRunFiles(t *testing.T) {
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
	keepControlLive(t, pg) // worker nodes claim nothing without a live control node
	stopped, cancel := context.WithCancel(context.Background())
	cancel()
	s := New(stopped, control, t.TempDir(), t.TempDir(), t.TempDir())
	s.archiveWG.Wait()
	<-s.side.done
	s.ctx = context.Background()
	control.node = NodeConfig{Role: RoleControl, NodeID: "ctl"} // gathers shared transcripts, as in production

	created, err := control.CreateTaskWithOptions("c-43dbfc archive", "worker-node files reach the archive", db.TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	tid, _ := strconv.ParseInt(created.ID, 10, 64)
	t.Cleanup(func() {
		_, _ = pg.Exec(`DELETE FROM task_archives WHERE task_id=$1`, tid)
		_ = pg.DeleteTask(tid)
	})
	task, _ := control.Task(created.ID)
	intent, err := task.Store.AddIntent(map[string]any{"summary": "write run files"}, 1, nil, "planner")
	if err != nil {
		t.Fatal(err)
	}
	session := agent.WorkerSessionID(task.ExpID, intent)

	// The worker node has its own data directory; the files its run writes
	// exist only there.
	marker := fmt.Sprintf("c-43dbfc-%d", time.Now().UnixNano())
	files := map[string]string{
		filepath.Join("tasks", created.ID, fmt.Sprintf("i%d", intent), "out.txt"):              "run " + marker,
		filepath.Join("spill", "tasks", created.ID, "spill-1.txt"):                             "spill " + marker,
		filepath.Join("transcripts", session, "subagents", "agent-a.jsonl"):                    `{"sidechain":"` + marker + `"}`,
		filepath.Join("tasks", created.ID, fmt.Sprintf("i%d", intent), "nested", "result.txt"): "nested " + marker,
	}
	nodeDir := t.TempDir()
	cmd := ""
	for rel, content := range files {
		p := filepath.Join(nodeDir, rel)
		cmd += fmt.Sprintf("mkdir -p %q && printf '%%s\\n' %q > %q && ", filepath.Dir(p), content, p)
	}
	node := startSharingWorkerNodeIn(t, nodeDir, "node-files", &commandProvider{taskID: task.ID, command: cmd + "true"})
	waitUntilFor(t, 60*time.Second, "the worker node to settle the intent", func() bool {
		st, _ := task.Store.IntentState(intent)
		return st != "open" && st != "running"
	})
	node.stop()
	for rel := range files {
		if _, err := os.Stat(filepath.Join(control.dir, rel)); !os.IsNotExist(err) {
			t.Fatalf("%s is on the control node's disk before the archive (%v): the test proves nothing", rel, err)
		}
	}

	if err := control.SetTaskPaused(created.ID, true); err != nil {
		t.Fatal(err)
	}
	job, err := pg.QueueTaskArchive(tid)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.runOneTaskArchiveJob(); err != nil {
		t.Fatal(err)
	}
	done, err := pg.GetTaskArchive(job.ID)
	if err != nil {
		t.Fatal(err)
	}
	extracted := t.TempDir()
	if err := extractTaskArchivePackage(done.ArchivePath, done.SHA256, extracted); err != nil {
		t.Fatal(err)
	}
	for rel, content := range files {
		got, err := os.ReadFile(filepath.Join(extracted, "files", rel))
		if err != nil || string(got) != content+"\n" {
			t.Fatalf("package %s = %q, %v; want %q", rel, got, err, content+"\n")
		}
	}
	if _, err := os.Stat(filepath.Join(extracted, "files", "transcripts", session+".jsonl")); err != nil {
		t.Fatalf("package lacks the main transcript: %v", err)
	}
	var left int
	if err := pg.QueryRow(`SELECT count(*) FROM task_files WHERE task_id=$1`, tid).Scan(&left); err != nil || left != 0 {
		t.Fatalf("task_files rows after the archive = %d, %v; want 0", left, err)
	}
}

// A gather on the control node writes only the task's worker-run files.
func TestTaskFileAllowed(t *testing.T) {
	allowed := taskFileAllowed(7, 3)
	for p, want := range map[string]bool{
		"tasks/7/i12/out.txt":                           true,
		"tasks/7/i12/a/b.txt":                           true,
		"spill/tasks/7/x.txt":                           true,
		"transcripts/exp3-worker-i12/subagents/a.jsonl": true,
		"tasks/7/main/upload.txt":                       false, // the control node's own run directory
		"tasks/7/i12":                                   false,
		"tasks/7/notes.txt":                             false,
		"tasks/8/i12/out.txt":                           false,
		"spill/tasks/70/x.txt":                          false,
		"spill/sessions/s/x.txt":                        false,
		"transcripts/exp3-worker-i12.jsonl":             false, // the main transcript is transcriptsync's
		"transcripts/exp30-worker-i12/a.jsonl":          false,
		"transcripts/exp3-main/a.jsonl":                 false,
		"transcripts/exp3-worker-i+12/a.jsonl":          false,
		"transcripts/exp3-worker-i-12/a.jsonl":          false,
		"keys/jwt.key":                                  false,
	} {
		if got := allowed(p); got != want {
			t.Errorf("allowed(%q) = %v, want %v", p, got, want)
		}
	}
	if got := runFileDirs(7, 3, 12); fmt.Sprint(got) != "[tasks/7/i12 spill/tasks/7 transcripts/exp3-worker-i12]" {
		t.Fatalf("runFileDirs = %v", got)
	}
}
