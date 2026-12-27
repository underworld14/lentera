package models

import "time"

// Format statuses. Done and failed are final.
const (
	FormatQueued = "queued"
	FormatDone   = "done"
	FormatFailed = "failed"
)

// Format is one Format button request that the worker runs in the sandbox.
type Format struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Language  string    `json:"language"`
	Code      string    `json:"code"`
	Status    string    `json:"status"`
	Result    string    `json:"result"`
	Error     string    `json:"error"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Final reports whether the worker has finished the format.
func (f Format) Final() bool { return f.Status == FormatDone || f.Status == FormatFailed }
