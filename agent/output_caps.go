package agent

// Per-role default output caps (c-83ae7b).
//
// A profile's max_tokens of 0 used to mean "send no cap", but norma's harness
// (harness/query.go loop.maxTokens) then sends 32768 for every provider format,
// and on a max_tokens truncation it retries the same turn up to three times with
// a resume nudge. A degenerate repetition loop in any role could therefore run
// 4×32768 output tokens per turn: 10–20 minutes on a single-slot local model,
// starving every other task, or wasted spend on a paid one.
//
// Each role now applies its own default when the profile sets 0. A profile cap
// above 0 is the operator's explicit choice and is used as is (larger or
// smaller). The goals decomposer has its own, stricter rule (GoalsMaxTokens,
// c-7361b4) because its output is a few small tool calls.
//
// Sizes come from llm_usage on the local deployment (2,553 replies, 2026-11-24):
//
//	role       n     p50  p99   max
//	worker     1891  119  1642  3511
//	planner    319   174  2337  2972
//	chat       239   89   4748  5823   (worker column empty)
//	compactor  98    0    368   368
//
// 16384 leaves about three times the largest observed reply (reasoning
// included) and halves the worst case of a runaway turn.
const (
	PlannerMaxTokens   = 16384
	WorkerMaxTokens    = 16384 // worker reports can be long; keep the same headroom as the planner
	MainAgentMaxTokens = 16384
	ChatMaxTokens      = 16384
	// CompactorMaxTokens caps one compression body. It never follows the profile:
	// the body is a short summary by contract.
	CompactorMaxTokens = 1500
)

// roleReplyCap resolves a role's per-reply output cap: the profile's value when
// it is set (> 0), else the role's default. fn may be nil (no profile wired).
func roleReplyCap(fn func() int, roleDefault int) int {
	if fn != nil {
		if v := fn(); v > 0 {
			return v
		}
	}
	return roleDefault
}
