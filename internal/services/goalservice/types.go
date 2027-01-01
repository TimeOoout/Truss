// 本文件（types.go）：goal 领域类型：预算、stage 规格/状态、goal 状态（JSON schema 保持不变）。
//
// truss: v2.7.10-alpha

package goalservice

import (
	"encoding/json"
	"time"
)

type GoalBudget struct {
	MaxRounds          int `json:"maxRounds"`
	MaxRetriesPerRound int `json:"maxRetriesPerRound"`
	TimeBudgetMinutes  int `json:"timeBudgetMinutes"`
}

type GoalStageSpec struct {
	ID              string          `json:"id"`
	Title           string          `json:"title,omitempty"`
	Instructions    string          `json:"instructions,omitempty"`
	Workflow        string          `json:"workflow,omitempty"`
	WorkflowSHA256  string          `json:"workflowSha256,omitempty"`
	InlineWorkflow  json.RawMessage `json:"inlineWorkflow,omitempty"`
	AcceptanceNodes []string        `json:"acceptanceNodes,omitempty"`
	Node            string          `json:"node,omitempty"`
}

type GoalStage struct {
	ID              string          `json:"id"`
	Title           string          `json:"title,omitempty"`
	Instructions    string          `json:"instructions,omitempty"`
	WorkflowID      string          `json:"workflowId,omitempty"`
	WorkflowPath    string          `json:"workflowPath,omitempty"`
	WorkflowSHA256  string          `json:"workflowSha256"`
	InlineWorkflow  json.RawMessage `json:"inlineWorkflow,omitempty"`
	AcceptanceNodes []string        `json:"acceptanceNodes"`
	RoundID         string          `json:"roundId,omitempty"`
	RoundFencing    uint64          `json:"roundFencing,omitempty"`
	RoundNode       string          `json:"roundNode,omitempty"`
	Status          string          `json:"status"`
	Attempts        int             `json:"attempts"`
	RoundIDs        []string        `json:"roundIds,omitempty"`
	RunIDs          []string        `json:"runIds,omitempty"`
	Evidence        []string        `json:"evidence,omitempty"`
	LastError       string          `json:"lastError,omitempty"`
}

type GoalState struct {
	SchemaVersion  string      `json:"schemaVersion"`
	ID             string      `json:"id"`
	ProjectRoot    string      `json:"projectRoot,omitempty"` // 启动恢复定位 round/store 用；旧 goal 可回退 activity.json/root.txt
	OwnerSessionID string      `json:"ownerSessionId,omitempty"`
	Goal           string      `json:"goal"`
	Inputs         []string    `json:"inputs,omitempty"`
	Outputs        []string    `json:"outputs,omitempty"`
	Acceptance     []string    `json:"acceptance,omitempty"`
	Constraints    []string    `json:"constraints,omitempty"`
	Budget         GoalBudget  `json:"budget"`
	Stages         []GoalStage `json:"stages"`
	Status         string      `json:"status"`
	CurrentStage   int         `json:"currentStage"`
	TotalRounds    int         `json:"totalRounds"`
	NoProgress     int         `json:"noProgress"`
	ProgressDigest string      `json:"progressDigest,omitempty"`
	CreatedAt      time.Time   `json:"createdAt"`
	UpdatedAt      time.Time   `json:"updatedAt"`
	DeadlineAt     time.Time   `json:"deadlineAt"`
	FinishReason   string      `json:"finishReason,omitempty"`
}
