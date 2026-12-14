package repos

import (
	"database/sql"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/waseem-polus/aycorn/server/internal/models"
)

var (
	ErrDuplicateDocumentTag        = errors.New("a tag with that name already exists in this project")
	ErrDocumentTaskProjectMismatch = errors.New("document and task must belong to the same project")
)

type DocumentRepo struct {
	DB *sql.DB
}

const (
	documentSummaryColumns = `id, project, title, kind, fileName, mime, fileSize, isOutdated, timeCreated, timeModified`
	documentDetailColumns  = `id, project, title, kind, body, markdown, fileName, mime, fileSize, isOutdated, timeCreated, timeModified`
)

func scanDocumentSummary(s rowScanner, d *models.DocumentSummary) error {
	var outdated int
	if err := s.Scan(
		&d.ID,
		&d.Project,
		&d.Title,
		&d.Kind,
		&d.FileName,
		&d.Mime,
		&d.FileSize,
		&outdated,
		&d.TimeCreated,
		&d.TimeModified,
	); err != nil {
		return err
	}
	d.IsOutdated = outdated != 0
	d.Tags = []models.DocumentTag{}
	d.LinkedTasks = []models.DocumentLinkedTask{}
	return nil
}

func scanDocumentDetail(s rowScanner, d *models.Document) error {
	var outdated int
	if err := s.Scan(
		&d.ID,
		&d.Project,
		&d.Title,
		&d.Kind,
		&d.Body,
		&d.Markdown,
		&d.FileName,
		&d.Mime,
		&d.FileSize,
		&outdated,
		&d.TimeCreated,
		&d.TimeModified,
	); err != nil {
		return err
	}
	d.IsOutdated = outdated != 0
	d.Tags = []models.DocumentTag{}
	d.LinkedTasks = []models.DocumentLinkedTask{}
	return nil
}

func scanDocumentTag(s rowScanner, t *models.DocumentTag) error {
	return s.Scan(&t.ID, &t.Project, &t.Name, &t.Color)
}

func scanDocumentAttachment(s rowScanner, a *models.DocumentAttachment) error {
	return s.Scan(&a.ID, &a.DocumentID, &a.Mime, &a.Size, &a.Data, &a.TimeCreated)
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

type docTagRow struct {
	docID int
	tag   models.DocumentTag
}

type docLinkedTaskRow struct {
	docID int
	task  models.DocumentLinkedTask
}

func (repo *DocumentRepo) loadTagsForDocuments(q sqlQuerier, docIDs []int) (map[int][]models.DocumentTag, error) {
	result := make(map[int][]models.DocumentTag, len(docIDs))
	if len(docIDs) == 0 {
		return result, nil
	}
	placeholders, args := intIdPlaceholders(docIDs)
	rows, err := queryRows(
		q,
		func(s rowScanner, r *docTagRow) error {
			return s.Scan(&r.docID, &r.tag.ID, &r.tag.Project, &r.tag.Name, &r.tag.Color)
		},
		`SELECT dta.document, dt.id, dt.project, dt.name, dt.color
		   FROM document_tag_assignment dta
		   INNER JOIN document_tag dt ON dt.id = dta.tag
		  WHERE dta.document IN (`+placeholders+`)
		  ORDER BY dt.name COLLATE NOCASE ASC, dt.id ASC;`,
		args...,
	)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.docID] = append(result[row.docID], row.tag)
	}
	return result, nil
}

func (repo *DocumentRepo) loadLinkedTasksForDocuments(q sqlQuerier, docIDs []int) (map[int][]models.DocumentLinkedTask, error) {
	result := make(map[int][]models.DocumentLinkedTask, len(docIDs))
	if len(docIDs) == 0 {
		return result, nil
	}
	placeholders, args := intIdPlaceholders(docIDs)
	rows, err := queryRows(
		q,
		func(s rowScanner, r *docLinkedTaskRow) error {
			return s.Scan(&r.docID, &r.task.ID, &r.task.Name)
		},
		`SELECT td.document, t.id, t.name
		   FROM task_document td
		   INNER JOIN task t ON t.id = td.task
		  WHERE td.document IN (`+placeholders+`)
		  ORDER BY t.id ASC;`,
		args...,
	)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.docID] = append(result[row.docID], row.task)
	}
	return result, nil
}

func (repo *DocumentRepo) hydrateSummaries(q sqlQuerier, docs []models.DocumentSummary) error {
	if len(docs) == 0 {
		return nil
	}
	docIDs := make([]int, len(docs))
	for i := range docs {
		docIDs[i] = docs[i].ID
	}
	tagsByDoc, err := repo.loadTagsForDocuments(q, docIDs)
	if err != nil {
		return err
	}
	tasksByDoc, err := repo.loadLinkedTasksForDocuments(q, docIDs)
	if err != nil {
		return err
	}
	for i := range docs {
		if tags, ok := tagsByDoc[docs[i].ID]; ok {
			docs[i].Tags = tags
		}
		if tasks, ok := tasksByDoc[docs[i].ID]; ok {
			docs[i].LinkedTasks = tasks
		}
	}
	return nil
}

// qualifiedSummaryColumns is documentSummaryColumns aliased to `d`, for
// queries that join document_fts (whose title/fileName/markdown would clash).
var qualifiedSummaryColumns = "d." + strings.ReplaceAll(documentSummaryColumns, ", ", ", d.")

// withExtraScan appends extra destinations after the shared summary columns so
// scanDocumentSummary stays the single scanner for every document list query.
type withExtraScan struct {
	rowScanner
	extra []any
}

func (s withExtraScan) Scan(dest ...any) error {
	return s.rowScanner.Scan(append(dest, s.extra...)...)
}

// appendDocumentFilters appends the WHERE predicates shared by ListAll and
// Search; queries must alias document as d.
func appendDocumentFilters(query string, args []any, f models.DocumentFilters) (string, []any) {
	if f.ProjectID > 0 {
		query += ` AND d.project = ?`
		args = append(args, f.ProjectID)
	}
	if !f.IncludeOutdated {
		query += ` AND d.isOutdated = 0`
	}
	if f.Kind != "" {
		query += ` AND d.kind = ?`
		args = append(args, f.Kind)
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		pat := "%" + escapeLike(s) + "%"
		query += ` AND (d.title LIKE ? ESCAPE '\' OR d.fileName LIKE ? ESCAPE '\' OR d.markdown LIKE ? ESCAPE '\')`
		args = append(args, pat, pat, pat)
	}
	if len(f.TagIDs) > 0 {
		placeholders, tagArgs := intIdPlaceholders(f.TagIDs)
		query += ` AND EXISTS (SELECT 1 FROM document_tag_assignment dta WHERE dta.document = d.id AND dta.tag IN (` + placeholders + `))`
		args = append(args, tagArgs...)
	}
	if len(f.TagNames) > 0 {
		placeholders, tagArgs := intIdPlaceholders(f.TagNames)
		query += ` AND EXISTS (
			SELECT 1
			  FROM document_tag_assignment dta
			  INNER JOIN document_tag dt ON dt.id = dta.tag
			 WHERE dta.document = d.id
			   AND dt.name COLLATE NOCASE IN (` + placeholders + `)
		)`
		args = append(args, tagArgs...)
	}
	switch f.Linked {
	case "linked":
		query += ` AND EXISTS (SELECT 1 FROM task_document td WHERE td.document = d.id)`
	case "unlinked":
		query += ` AND NOT EXISTS (SELECT 1 FROM task_document td WHERE td.document = d.id)`
	}
	if f.TaskID > 0 {
		query += ` AND EXISTS (SELECT 1 FROM task_document td WHERE td.document = d.id AND td.task = ?)`
		args = append(args, f.TaskID)
	}
	return query, args
}

// ListAll returns hydrated summaries matching filters, newest first, capped at
// limit when limit > 0, plus the total number of matches before the cap.
func (repo *DocumentRepo) ListAll(filters models.DocumentFilters, limit int) ([]models.DocumentSummary, int, error) {
	query, args := appendDocumentFilters(
		`SELECT `+qualifiedSummaryColumns+`, COUNT(*) OVER () FROM document d WHERE 1=1`, nil, filters,
	)
	query += ` ORDER BY d.timeModified DESC, d.id DESC`
	if limit > 0 {
		query += ` LIMIT ?`
		args = append(args, limit)
	}

	total := 0
	docs, err := queryRows(repo.DB, func(s rowScanner, d *models.DocumentSummary) error {
		return scanDocumentSummary(withExtraScan{s, []any{&total}}, d)
	}, query+`;`, args...)
	if err != nil {
		return nil, 0, err
	}
	if err := repo.hydrateSummaries(repo.DB, docs); err != nil {
		return nil, 0, err
	}
	return docs, total, nil
}

// DocumentSearchRow pairs a hydrated DocumentSummary with its raw markdown
// (used by the service layer to compute matched headings) and ranking metadata.
type DocumentSearchRow struct {
	Document models.DocumentSummary
	Markdown string
	Score    float64
	Snippet  string
}

const (
	maxSearchTerms = 16
	// FTS5 snippet highlight sentinels: control characters cannot collide with
	// literal "<<"/">>" in document text (e.g. shell heredocs), so the body-vs-
	// title snippet choice is exact. They become "<<"/">>" before returning.
	snippetOpen  = "\x02"
	snippetClose = "\x03"
)

var snippetMarkers = strings.NewReplacer(snippetOpen, "<<", snippetClose, ">>")

// tokenizeSearchQuery extracts deduplicated Unicode alphanumeric tokens so any
// user or agent query (including punctuation, quotes, colons, hyphens, or FTS5
// keywords like AND/OR/NOT/NEAR) compiles into a valid FTS5 query.
func tokenizeSearchQuery(raw string) []string {
	var terms []string
	seen := make(map[string]struct{})
	var cur strings.Builder

	flush := func() {
		if cur.Len() == 0 {
			return
		}
		tok := cur.String()
		cur.Reset()
		if _, ok := seen[tok]; ok || len(terms) >= maxSearchTerms {
			return
		}
		seen[tok] = struct{}{}
		terms = append(terms, tok)
	}

	for _, r := range raw {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			cur.WriteRune(unicode.ToLower(r))
		} else {
			flush()
		}
	}
	flush()
	return terms
}

// buildFTS5Query quotes each term (terms hold only letters/digits, so quoting
// neutralises FTS5 syntax) and prefix-matches terms of two or more runes, so
// "deploy" finds "deployment" while "C++" -> "c" stays an exact token match
// instead of matching every word starting with c.
func buildFTS5Query(terms []string, useOr bool) string {
	quoted := make([]string, len(terms))
	for i, t := range terms {
		quoted[i] = `"` + t + `"`
		if utf8.RuneCountInString(t) >= 2 {
			quoted[i] += `*`
		}
	}
	sep := " "
	if useOr {
		sep = " OR "
	}
	return strings.Join(quoted, sep)
}

func extractPlainSnippet(title, fileName, markdown, needle string) string {
	lowerNeedle := strings.ToLower(needle)
	for _, src := range []string{markdown, title, fileName} {
		if src == "" {
			continue
		}
		idx := strings.Index(strings.ToLower(src), lowerNeedle)
		if idx < 0 {
			continue
		}
		runes := []rune(src)
		runeStart := len([]rune(src[:idx]))
		runeEnd := runeStart + len([]rune(needle))
		winStart := max(0, runeStart-60)
		winEnd := min(len(runes), runeEnd+80)

		var b strings.Builder
		if winStart > 0 {
			b.WriteString("...")
		}
		b.WriteString(string(runes[winStart:runeStart]))
		b.WriteString("<<")
		b.WriteString(string(runes[runeStart:runeEnd]))
		b.WriteString(">>")
		b.WriteString(string(runes[runeEnd:winEnd]))
		if winEnd < len(runes) {
			b.WriteString("...")
		}
		return strings.Join(strings.Fields(b.String()), " ")
	}
	return ""
}

func (repo *DocumentRepo) searchFTS(ftsQuery string, opts models.DocumentSearchOptions) ([]DocumentSearchRow, error) {
	query, args := appendDocumentFilters(
		`SELECT `+qualifiedSummaryColumns+`, d.markdown,
		        bm25(document_fts, 10.0, 5.0, 1.0) AS rank,
		        snippet(document_fts, 2, char(2), char(3), '...', 24),
		        snippet(document_fts, -1, char(2), char(3), '...', 24)
		   FROM document_fts
		   INNER JOIN document d ON d.id = document_fts.rowid
		  WHERE document_fts MATCH ?`,
		[]any{ftsQuery},
		opts.Filters,
	)
	query += ` ORDER BY rank ASC, d.timeModified DESC, d.id DESC LIMIT ?;`
	args = append(args, opts.Limit)

	return queryRows(repo.DB, func(s rowScanner, r *DocumentSearchRow) error {
		var rank float64
		var bodySnippet, anySnippet string
		if err := scanDocumentSummary(
			withExtraScan{s, []any{&r.Markdown, &rank, &bodySnippet, &anySnippet}}, &r.Document,
		); err != nil {
			return err
		}
		// bm25 is negative; more negative ranks better.
		r.Score = max(-rank, 0)
		// Prefer a highlighted body excerpt; fall back to the best-matching
		// column (title/file name) when only those matched.
		r.Snippet = bodySnippet
		if !strings.Contains(bodySnippet, snippetOpen) {
			r.Snippet = anySnippet
		}
		r.Snippet = snippetMarkers.Replace(r.Snippet)
		return nil
	}, query, args...)
}

func (repo *DocumentRepo) searchLikeFallback(rawQuery string, opts models.DocumentSearchOptions) ([]DocumentSearchRow, error) {
	pat := "%" + escapeLike(rawQuery) + "%"
	query, args := appendDocumentFilters(
		`SELECT `+qualifiedSummaryColumns+`, d.markdown
		   FROM document d
		  WHERE (d.title LIKE ? ESCAPE '\' OR d.fileName LIKE ? ESCAPE '\' OR d.markdown LIKE ? ESCAPE '\')`,
		[]any{pat, pat, pat},
		opts.Filters,
	)
	query += ` ORDER BY CASE WHEN d.title LIKE ? ESCAPE '\' THEN 0 WHEN d.fileName LIKE ? ESCAPE '\' THEN 1 ELSE 2 END ASC, d.timeModified DESC, d.id DESC LIMIT ?;`
	args = append(args, pat, pat, opts.Limit)

	return queryRows(repo.DB, func(s rowScanner, r *DocumentSearchRow) error {
		if err := scanDocumentSummary(withExtraScan{s, []any{&r.Markdown}}, &r.Document); err != nil {
			return err
		}
		r.Score = 1.0
		r.Snippet = extractPlainSnippet(r.Document.Title, r.Document.FileName, r.Markdown, rawQuery)
		return nil
	}, query, args...)
}

// Search performs BM25-ranked FTS5 search across documents with safe query
// tokenization, AND-then-OR fallback, punctuation-only LIKE fallback, and
// set-based hydration of tags and linked tasks. It also returns the query terms
// used, for heading matching.
func (repo *DocumentRepo) Search(opts models.DocumentSearchOptions) ([]DocumentSearchRow, []string, error) {
	trimmed := strings.TrimSpace(opts.Query)
	if trimmed == "" {
		return []DocumentSearchRow{}, []string{}, nil
	}

	terms := tokenizeSearchQuery(trimmed)
	var (
		rows []DocumentSearchRow
		err  error
	)
	switch {
	case len(terms) == 0:
		rows, err = repo.searchLikeFallback(trimmed, opts)
	default:
		rows, err = repo.searchFTS(buildFTS5Query(terms, false), opts)
		if err == nil && len(rows) == 0 && len(terms) > 1 {
			rows, err = repo.searchFTS(buildFTS5Query(terms, true), opts)
		}
	}
	if err != nil {
		return nil, nil, err
	}

	summaries := make([]models.DocumentSummary, len(rows))
	for i := range rows {
		summaries[i] = rows[i].Document
	}
	if err := repo.hydrateSummaries(repo.DB, summaries); err != nil {
		return nil, nil, err
	}
	for i := range rows {
		rows[i].Document = summaries[i]
	}
	return rows, terms, nil
}

func (repo *DocumentRepo) ListByTask(taskID int) ([]models.DocumentSummary, error) {
	docs, err := queryRows(
		repo.DB,
		scanDocumentSummary,
		`SELECT d.id, d.project, d.title, d.kind, d.fileName, d.mime, d.fileSize, d.isOutdated, d.timeCreated, d.timeModified
		   FROM task_document td
		   INNER JOIN document d ON d.id = td.document
		  WHERE td.task = ?
		  ORDER BY td.timeCreated DESC, d.timeModified DESC, d.id DESC;`,
		taskID,
	)
	if err != nil {
		return nil, err
	}
	if err := repo.hydrateSummaries(repo.DB, docs); err != nil {
		return nil, err
	}
	return docs, nil
}

func (repo *DocumentRepo) GetByID(id int) (*models.Document, error) {
	doc, err := queryOne(
		repo.DB,
		scanDocumentDetail,
		`SELECT `+documentDetailColumns+` FROM document WHERE id = ?;`,
		id,
	)
	if err != nil {
		return nil, err
	}
	tagsByDoc, err := repo.loadTagsForDocuments(repo.DB, []int{id})
	if err != nil {
		return nil, err
	}
	if tags, ok := tagsByDoc[id]; ok {
		doc.Tags = tags
	}
	tasksByDoc, err := repo.loadLinkedTasksForDocuments(repo.DB, []int{id})
	if err != nil {
		return nil, err
	}
	if tasks, ok := tasksByDoc[id]; ok {
		doc.LinkedTasks = tasks
	}
	return doc, nil
}

func (repo *DocumentRepo) GetSummaryByID(id int) (*models.DocumentSummary, error) {
	doc, err := repo.GetMetaByID(id)
	if err != nil {
		return nil, err
	}
	docs := []models.DocumentSummary{*doc}
	if err := repo.hydrateSummaries(repo.DB, docs); err != nil {
		return nil, err
	}
	return &docs[0], nil
}

func (repo *DocumentRepo) GetMetaByID(id int) (*models.DocumentSummary, error) {
	return queryOne(
		repo.DB,
		scanDocumentSummary,
		`SELECT `+documentSummaryColumns+` FROM document WHERE id = ?;`,
		id,
	)
}

// GetDownloadByID reads a document's downloadable bytes: the stored file for
// PDFs, the markdown text otherwise.
func (repo *DocumentRepo) GetDownloadByID(id int) (*models.DocumentDownload, error) {
	return queryOne(
		repo.DB,
		func(s rowScanner, d *models.DocumentDownload) error {
			return s.Scan(&d.Kind, &d.Title, &d.FileName, &d.Data)
		},
		`SELECT kind, title, fileName,
		        CASE WHEN kind = 'pdf' THEN fileData ELSE CAST(markdown AS BLOB) END
		   FROM document WHERE id = ?;`,
		id,
	)
}

func insertDocumentInTx(tx *sql.Tx, doc models.Document, fileData []byte, tagIDs []int) (int, error) {
	var blobArg any
	if len(fileData) > 0 {
		blobArg = fileData
	}
	id, err := execInsertID(
		tx,
		`INSERT INTO document (project, title, kind, body, markdown, fileName, mime, fileSize, fileData, isOutdated, timeCreated, timeModified)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);`,
		doc.Project,
		doc.Title,
		doc.Kind,
		doc.Body,
		doc.Markdown,
		doc.FileName,
		doc.Mime,
		doc.FileSize,
		blobArg,
		boolToInt(doc.IsOutdated),
		doc.TimeCreated,
		doc.TimeModified,
	)
	if err != nil {
		return 0, err
	}
	createdID := int(id)

	if len(tagIDs) > 0 {
		placeholders, tagArgs := intIdPlaceholders(tagIDs)
		args := append([]any{createdID, doc.Project}, tagArgs...)
		if _, err := tx.Exec(
			`INSERT OR IGNORE INTO document_tag_assignment (document, tag)
			 SELECT ?, id FROM document_tag WHERE project = ? AND id IN (`+placeholders+`);`,
			args...,
		); err != nil {
			return 0, err
		}
	}
	// Sync the new document's own references, plus any document whose
	// [[Title]] wiki-link may now resolve to it.
	sources, err := wikiReferrersInTx(tx, []string{doc.Title})
	if err != nil {
		return 0, err
	}
	if doc.Kind == "markdown" {
		self := referenceSource{id: createdID, project: doc.Project, body: doc.Body, markdown: doc.Markdown}
		sources = append([]referenceSource{self}, sources...)
	}
	if err := syncReferencesInTx(tx, sources, doc.TimeCreated); err != nil {
		return 0, err
	}
	return createdID, nil
}

func (repo *DocumentRepo) Create(doc models.Document, fileData []byte, tagIDs []int) (int, error) {
	var createdID int
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		var err error
		createdID, err = insertDocumentInTx(tx, doc, fileData, tagIDs)
		return err
	})
	if err != nil {
		return 0, err
	}
	return createdID, nil
}

// CreateAndLinkToTask atomically creates the document and inserts its
// task_document link inside a single SQLite transaction, re-verifying the
// task's project inside the transaction so an orphan document can never remain.
func (repo *DocumentRepo) CreateAndLinkToTask(doc models.Document, fileData []byte, tagIDs []int, taskID int) (int, error) {
	var createdID int
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		taskProjectID, err := taskProjectIDInTx(tx, taskID)
		if err != nil {
			return err
		}
		doc.Project = taskProjectID
		createdID, err = insertDocumentInTx(tx, doc, fileData, tagIDs)
		if err != nil {
			return err
		}
		_, err = tx.Exec(
			`INSERT INTO task_document (task, document, timeCreated) VALUES (?, ?, ?);`,
			taskID, createdID, doc.TimeCreated,
		)
		return err
	})
	if err != nil {
		return 0, err
	}
	return createdID, nil
}

// LinkTask links a document to a task in one transaction, so a concurrent
// task move can't slip between the project check and the insert. Returns
// sql.ErrNoRows when the task or document is missing and
// ErrDocumentTaskProjectMismatch across projects. The insert is idempotent
// (ON CONFLICT DO NOTHING); the bool reports whether a new link was created.
func (repo *DocumentRepo) LinkTask(taskID, docID int, timeCreated string) (bool, error) {
	created := false
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		taskProjectID, err := taskProjectIDInTx(tx, taskID)
		if err != nil {
			return err
		}
		var docProjectID int
		if err := tx.QueryRow(
			`SELECT project FROM document WHERE id = ?;`, docID,
		).Scan(&docProjectID); err != nil {
			return err
		}
		if docProjectID != taskProjectID {
			return ErrDocumentTaskProjectMismatch
		}
		created, err = execModified(
			tx,
			`INSERT INTO task_document (task, document, timeCreated) VALUES (?, ?, ?)
			 ON CONFLICT(task, document) DO NOTHING;`,
			taskID, docID, timeCreated,
		)
		return err
	})
	return created, err
}

func (repo *DocumentRepo) UnlinkTask(taskID, docID int) error {
	return execMustAffect(
		repo.DB,
		`DELETE FROM task_document WHERE task = ? AND document = ?;`,
		taskID, docID,
	)
}

func (repo *DocumentRepo) UpdateMetadata(id, projectID int, title, fileName *string, isOutdated *bool, tagIDs *[]int) error {
	return withTx(repo.DB, func(tx *sql.Tx) error {
		setParts := []string{}
		args := []any{}
		var oldTitle string
		if title != nil {
			if err := tx.QueryRow(`SELECT title FROM document WHERE id = ?;`, id).Scan(&oldTitle); err != nil {
				return err
			}
			setParts = append(setParts, "title = ?")
			args = append(args, *title)
		}
		if fileName != nil {
			setParts = append(setParts, "fileName = ?")
			args = append(args, *fileName)
		}
		if isOutdated != nil {
			setParts = append(setParts, "isOutdated = ?")
			args = append(args, boolToInt(*isOutdated))
		}

		if len(setParts) > 0 {
			args = append(args, id)
			if err := execMustAffect(
				tx,
				`UPDATE document SET `+strings.Join(setParts, ", ")+` WHERE id = ?;`,
				args...,
			); err != nil {
				return err
			}
		} else {
			var exists int
			if err := tx.QueryRow(`SELECT 1 FROM document WHERE id = ?;`, id).Scan(&exists); err != nil {
				return err
			}
		}
		if title != nil && *title != oldTitle {
			if err := resyncWikiReferrersInTx(tx, oldTitle, *title); err != nil {
				return err
			}
		}

		if tagIDs != nil {
			if _, err := tx.Exec(`DELETE FROM document_tag_assignment WHERE document = ?;`, id); err != nil {
				return err
			}
			if len(*tagIDs) > 0 {
				placeholders, tagArgs := intIdPlaceholders(*tagIDs)
				insertArgs := append([]any{id, projectID}, tagArgs...)
				if _, err := tx.Exec(
					`INSERT OR IGNORE INTO document_tag_assignment (document, tag)
					 SELECT ?, id FROM document_tag WHERE project = ? AND id IN (`+placeholders+`);`,
					insertArgs...,
				); err != nil {
					return err
				}
			}
			if len(setParts) == 0 {
				if _, err := tx.Exec(
					`UPDATE document SET timeModified = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = ?;`,
					id,
				); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// UpdateBody writes a markdown document's content and atomically syncs its
// outgoing inline references. An unchanged body and markdown is a no-op, so
// saving without edits leaves timeModified alone.
func (repo *DocumentRepo) UpdateBody(id int, body, markdown string) error {
	return withTx(repo.DB, func(tx *sql.Tx) error {
		var projectID int
		if err := tx.QueryRow(`SELECT project FROM document WHERE id = ? AND kind = 'markdown';`, id).Scan(&projectID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil
			}
			return err
		}
		changed, err := execModified(
			tx,
			`UPDATE document SET body = ?1, markdown = ?2, fileSize = length(CAST(?2 AS BLOB))
			  WHERE id = ?3 AND kind = 'markdown' AND (body <> ?1 OR markdown <> ?2);`,
			body, markdown, id,
		)
		if err != nil {
			return err
		}
		if !changed {
			return nil
		}
		self := referenceSource{id: id, project: projectID, body: body, markdown: markdown}
		return syncReferencesInTx(tx, []referenceSource{self}, "")
	})
}

func (repo *DocumentRepo) Delete(id int) error {
	deleted, err := repo.BulkDelete([]int{id})
	if err != nil {
		return err
	}
	if deleted == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// BulkDelete deletes documents (links cascade) and re-resolves [[Title]]
// wiki-links that pointed at them, which may now resolve to a remaining
// document with the same title.
func (repo *DocumentRepo) BulkDelete(ids []int) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	deleted := 0
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		placeholders, args := intIdPlaceholders(ids)
		titles, err := queryScalars[string](
			tx,
			`DELETE FROM document WHERE id IN (`+placeholders+`) RETURNING title;`,
			args...,
		)
		if err != nil {
			return err
		}
		deleted = len(titles)
		return resyncWikiReferrersInTx(tx, titles...)
	})
	return deleted, err
}

func (repo *DocumentRepo) BulkSetOutdated(ids []int, isOutdated bool) (int, error) {
	return updateManyFields(repo.DB, "document", ids, map[string]any{
		"isOutdated": boolToInt(isOutdated),
	})
}

func (repo *DocumentRepo) BulkUpdateTags(ids, addTagIDs, removeTagIDs []int) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	affected := 0
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		docPlaceholders, docArgs := intIdPlaceholders(ids)
		existingIDs, err := queryScalars[int](
			tx,
			`SELECT id FROM document WHERE id IN (`+docPlaceholders+`);`,
			docArgs...,
		)
		if err != nil {
			return err
		}
		if len(existingIDs) == 0 {
			return nil
		}
		affected = len(existingIDs)
		existPlaceholders, existArgs := intIdPlaceholders(existingIDs)

		if len(removeTagIDs) > 0 {
			remPlaceholders, remArgs := intIdPlaceholders(removeTagIDs)
			args := append(append([]any{}, existArgs...), remArgs...)
			if _, err := tx.Exec(
				`DELETE FROM document_tag_assignment WHERE document IN (`+existPlaceholders+`) AND tag IN (`+remPlaceholders+`);`,
				args...,
			); err != nil {
				return err
			}
		}

		if len(addTagIDs) > 0 {
			addPlaceholders, addArgs := intIdPlaceholders(addTagIDs)
			args := append(append([]any{}, existArgs...), addArgs...)
			if _, err := tx.Exec(
				`INSERT OR IGNORE INTO document_tag_assignment (document, tag)
				 SELECT d.id, t.id
				   FROM document d
				   INNER JOIN document_tag t ON t.project = d.project
				  WHERE d.id IN (`+existPlaceholders+`) AND t.id IN (`+addPlaceholders+`);`,
				args...,
			); err != nil {
				return err
			}
		}

		if len(addTagIDs) > 0 || len(removeTagIDs) > 0 {
			if _, err := tx.Exec(
				`UPDATE document SET timeModified = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id IN (`+existPlaceholders+`);`,
				existArgs...,
			); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return affected, nil
}

// ProjectsForDocuments returns the distinct projects of the existing documents in ids.
func (repo *DocumentRepo) ProjectsForDocuments(ids []int) ([]int, error) {
	placeholders, args := intIdPlaceholders(ids)
	return queryScalars[int](
		repo.DB,
		`SELECT DISTINCT project FROM document WHERE id IN (`+placeholders+`);`,
		args...,
	)
}

func (repo *DocumentRepo) CountTagsInProject(projectID int, tagIDs []int) (int, error) {
	if len(tagIDs) == 0 {
		return 0, nil
	}
	placeholders, tagArgs := intIdPlaceholders(tagIDs)
	args := append([]any{projectID}, tagArgs...)
	var count int
	if err := repo.DB.QueryRow(
		`SELECT COUNT(*) FROM document_tag WHERE project = ? AND id IN (`+placeholders+`);`,
		args...,
	).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

// ensureTagsInTx creates any missing project tags (case-insensitive, default
// gray) in one multi-row INSERT. names must be non-empty and deduplicated.
func ensureTagsInTx(tx *sql.Tx, projectID int, names []string) error {
	values := strings.TrimRight(strings.Repeat("(?, ?, 'gray'),", len(names)), ",")
	args := make([]any, 0, 2*len(names))
	for _, name := range names {
		args = append(args, projectID, name)
	}
	_, err := tx.Exec(
		`INSERT INTO document_tag (project, name, color) VALUES `+values+`
		 ON CONFLICT(project, name COLLATE NOCASE) DO NOTHING;`,
		args...,
	)
	return err
}

// assignTagNamesInTx ensures the named project tags exist and assigns them to
// the document, set-based.
func assignTagNamesInTx(tx *sql.Tx, docID, projectID int, names []string) error {
	if len(names) == 0 {
		return nil
	}
	if err := ensureTagsInTx(tx, projectID, names); err != nil {
		return err
	}
	placeholders, nameArgs := intIdPlaceholders(names)
	_, err := tx.Exec(
		`INSERT OR IGNORE INTO document_tag_assignment (document, tag)
		 SELECT ?, id FROM document_tag WHERE project = ? AND name COLLATE NOCASE IN (`+placeholders+`);`,
		append([]any{docID, projectID}, nameArgs...)...,
	)
	return err
}

func (repo *DocumentRepo) ResolveOrCreateTagsByName(projectID int, names []string) ([]int, error) {
	if len(names) == 0 {
		return []int{}, nil
	}
	var ids []int
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		if err := ensureTagsInTx(tx, projectID, names); err != nil {
			return err
		}
		placeholders, nameArgs := intIdPlaceholders(names)
		var err error
		ids, err = queryScalars[int](
			tx,
			`SELECT id FROM document_tag WHERE project = ? AND name COLLATE NOCASE IN (`+placeholders+`) ORDER BY id ASC;`,
			append([]any{projectID}, nameArgs...)...,
		)
		return err
	})
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// CreateFromMarkdown atomically validates that every taskID exists in
// doc.Project, inserts the document, creates/assigns tags by name, and links
// all taskIDs inside a single SQLite transaction.
func (repo *DocumentRepo) CreateFromMarkdown(doc models.Document, tagNames []string, taskIDs []int) (int, error) {
	var createdID int
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		var taskPlaceholders string
		var taskArgs []any
		if len(taskIDs) > 0 {
			taskPlaceholders, taskArgs = intIdPlaceholders(taskIDs)
			projects, err := queryScalars[int](
				tx,
				`SELECT c.project
				   FROM task t
				   INNER JOIN checklist c ON c.id = t.checklist
				  WHERE t.id IN (`+taskPlaceholders+`);`,
				taskArgs...,
			)
			if err != nil {
				return err
			}
			if len(projects) != len(taskIDs) {
				return sql.ErrNoRows
			}
			for _, p := range projects {
				if p != doc.Project {
					return ErrDocumentTaskProjectMismatch
				}
			}
		}

		var err error
		createdID, err = insertDocumentInTx(tx, doc, nil, nil)
		if err != nil {
			return err
		}
		if err := assignTagNamesInTx(tx, createdID, doc.Project, tagNames); err != nil {
			return err
		}
		if len(taskIDs) > 0 {
			_, err = tx.Exec(
				`INSERT OR IGNORE INTO task_document (task, document, timeCreated)
				 SELECT id, ?, ? FROM task WHERE id IN (`+taskPlaceholders+`);`,
				append([]any{createdID, doc.TimeCreated}, taskArgs...)...,
			)
		}
		return err
	})
	if err != nil {
		return 0, err
	}
	return createdID, nil
}

// DocumentAtomicUpdate describes a transactional partial update to a document's
// metadata, content, and tag assignments.
type DocumentAtomicUpdate struct {
	Title       *string
	FileNameFn  func(kind string) *string
	IsOutdated  *bool
	ContentFn   func(kind, existingBody, existingMarkdown string) (newBody, newMarkdown string, changed bool, err error)
	ReplaceTags *[]string
	AddTags     []string
	RemoveTags  []string
}

// UpdateAtomic executes an all-or-nothing document update inside a single
// SQLite transaction.
func (repo *DocumentRepo) UpdateAtomic(id int, opts DocumentAtomicUpdate) error {
	return withTx(repo.DB, func(tx *sql.Tx) error {
		var (
			project          int
			kind             string
			existingTitle    string
			existingBody     string
			existingMarkdown string
		)
		if err := tx.QueryRow(
			`SELECT project, kind, title, body, markdown FROM document WHERE id = ?;`, id,
		).Scan(&project, &kind, &existingTitle, &existingBody, &existingMarkdown); err != nil {
			return err
		}

		setParts := []string{}
		args := []any{}

		if opts.Title != nil {
			setParts = append(setParts, "title = ?")
			args = append(args, *opts.Title)
			if opts.FileNameFn != nil {
				if fn := opts.FileNameFn(kind); fn != nil {
					setParts = append(setParts, "fileName = ?")
					args = append(args, *fn)
				}
			}
		}
		if opts.IsOutdated != nil {
			setParts = append(setParts, "isOutdated = ?")
			args = append(args, boolToInt(*opts.IsOutdated))
		}
		var (
			contentChanged bool
			syncedBody     string
			syncedMarkdown string
		)
		if opts.ContentFn != nil {
			newBody, newMarkdown, changed, err := opts.ContentFn(kind, existingBody, existingMarkdown)
			if err != nil {
				return err
			}
			if changed {
				contentChanged = true
				syncedBody = newBody
				syncedMarkdown = newMarkdown
				setParts = append(setParts, "body = ?", "markdown = ?", "fileSize = length(CAST(? AS BLOB))")
				args = append(args, newBody, newMarkdown, newMarkdown)
			}
		}

		if len(setParts) > 0 {
			args = append(args, id)
			if err := execMustAffect(
				tx,
				`UPDATE document SET `+strings.Join(setParts, ", ")+` WHERE id = ?;`,
				args...,
			); err != nil {
				return err
			}
		}

		var sources []referenceSource
		if contentChanged && kind == "markdown" {
			sources = append(sources, referenceSource{id: id, project: project, body: syncedBody, markdown: syncedMarkdown})
		}
		if opts.Title != nil && *opts.Title != existingTitle {
			referrers, err := wikiReferrersInTx(tx, []string{existingTitle, *opts.Title})
			if err != nil {
				return err
			}
			sources = append(sources, referrers...)
		}
		if err := syncReferencesInTx(tx, sources, ""); err != nil {
			return err
		}

		tagsTouched := opts.ReplaceTags != nil || len(opts.AddTags) > 0 || len(opts.RemoveTags) > 0
		if opts.ReplaceTags != nil {
			if _, err := tx.Exec(`DELETE FROM document_tag_assignment WHERE document = ?;`, id); err != nil {
				return err
			}
			if err := assignTagNamesInTx(tx, id, project, *opts.ReplaceTags); err != nil {
				return err
			}
		}
		if len(opts.RemoveTags) > 0 {
			placeholders, remArgs := intIdPlaceholders(opts.RemoveTags)
			if _, err := tx.Exec(
				`DELETE FROM document_tag_assignment
				  WHERE document = ?
				    AND tag IN (SELECT id FROM document_tag WHERE project = ? AND name COLLATE NOCASE IN (`+placeholders+`));`,
				append([]any{id, project}, remArgs...)...,
			); err != nil {
				return err
			}
		}
		if err := assignTagNamesInTx(tx, id, project, opts.AddTags); err != nil {
			return err
		}

		if tagsTouched && len(setParts) == 0 {
			if _, err := tx.Exec(
				`UPDATE document SET timeModified = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = ?;`,
				id,
			); err != nil {
				return err
			}
		}
		return nil
	})
}

func (repo *DocumentRepo) ListTagsByProject(projectID int) ([]models.DocumentTag, error) {
	return queryRows(
		repo.DB,
		scanDocumentTag,
		`SELECT id, project, name, color FROM document_tag WHERE project = ? ORDER BY name COLLATE NOCASE ASC, id ASC;`,
		projectID,
	)
}

func (repo *DocumentRepo) ListAllTags() ([]models.DocumentTag, error) {
	return queryRows(
		repo.DB,
		scanDocumentTag,
		`SELECT id, project, name, color FROM document_tag ORDER BY project ASC, name COLLATE NOCASE ASC, id ASC;`,
	)
}

func (repo *DocumentRepo) CreateTag(projectID int, name, color string) (*models.DocumentTag, error) {
	res, err := repo.DB.Exec(
		`INSERT INTO document_tag (project, name, color) VALUES (?, ?, ?) ON CONFLICT(project, name COLLATE NOCASE) DO NOTHING;`,
		projectID, name, color,
	)
	if err != nil {
		return nil, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, ErrDuplicateDocumentTag
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return &models.DocumentTag{
		ID:      int(id),
		Project: projectID,
		Name:    name,
		Color:   color,
	}, nil
}

// UpdateTag sets whichever of name and color is non-nil and returns the tag.
func (repo *DocumentRepo) UpdateTag(tagID int, name, color *string) (*models.DocumentTag, error) {
	var updated *models.DocumentTag
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		if name != nil {
			var dup int
			if err := tx.QueryRow(
				`SELECT COUNT(*) FROM document_tag
				  WHERE project = (SELECT project FROM document_tag WHERE id = ?1)
				    AND name = ?2 COLLATE NOCASE AND id <> ?1;`,
				tagID, *name,
			).Scan(&dup); err != nil {
				return err
			}
			if dup > 0 {
				return ErrDuplicateDocumentTag
			}
		}
		var err error
		updated, err = queryOne(
			tx,
			scanDocumentTag,
			`UPDATE document_tag SET name = COALESCE(?, name), color = COALESCE(?, color)
			  WHERE id = ? RETURNING id, project, name, color;`,
			name, color, tagID,
		)
		return err
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func (repo *DocumentRepo) DeleteTag(tagID int) error {
	return execMustAffect(repo.DB, `DELETE FROM document_tag WHERE id = ?;`, tagID)
}

func (repo *DocumentRepo) CreateAttachment(docID int, mime string, data []byte, timeCreated string) (int, error) {
	id, err := execInsertID(
		repo.DB,
		`INSERT INTO document_attachment (document, mime, size, data, timeCreated) VALUES (?, ?, ?, ?, ?);`,
		docID, mime, len(data), data, timeCreated,
	)
	if err != nil {
		return 0, err
	}
	return int(id), nil
}

func (repo *DocumentRepo) GetAttachmentByID(id int) (*models.DocumentAttachment, error) {
	return queryOne(
		repo.DB,
		scanDocumentAttachment,
		`SELECT id, document, mime, size, data, timeCreated FROM document_attachment WHERE id = ?;`,
		id,
	)
}
