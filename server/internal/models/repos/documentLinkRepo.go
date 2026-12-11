package repos

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/plate"
)

var (
	ErrDocumentLinkProjectMismatch = errors.New("linked documents must belong to the same project")
	ErrDocumentLinkCycle           = errors.New("link would create a cycle")
)

type DocumentLinkRepo struct {
	DB           *sql.DB
	DocumentRepo *DocumentRepo
}

func scanDocumentLink(s rowScanner, l *models.DocumentLink) error {
	return s.Scan(&l.ID, &l.FromDocument, &l.ToDocument, &l.LinkType, &l.Label, &l.TimeCreated)
}

func scanDocumentGraphEdge(s rowScanner, e *models.DocumentGraphEdge) error {
	return s.Scan(&e.ID, &e.FromDocument, &e.ToDocument, &e.LinkType, &e.Label)
}

type directedEdge struct {
	from int
	to   int
}

// hasDirectedPathInTx reports whether targetID is reachable from startID using
// edges of linkType inside projectID. Runs one set-based query and a visited-set
// BFS in memory.
func hasDirectedPathInTx(tx *sql.Tx, projectID int, linkType string, startID, targetID int) (bool, error) {
	if startID == targetID {
		return true, nil
	}
	edges, err := queryRows(
		tx,
		func(s rowScanner, e *directedEdge) error {
			return s.Scan(&e.from, &e.to)
		},
		`SELECT dl.fromDocument, dl.toDocument
		   FROM document_link dl
		   INNER JOIN document d ON d.id = dl.fromDocument
		  WHERE d.project = ? AND dl.linkType = ?;`,
		projectID, linkType,
	)
	if err != nil {
		return false, err
	}

	adj := make(map[int][]int, len(edges))
	for _, e := range edges {
		adj[e.from] = append(adj[e.from], e.to)
	}

	visited := map[int]struct{}{startID: {}}
	queue := []int{startID}
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		for _, next := range adj[curr] {
			if next == targetID {
				return true, nil
			}
			if _, seen := visited[next]; seen {
				continue
			}
			visited[next] = struct{}{}
			queue = append(queue, next)
		}
	}
	return false, nil
}

// syncReferencesInTx parses internal `/document/{id}` links and `[[Title]]`
// wiki-links from a markdown document and atomically reconciles its outgoing
// `references` edges inside the caller's transaction. Self-links and targets
// outside projectID are ignored.
func syncReferencesInTx(tx *sql.Tx, fromDocID, projectID int, body, markdown, timeCreated string) error {
	refs := plate.ExtractDocumentReferences(markdown, body)

	seen := make(map[int]struct{})
	targetIDs := make([]int, 0, len(refs.DocIDs)+len(refs.Titles))
	addTarget := func(id int) {
		if id <= 0 || id == fromDocID {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		targetIDs = append(targetIDs, id)
	}

	if len(refs.DocIDs) > 0 {
		candidates := make([]int, 0, len(refs.DocIDs))
		for _, id := range refs.DocIDs {
			if id > 0 && id != fromDocID {
				candidates = append(candidates, id)
			}
		}
		if len(candidates) > 0 {
			placeholders, idArgs := intIdPlaceholders(candidates)
			args := append([]any{projectID}, idArgs...)
			matchedIDs, err := queryScalars[int](
				tx,
				`SELECT id FROM document WHERE project = ? AND id IN (`+placeholders+`);`,
				args...,
			)
			if err != nil {
				return err
			}
			for _, id := range matchedIDs {
				addTarget(id)
			}
		}
	}

	if len(refs.Titles) > 0 {
		placeholders, titleArgs := intIdPlaceholders(refs.Titles)
		args := append([]any{projectID, fromDocID}, titleArgs...)
		matchedIDs, err := queryScalars[int](
			tx,
			`SELECT id FROM document WHERE project = ? AND id <> ? AND title COLLATE NOCASE IN (`+placeholders+`);`,
			args...,
		)
		if err != nil {
			return err
		}
		for _, id := range matchedIDs {
			addTarget(id)
		}
	}

	if len(targetIDs) == 0 {
		_, err := tx.Exec(
			`DELETE FROM document_link WHERE fromDocument = ? AND linkType = ?;`,
			fromDocID, models.DocumentLinkReferences,
		)
		return err
	}

	placeholders, targetArgs := intIdPlaceholders(targetIDs)
	delArgs := append([]any{fromDocID, models.DocumentLinkReferences}, targetArgs...)
	if _, err := tx.Exec(
		`DELETE FROM document_link
		  WHERE fromDocument = ? AND linkType = ? AND toDocument NOT IN (`+placeholders+`);`,
		delArgs...,
	); err != nil {
		return err
	}

	insArgs := append([]any{fromDocID, models.DocumentLinkReferences, timeCreated, projectID}, targetArgs...)
	_, err := tx.Exec(
		`INSERT INTO document_link (fromDocument, toDocument, linkType, label, timeCreated)
		 SELECT ?, id, ?, '', COALESCE(NULLIF(?, ''), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
		   FROM document
		  WHERE project = ? AND id IN (`+placeholders+`)
		 ON CONFLICT(fromDocument, toDocument, linkType) DO NOTHING;`,
		insArgs...,
	)
	return err
}

// CreateLink validates same-project ownership and cycle invariants inside one
// transaction and inserts the directed link. Returns (link, created, err); an
// existing (from, to, linkType) link returns (existing, false, nil) idempotently.
func (repo *DocumentLinkRepo) CreateLink(fromDocID, toDocID int, linkType, label, timeCreated string) (*models.DocumentLink, bool, error) {
	var link *models.DocumentLink
	created := false

	err := withTx(repo.DB, func(tx *sql.Tx) error {
		type docProject struct {
			id      int
			project int
		}
		rows, err := queryRows(
			tx,
			func(s rowScanner, r *docProject) error {
				return s.Scan(&r.id, &r.project)
			},
			`SELECT id, project FROM document WHERE id IN (?, ?);`,
			fromDocID, toDocID,
		)
		if err != nil {
			return err
		}
		if len(rows) < 2 {
			return sql.ErrNoRows
		}
		if rows[0].project != rows[1].project {
			return ErrDocumentLinkProjectMismatch
		}
		projectID := rows[0].project

		// Check idempotency before cycle check so re-posting an existing edge
		// succeeds cleanly.
		existing, err := queryOne(
			tx,
			scanDocumentLink,
			`SELECT id, fromDocument, toDocument, linkType, label, timeCreated
			   FROM document_link
			  WHERE fromDocument = ? AND toDocument = ? AND linkType = ?;`,
			fromDocID, toDocID, linkType,
		)
		if err == nil {
			link = existing
			created = false
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		// Prevent cycles in sequence chains and parent_child hierarchies.
		if linkType == models.DocumentLinkSequence || linkType == models.DocumentLinkParentChild {
			hasCycle, err := hasDirectedPathInTx(tx, projectID, linkType, toDocID, fromDocID)
			if err != nil {
				return err
			}
			if hasCycle {
				return ErrDocumentLinkCycle
			}
		}

		inserted, err := queryOne(
			tx,
			scanDocumentLink,
			`INSERT INTO document_link (fromDocument, toDocument, linkType, label, timeCreated)
			 VALUES (?, ?, ?, ?, ?)
			 RETURNING id, fromDocument, toDocument, linkType, label, timeCreated;`,
			fromDocID, toDocID, linkType, label, timeCreated,
		)
		if err != nil {
			return err
		}
		link = inserted
		created = true
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	return link, created, nil
}

func (repo *DocumentLinkRepo) DeleteLink(linkID int) error {
	return execMustAffect(repo.DB, `DELETE FROM document_link WHERE id = ?;`, linkID)
}

type rawLinkNeighborRow struct {
	direction string
	neighbor  models.DocumentLinkNeighbor
}

// GetLinks returns all incoming and outgoing links for docID grouped by role,
// with neighbor document tags hydrated in a single set-based query.
func (repo *DocumentLinkRepo) GetLinks(docID int) (*models.DocumentLinksView, error) {
	var exists int
	if err := repo.DB.QueryRow(`SELECT 1 FROM document WHERE id = ?;`, docID).Scan(&exists); err != nil {
		return nil, err
	}

	rows, err := queryRows(
		repo.DB,
		func(s rowScanner, r *rawLinkNeighborRow) error {
			var outdated int
			if err := s.Scan(
				&r.direction,
				&r.neighbor.LinkID,
				&r.neighbor.DocumentID,
				&r.neighbor.Title,
				&r.neighbor.Kind,
				&outdated,
				&r.neighbor.LinkType,
				&r.neighbor.Label,
			); err != nil {
				return err
			}
			r.neighbor.IsOutdated = outdated != 0
			r.neighbor.Tags = []models.DocumentTag{}
			return nil
		},
		`SELECT 'outgoing' AS direction, dl.id AS linkId, d.id AS docId, d.title AS title, d.kind, d.isOutdated, dl.linkType, dl.label
		   FROM document_link dl
		   INNER JOIN document d ON d.id = dl.toDocument
		  WHERE dl.fromDocument = ?
		 UNION ALL
		 SELECT 'incoming' AS direction, dl.id AS linkId, d.id AS docId, d.title AS title, d.kind, d.isOutdated, dl.linkType, dl.label
		   FROM document_link dl
		   INNER JOIN document d ON d.id = dl.fromDocument
		  WHERE dl.toDocument = ?
		 ORDER BY direction ASC, title COLLATE NOCASE ASC, linkId ASC;`,
		docID, docID,
	)
	if err != nil {
		return nil, err
	}

	// Hydrate neighbor tags in ONE set-based query.
	if len(rows) > 0 && repo.DocumentRepo != nil {
		seen := make(map[int]struct{}, len(rows))
		neighborIDs := make([]int, 0, len(rows))
		for _, r := range rows {
			if _, ok := seen[r.neighbor.DocumentID]; !ok {
				seen[r.neighbor.DocumentID] = struct{}{}
				neighborIDs = append(neighborIDs, r.neighbor.DocumentID)
			}
		}
		tagsByDoc, err := repo.DocumentRepo.loadTagsForDocuments(repo.DB, neighborIDs)
		if err != nil {
			return nil, err
		}
		for i := range rows {
			if tags, ok := tagsByDoc[rows[i].neighbor.DocumentID]; ok {
				rows[i].neighbor.Tags = tags
			}
		}
	}

	view := &models.DocumentLinksView{
		Previous:     []models.DocumentLinkNeighbor{},
		Next:         []models.DocumentLinkNeighbor{},
		Parents:      []models.DocumentLinkNeighbor{},
		SubDocuments: []models.DocumentLinkNeighbor{},
		Outgoing:     []models.DocumentLinkNeighbor{},
		Backlinks:    []models.DocumentLinkNeighbor{},
	}
	for _, r := range rows {
		switch r.neighbor.LinkType {
		case models.DocumentLinkSequence:
			if r.direction == "incoming" {
				view.Previous = append(view.Previous, r.neighbor)
			} else {
				view.Next = append(view.Next, r.neighbor)
			}
		case models.DocumentLinkParentChild:
			if r.direction == "incoming" {
				view.Parents = append(view.Parents, r.neighbor)
			} else {
				view.SubDocuments = append(view.SubDocuments, r.neighbor)
			}
		default: // relates_to, references
			if r.direction == "outgoing" {
				view.Outgoing = append(view.Outgoing, r.neighbor)
			} else {
				view.Backlinks = append(view.Backlinks, r.neighbor)
			}
		}
	}
	return view, nil
}

// GetGraph loads filtered project documents as nodes and returns only edges
// whose endpoints both belong to the returned node set (zero dangling edges).
func (repo *DocumentLinkRepo) GetGraph(filters models.DocumentGraphFilters) (*models.DocumentGraph, error) {
	docFilters := models.DocumentFilters{
		ProjectID:       filters.ProjectID,
		IncludeOutdated: filters.IncludeOutdated,
		TagIDs:          filters.TagIDs,
		TaskID:          filters.TaskID,
	}

	docs, _, err := repo.DocumentRepo.ListAll(docFilters, 0)
	if err != nil {
		return nil, err
	}

	nodes := make([]models.DocumentGraphNode, len(docs))
	nodeIDs := make([]int, len(docs))
	nodeIdx := make(map[int]int, len(docs))
	for i, d := range docs {
		nodes[i] = models.DocumentGraphNode{
			ID:          d.ID,
			Title:       d.Title,
			Kind:        d.Kind,
			IsOutdated:  d.IsOutdated,
			Tags:        d.Tags,
			LinkedTasks: d.LinkedTasks,
		}
		nodeIDs[i] = d.ID
		nodeIdx[d.ID] = i
	}

	if len(nodeIDs) == 0 {
		return &models.DocumentGraph{
			Nodes: nodes,
			Edges: []models.DocumentGraphEdge{},
		}, nil
	}

	placeholders, idArgs := intIdPlaceholders(nodeIDs)
	query := `SELECT id, fromDocument, toDocument, linkType, label
	            FROM document_link
	           WHERE fromDocument IN (` + placeholders + `)
	             AND toDocument IN (` + placeholders + `)`
	args := make([]any, 0, len(idArgs)*2+len(filters.LinkTypes))
	args = append(args, idArgs...)
	args = append(args, idArgs...)

	if len(filters.LinkTypes) > 0 {
		ltPlaceholders, ltArgs := intIdPlaceholders(filters.LinkTypes)
		query += ` AND linkType IN (` + ltPlaceholders + `)`
		args = append(args, ltArgs...)
	}
	query += ` ORDER BY id ASC;`

	edges, err := queryRows(repo.DB, scanDocumentGraphEdge, query, args...)
	if err != nil {
		return nil, err
	}

	for _, e := range edges {
		if idx, ok := nodeIdx[e.FromDocument]; ok {
			nodes[idx].OutDegree++
		}
		if idx, ok := nodeIdx[e.ToDocument]; ok {
			nodes[idx].InDegree++
		}
	}

	return &models.DocumentGraph{
		Nodes: nodes,
		Edges: edges,
	}, nil
}

type neighborRefRow struct {
	sourceDoc int
	ref       models.DocumentGraphNeighborRef
}

// LoadNeighborsForDocuments loads 1-hop graph neighbors for all docIDs in a
// single set-based query, excluding outdated neighbors unless includeOutdated
// is true.
func (repo *DocumentLinkRepo) LoadNeighborsForDocuments(docIDs []int, includeOutdated bool) (map[int][]models.DocumentGraphNeighborRef, error) {
	result := make(map[int][]models.DocumentGraphNeighborRef, len(docIDs))
	if len(docIDs) == 0 {
		return result, nil
	}
	placeholders, idArgs := intIdPlaceholders(docIDs)
	outdatedClause := ""
	if !includeOutdated {
		outdatedClause = ` AND d.isOutdated = 0`
	}
	args := make([]any, 0, len(idArgs)*2)
	args = append(args, idArgs...)
	args = append(args, idArgs...)

	rows, err := queryRows(
		repo.DB,
		func(s rowScanner, r *neighborRefRow) error {
			var outdated int
			if err := s.Scan(
				&r.sourceDoc,
				&r.ref.DocumentID,
				&r.ref.Title,
				&r.ref.Kind,
				&outdated,
				&r.ref.LinkType,
				&r.ref.Direction,
				&r.ref.Label,
			); err != nil {
				return err
			}
			r.ref.IsOutdated = outdated != 0
			return nil
		},
		`SELECT dl.fromDocument AS sourceDoc, d.id AS docId, d.title AS title, d.kind, d.isOutdated, dl.linkType AS linkType, 'outgoing' AS direction, dl.label
		   FROM document_link dl
		   INNER JOIN document d ON d.id = dl.toDocument
		  WHERE dl.fromDocument IN (`+placeholders+`)`+outdatedClause+`
		 UNION ALL
		 SELECT dl.toDocument AS sourceDoc, d.id AS docId, d.title AS title, d.kind, d.isOutdated, dl.linkType AS linkType, 'incoming' AS direction, dl.label
		   FROM document_link dl
		   INNER JOIN document d ON d.id = dl.fromDocument
		  WHERE dl.toDocument IN (`+placeholders+`)`+outdatedClause+`
		 ORDER BY sourceDoc ASC, linkType ASC, title COLLATE NOCASE ASC, docId ASC;`,
		args...,
	)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		result[r.sourceDoc] = append(result[r.sourceDoc], r.ref)
	}
	return result, nil
}

func escapeMarkdownLinkText(title string) string {
	r := strings.NewReplacer(`\`, `\\`, `[`, `\[`, `]`, `\]`)
	return r.Replace(title)
}

func appendMarkdownLine(existing, line string) string {
	if strings.TrimSpace(existing) == "" {
		return line
	}
	return strings.TrimRight(existing, "\r\n") + "\n\n" + line
}

// CreateSubDocument atomically creates a child markdown document in the
// parent's project, links parent -> child with 'parent_child', and when
// insertReference is true (and parent is markdown) appends a reference link to
// the parent's markdown and Plate body and syncs the parent's references.
func (repo *DocumentLinkRepo) CreateSubDocument(parentDocID int, childDoc models.Document, insertReference bool) (int, error) {
	var createdID int
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		var (
			parentProject  int
			parentKind     string
			parentBody     string
			parentMarkdown string
		)
		if err := tx.QueryRow(
			`SELECT project, kind, body, markdown FROM document WHERE id = ?;`,
			parentDocID,
		).Scan(&parentProject, &parentKind, &parentBody, &parentMarkdown); err != nil {
			return err
		}

		childDoc.Project = parentProject
		var err error
		createdID, err = insertDocumentInTx(tx, childDoc, nil, nil)
		if err != nil {
			return err
		}

		if _, err := tx.Exec(
			`INSERT INTO document_link (fromDocument, toDocument, linkType, label, timeCreated)
			 VALUES (?, ?, ?, '', ?);`,
			parentDocID, createdID, models.DocumentLinkParentChild, childDoc.TimeCreated,
		); err != nil {
			return err
		}

		if insertReference && parentKind == "markdown" {
			refLine := fmt.Sprintf("- [%s](/document/%d)", escapeMarkdownLinkText(childDoc.Title), createdID)
			newMarkdown := appendMarkdownLine(parentMarkdown, refLine)
			newBody := plate.AppendMarkdown(parentBody, refLine)
			if _, err := tx.Exec(
				`UPDATE document SET body = ?, markdown = ?, fileSize = length(CAST(? AS BLOB)) WHERE id = ?;`,
				newBody, newMarkdown, newMarkdown, parentDocID,
			); err != nil {
				return err
			}
			if err := syncReferencesInTx(tx, parentDocID, parentProject, newBody, newMarkdown, childDoc.TimeCreated); err != nil {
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

// CreateNextDocument atomically creates a markdown document in docID's project
// and links docID -> newDoc with linkType='sequence'. When insertBetween is
// true and docID already has outgoing sequence links (A -> B), it cleanly
// splices the chain to A -> New -> B.
func (repo *DocumentLinkRepo) CreateNextDocument(docID int, nextDoc models.Document, insertBetween bool) (int, error) {
	var createdID int
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		var projectID int
		if err := tx.QueryRow(`SELECT project FROM document WHERE id = ?;`, docID).Scan(&projectID); err != nil {
			return err
		}

		nextDoc.Project = projectID
		var err error
		createdID, err = insertDocumentInTx(tx, nextDoc, nil, nil)
		if err != nil {
			return err
		}

		if insertBetween {
			type existingNext struct {
				toDoc int
				label string
			}
			prevNexts, err := queryRows(
				tx,
				func(s rowScanner, r *existingNext) error {
					return s.Scan(&r.toDoc, &r.label)
				},
				`SELECT toDocument, label FROM document_link WHERE fromDocument = ? AND linkType = ? ORDER BY id ASC;`,
				docID, models.DocumentLinkSequence,
			)
			if err != nil {
				return err
			}
			if len(prevNexts) > 0 {
				if _, err := tx.Exec(
					`DELETE FROM document_link WHERE fromDocument = ? AND linkType = ?;`,
					docID, models.DocumentLinkSequence,
				); err != nil {
					return err
				}
				if _, err := tx.Exec(
					`INSERT INTO document_link (fromDocument, toDocument, linkType, label, timeCreated)
					 VALUES (?, ?, ?, '', ?);`,
					docID, createdID, models.DocumentLinkSequence, nextDoc.TimeCreated,
				); err != nil {
					return err
				}
				for _, pn := range prevNexts {
					if _, err := tx.Exec(
						`INSERT INTO document_link (fromDocument, toDocument, linkType, label, timeCreated)
						 VALUES (?, ?, ?, ?, ?)
						 ON CONFLICT(fromDocument, toDocument, linkType) DO NOTHING;`,
						createdID, pn.toDoc, models.DocumentLinkSequence, pn.label, nextDoc.TimeCreated,
					); err != nil {
						return err
					}
				}
				return nil
			}
		}

		_, err = tx.Exec(
			`INSERT INTO document_link (fromDocument, toDocument, linkType, label, timeCreated)
			 VALUES (?, ?, ?, '', ?);`,
			docID, createdID, models.DocumentLinkSequence, nextDoc.TimeCreated,
		)
		return err
	})
	if err != nil {
		return 0, err
	}
	return createdID, nil
}
