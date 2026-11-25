package db

// LLMConfigFingerprint is a digest of everything a process builds its LLM
// providers and task agent bundles from: every llm_profiles row (the active
// flag, model, endpoint, sealed key, rates, failover order, streaming, caps),
// every agents row (profile binding, turn/time budgets, web search, prompts),
// and the settings rows named by settingKeys. A worker node polls it (E7,
// docs/DISTRIBUTED.md) because the control node's API applies a profile or
// agent change only in its own memory; the digest changes on any write through
// any path, so no write site has to remember to bump a revision.
func (d *DB) LLMConfigFingerprint(settingKeys []string) (string, error) {
	var fp string
	err := d.QueryRow(`SELECT md5(
  COALESCE((SELECT string_agg(p::text, E'\n' ORDER BY p.id) FROM llm_profiles p), '') || E'\x1e' ||
  COALESCE((SELECT string_agg(a::text, E'\n' ORDER BY a.id) FROM agents a), '') || E'\x1e' ||
  COALESCE((SELECT string_agg(s.key || '=' || s.value, E'\n' ORDER BY s.key) FROM settings s WHERE s.key = ANY($1)), ''))`,
		settingKeys).Scan(&fp)
	return fp, err
}
