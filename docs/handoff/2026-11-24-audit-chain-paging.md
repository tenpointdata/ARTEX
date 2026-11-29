# Audit Chain newest-first paging and approval row deep link (c-601ec6)

Follow-up of c-869050 (E5 web UI).

`GET /api/intercept/history/chain` takes `order=desc` and `before_seq` (`db.AuditFilter.Desc/BeforeSeq`;
ascending stays the default). The Chain tab opens on the newest entries and Load more pages back. The
approvals page takes `?row=<id>` and opens that intercept row read-only in `ApprovalRowSheet`
(reuses `ApprovalDetail`); Verify's mismatched ids narrow the chain and open the row, and a
`row.intercept_pending` chain entry offers "Open approval". Verified: `TestAuditChainPG` and
`TestGovernanceEndpointsPG` against Postgres 17, web `tsc`, i18n, web suites, static build. Not
browser-checked.

## Where
- `db/audit_chain.go` (`AuditFilter.Desc`, `BeforeSeq`), `server/governance_api.go` (`listAuditChain`).
- `web/src/components/audit-chain.tsx`, `audit-chain-detail.tsx`, `audit-chain-verify.tsx`,
  `approval-row-sheet.tsx` (new), `web/src/app/(main)/system/intercept/approvals/page.tsx`.
- `ApprovalDetail`'s `decide` is now optional; without it (or with `readOnly`) no decision actions render.

## Not done
- Not browser-checked: open `/system/intercept/approvals?row=<id>` and the Chain tab against a real backend.
- The active tab is not in the URL, so a `?row=` link opens on the Approvals tab.
