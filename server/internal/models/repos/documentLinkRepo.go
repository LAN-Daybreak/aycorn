package repos

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/plate"
)

var (
	ErrDocumentLinkProjectMismatch = errors.New("linked documents must belong to the same project")
	ErrDocumentLinkCycle           = errors.New("link would create a cycle")
	ErrSequenceLinkAlreadyExists   = errors.New("a document can have only one next and one previous document in a sequence; remove the existing sequence link first")
)

type DocumentLinkRepo struct {
	DB           *sql.DB
	DocumentRepo *DocumentRepo
}

const documentLinkColumns = `id, fromDocument, toDocument, linkType, label, timeCreated`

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

		// Check idempotency before the invariant checks so re-posting an
		// existing edge succeeds cleanly; the latest label wins.
		existing, err := queryOne(
			tx,
			scanDocumentLink,
			`SELECT `+documentLinkColumns+`
			   FROM document_link
			  WHERE fromDocument = ? AND toDocument = ? AND linkType = ?;`,
			fromDocID, toDocID, linkType,
		)
		if err == nil {
			if existing.Label != label {
				if _, err := tx.Exec(`UPDATE document_link SET label = ? WHERE id = ?;`, label, existing.ID); err != nil {
					return err
				}
				existing.Label = label
			}
			link = existing
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		// Sequences are strict doubly-linked chains: at most one next and one
		// previous per document (also enforced by partial unique indexes).
		if linkType == models.DocumentLinkSequence {
			var taken bool
			if err := tx.QueryRow(
				`SELECT EXISTS (
				        SELECT 1 FROM document_link
				         WHERE linkType = ? AND (fromDocument = ? OR toDocument = ?)
				 );`,
				models.DocumentLinkSequence, fromDocID, toDocID,
			).Scan(&taken); err != nil {
				return err
			}
			if taken {
				return ErrSequenceLinkAlreadyExists
			}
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
			 RETURNING `+documentLinkColumns+`;`,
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
		nodeIdx[d.ID] = i
	}

	if len(nodes) == 0 {
		return &models.DocumentGraph{
			Nodes: nodes,
			Edges: []models.DocumentGraphEdge{},
		}, nil
	}

	// Links never cross projects, so one project-scoped query returns every
	// candidate edge; edges to filtered-out nodes are dropped below.
	query := `SELECT dl.id, dl.fromDocument, dl.toDocument, dl.linkType, dl.label
	            FROM document_link dl
	            INNER JOIN document d ON d.id = dl.fromDocument
	           WHERE d.project = ?`
	args := []any{filters.ProjectID}
	query, args = appendInClause(query, args, "dl.linkType", filters.LinkTypes)
	query += ` ORDER BY dl.id ASC;`

	candidates, err := queryRows(repo.DB, scanDocumentGraphEdge, query, args...)
	if err != nil {
		return nil, err
	}

	edges := make([]models.DocumentGraphEdge, 0, len(candidates))
	for _, e := range candidates {
		fromIdx, okFrom := nodeIdx[e.FromDocument]
		toIdx, okTo := nodeIdx[e.ToDocument]
		if !okFrom || !okTo {
			continue
		}
		edges = append(edges, e)
		nodes[fromIdx].OutDegree++
		nodes[toIdx].InDegree++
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
// is true. Each neighbor appears once per source document (its strongest link
// wins: sequence, parent_child, relates_to, then references), and at most
// perDocLimit neighbors are returned per source.
func (repo *DocumentLinkRepo) LoadNeighborsForDocuments(docIDs []int, includeOutdated bool, perDocLimit int) (map[int][]models.DocumentGraphNeighborRef, error) {
	result := make(map[int][]models.DocumentGraphNeighborRef, len(docIDs))
	if len(docIDs) == 0 || perDocLimit <= 0 {
		return result, nil
	}
	placeholders, idArgs := intIdPlaceholders(docIDs)
	outdatedClause := ""
	if !includeOutdated {
		outdatedClause = ` WHERE d.isOutdated = 0`
	}
	args := make([]any, 0, len(idArgs)*2+1)
	args = append(args, idArgs...)
	args = append(args, idArgs...)
	args = append(args, perDocLimit)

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
		`WITH hop AS (
		      SELECT fromDocument AS sourceDoc, toDocument AS docId, linkType, 'outgoing' AS direction, label
		        FROM document_link WHERE fromDocument IN (`+placeholders+`)
		      UNION ALL
		      SELECT toDocument, fromDocument, linkType, 'incoming', label
		        FROM document_link WHERE toDocument IN (`+placeholders+`)
		 ),
		 ranked AS (
		      SELECT hop.*, d.title, d.kind, d.isOutdated,
		             CASE hop.linkType WHEN 'sequence' THEN 0 WHEN 'parent_child' THEN 1 WHEN 'relates_to' THEN 2 ELSE 3 END AS priority,
		             ROW_NUMBER() OVER (
		                 PARTITION BY hop.sourceDoc, hop.docId
		                 ORDER BY CASE hop.linkType WHEN 'sequence' THEN 0 WHEN 'parent_child' THEN 1 WHEN 'relates_to' THEN 2 ELSE 3 END,
		                          hop.direction DESC
		             ) AS dupRank
		        FROM hop
		        INNER JOIN document d ON d.id = hop.docId`+outdatedClause+`
		 ),
		 capped AS (
		      SELECT *, ROW_NUMBER() OVER (
		                    PARTITION BY sourceDoc
		                    ORDER BY priority, title COLLATE NOCASE, docId
		                ) AS hitRank
		        FROM ranked
		       WHERE dupRank = 1
		 )
		 SELECT sourceDoc, docId, title, kind, isOutdated, linkType, direction, label
		   FROM capped
		  WHERE hitRank <= ?
		  ORDER BY sourceDoc ASC, hitRank ASC;`,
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

// CreateSubDocument atomically creates a child markdown document in the
// parent's project, links parent -> child with 'parent_child', and when
// insertReference is true (and parent is markdown) appends a bulleted link to
// the child in the parent's Markdown and Plate body and syncs the parent's
// references.
func (repo *DocumentLinkRepo) CreateSubDocument(parentDocID int, childDoc models.Document, insertReference bool) (int, error) {
	var createdID int
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		var parentKind string
		parent, err := queryOne(
			tx,
			func(s rowScanner, r *referenceSource) error {
				return s.Scan(&r.id, &r.project, &r.body, &r.markdown, &parentKind)
			},
			`SELECT `+referenceSourceColumns+`, kind FROM document WHERE id = ?;`,
			parentDocID,
		)
		if err != nil {
			return err
		}

		childDoc.Project = parent.project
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

		if !insertReference || parentKind != "markdown" {
			return nil
		}
		parent.body, parent.markdown = plate.AppendLinkListItem(
			parent.body, parent.markdown, childDoc.Title, fmt.Sprintf("/document/%d", createdID),
		)
		if _, err := tx.Exec(
			`UPDATE document SET body = ?1, markdown = ?2, fileSize = length(CAST(?2 AS BLOB)) WHERE id = ?3;`,
			parent.body, parent.markdown, parentDocID,
		); err != nil {
			return err
		}
		return syncReferencesInTx(tx, []referenceSource{*parent}, childDoc.TimeCreated)
	})
	if err != nil {
		return 0, err
	}
	return createdID, nil
}

// CreateNextDocument atomically creates a markdown document in docID's project
// and links docID -> newDoc with linkType='sequence'. When docID already has a
// next document B, insertBetween splices the chain to docID -> New -> B;
// otherwise it fails with ErrSequenceLinkAlreadyExists.
func (repo *DocumentLinkRepo) CreateNextDocument(docID int, nextDoc models.Document, insertBetween bool) (int, error) {
	var createdID int
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		var projectID int
		if err := tx.QueryRow(`SELECT project FROM document WHERE id = ?;`, docID).Scan(&projectID); err != nil {
			return err
		}
		oldNext, err := queryOne(
			tx,
			scanDocumentLink,
			`SELECT `+documentLinkColumns+` FROM document_link WHERE fromDocument = ? AND linkType = ?;`,
			docID, models.DocumentLinkSequence,
		)
		hasNext := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if hasNext && !insertBetween {
			return ErrSequenceLinkAlreadyExists
		}

		nextDoc.Project = projectID
		createdID, err = insertDocumentInTx(tx, nextDoc, nil, nil)
		if err != nil {
			return err
		}

		if !hasNext {
			_, err = tx.Exec(
				`INSERT INTO document_link (fromDocument, toDocument, linkType, label, timeCreated)
				 VALUES (?, ?, ?, '', ?);`,
				docID, createdID, models.DocumentLinkSequence, nextDoc.TimeCreated,
			)
			return err
		}
		// Splice docID -> B into docID -> New -> B. Deleting first keeps both
		// partial unique indexes (one next, one previous) satisfied.
		if _, err := tx.Exec(`DELETE FROM document_link WHERE id = ?;`, oldNext.ID); err != nil {
			return err
		}
		_, err = tx.Exec(
			`INSERT INTO document_link (fromDocument, toDocument, linkType, label, timeCreated)
			 VALUES (?1, ?2, ?3, '', ?4), (?2, ?5, ?3, ?6, ?4);`,
			docID, createdID, models.DocumentLinkSequence, nextDoc.TimeCreated, oldNext.ToDocument, oldNext.Label,
		)
		return err
	})
	if err != nil {
		return 0, err
	}
	return createdID, nil
}
