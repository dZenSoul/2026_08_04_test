package domain

import "time"

type TeamActivityReport struct {
	TeamID         uint64
	TeamName       string
	MemberCount    uint64
	CompletedTasks uint64
}

type TopCreatorReport struct {
	TeamID    uint64
	TeamName  string
	UserID    uint64
	UserName  string
	TaskCount uint64
	Rank      uint64
}

type AssigneeIntegrityReport struct {
	TaskID     uint64
	TeamID     uint64
	AssigneeID uint64
	Title      string
}

type ReportPeriod struct {
	From     time.Time
	To       time.Time
	Timezone string
}
