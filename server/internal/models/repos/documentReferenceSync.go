package repos

import (
	"database/sql"
	"strings"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/plate"
)

// referenceSource is a markdown document whose outgoing auto-managed
// 'references' links are derived from its content.
type referenceSource struct {
	id       int
	project  int
	body     string
	markdown string
}

type referencePair struct {
	from int
	to   int
}

func scanReferenceSource(s rowScanner, r *referenceSource) error {
	return s.Scan(&r.id, &r.project, &r.body, &r.markdown)
}

const referenceSourceColumns = `id, project, body, markdown`

// syncReferencesInTx reconciles the outgoing 'references' links of every
// source from its `/document/{id}` links and `[[Title]]` wiki-links, in a fixed
// number of set-based statements regardless of how many sources are given.
//
// A wiki-link resolves to the oldest (lowest id) other document in the same
// project whose title matches case-insensitively. Self-links and targets in
// other projects are ignored. Only missing links are inserted, so unchanged
// links keep their id and timeCreated. An empty timeCreated means now.
func syncReferencesInTx(tx *sql.Tx, sources []referenceSource, timeCreated string) error {
	if len(sources) == 0 {
		return nil
	}

	type parsedSource struct {
		src  referenceSource
		refs plate.DocumentReferences
	}
	parsed := make([]parsedSource, 0, len(sources))
	seenSource := make(map[int]struct{}, len(sources))
	idSet := make(map[int]struct{})
	titleSet := make(map[string]struct{})
	var allIDs []int
	var allTitles []string
	for _, src := range sources {
		if _, dup := seenSource[src.id]; dup {
			continue
		}
		seenSource[src.id] = struct{}{}
		refs := plate.ExtractDocumentReferences(src.markdown, src.body)
		parsed = append(parsed, parsedSource{src: src, refs: refs})
		for _, id := range refs.DocIDs {
			if _, ok := idSet[id]; !ok {
				idSet[id] = struct{}{}
				allIDs = append(allIDs, id)
			}
		}
		for _, title := range refs.Titles {
			key := strings.ToLower(title)
			if _, ok := titleSet[key]; !ok {
				titleSet[key] = struct{}{}
				allTitles = append(allTitles, title)
			}
		}
	}

	projectByID := make(map[int]int, len(allIDs))
	if len(allIDs) > 0 {
		placeholders, args := intIdPlaceholders(allIDs)
		rows, err := queryRows(tx, func(s rowScanner, r *referencePair) error {
			return s.Scan(&r.from, &r.to)
		}, `SELECT id, project FROM document WHERE id IN (`+placeholders+`);`, args...)
		if err != nil {
			return err
		}
		for _, r := range rows {
			projectByID[r.from] = r.to
		}
	}

	type titleKey struct {
		project int
		title   string
	}
	// Ordered by id so the first entry per key is the oldest document.
	idsByTitle := make(map[titleKey][]int)
	if len(allTitles) > 0 {
		type titleRow struct {
			id      int
			project int
			title   string
		}
		placeholders, args := intIdPlaceholders(allTitles)
		rows, err := queryRows(tx, func(s rowScanner, r *titleRow) error {
			return s.Scan(&r.id, &r.project, &r.title)
		}, `SELECT id, project, title FROM document
		     WHERE title COLLATE NOCASE IN (`+placeholders+`)
		     ORDER BY id ASC;`, args...)
		if err != nil {
			return err
		}
		for _, r := range rows {
			key := titleKey{project: r.project, title: strings.ToLower(r.title)}
			idsByTitle[key] = append(idsByTitle[key], r.id)
		}
	}

	sourceIDs := make([]int, 0, len(parsed))
	var pairs []referencePair
	for _, p := range parsed {
		sourceIDs = append(sourceIDs, p.src.id)
		seen := make(map[int]struct{})
		add := func(to int) {
			if to == p.src.id {
				return
			}
			if _, ok := seen[to]; ok {
				return
			}
			seen[to] = struct{}{}
			pairs = append(pairs, referencePair{from: p.src.id, to: to})
		}
		for _, id := range p.refs.DocIDs {
			if project, ok := projectByID[id]; ok && project == p.src.project {
				add(id)
			}
		}
		for _, title := range p.refs.Titles {
			for _, id := range idsByTitle[titleKey{project: p.src.project, title: strings.ToLower(title)}] {
				if id != p.src.id {
					add(id)
					break
				}
			}
		}
	}

	srcPlaceholders, srcArgs := intIdPlaceholders(sourceIDs)
	deleteQuery := `DELETE FROM document_link
	                 WHERE linkType = ? AND fromDocument IN (` + srcPlaceholders + `)`
	deleteArgs := append([]any{models.DocumentLinkReferences}, srcArgs...)
	if len(pairs) == 0 {
		_, err := tx.Exec(deleteQuery+`;`, deleteArgs...)
		return err
	}

	values, pairArgs := pairValues(pairs)
	if _, err := tx.Exec(
		deleteQuery+` AND (fromDocument, toDocument) NOT IN (VALUES `+values+`);`,
		append(deleteArgs, pairArgs...)...,
	); err != nil {
		return err
	}

	insertArgs := append([]any{models.DocumentLinkReferences, timeCreated}, pairArgs...)
	insertArgs = append(insertArgs, models.DocumentLinkReferences)
	_, err := tx.Exec(
		`INSERT INTO document_link (fromDocument, toDocument, linkType, label, timeCreated)
		 SELECT v.column1, v.column2, ?, '', COALESCE(NULLIF(?, ''), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
		   FROM (VALUES `+values+`) AS v
		  WHERE NOT EXISTS (
		        SELECT 1 FROM document_link dl
		         WHERE dl.fromDocument = v.column1 AND dl.toDocument = v.column2 AND dl.linkType = ?
		  );`,
		insertArgs...,
	)
	return err
}

func pairValues(pairs []referencePair) (string, []any) {
	args := make([]any, 0, len(pairs)*2)
	for _, p := range pairs {
		args = append(args, p.from, p.to)
	}
	return strings.TrimSuffix(strings.Repeat("(?, ?), ", len(pairs)), ", "), args
}

// wikiReferrersInTx loads the markdown documents whose content may contain a
// `[[Title]]` wiki-link to any of titles. It is a cheap superset filter; the
// caller re-derives exact references with syncReferencesInTx.
func wikiReferrersInTx(tx *sql.Tx, titles []string) ([]referenceSource, error) {
	conds := make([]string, 0, len(titles))
	args := make([]any, 0, len(titles))
	seen := make(map[string]struct{}, len(titles))
	for _, t := range titles {
		t = strings.TrimSpace(t)
		key := strings.ToLower(t)
		if t == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		conds = append(conds, `markdown LIKE ? ESCAPE '\'`)
		args = append(args, "%"+escapeLike(t)+"%")
	}
	if len(conds) == 0 {
		return nil, nil
	}
	return queryRows(
		tx,
		scanReferenceSource,
		`SELECT `+referenceSourceColumns+` FROM document
		  WHERE kind = 'markdown' AND instr(markdown, '[[') > 0
		    AND (`+strings.Join(conds, " OR ")+`);`,
		args...,
	)
}

// resyncWikiReferrersInTx re-derives the references of every document whose
// wiki-links may resolve differently now that documents with these titles were
// created, renamed, or deleted.
func resyncWikiReferrersInTx(tx *sql.Tx, titles ...string) error {
	sources, err := wikiReferrersInTx(tx, titles)
	if err != nil {
		return err
	}
	return syncReferencesInTx(tx, sources, "")
}

// SyncAllDocumentReferences rebuilds every markdown document's auto-managed
// 'references' links from its content. Run once when upgrading past the
// migration that introduced document_link, so existing content shows up in the
// knowledge graph without each document needing an edit first.
func SyncAllDocumentReferences(db *sql.DB) error {
	return withTx(db, func(tx *sql.Tx) error {
		sources, err := queryRows(
			tx,
			scanReferenceSource,
			`SELECT `+referenceSourceColumns+` FROM document
			  WHERE kind = 'markdown' AND (markdown <> '' OR body NOT IN ('', '[]'))
			  ORDER BY id ASC;`,
		)
		if err != nil {
			return err
		}
		// Chunk to stay well inside SQLite's bound-parameter limit.
		const chunk = 200
		for start := 0; start < len(sources); start += chunk {
			end := min(start+chunk, len(sources))
			if err := syncReferencesInTx(tx, sources[start:end], ""); err != nil {
				return err
			}
		}
		return nil
	})
}
