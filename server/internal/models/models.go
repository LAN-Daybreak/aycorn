package models

import (
	"time"

	"github.com/waseem-polus/aycorn/server/internal/plate"
)

type Project struct {
	ID    int
	Name  string
	Icon  string
	Color string
	// Pinned is derived from the pinned_project table on read. It is never
	// written through UpdateProject — pin changes go through the pinned bulk
	// endpoint so membership and pin order stay in one place.
	Pinned       bool
	Archived     bool
	Folder       int
	Workflow     int
	WorkflowName string
	// TaskCount and DoneTaskCount are derived on read (see projectSelect).
	// Like Pinned and WorkflowName they are never written through
	// UpdateProject.
	TaskCount     int
	DoneTaskCount int
	TimeCreated   *time.Time
	TimeModified  *time.Time
}

type ProjectDeletionSummary struct {
	Name           string
	TaskCount      int
	ChecklistCount int
	DocumentCount  int
}

type OrderedGroup struct {
	ID        int    `json:"ID"`
	Name      string `json:"Name"`
	IsDefault bool   `json:"IsDefault"`
	SortOrder int    `json:"SortOrder"`
}

type ProjectFolder = OrderedGroup
type TaskTypeCategory = OrderedGroup

type Checklist struct {
	ID           int
	Name         string
	Description  string
	Project      int
	TimeCreated  *time.Time
	TimeModified *time.Time
	IsDefault    bool
}

type StageCount struct {
	StageID int
	Count   int
}

type ChecklistDetails struct {
	Checklist
	DoneCount   int
	TotalCount  int
	Status      string
	StageCounts []StageCount
}

type TaskType struct {
	ID          int    `json:"ID"`
	Name        string `json:"Name"`
	Description string `json:"Description"`
	Icon        string `json:"Icon"`
	Color       string `json:"Color"`
	IsDefault   bool   `json:"IsDefault"`
	Category    int    `json:"Category"`
}

// TaskTypeGlobal augments a type with how widely it is used: ProjectCount is
// the number of distinct projects holding a task of this type.
type TaskTypeGlobal struct {
	TaskType
	ProjectCount int `json:"ProjectCount"`
	TaskCount    int `json:"TaskCount"`
}

type Task struct {
	ID                  int
	Checklist           int
	Stage               int
	Name                string
	Body                string
	TimeCreated         *time.Time
	TimeModified        *time.Time
	TimePlannedStart    *time.Time
	TimePlannedEnd      *time.Time
	HasTimePlannedStart bool
	HasTimePlannedEnd   bool
	TimeCompleted       *time.Time
	Assignees           []string
	Priority            string
	Type                TaskType
}

type ChecklistTask struct {
	Task
	ChecklistName string
}

type TaskWithProject struct {
	ChecklistTask
	ProjectID int
}

type Workflow struct {
	ID           int
	Name         string
	Description  string
	TimeCreated  *time.Time
	TimeModified *time.Time
}

type Stage struct {
	ID           int
	Workflow     int
	Name         string
	Description  string
	Color        string
	Icon         string
	Position     int
	Type         string
	TaskCount    int
	TimeCreated  *time.Time
	TimeModified *time.Time
}

type TaskRelationshipType struct {
	ID         int    `json:"ID"`
	FromName   string `json:"FromName"`
	ToName     string `json:"ToName"`
	Behavior   string `json:"Behavior"`
	Icon       string `json:"Icon"`
	Color      string `json:"Color"`
	IsSystem   bool   `json:"IsSystem"`
	UsageCount int    `json:"UsageCount"`
}

// RelatedTask is the "other" task in a relationship, summarized from the
// queried task's perspective. It carries enough to render a task row (priority,
// stage, type) without a second fetch, since the task may live in any project.
type RelatedTask struct {
	ID            int      `json:"ID"`
	Name          string   `json:"Name"`
	ProjectID     int      `json:"ProjectID"`
	ProjectName   string   `json:"ProjectName"`
	ChecklistName string   `json:"ChecklistName"`
	Priority      string   `json:"Priority"`
	IsDone        bool     `json:"IsDone"`
	Stage         Stage    `json:"Stage"`
	Type          TaskType `json:"Type"`
}

type TaskRelationship struct {
	ID        int                  `json:"ID"`
	Type      TaskRelationshipType `json:"Type"`
	Direction string               `json:"Direction"` // "from" if the queried task is fromTask, else "to"
	Other     RelatedTask          `json:"Other"`
}

type TaskRelationshipsResult struct {
	Relationships []TaskRelationship `json:"Relationships"`
}

// ProjectTaskLink is the subset of an incoming relationship used by task cards.
type ProjectTaskLink struct {
	FromTask int
	ToTask   int
	Behavior string
	IsDone   bool
}

type BulkResult struct {
	Success int `json:"success"`
	Failed  int `json:"failed"`
	Skipped int `json:"skipped"`
}

type TaskFacets struct {
	Assignees  []string         `json:"assignees"`
	Checklists []ChecklistFacet `json:"checklists"`
}

type ChecklistFacet struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	ProjectID int    `json:"projectId"`
}

type Attachment struct {
	ID          int
	TaskID      int
	Mime        string
	Size        int
	Data        []byte
	TimeCreated string
}

type DocumentTag struct {
	ID      int    `json:"id"`
	Project int    `json:"project"`
	Name    string `json:"name"`
	Color   string `json:"color"`
}

type DocumentLinkedTask struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type DocumentSummary struct {
	ID           int                  `json:"id"`
	Project      int                  `json:"project"`
	Title        string               `json:"title"`
	Kind         string               `json:"kind"`
	FileName     string               `json:"fileName"`
	Mime         string               `json:"mime"`
	FileSize     int                  `json:"fileSize"`
	IsOutdated   bool                 `json:"isOutdated"`
	Tags         []DocumentTag        `json:"tags"`
	LinkedTasks  []DocumentLinkedTask `json:"linkedTasks"`
	TimeCreated  string               `json:"timeCreated"`
	TimeModified string               `json:"timeModified"`
}

type Document struct {
	DocumentSummary
	Body     string `json:"body"`
	Markdown string `json:"markdown"`
}

type DocumentFilters struct {
	ProjectID       int
	Search          string
	TagIDs          []int
	TagNames        []string
	Kind            string
	IncludeOutdated bool
	Linked          string
	TaskID          int
}

// DocumentSearchOptions is a full-text query plus the same filters ListAll
// accepts. Limit <= 0 means the service default.
type DocumentSearchOptions struct {
	Query   string
	Limit   int
	Filters DocumentFilters
}

type DocumentSearchResult struct {
	Document         DocumentSummary            `json:"document"`
	Score            float64                    `json:"score"`
	Snippet          string                     `json:"snippet"`
	MatchedHeadings  []plate.Heading            `json:"matchedHeadings"`
	RelatedDocuments []DocumentGraphNeighborRef `json:"relatedDocuments"`
	RelatedTruncated bool                       `json:"relatedTruncated"`
}

const (
	DocumentLinkSequence    = "sequence"
	DocumentLinkParentChild = "parent_child"
	DocumentLinkReferences  = "references"
	DocumentLinkRelatesTo   = "relates_to"
)

type DocumentLink struct {
	ID           int    `json:"id"`
	FromDocument int    `json:"fromDocument"`
	ToDocument   int    `json:"toDocument"`
	LinkType     string `json:"linkType"`
	Label        string `json:"label"`
	TimeCreated  string `json:"timeCreated"`
}

type DocumentLinkNeighbor struct {
	LinkID     int           `json:"linkId"`
	DocumentID int           `json:"documentId"`
	Title      string        `json:"title"`
	Kind       string        `json:"kind"`
	IsOutdated bool          `json:"isOutdated"`
	LinkType   string        `json:"linkType"`
	Label      string        `json:"label"`
	Tags       []DocumentTag `json:"tags"`
}

type DocumentLinksView struct {
	Previous     []DocumentLinkNeighbor `json:"previous"`
	Next         []DocumentLinkNeighbor `json:"next"`
	Parents      []DocumentLinkNeighbor `json:"parents"`
	SubDocuments []DocumentLinkNeighbor `json:"subDocuments"`
	Outgoing     []DocumentLinkNeighbor `json:"outgoing"`
	Backlinks    []DocumentLinkNeighbor `json:"backlinks"`
}

type DocumentGraphNode struct {
	ID          int                  `json:"id"`
	Title       string               `json:"title"`
	Kind        string               `json:"kind"`
	IsOutdated  bool                 `json:"isOutdated"`
	Tags        []DocumentTag        `json:"tags"`
	LinkedTasks []DocumentLinkedTask `json:"linkedTasks"`
	InDegree    int                  `json:"inDegree"`
	OutDegree   int                  `json:"outDegree"`
}

type DocumentGraphEdge struct {
	ID           int    `json:"id"`
	FromDocument int    `json:"fromDocument"`
	ToDocument   int    `json:"toDocument"`
	LinkType     string `json:"linkType"`
	Label        string `json:"label"`
}

type DocumentGraph struct {
	Nodes []DocumentGraphNode `json:"nodes"`
	Edges []DocumentGraphEdge `json:"edges"`
}

type DocumentGraphFilters struct {
	ProjectID       int
	IncludeOutdated bool
	TagIDs          []int
	LinkTypes       []string
	TaskID          int
}

type DocumentGraphNeighborRef struct {
	DocumentID int    `json:"documentId"`
	Title      string `json:"title"`
	Kind       string `json:"kind"`
	IsOutdated bool   `json:"isOutdated"`
	LinkType   string `json:"linkType"`
	Direction  string `json:"direction"`
	Label      string `json:"label"`
}

type DocumentDownload struct {
	Kind     string
	Title    string
	FileName string
	Mime     string
	Data     []byte
}

type DocumentAttachment struct {
	ID          int
	DocumentID  int
	Mime        string
	Size        int
	Data        []byte
	TimeCreated string
}
