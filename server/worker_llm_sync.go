package server

import (
	"log"

	"github.com/Autumn-27/artex/db"
)

// sharedLLMSettingKeys are the settings rows whose change makes the control
// node's API rebuild providers or agents (putSettings, pgSaveLLMRetryPolicy):
// they are held in a process's memory or read only when a chain or a bundle is
// built. The capture switch, global proxy and web search follow their own path
// (syncSharedEgress); rows read on every call (noa_compaction) need nothing.
var sharedLLMSettingKeys = []string{settingLLMRecord, settingLLMPoolOn, settingLLMPoolBindFallback,
	settingAgentTrafficBinding, db.LLMRetryPolicyKey}

// syncSharedLLM applies an LLM profile, agent binding or LLM setting changed
// through the control node's API, which rebuilds providers and agents only in
// the control process. Each poll the worker node reads db.LLMConfigFingerprint;
// on a change it re-reads the in-memory settings, drops the per-profile
// provider caches and the task agent bundles and reapplies the active profile
// (as the control node's handlers do), so the next intent claimed here runs on
// the new configuration. A read error keeps the current agents: unlike the
// egress path, a stale model is not a scope risk, and the next poll retries.
func (s *Server) syncSharedLLM() {
	fp, err := s.m.pg.LLMConfigFingerprint(sharedLLMSettingKeys)
	w := s.engine.wnode
	if err != nil {
		log.Printf("[node %s] read LLM configuration: %v", s.node.NodeID, err)
		return
	}
	if w.llmConfig == fp {
		return
	}
	first := w.llmConfig == ""
	w.llmConfig = fp
	if first {
		return // the agents were built from this configuration at start-up
	}
	log.Printf("[node %s] LLM profiles or agents changed on the control node; rebuilding providers and task agents", s.node.NodeID)
	s.m.reloadLLMRecord()
	s.applyRetryPolicy() // circuit-breaker thresholds, as pgSaveLLMRetryPolicy does
	s.invalidateProfileAgents()
	s.reapplyActiveProfile()
}
