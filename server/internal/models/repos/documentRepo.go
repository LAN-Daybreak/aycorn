package repos

import (
	"database/sql"
	"errors"
	"strings"
	"unicode"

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

func stringPlaceholders(vals []string) (string, []any) {
	placeholders := strings.TrimRight(strings.Repeat("?,", len(vals)), ",")
	args := make([]any, len(vals))
	for i, v := range vals {
		args[i] = v
	}
	return placeholders, args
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

func (repo *DocumentRepo) ListByProject(projectID int, filters models.DocumentFilters) ([]models.DocumentSummary, error) {
	filters.ProjectID = projectID
	return repo.ListAll(filters, 0)
}

func (repo *DocumentRepo) ListAll(filters models.DocumentFilters, limit int) ([]models.DocumentSummary, error) {
	query := `SELECT ` + documentSummaryColumns + ` FROM document WHERE 1=1`
	args := []any{}

	if filters.ProjectID > 0 {
		query += ` AND project = ?`
		args = append(args, filters.ProjectID)
	}
	if !filters.IncludeOutdated {
		query += ` AND isOutdated = 0`
	}
	if filters.Kind != "" {
		query += ` AND kind = ?`
		args = append(args, filters.Kind)
	}
	if s := strings.TrimSpace(filters.Search); s != "" {
		pat := "%" + escapeLike(s) + "%"
		query += ` AND (title LIKE ? ESCAPE '\' OR fileName LIKE ? ESCAPE '\' OR markdown LIKE ? ESCAPE '\')`
		args = append(args, pat, pat, pat)
	}
	if len(filters.TagIDs) > 0 {
		placeholders, tagArgs := intIdPlaceholders(filters.TagIDs)
		query += ` AND EXISTS (SELECT 1 FROM document_tag_assignment dta WHERE dta.document = document.id AND dta.tag IN (` + placeholders + `))`
		args = append(args, tagArgs...)
	}
	if len(filters.TagNames) > 0 {
		placeholders, tagArgs := stringPlaceholders(filters.TagNames)
		query += ` AND EXISTS (
			SELECT 1
			  FROM document_tag_assignment dta
			  INNER JOIN document_tag dt ON dt.id = dta.tag
			 WHERE dta.document = document.id
			   AND dt.name COLLATE NOCASE IN (` + placeholders + `)
		)`
		args = append(args, tagArgs...)
	}
	switch filters.Linked {
	case "linked":
		query += ` AND EXISTS (SELECT 1 FROM task_document td WHERE td.document = document.id)`
	case "unlinked":
		query += ` AND NOT EXISTS (SELECT 1 FROM task_document td WHERE td.document = document.id)`
	}
	if filters.TaskID > 0 {
		query += ` AND EXISTS (SELECT 1 FROM task_document td WHERE td.document = document.id AND td.task = ?)`
		args = append(args, filters.TaskID)
	}

	query += ` ORDER BY timeModified DESC, id DESC`
	if limit > 0 {
		query += ` LIMIT ?`
		args = append(args, limit)
	}
	query += `;`

	docs, err := queryRows(repo.DB, scanDocumentSummary, query, args...)
	if err != nil {
		return nil, err
	}
	if err := repo.hydrateSummaries(repo.DB, docs); err != nil {
		return nil, err
	}
	return docs, nil
}

// DocumentSearchRow pairs a hydrated DocumentSummary with its raw markdown
// (used by the service layer to compute matched headings) and ranking metadata.
type DocumentSearchRow struct {
	Document models.DocumentSummary
	Markdown string
	Score    float64
	Snippet  string
}

const maxSearchTerms = 16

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
		tok := strings.ToLower(cur.String())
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

func buildFTS5Query(terms []string, useOr bool) string {
	quoted := make([]string, len(terms))
	for i, t := range terms {
		// Defensive quote escaping even though terms only contain letters/numbers.
		escaped := strings.ReplaceAll(t, `"`, `""`)
		quoted[i] = `"` + escaped + `"*`
	}
	if useOr {
		return strings.Join(quoted, " OR ")
	}
	return strings.Join(quoted, " ")
}

func appendSearchFilterClauses(query string, args []any, opts models.DocumentSearchOptions) (string, []any) {
	if opts.ProjectID > 0 {
		query += ` AND d.project = ?`
		args = append(args, opts.ProjectID)
	}
	if !opts.IncludeOutdated {
		query += ` AND d.isOutdated = 0`
	}
	if opts.Kind != "" {
		query += ` AND d.kind = ?`
		args = append(args, opts.Kind)
	}
	if len(opts.TagIDs) > 0 {
		placeholders, tagArgs := intIdPlaceholders(opts.TagIDs)
		query += ` AND EXISTS (SELECT 1 FROM document_tag_assignment dta WHERE dta.document = d.id AND dta.tag IN (` + placeholders + `))`
		args = append(args, tagArgs...)
	}
	if len(opts.TagNames) > 0 {
		placeholders, tagArgs := stringPlaceholders(opts.TagNames)
		query += ` AND EXISTS (
			SELECT 1
			  FROM document_tag_assignment dta
			  INNER JOIN document_tag dt ON dt.id = dta.tag
			 WHERE dta.document = d.id
			   AND dt.name COLLATE NOCASE IN (` + placeholders + `)
		)`
		args = append(args, tagArgs...)
	}
	return query, args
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
	query := `SELECT d.id, d.project, d.title, d.kind, d.fileName, d.mime, d.fileSize, d.isOutdated, d.timeCreated, d.timeModified,
	                 d.markdown,
	                 bm25(document_fts, 10.0, 5.0, 1.0) AS rank,
	                 snippet(document_fts, 2, '<<', '>>', '...', 24) AS bodySnippet,
	                 snippet(document_fts, -1, '<<', '>>', '...', 24) AS anySnippet
	            FROM document_fts
	            INNER JOIN document d ON d.id = document_fts.rowid
	           WHERE document_fts MATCH ?`
	args := []any{ftsQuery}
	query, args = appendSearchFilterClauses(query, args, opts)
	query += ` ORDER BY rank ASC, d.timeModified DESC, d.id DESC LIMIT ?;`
	args = append(args, opts.Limit)

	type rawRow struct {
		doc         models.DocumentSummary
		markdown    string
		rank        float64
		bodySnippet string
		anySnippet  string
	}
	rawRows, err := queryRows(
		repo.DB,
		func(s rowScanner, r *rawRow) error {
			var outdated int
			if err := s.Scan(
				&r.doc.ID,
				&r.doc.Project,
				&r.doc.Title,
				&r.doc.Kind,
				&r.doc.FileName,
				&r.doc.Mime,
				&r.doc.FileSize,
				&outdated,
				&r.doc.TimeCreated,
				&r.doc.TimeModified,
				&r.markdown,
				&r.rank,
				&r.bodySnippet,
				&r.anySnippet,
			); err != nil {
				return err
			}
			r.doc.IsOutdated = outdated != 0
			r.doc.Tags = []models.DocumentTag{}
			r.doc.LinkedTasks = []models.DocumentLinkedTask{}
			return nil
		},
		query,
		args...,
	)
	if err != nil {
		return nil, err
	}

	out := make([]DocumentSearchRow, len(rawRows))
	for i, r := range rawRows {
		score := -r.rank
		if score <= 0 {
			score = 0
		}
		snip := r.bodySnippet
		if !strings.Contains(snip, "<<") && r.anySnippet != "" {
			snip = r.anySnippet
		}
		out[i] = DocumentSearchRow{
			Document: r.doc,
			Markdown: r.markdown,
			Score:    score,
			Snippet:  snip,
		}
	}
	return out, nil
}

func (repo *DocumentRepo) searchLikeFallback(rawQuery string, opts models.DocumentSearchOptions) ([]DocumentSearchRow, error) {
	pat := "%" + escapeLike(rawQuery) + "%"
	query := `SELECT d.id, d.project, d.title, d.kind, d.fileName, d.mime, d.fileSize, d.isOutdated, d.timeCreated, d.timeModified,
	                 d.markdown
	            FROM document d
	           WHERE (d.title LIKE ? ESCAPE '\' OR d.fileName LIKE ? ESCAPE '\' OR d.markdown LIKE ? ESCAPE '\')`
	args := []any{pat, pat, pat}
	query, args = appendSearchFilterClauses(query, args, opts)
	query += ` ORDER BY CASE WHEN d.title LIKE ? ESCAPE '\' THEN 0 WHEN d.fileName LIKE ? ESCAPE '\' THEN 1 ELSE 2 END ASC, d.timeModified DESC, d.id DESC LIMIT ?;`
	args = append(args, pat, pat, opts.Limit)

	rawRows, err := queryRows(
		repo.DB,
		func(s rowScanner, r *DocumentSearchRow) error {
			var outdated int
			if err := s.Scan(
				&r.Document.ID,
				&r.Document.Project,
				&r.Document.Title,
				&r.Document.Kind,
				&r.Document.FileName,
				&r.Document.Mime,
				&r.Document.FileSize,
				&outdated,
				&r.Document.TimeCreated,
				&r.Document.TimeModified,
				&r.Markdown,
			); err != nil {
				return err
			}
			r.Document.IsOutdated = outdated != 0
			r.Document.Tags = []models.DocumentTag{}
			r.Document.LinkedTasks = []models.DocumentLinkedTask{}
			r.Score = 1.0
			r.Snippet = extractPlainSnippet(r.Document.Title, r.Document.FileName, r.Markdown, rawQuery)
			return nil
		},
		query,
		args...,
	)
	return rawRows, err
}

// Search performs BM25-ranked FTS5 search across documents with safe query
// tokenization, AND-then-OR fallback, punctuation-only LIKE fallback, and
// set-based hydration of tags and linked tasks.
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

	if len(terms) > 0 {
		rows, err = repo.searchFTS(buildFTS5Query(terms, false), opts)
		if err != nil {
			return nil, nil, err
		}
		if len(rows) == 0 && len(terms) > 1 {
			rows, err = repo.searchFTS(buildFTS5Query(terms, true), opts)
			if err != nil {
				return nil, nil, err
			}
		}
	} else {
		rows, err = repo.searchLikeFallback(trimmed, opts)
		if err != nil {
			return nil, nil, err
		}
	}

	if len(rows) > 0 {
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
		if title != nil {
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

// UpdateBody writes a markdown document's content. An unchanged body and
// markdown is a no-op, so saving without edits leaves timeModified alone.
func (repo *DocumentRepo) UpdateBody(id int, body, markdown string) error {
	_, err := execAffected(
		repo.DB,
		`UPDATE document SET body = ?1, markdown = ?2, fileSize = length(CAST(?2 AS BLOB))
		  WHERE id = ?3 AND kind = 'markdown' AND (body <> ?1 OR markdown <> ?2);`,
		body, markdown, id,
	)
	return err
}

func (repo *DocumentRepo) Delete(id int) error {
	return execMustAffect(repo.DB, `DELETE FROM document WHERE id = ?;`, id)
}

func (repo *DocumentRepo) BulkDelete(ids []int) (int, error) {
	return deleteManyByID(repo.DB, "document", ids)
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

func resolveOrCreateTagsInTx(tx *sql.Tx, projectID int, names []string) ([]int, error) {
	if len(names) == 0 {
		return []int{}, nil
	}
	stmt, err := tx.Prepare(`INSERT INTO document_tag (project, name, color) VALUES (?, ?, 'gray') ON CONFLICT(project, name COLLATE NOCASE) DO NOTHING;`)
	if err != nil {
		return nil, err
	}
	defer stmt.Close()
	for _, name := range names {
		if _, err := stmt.Exec(projectID, name); err != nil {
			return nil, err
		}
	}

	placeholders, nameArgs := stringPlaceholders(names)
	args := append([]any{projectID}, nameArgs...)
	return queryScalars[int](
		tx,
		`SELECT id FROM document_tag WHERE project = ? AND name COLLATE NOCASE IN (`+placeholders+`) ORDER BY id ASC;`,
		args...,
	)
}

func (repo *DocumentRepo) ResolveOrCreateTagsByName(projectID int, names []string) ([]int, error) {
	if len(names) == 0 {
		return []int{}, nil
	}
	var ids []int
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		var err error
		ids, err = resolveOrCreateTagsInTx(tx, projectID, names)
		return err
	})
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// CreateFromMarkdown atomically resolves/creates tags by name, validates that
// every taskID exists in doc.Project, inserts the document and tag assignments,
// and links all taskIDs inside a single SQLite transaction.
func (repo *DocumentRepo) CreateFromMarkdown(doc models.Document, tagNames []string, taskIDs []int) (int, error) {
	var createdID int
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		if len(taskIDs) > 0 {
			type taskProjRow struct {
				taskID    int
				projectID int
			}
			placeholders, taskArgs := intIdPlaceholders(taskIDs)
			rows, err := queryRows(
				tx,
				func(s rowScanner, r *taskProjRow) error {
					return s.Scan(&r.taskID, &r.projectID)
				},
				`SELECT t.id, c.project
				   FROM task t
				   INNER JOIN checklist c ON c.id = t.checklist
				  WHERE t.id IN (`+placeholders+`);`,
				taskArgs...,
			)
			if err != nil {
				return err
			}
			if len(rows) != len(taskIDs) {
				return sql.ErrNoRows
			}
			for _, r := range rows {
				if r.projectID != doc.Project {
					return ErrDocumentTaskProjectMismatch
				}
			}
		}

		tagIDs, err := resolveOrCreateTagsInTx(tx, doc.Project, tagNames)
		if err != nil {
			return err
		}

		createdID, err = insertDocumentInTx(tx, doc, nil, tagIDs)
		if err != nil {
			return err
		}

		if len(taskIDs) > 0 {
			stmt, err := tx.Prepare(`INSERT OR IGNORE INTO task_document (task, document, timeCreated) VALUES (?, ?, ?);`)
			if err != nil {
				return err
			}
			defer stmt.Close()
			for _, taskID := range taskIDs {
				if _, err := stmt.Exec(taskID, createdID, doc.TimeCreated); err != nil {
					return err
				}
			}
		}
		return nil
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
			existingBody     string
			existingMarkdown string
		)
		if err := tx.QueryRow(
			`SELECT project, kind, body, markdown FROM document WHERE id = ?;`, id,
		).Scan(&project, &kind, &existingBody, &existingMarkdown); err != nil {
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
		if opts.ContentFn != nil {
			newBody, newMarkdown, changed, err := opts.ContentFn(kind, existingBody, existingMarkdown)
			if err != nil {
				return err
			}
			if changed {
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

		tagsTouched := false
		if opts.ReplaceTags != nil {
			if _, err := tx.Exec(`DELETE FROM document_tag_assignment WHERE document = ?;`, id); err != nil {
				return err
			}
			tagIDs, err := resolveOrCreateTagsInTx(tx, project, *opts.ReplaceTags)
			if err != nil {
				return err
			}
			if len(tagIDs) > 0 {
				placeholders, tagArgs := intIdPlaceholders(tagIDs)
				insertArgs := append([]any{id, project}, tagArgs...)
				if _, err := tx.Exec(
					`INSERT OR IGNORE INTO document_tag_assignment (document, tag)
					 SELECT ?, id FROM document_tag WHERE project = ? AND id IN (`+placeholders+`);`,
					insertArgs...,
				); err != nil {
					return err
				}
			}
			tagsTouched = true
		} else {
			if len(opts.RemoveTags) > 0 {
				placeholders, remArgs := stringPlaceholders(opts.RemoveTags)
				delArgs := append([]any{id, project}, remArgs...)
				if _, err := tx.Exec(
					`DELETE FROM document_tag_assignment
					  WHERE document = ?
					    AND tag IN (SELECT id FROM document_tag WHERE project = ? AND name COLLATE NOCASE IN (`+placeholders+`));`,
					delArgs...,
				); err != nil {
					return err
				}
				tagsTouched = true
			}
			if len(opts.AddTags) > 0 {
				tagIDs, err := resolveOrCreateTagsInTx(tx, project, opts.AddTags)
				if err != nil {
					return err
				}
				if len(tagIDs) > 0 {
					placeholders, tagArgs := intIdPlaceholders(tagIDs)
					insertArgs := append([]any{id, project}, tagArgs...)
					if _, err := tx.Exec(
						`INSERT OR IGNORE INTO document_tag_assignment (document, tag)
						 SELECT ?, id FROM document_tag WHERE project = ? AND id IN (`+placeholders+`);`,
						insertArgs...,
					); err != nil {
						return err
					}
				}
				tagsTouched = true
			}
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
