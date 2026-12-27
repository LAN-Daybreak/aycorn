package models

import "time"

// WorkItem is the compact cross-project task list projection.
type WorkItem struct {
	ID                  int
	Name                string
	Priority            string
	TimeCreated         *time.Time
	TimePlannedStart    *time.Time
	TimePlannedEnd      *time.Time
	HasTimePlannedStart bool
	HasTimePlannedEnd   bool
	ChecklistName       string
	StageName           string
	StageColor          string
	Project             struct {
		ID    int
		Name  string
		Icon  string
		Color string
	}
	Blockers []WorkBlocker
}

type WorkBlocker struct {
	ID   int
	Name string
}
