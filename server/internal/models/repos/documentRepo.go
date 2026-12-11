package repos

import (
	"database/sql"
	"errors"
	"strings"

	"github.com/waseem-polus/aycorn/server/internal/models"
)

var ErrDuplicateDocumentTag = errors.New("a tag with that name already exists in this project")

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

func (repo *DocumentRepo) ListByProject(projectID int, filters models.DocumentFilters) ([]models.DocumentSummary, error) {
	query := `SELECT ` + documentSummaryColumns + ` FROM document WHERE project = ?`
	args := []any{projectID}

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

	query += ` ORDER BY timeModified DESC, id DESC;`

	docs, err := queryRows(repo.DB, scanDocumentSummary, query, args...)
	if err != nil {
		return nil, err
	}
	if len(docs) == 0 {
		return docs, nil
	}

	docIDs := make([]int, len(docs))
	for i := range docs {
		docIDs[i] = docs[i].ID
	}
	tagsByDoc, err := repo.loadTagsForDocuments(repo.DB, docIDs)
	if err != nil {
		return nil, err
	}
	for i := range docs {
		if tags, ok := tagsByDoc[docs[i].ID]; ok {
			docs[i].Tags = tags
		}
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
	return doc, nil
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

func (repo *DocumentRepo) Create(doc models.Document, fileData []byte, tagIDs []int) (int, error) {
	var createdID int
	err := withTx(repo.DB, func(tx *sql.Tx) error {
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
			return err
		}
		createdID = int(id)

		if len(tagIDs) > 0 {
			placeholders, tagArgs := intIdPlaceholders(tagIDs)
			args := append([]any{createdID, doc.Project}, tagArgs...)
			if _, err := tx.Exec(
				`INSERT OR IGNORE INTO document_tag_assignment (document, tag)
				 SELECT ?, id FROM document_tag WHERE project = ? AND id IN (`+placeholders+`);`,
				args...,
			); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return createdID, nil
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

func (repo *DocumentRepo) ListTagsByProject(projectID int) ([]models.DocumentTag, error) {
	return queryRows(
		repo.DB,
		scanDocumentTag,
		`SELECT id, project, name, color FROM document_tag WHERE project = ? ORDER BY name COLLATE NOCASE ASC, id ASC;`,
		projectID,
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
