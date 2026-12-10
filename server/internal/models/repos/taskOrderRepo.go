package repos

import (
	"database/sql"
	"encoding/json"
	"sort"
	"strings"
)

func parseTaskOrder(raw string) map[int]int {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "{}" {
		return map[int]int{}
	}
	order := map[int]int{}
	if err := json.Unmarshal([]byte(trimmed), &order); err != nil {
		return map[int]int{}
	}
	return order
}

func marshalTaskOrder(order map[int]int) (string, error) {
	if len(order) == 0 {
		return "{}", nil
	}
	b, err := json.Marshal(order)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func readProjectTaskOrder(q sqlQuerier, projectID int) (map[int]int, error) {
	var raw string
	if err := q.QueryRow("SELECT COALESCE(taskOrder, '{}') FROM project WHERE id = ?;", projectID).Scan(&raw); err != nil {
		return nil, err
	}
	return parseTaskOrder(raw), nil
}

func writeProjectTaskOrder(e sqlExecer, projectID int, order map[int]int) error {
	encoded, err := marshalTaskOrder(order)
	if err != nil {
		return err
	}
	_, err = e.Exec("UPDATE project SET taskOrder = ? WHERE id = ?;", encoded, projectID)
	return err
}

func checklistProjectID(q sqlQuerier, checklistID int) (int, error) {
	var projectID int
	if err := q.QueryRow("SELECT project FROM checklist WHERE id = ?;", checklistID).Scan(&projectID); err != nil {
		return 0, err
	}
	return projectID, nil
}

func taskProjectsByID(q sqlQuerier, ids []int) (map[int]int, error) {
	if len(ids) == 0 {
		return map[int]int{}, nil
	}
	placeholders, args := intIdPlaceholders(ids)
	type row struct {
		taskID    int
		projectID int
	}
	rows, err := queryRows(
		q,
		func(s rowScanner, r *row) error { return s.Scan(&r.taskID, &r.projectID) },
		`SELECT t.id, c.project
		   FROM task t
		  INNER JOIN checklist c ON c.id = t.checklist
		  WHERE t.id IN (`+placeholders+`);`,
		args...,
	)
	if err != nil {
		return nil, err
	}
	out := make(map[int]int, len(rows))
	for _, r := range rows {
		out[r.taskID] = r.projectID
	}
	return out, nil
}

// syncMovedTasksOrderInTx removes tasks from their previous project's taskOrder
// and appends them to the top of destProjectID's taskOrder when a checklist
// change moves them across projects.
func syncMovedTasksOrderInTx(tx *sql.Tx, oldProjectByTask map[int]int, destProjectID int, taskIDs []int) error {
	removedByProject := map[int][]int{}
	addedToDest := []int{}
	for _, id := range taskIDs {
		oldProj, ok := oldProjectByTask[id]
		if !ok || oldProj == destProjectID {
			continue
		}
		removedByProject[oldProj] = append(removedByProject[oldProj], id)
		addedToDest = append(addedToDest, id)
	}
	for oldProj, removedIDs := range removedByProject {
		if err := removeTasksFromProjectOrderInTx(tx, oldProj, removedIDs); err != nil {
			return err
		}
	}
	return addTasksToProjectOrderInTx(tx, destProjectID, addedToDest)
}

// addTasksToProjectOrderInTx appends taskIDs to the top of projectID's taskOrder
// JSON using ascending ranks above the current maximum (starting at 0 when empty),
// so higher numbers sit higher in the list.
func addTasksToProjectOrderInTx(tx *sql.Tx, projectID int, taskIDs []int) error {
	if len(taskIDs) == 0 {
		return nil
	}
	order, err := readProjectTaskOrder(tx, projectID)
	if err != nil {
		return err
	}
	maxRank := -1
	for _, rank := range order {
		if rank > maxRank {
			maxRank = rank
		}
	}
	for _, id := range taskIDs {
		maxRank++
		order[id] = maxRank
	}
	return writeProjectTaskOrder(tx, projectID, order)
}

func removeTasksFromProjectOrderInTx(tx *sql.Tx, projectID int, taskIDs []int) error {
	if len(taskIDs) == 0 {
		return nil
	}
	order, err := readProjectTaskOrder(tx, projectID)
	if err != nil {
		return err
	}
	changed := false
	for _, id := range taskIDs {
		if _, exists := order[id]; exists {
			delete(order, id)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return writeProjectTaskOrder(tx, projectID, order)
}

// projectTaskRank extracts t.id's rank from project p's taskOrder JSON. Invalid
// JSON is treated as '{}' so a corrupt value degrades to the fallback order
// instead of failing every task-list query with "malformed JSON".
const projectTaskRank = `CAST(json_extract(
		CASE WHEN json_valid(p.taskOrder) THEN p.taskOrder ELSE '{}' END,
		'$."' || t.id || '"') AS INTEGER)`

// projectTaskOrderBy sorts project tasks by taskOrder rank descending (highest
// first, 0 last); unranked tasks sort after all ranked ones, newest first.
const projectTaskOrderBy = `
	ORDER BY
		(` + projectTaskRank + ` IS NULL) ASC,
		` + projectTaskRank + ` DESC,
		t.timeCreated DESC,
		t.id DESC`

func (repo *ProjectRepo) GetTaskOrder(projectID int) (map[int]int, error) {
	return readProjectTaskOrder(repo.DB, projectID)
}

func (repo *ProjectRepo) TaskIDsInProject(projectID int) ([]int, error) {
	return queryScalars[int](
		repo.DB,
		`SELECT t.id
		   FROM task t
		  INNER JOIN checklist c ON c.id = t.checklist
		  WHERE c.project = ?;`,
		projectID,
	)
}

// ReorderTasks persists a new manual ordering for orderedTaskIDs (ordered top
// to bottom). When orderedTaskIDs is a filtered subset of the project's tasks,
// those tasks swap only the rank slots they currently occupy so hidden tasks
// keep their relative positions. Ranks are compacted to 0..N-1 (higher = top).
func (repo *ProjectRepo) ReorderTasks(projectID int, orderedTaskIDs []int) (map[int]int, error) {
	var result map[int]int
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		allOrdered, err := queryScalars[int](
			tx,
			`SELECT t.id
			   FROM task t
			  INNER JOIN checklist c ON c.id = t.checklist
			  INNER JOIN project p ON p.id = c.project
			  WHERE c.project = ?`+projectTaskOrderBy+`;`,
			projectID,
		)
		if err != nil {
			return err
		}

		n := len(allOrdered)
		normalized := make(map[int]int, n)
		for i, id := range allOrdered {
			normalized[id] = n - 1 - i
		}

		if len(orderedTaskIDs) > 0 {
			slots := make([]int, 0, len(orderedTaskIDs))
			validIDs := make([]int, 0, len(orderedTaskIDs))
			for _, id := range orderedTaskIDs {
				rank, ok := normalized[id]
				if !ok {
					continue
				}
				slots = append(slots, rank)
				validIDs = append(validIDs, id)
			}
			sort.Slice(slots, func(i, j int) bool { return slots[i] > slots[j] })
			for i, id := range validIDs {
				normalized[id] = slots[i]
			}
		}

		if err := writeProjectTaskOrder(tx, projectID, normalized); err != nil {
			return err
		}
		result = normalized
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
