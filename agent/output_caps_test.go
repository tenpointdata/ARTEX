package agent

import (
	"context"
	"iter"
	"testing"

	"github.com/Autumn-27/norma/llm"
)

// Each role resolves its cap the same way: no resolver or a profile value of 0
// gives the role default, a positive profile value wins as is.
func TestRoleOutputCapDefaults(t *testing.T) {
	type role struct {
		name    string
		def     int
		resolve func(fn func() int) int
	}
	roles := []role{
		{"planner", PlannerMaxTokens, func(fn func() int) int { p := &Planner{}; p.SetMaxTokens(fn); return p.maxTokens() }},
		{"worker", WorkerMaxTokens, func(fn func() int) int { w := &Worker{}; w.SetMaxTokens(fn); return w.maxTokens() }},
		{"mainagent", MainAgentMaxTokens, func(fn func() int) int { m := &MainAgent{}; m.SetMaxTokens(fn); return m.maxTokens() }},
		{"chat", ChatMaxTokens, func(fn func() int) int { c := &ChatAgent{}; c.SetMaxTokens(fn); return c.maxTokens() }},
	}
	for _, r := range roles {
		t.Run(r.name, func(t *testing.T) {
			if r.def <= 0 || r.def >= 32768 {
				t.Fatalf("default %d must be positive and below norma's 32768 fallback", r.def)
			}
			cases := []struct {
				name string
				fn   func() int
				want int
			}{
				{"unset", nil, r.def},
				{"profile 0", func() int { return 0 }, r.def},
				{"profile negative", func() int { return -1 }, r.def},
				{"profile smaller", func() int { return 4096 }, 4096},
				{"profile larger", func() int { return 65536 }, 65536},
			}
			for _, c := range cases {
				if got := r.resolve(c.fn); got != c.want {
					t.Errorf("%s: got %d, want %d", c.name, got, c.want)
				}
			}
		})
	}
}

// capProvider records the MaxTokens of every request it receives.
type capProvider struct{ seen []int }

func (p *capProvider) Stream(_ context.Context, req llm.CompletionRequest) iter.Seq2[llm.StreamEvent, error] {
	p.seen = append(p.seen, req.MaxTokens)
	return func(yield func(llm.StreamEvent, error) bool) {
		if yield(llm.StreamEvent{Type: llm.SETextDelta, Text: "ok"}, nil) {
			yield(llm.StreamEvent{Type: llm.SEMessageStop}, nil)
		}
	}
}

func (p *capProvider) Complete(_ context.Context, req llm.CompletionRequest) (llm.Message, string, llm.Usage, error) {
	p.seen = append(p.seen, req.MaxTokens)
	return llm.Message{Role: llm.RoleAssistant, Content: []llm.ContentBlock{llm.TextBlock("ok")}}, "end_turn", llm.Usage{}, nil
}

// End to end through the norma harness: a worker with a profile cap of 0 sends
// WorkerMaxTokens on the wire, not norma's 32768 fallback.
func TestWorkerSendsRoleDefaultCapThroughHarness(t *testing.T) {
	f := newSessionFixture(t)
	prov := &capProvider{}
	w := NewWorker(prov, "test-model", t.TempDir(), nil, 0, 3)
	w.SetMaxTokens(func() int { return 0 })
	if _, _, err := w.Execute(t.Context(), "work#1", f.expID, nil, f.ts, f.intent, passHooks{}, nil, nil, nil); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(prov.seen) == 0 {
		t.Fatal("provider saw no request")
	}
	for i, got := range prov.seen {
		if got != WorkerMaxTokens {
			t.Fatalf("request %d sent max_tokens=%d, want %d", i, got, WorkerMaxTokens)
		}
	}
}

// The compactor's body call is capped by CompactorMaxTokens, independent of any profile.
func TestCompactorBodyUsesCompactorCap(t *testing.T) {
	prov := &capProvider{}
	c := &Compactor{prov: prov}
	if _, err := c.compress(t.Context(), &coldGraph{}, block{Members: []int64{1}}, nil); err != nil {
		t.Fatalf("compress: %v", err)
	}
	if len(prov.seen) != 1 || prov.seen[0] != CompactorMaxTokens {
		t.Fatalf("seen=%v, want one request with %d", prov.seen, CompactorMaxTokens)
	}
}
