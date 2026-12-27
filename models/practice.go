package models

import (
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"
	"go.laravel.com/db"

	"app/content"
)

// Problem statuses. A problem is verified when the sandbox verified one
// language or more, and rejected when it verified none.
const (
	ProblemImported = "imported"
	ProblemVerified = "verified"
	ProblemRejected = "rejected"
)

// Language statuses of a problem.
const (
	LanguagePending  = "pending"
	LanguageVerified = "verified"
	LanguageRejected = "rejected"
)

// ProblemLanguage is one language of a practice problem.
type ProblemLanguage struct {
	Challenge content.Challenge `json:"challenge"`
	Signature string            `json:"signature"`
	Status    string            `json:"status"`
	Reason    string            `json:"reason,omitempty"`
}

// PracticeProblem is one problem of the practice bank.
type PracticeProblem struct {
	ID        int64                               `json:"id"`
	Slug      string                              `json:"slug"`
	Title     string                              `json:"title"`
	Statement string                              `json:"statement"`
	Concepts  db.JSON[[]string]                   `json:"concepts"`
	Rating    float64                             `json:"rating"`
	Languages db.JSON[map[string]ProblemLanguage] `json:"languages"`
	Status    string                              `json:"status"`
	Source    string                              `json:"source"`
	License   string                              `json:"license"`
	// Hash and Cases are set for problems that the generator made, and for
	// imported problems after an import. Hash removes duplicates. Cases has
	// one key per test case, to find problems whose tests overlap.
	Hash  *string           `json:"hash"`
	Cases db.JSON[[]string] `json:"cases"`
	// FlaggedAt is set when the learner flagged the problem as bad. A
	// flagged problem leaves the pick and the review queue.
	FlaggedAt  *time.Time         `json:"flagged_at"`
	FlagReason string             `json:"flag_reason"`
	ReviewAI   *db.JSON[ReviewAI] `json:"review_ai" db:"review_ai"`
	CreatedAt  time.Time          `json:"created_at"`
	UpdatedAt  time.Time          `json:"updated_at"`
}

// ReviewAI is the buggy variant of a generated problem for "Review AI
// code". The sandbox showed that only TargetTest fails for Code.
type ReviewAI struct {
	Language   string `json:"language"`
	Code       string `json:"code"`
	TargetTest string `json:"targetTest"`
}

// Sources of the problems that the generator makes.
const GeneratedSource = "generated"

func (PracticeProblem) TableName() string {
	return "practice_problems"
}

// Verified tells that the sandbox verified the language of the problem.
func (p PracticeProblem) Verified(language string) bool {
	return p.Languages.V[language].Status == LanguageVerified
}

// StartRating is the Elo rating of a user in a concept before the first
// rated attempt.
const StartRating = 1000.0

// PracticeRating is the Elo rating of one user in one concept.
type PracticeRating struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Concept   string    `json:"concept"`
	Rating    float64   `json:"rating"`
	Attempts  int       `json:"attempts"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (PracticeRating) TableName() string {
	return "practice_ratings"
}

// PracticeAttempt is one submit of a practice problem. Only the first
// attempt of a problem in a study day is rated: RatedOn is set, and the
// ratings changed by RatingChange.
type PracticeAttempt struct {
	ID           int64     `json:"id"`
	UserID       int64     `json:"user_id"`
	ProblemID    int64     `json:"problem_id"`
	Language     string    `json:"language"`
	RunID        *int64    `json:"run_id"`
	Passed       bool      `json:"passed"`
	StudiedOn    string    `json:"studied_on"`
	RatedOn      *string   `json:"rated_on"`
	Expected     float64   `json:"expected"`
	RatingChange float64   `json:"rating_change"`
	Review       bool      `json:"review"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func (PracticeAttempt) TableName() string {
	return "practice_attempts"
}

// Rated tells that the attempt changed the ratings.
func (a PracticeAttempt) Rated() bool {
	return a.RatedOn != nil
}

// PracticeReview is the FSRS card of one user and one practice problem.
// Due is the time when the problem is due for review again.
type PracticeReview struct {
	ID        int64              `json:"id"`
	UserID    int64              `json:"user_id"`
	ProblemID int64              `json:"problem_id"`
	Card      db.JSON[fsrs.Card] `json:"card"`
	Due       time.Time          `json:"due"`
	CreatedAt time.Time          `json:"created_at"`
	UpdatedAt time.Time          `json:"updated_at"`
}

func (PracticeReview) TableName() string {
	return "practice_reviews"
}

// Generation statuses. Ready and rejected are final.
const (
	GenerationGenerating = "generating"
	GenerationVerifying  = "verifying"
	GenerationReady      = "ready"
	GenerationRejected   = "rejected"
)

// GenerationMix is the random mix of one generation request. It keeps the
// generated problems varied.
type GenerationMix struct {
	Concept    string `json:"concept"`
	Pattern    string `json:"pattern"`
	Theme      string `json:"theme"`
	Constraint string `json:"constraint"`
}

// PracticeGeneration is one request for a new problem from the LLM.
// RejectCode groups the reason of a rejected generation.
type PracticeGeneration struct {
	ID         int64                  `json:"id"`
	UserID     int64                  `json:"user_id"`
	Concept    string                 `json:"concept"`
	Language   string                 `json:"language"`
	Mix        db.JSON[GenerationMix] `json:"mix"`
	Status     string                 `json:"status"`
	RejectCode string                 `json:"reject_code"`
	Reason     string                 `json:"reason"`
	ProblemID  *int64                 `json:"problem_id"`
	CreatedAt  time.Time              `json:"created_at"`
	UpdatedAt  time.Time              `json:"updated_at"`
}

func (PracticeGeneration) TableName() string {
	return "practice_generations"
}

// Final tells that the generation will not change again.
func (g PracticeGeneration) Final() bool {
	return g.Status == GenerationReady || g.Status == GenerationRejected
}

// PracticeExplanation is the explanation of a solution by the learner,
// with the grade and the feedback of the tutor.
type PracticeExplanation struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	ProblemID int64     `json:"problem_id"`
	RunID     int64     `json:"run_id"`
	Text      string    `json:"text"`
	Grade     int       `json:"grade"`
	Feedback  string    `json:"feedback"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (PracticeExplanation) TableName() string {
	return "practice_explanations"
}
