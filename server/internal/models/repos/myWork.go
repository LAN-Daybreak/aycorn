package repos

import (
	"encoding/json"

	"github.com/waseem-polus/aycorn/server/internal/models"
)

// Aggregate incoming links once. A blocker can belong to any person or project,
// and multiple custom blocking relationships can point to the same task.
func (repo *TaskRepo) WorkForAssignee(name string) ([]models.WorkItem, error) {
	const query = `
		WITH assigned AS (
			SELECT task FROM task_assignee WHERE name = ?
		), blockers AS (
			SELECT r.toTask, json_group_array(DISTINCT json_object(
				'ID', source.id, 'Name', COALESCE(source.name, '')
			) ORDER BY source.id) AS items
			  FROM task_relationship r
			  JOIN task_relationship_type rt ON rt.id = r.relationshipType
			  JOIN task source ON source.id = r.fromTask
			  JOIN stage s ON s.id = source.stage
			 WHERE r.toTask IN (SELECT task FROM assigned)
			   AND rt.behavior = 'blocking' AND s.type <> 'done'
			 GROUP BY r.toTask
		)
		SELECT t.id, COALESCE(t.name, ''), COALESCE(t.priority, ''), t.timeCreated,
		       t.timePlannedStart, t.timePlannedEnd, t.hasTimePlannedStart, t.hasTimePlannedEnd,
		       COALESCE(c.name, ''), s.name, s.color, p.id, COALESCE(p.name, ''), p.icon, p.color,
		       COALESCE(b.items, '[]')
		  FROM assigned a
		  JOIN task t ON t.id = a.task
		  JOIN checklist c ON c.id = t.checklist
		  JOIN project p ON p.id = c.project
		  JOIN stage s ON s.id = t.stage
		  LEFT JOIN blockers b ON b.toTask = t.id
		 WHERE p.archived = 0 AND s.type <> 'done'
		 ORDER BY CASE t.priority WHEN 'Urgent' THEN 1 WHEN 'High' THEN 2
		                          WHEN 'Medium' THEN 3 WHEN 'Low' THEN 4 ELSE 5 END,
		          t.timeCreated IS NULL, t.timeCreated, t.id`
	return queryRows(repo.DB, func(s rowScanner, item *models.WorkItem) error {
		var blockers []byte
		if err := s.Scan(
			&item.ID, &item.Name, &item.Priority, &item.TimeCreated,
			&item.TimePlannedStart, &item.TimePlannedEnd, &item.HasTimePlannedStart, &item.HasTimePlannedEnd,
			&item.ChecklistName, &item.StageName, &item.StageColor,
			&item.Project.ID, &item.Project.Name, &item.Project.Icon, &item.Project.Color, &blockers,
		); err != nil {
			return err
		}
		return json.Unmarshal(blockers, &item.Blockers)
	}, query, name)
}
