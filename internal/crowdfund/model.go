package crowdfund

import "time"

type Status string

const (
	StatusOpen      Status = "open"
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
)

type Pledge struct {
	UserID      string    `json:"user_id"`
	AmountCents int64     `json:"amount_cents"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type CollectionItem struct {
	UserID      string `json:"user_id"`
	AmountCents int64  `json:"amount_cents"`
}

type Settlement struct {
	ProjectID      string           `json:"project_id"`
	Status         Status           `json:"status"`
	TotalCents     int64            `json:"total_cents"`
	SettledAt      time.Time        `json:"settled_at"`
	CollectionList []CollectionItem `json:"collection_list"`
}

type Project struct {
	ProjectID   string      `json:"project_id"`
	TargetCents int64       `json:"target_cents"`
	Deadline    time.Time   `json:"deadline"`
	Status      Status      `json:"status"`
	TotalCents  int64       `json:"total_cents"`
	Pledges     []Pledge    `json:"pledges"`
	Settlement  *Settlement `json:"settlement,omitempty"`
}
