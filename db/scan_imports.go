package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// Scanner imports: one scan_imports row per uploaded file, the assets it
// touched (scan_import_assets) and the findings it created
// (finding_import_sources). An imported finding is a scanner claim, never a
// verified one: it is written unverified at POE 0, and a re-import of the same
// result (same dedup key) leaves the existing finding untouched.

// ScanImport is one uploaded scanner file and its outcome counters.
type ScanImport struct {
	ID               int64   `json:"id"`
	Format           string  `json:"format"`
	ToolName         string  `json:"tool_name"`
	ToolVersion      string  `json:"tool_version"`
	FileName         string  `json:"file_name"`
	FileSHA256       string  `json:"file_sha256"`
	TaskID           *int64  `json:"task_id,omitempty"`
	ImportedBy       string  `json:"imported_by"`
	Records          int     `json:"records"`
	Assets           int     `json:"assets"`
	FindingsNew      int     `json:"findings_new"`
	FindingsExisting int     `json:"findings_existing"`
	Skipped          int     `json:"skipped"`
	Informational    int     `json:"informational"`
	Truncated        bool    `json:"truncated"`
	FactNodeID       *int64  `json:"fact_node_id,omitempty"`     // the import's exploration fact (task imports)
	AnchorAssetIDs   []int64 `json:"anchor_asset_ids,omitempty"` // runtime assets the code findings anchor to
	// LaneCounts counts the findings this import created, per lane (runtime |
	// sast | sca); filled by ListScanImports.
	LaneCounts map[string]int `json:"lane_counts,omitempty"`
	CreatedAt  time.Time      `json:"created_at"`
}

func nullTask(id *int64) any {
	if id == nil || *id <= 0 {
		return nil
	}
	return *id
}

// CreateScanImport inserts the import row (counters are filled by FinishScanImport).
func (d *DB) CreateScanImport(ctx context.Context, im *ScanImport) error {
	return d.QueryRowContext(ctx, `INSERT INTO scan_imports(format, tool_name, tool_version, file_name, file_sha256, task_id, imported_by)
VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id, created_at`,
		im.Format, im.ToolName, im.ToolVersion, im.FileName, im.FileSHA256, nullTask(im.TaskID), im.ImportedBy,
	).Scan(&im.ID, &im.CreatedAt)
}

// FinishScanImport stores the outcome counters.
func (d *DB) FinishScanImport(ctx context.Context, im *ScanImport) error {
	_, err := d.ExecContext(ctx, `UPDATE scan_imports SET records=$2, assets=$3, findings_new=$4, findings_existing=$5,
	skipped=$6, informational=$7, truncated=$8 WHERE id=$1`,
		im.ID, im.Records, im.Assets, im.FindingsNew, im.FindingsExisting, im.Skipped, im.Informational, im.Truncated)
	return err
}

// ListScanImports returns one page of imports, newest first, and the total
// number of imports (for the pager). limit is clamped to 1..500 (default 100);
// a negative offset counts as 0.
func (d *DB) ListScanImports(ctx context.Context, limit, offset int) ([]*ScanImport, int, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	var total int
	if err := d.QueryRowContext(ctx, `SELECT count(*) FROM scan_imports`).Scan(&total); err != nil {
		return nil, 0, err
	}
	out, err := d.scanImportPage(ctx, limit, offset)
	return out, total, err
}

func (d *DB) scanImportPage(ctx context.Context, limit, offset int) ([]*ScanImport, error) {
	rows, err := d.QueryContext(ctx, `SELECT id, format, tool_name, tool_version, file_name, file_sha256, task_id, imported_by,
	records, assets, findings_new, findings_existing, skipped, informational, truncated, fact_node_id, anchor_asset_ids, created_at,
	(SELECT COALESCE(jsonb_object_agg(l.lane, l.n), '{}'::jsonb) FROM (
		SELECT CASE WHEN s.lane = '' THEN 'runtime' ELSE s.lane END AS lane, count(*) AS n
		FROM finding_import_sources s WHERE s.import_id = scan_imports.id GROUP BY 1) l)
FROM scan_imports ORDER BY created_at DESC, id DESC LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*ScanImport
	for rows.Next() {
		var im ScanImport
		var task, fact sql.NullInt64
		var anchors, lanes []byte
		if err := rows.Scan(&im.ID, &im.Format, &im.ToolName, &im.ToolVersion, &im.FileName, &im.FileSHA256, &task, &im.ImportedBy,
			&im.Records, &im.Assets, &im.FindingsNew, &im.FindingsExisting, &im.Skipped, &im.Informational, &im.Truncated,
			&fact, &anchors, &im.CreatedAt, &lanes); err != nil {
			return nil, err
		}
		if fact.Valid {
			im.FactNodeID = &fact.Int64
		}
		_ = json.Unmarshal(anchors, &im.AnchorAssetIDs)
		_ = json.Unmarshal(lanes, &im.LaneCounts)
		if task.Valid {
			im.TaskID = &task.Int64
		}
		out = append(out, &im)
	}
	return out, rows.Err()
}

// AddScanImportAsset records that an import touched an asset. Idempotent.
func (d *DB) AddScanImportAsset(ctx context.Context, importID, assetID int64, record string) error {
	_, err := d.ExecContext(ctx, `INSERT INTO scan_import_assets(import_id, asset_id, record) VALUES ($1,$2,$3)
ON CONFLICT (import_id, asset_id) DO NOTHING`, importID, assetID, record)
	return err
}

// ImportedFinding is one scanner result to store as an unverified finding.
// Summary must be built from typed fields only; scanner free text belongs in
// Evidence, already framed as untrusted data by the caller.
type ImportedFinding struct {
	ImportID  int64
	TaskID    *int64
	VulnClass string
	Name      string
	Severity  string
	Summary   string
	Evidence  string
	Worker    string
	AssetIDs  []int64
	Tool      string
	RuleID    string
	DedupKey  string
	Record    string
	Note      string // verification note, e.g. "imported from nuclei; not verified"

	// Lane is runtime, sast or sca; Location and Line are the repo-relative
	// code location of a code finding (empty for runtime findings).
	Lane     string
	Location string
	Line     int
	// FactNodeID, when set, is the import's exploration fact (AddScanImportFact):
	// a new finding then also becomes a finding node of the task's exploration
	// graph, anchored to AssetIDs, that the fact yields. Requires TaskID.
	FactNodeID int64
}

// ErrImportedFindingInvalid is returned for a missing dedup key or bad severity.
var ErrImportedFindingInvalid = errors.New("imported finding needs a dedup key and a valid severity")

// AddImportedFinding inserts the finding and its provenance in one transaction.
// When the dedup key is already known it returns that finding's id with
// created=false and changes nothing: an import never edits, re-opens or
// promotes an existing finding.
func (d *DB) AddImportedFinding(ctx context.Context, f ImportedFinding) (id int64, created bool, err error) {
	if f.DedupKey == "" || !ValidSeverity(f.Severity) {
		return 0, false, ErrImportedFindingInvalid
	}
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback()
	// Serialize writers of one key so two concurrent imports cannot both insert.
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('finding_import:' || $1))`, f.DedupKey); err != nil {
		return 0, false, err
	}
	err = tx.QueryRowContext(ctx, `SELECT finding_id FROM finding_import_sources WHERE dedup_key=$1`, f.DedupKey).Scan(&id)
	if err == nil {
		if err = addFindingImportLink(ctx, tx, id, f); err != nil {
			return 0, false, err
		}
		return id, false, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, false, err
	}
	aids := f.AssetIDs
	if aids == nil {
		aids = []int64{}
	}
	aidsJSON, _ := json.Marshal(aids)
	var node any
	if f.FactNodeID > 0 {
		nid, gerr := importedFindingNodeTx(ctx, tx, f)
		if gerr != nil {
			return 0, false, gerr
		}
		node = nid
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO findings
	(task_id, node_id, vulnclass, name, severity, summary, evidence, worker, asset_ids, status, verification_status, poe_level, verification_note)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb,$10,$11,0,$12) RETURNING id`,
		nullTask(f.TaskID), node, f.VulnClass, f.Name, f.Severity, f.Summary, f.Evidence, f.Worker, string(aidsJSON),
		FindingPending, VerificationUnverified, f.Note).Scan(&id)
	if err != nil {
		return 0, false, err
	}
	var imp any
	if f.ImportID > 0 {
		imp = f.ImportID
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO finding_import_sources(finding_id, import_id, tool, rule_id, dedup_key, record, lane, location, line)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`, id, imp, f.Tool, f.RuleID, f.DedupKey, f.Record, f.Lane, f.Location, f.Line); err != nil {
		return 0, false, err
	}
	if err = addFindingImportLink(ctx, tx, id, f); err != nil {
		return 0, false, err
	}
	return id, true, tx.Commit()
}

// addFindingImportLink records that f's import reported the finding. Idempotent;
// a no-op for findings added without an import.
func addFindingImportLink(ctx context.Context, tx *sql.Tx, findingID int64, f ImportedFinding) error {
	if f.ImportID <= 0 {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO finding_import_links(finding_id, import_id, record) VALUES ($1,$2,$3)
ON CONFLICT (finding_id, import_id) DO NOTHING`, findingID, f.ImportID, f.Record)
	return err
}

// FindingImportSource is the provenance of an imported finding.
type FindingImportSource struct {
	FindingID int64     `json:"finding_id"`
	ImportID  *int64    `json:"import_id,omitempty"`
	Tool      string    `json:"tool"`
	RuleID    string    `json:"rule_id"`
	DedupKey  string    `json:"dedup_key"`
	Record    string    `json:"record"`
	Lane      string    `json:"lane"`
	Location  string    `json:"location,omitempty"`
	Line      int       `json:"line,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	// Imports lists every import that reported the finding, oldest first.
	Imports []FindingImportLink `json:"imports"`
}

// FindingImportLink is one import that reported a finding.
type FindingImportLink struct {
	ImportID  int64     `json:"import_id"`
	TaskID    *int64    `json:"task_id,omitempty"`
	Format    string    `json:"format"`
	Record    string    `json:"record"`
	CreatedAt time.Time `json:"created_at"`
}

// FindingImportSourceByFinding returns the provenance of a finding, nil when
// the finding was not imported.
func (d *DB) FindingImportSourceByFinding(ctx context.Context, findingID int64) (*FindingImportSource, error) {
	var s FindingImportSource
	var imp sql.NullInt64
	err := d.QueryRowContext(ctx, `SELECT finding_id, import_id, tool, rule_id, dedup_key, record, lane, location, line, created_at
FROM finding_import_sources WHERE finding_id=$1`, findingID).Scan(&s.FindingID, &imp, &s.Tool, &s.RuleID, &s.DedupKey, &s.Record,
		&s.Lane, &s.Location, &s.Line, &s.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if imp.Valid {
		s.ImportID = &imp.Int64
	}
	s.Imports = []FindingImportLink{}
	rows, err := d.QueryContext(ctx, `SELECT l.import_id, i.task_id, i.format, l.record, l.created_at
FROM finding_import_links l JOIN scan_imports i ON i.id = l.import_id
WHERE l.finding_id=$1 ORDER BY l.created_at, l.import_id`, findingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var l FindingImportLink
		var task sql.NullInt64
		if err := rows.Scan(&l.ImportID, &task, &l.Format, &l.Record, &l.CreatedAt); err != nil {
			return nil, err
		}
		if task.Valid {
			l.TaskID = &task.Int64
		}
		s.Imports = append(s.Imports, l)
	}
	return &s, rows.Err()
}
