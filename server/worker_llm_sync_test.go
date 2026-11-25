package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Autumn-27/artex/db"
)

// c-1d3e0a: an LLM profile changed on the control node is used by a worker
// node's next intent, without restarting the worker node.

// fakeAnthropic is a non-streaming Anthropic Messages endpoint that ends every
// turn at once and counts its requests.
func fakeAnthropic(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"m","type":"message","role":"assistant","model":"m","content":[{"type":"text","text":"done"}],"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`))
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func TestWorkerNodeFollowsLLMProfileChange(t *testing.T) {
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
	// Only this test's profile; agents fall back to the active profile.
	if _, err := pg.Exec(`UPDATE llm_profiles SET is_default=false`); err != nil {
		t.Fatal(err)
	}
	if _, err := pg.Exec(`UPDATE agents SET llm_profile_id=NULL`); err != nil {
		t.Fatal(err)
	}
	before, beforeHits := fakeAnthropic(t)
	after, afterHits := fakeAnthropic(t)
	prof := &db.LLMProfile{Name: "c-1d3e0a worker reload", Format: "anthropic", Model: "m", BaseURL: before.URL, APIKey: "sk-test"}
	id, err := pg.SaveProfile(prof)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pg.Exec(`UPDATE llm_profiles SET is_default=false WHERE id=$1`, id)
		_ = pg.DeleteProfile(id)
	})
	if _, err := pg.Exec(`UPDATE llm_profiles SET streaming=false WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	if err := pg.SetActiveProfile(id); err != nil {
		t.Fatal(err)
	}

	// The worker node is a full server in the worker role: its agents come from
	// the active profile it read at start-up, as in production.
	wm, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	wctx, wcancel := context.WithCancel(context.Background())
	td := t.TempDir()
	ws := New(wctx, wm, td, td, td, WithNodeConfig(NodeConfig{Role: RoleWorker, NodeID: "node-llm", Host: "node-llm", Workers: 1}))
	t.Cleanup(func() {
		wcancel()
		ctx, done := context.WithTimeout(context.Background(), 30*time.Second)
		defer done()
		_ = ws.engine.Wait(ctx)
		_ = wm.Close()
	})

	created, err := control.CreateTaskWithOptions("e7 llm reload", "a worker node follows the control node's LLM profile", db.TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = control.DeleteTask(created.ID, DeleteTaskOptions{}) })
	task, _ := control.Task(created.ID)
	runIntent := func(summary string) {
		t.Helper()
		intent, err := task.Store.AddIntent(map[string]any{"summary": summary}, 1, nil, "planner")
		if err != nil {
			t.Fatal(err)
		}
		waitUntilFor(t, 60*time.Second, "intent "+summary+" to finish on the worker node", func() bool {
			st, _ := task.Store.IntentState(intent)
			return st == "done" || st == "failed"
		})
	}

	runIntent("on the start-up profile")
	if beforeHits.Load() == 0 || afterHits.Load() != 0 {
		t.Fatalf("first intent: start-up endpoint hits=%d, new endpoint hits=%d", beforeHits.Load(), afterHits.Load())
	}

	// The control node's API edits the profile: only the database changes for
	// the worker node.
	prof.ID, prof.BaseURL, prof.APIKey = id, after.URL, ""
	if _, err := pg.SaveProfile(prof); err != nil {
		t.Fatal(err)
	}
	if _, err := pg.Exec(`UPDATE llm_profiles SET streaming=false WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * distributedPoll) // one dispatch poll reads the new fingerprint
	used := beforeHits.Load()
	runIntent("after the profile change")
	if afterHits.Load() == 0 {
		t.Fatalf("intent after the profile change never reached the new endpoint (old endpoint hits %d → %d)", used, beforeHits.Load())
	}
	if beforeHits.Load() != used {
		t.Fatalf("intent after the profile change still used the old endpoint (%d → %d)", used, beforeHits.Load())
	}
}
