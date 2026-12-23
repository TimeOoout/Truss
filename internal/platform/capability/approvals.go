// 本文件（approvals.go）：M32 运行时权限申请与审批（PendingApproval + 临时 grant）。
//
// 策略：manifest 声明仍是上限；runtime grant 只能绕过 project/workspace allowlist。
// 默认关闭（enabled=false）；approver 只能配置为 agent / human；授权默认一次性或运行期 TTL。
// run 作用域带 runId；run 结束时由 stack 调用 RevokeRun 撤销；request/approve/deny/expire/consume/use/revoke 经 audit 回调留痕。
//
// truss: v2.5.4-alpha
package capability

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// Approval 是一条运行时权限申请 / 决策记录。
type Approval struct {
	ID             string     `json:"id"`
	Plugin         string     `json:"plugin"`
	Capability     string     `json:"capability"`
	Reason         string     `json:"reason,omitempty"`
	RunID          string     `json:"runId,omitempty"`
	Status         string     `json:"status"` // pending / approved / denied / expired / consumed
	Scope          string     `json:"scope,omitempty"`
	Approver       string     `json:"approver,omitempty"`
	RequestedBy    string     `json:"requestedBy,omitempty"`
	DecidedBy      string     `json:"decidedBy,omitempty"`
	DecidedAt      *time.Time `json:"decidedAt,omitempty"`
	RequestedAt    time.Time  `json:"requestedAt"`
	ExpiresAt      time.Time  `json:"expiresAt"`
	DecisionReason string     `json:"decisionReason,omitempty"`
	UsedAt         *time.Time `json:"usedAt,omitempty"`
}

// ApprovalManager 保存运行时 pending approvals 与临时 grants。所有方法线程安全。
type ApprovalManager struct {
	mu       sync.Mutex
	enabled  bool
	approver string
	ttl      time.Duration
	now      func() time.Time
	items    map[string]*Approval
	seq      uint64
	nonce    string
	audit    func(event string, fields map[string]any)
}

// ApprovalOption 配置审批管理器。
type ApprovalOption func(*ApprovalManager)

// WithApprovalAudit 接入宿主审计回调（request/approve/deny/expire/consume/use/revoke）。
func WithApprovalAudit(fn func(event string, fields map[string]any)) ApprovalOption {
	return func(m *ApprovalManager) { m.audit = fn }
}

// NewApprovalManager 构造审批管理器；enabled=false 时任何申请都会被拒绝。
func NewApprovalManager(enabled bool, approver string, ttl time.Duration, opts ...ApprovalOption) *ApprovalManager {
	approver = strings.ToLower(strings.TrimSpace(approver))
	if approver != "agent" && approver != "human" {
		approver = "human"
	}
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	m := &ApprovalManager{enabled: enabled, approver: approver, ttl: ttl, now: time.Now, items: map[string]*Approval{}}
	buf := make([]byte, 4)
	if _, err := rand.Read(buf); err == nil {
		m.nonce = hex.EncodeToString(buf)
	}
	for _, opt := range opts {
		opt(m)
	}
	return m
}

func (m *ApprovalManager) emit(event string, a *Approval, extra map[string]any) {
	if m == nil || m.audit == nil || a == nil {
		return
	}
	fields := map[string]any{"approval": a.ID, "plugin": a.Plugin, "capability": a.Capability}
	if a.RunID != "" {
		fields["runId"] = a.RunID
	}
	if a.Reason != "" {
		fields["reason"] = a.Reason
	}
	if a.Scope != "" {
		fields["scope"] = a.Scope
	}
	if a.Approver != "" {
		fields["approver"] = a.Approver
	}
	if a.DecidedBy != "" {
		fields["decidedBy"] = a.DecidedBy
	}
	if a.DecisionReason != "" {
		fields["decisionReason"] = a.DecisionReason
	}
	if a.UsedAt != nil {
		fields["usedAt"] = a.UsedAt.UTC().Format(time.RFC3339Nano)
	}
	for k, v := range extra {
		fields[k] = v
	}
	m.audit(event, fields)
}

// Enabled 表示项目策略是否允许运行时申请。
func (m *ApprovalManager) Enabled() bool { return m != nil && m.enabled }

// Approver 返回策略配置的审批者（agent / human）。
func (m *ApprovalManager) Approver() string {
	if m == nil {
		return ""
	}
	return m.approver
}

func (m *ApprovalManager) expireLocked(now time.Time) {
	for _, a := range m.items {
		if (a.Status == "pending" || a.Status == "approved") && !a.ExpiresAt.IsZero() && !now.Before(a.ExpiresAt) {
			prev := a.Status
			a.Status = "expired"
			m.emit("permission.expire", a, map[string]any{"previousStatus": prev})
		}
	}
	m.pruneLocked()
}

const (
	maxApprovalReasonBytes = 16 << 10
	maxApprovalHistory     = 512
)

func (m *ApprovalManager) pruneLocked() {
	if len(m.items) <= maxApprovalHistory {
		return
	}
	var terminal []*Approval
	for _, a := range m.items {
		if a.Status != "pending" {
			terminal = append(terminal, a)
		}
	}
	sort.Slice(terminal, func(i, j int) bool { return terminal[i].RequestedAt.Before(terminal[j].RequestedAt) })
	for _, a := range terminal {
		if len(m.items) <= maxApprovalHistory {
			break
		}
		delete(m.items, a.ID)
	}
}

func (m *ApprovalManager) copyLocked(a *Approval) Approval {
	c := *a
	if a.DecidedAt != nil {
		t := *a.DecidedAt
		c.DecidedAt = &t
	}
	if a.UsedAt != nil {
		t := *a.UsedAt
		c.UsedAt = &t
	}
	return c
}

// Request 登记一条 pending 申请（调用方已校验 manifest 声明与 allowlist）。
// runID 为空表示非 workflow（仅 TTL）；同一插件/能力/run 的 pending 复用。
func (m *ApprovalManager) Request(plugin, capabilityName, reason, runID string) (Approval, error) {
	if m == nil || !m.enabled {
		return Approval{}, fmt.Errorf("运行时权限申请未启用（project.json approvals.enabled=false）")
	}
	plugin = strings.TrimSpace(plugin)
	capabilityName = strings.TrimSpace(capabilityName)
	runID = strings.TrimSpace(runID)
	if plugin == "" || capabilityName == "" {
		return Approval{}, fmt.Errorf("plugin 与 capability 必填")
	}
	reason = strings.TrimSpace(reason)
	if len(reason) > maxApprovalReasonBytes {
		return Approval{}, fmt.Errorf("权限申请理由过长（最多 %d 字节）", maxApprovalReasonBytes)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	m.expireLocked(now)
	pending := 0
	for _, a := range m.items {
		if a.Status == "pending" && a.Plugin == plugin {
			pending++
			if a.Capability == capabilityName && a.RunID == runID {
				return m.copyLocked(a), nil // 同一插件/能力/run 复用 pending
			}
		}
	}
	if pending >= 8 {
		return Approval{}, fmt.Errorf("插件 %s 的 pending 权限申请过多，请先处理已有审批", plugin)
	}
	m.seq++
	a := &Approval{
		ID: fmt.Sprintf("apr-%d-%d-%s", now.Unix(), m.seq, m.nonce), Plugin: plugin, Capability: capabilityName,
		Reason: reason, RunID: runID, Status: "pending", Approver: m.approver,
		RequestedBy: plugin, RequestedAt: now, ExpiresAt: now.Add(m.ttl),
	}
	m.items[a.ID] = a
	m.emit("permission.request", a, nil)
	return m.copyLocked(a), nil
}

// Decide 审批 pending 申请：decision=approve|deny，scope=once|run，by=agent|human。
func (m *ApprovalManager) Decide(id, decision, scope, by, reason string) (Approval, error) {
	if m == nil {
		return Approval{}, fmt.Errorf("审批管理器未接入")
	}
	id = strings.TrimSpace(id)
	decision = strings.ToLower(strings.TrimSpace(decision))
	by = strings.ToLower(strings.TrimSpace(by))
	if by == "" {
		return Approval{}, fmt.Errorf("审批 actor 缺失（必须由宿主认证通道派生）")
	}
	if by != "agent" && by != "human" {
		return Approval{}, fmt.Errorf("by 只能是 agent / human")
	}
	if by != m.approver {
		return Approval{}, fmt.Errorf("当前项目审批者策略是 %s，不能由 %s 审批", m.approver, by)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	m.expireLocked(now)
	a := m.items[id]
	if a == nil {
		return Approval{}, fmt.Errorf("未找到 approval %q", id)
	}
	if a.Status != "pending" {
		return Approval{}, fmt.Errorf("approval %s 当前状态为 %s，不能再次决策", id, a.Status)
	}
	switch decision {
	case "approve":
		if scope == "" {
			scope = "once"
		}
		if scope != "once" && scope != "run" {
			return Approval{}, fmt.Errorf("scope 只能是 once / run")
		}
		a.Status = "approved"
		a.Scope = scope
		a.ExpiresAt = now.Add(m.ttl)
		a.DecidedBy = by
		a.DecisionReason = strings.TrimSpace(reason)
		a.DecidedAt = &now
		m.emit("permission.approve", a, map[string]any{"scope": scope, "by": by})
	case "deny":
		a.Status = "denied"
		a.Scope = ""
		a.DecidedBy = by
		a.DecisionReason = strings.TrimSpace(reason)
		a.DecidedAt = &now
		m.emit("permission.deny", a, map[string]any{"by": by})
	default:
		return Approval{}, fmt.Errorf("decision 只能是 approve / deny")
	}
	return m.copyLocked(a), nil
}

// Allow 在 Host 策略检查中消费/检查临时 grant；一次性 grant 消费后变为 consumed。
func (m *ApprovalManager) Allow(plugin, capabilityName, runID string) bool {
	if !m.Check(plugin, capabilityName, runID) {
		return false
	}
	return m.Consume(plugin, capabilityName, runID)
}

// Check 只检查是否存在匹配的 approved grant，不消费（CR-307）。
func (m *ApprovalManager) Check(plugin, capabilityName, runID string) bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	m.expireLocked(now)
	var ids []string
	for id := range m.items {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		a := m.items[id]
		if a.Status != "approved" || a.Plugin != plugin || a.Capability != capabilityName || a.RunID != runID {
			continue
		}
		return true
	}
	return false
}

// Consume 在路径/根校验通过后消费匹配的 grant（once）。
func (m *ApprovalManager) Consume(plugin, capabilityName, runID string) bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	m.expireLocked(now)
	for _, a := range m.items {
		if a.Status != "approved" || a.Plugin != plugin || a.Capability != capabilityName || a.RunID != runID {
			continue
		}
		if a.Scope == "once" {
			a.Status = "consumed"
			a.UsedAt = &now
			m.emit("permission.consume", a, map[string]any{"scope": "once"})
		} else if a.Scope == "run" && a.UsedAt == nil {
			a.UsedAt = &now
			m.emit("permission.use", a, map[string]any{"scope": "run"})
		}
		return true
	}
	return false
}

// List 返回按申请时间倒序的审批；status 为空表示全部（含已过期）。
func (m *ApprovalManager) List(status string) []Approval {
	if m == nil {
		return []Approval{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.expireLocked(m.now())
	status = strings.ToLower(strings.TrimSpace(status))
	out := make([]Approval, 0, len(m.items))
	for _, a := range m.items {
		if status == "" || a.Status == status {
			out = append(out, m.copyLocked(a))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].RequestedAt.Equal(out[j].RequestedAt) {
			return out[i].ID > out[j].ID
		}
		return out[i].RequestedAt.After(out[j].RequestedAt)
	})
	return out
}

// Get 返回单条审批。
func (m *ApprovalManager) Get(id string) (Approval, error) {
	if m == nil {
		return Approval{}, fmt.Errorf("审批管理器未接入")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.expireLocked(m.now())
	a := m.items[strings.TrimSpace(id)]
	if a == nil {
		return Approval{}, fmt.Errorf("未找到 approval %q", id)
	}
	return m.copyLocked(a), nil
}

// RevokeRun 在 run 结束时把该 run 相关的 pending/approved 记录置为 expired。
func (m *ApprovalManager) RevokeRun(runID string) {
	if m == nil || strings.TrimSpace(runID) == "" {
		return
	}
	runID = strings.TrimSpace(runID)
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, a := range m.items {
		if a.RunID == runID && (a.Status == "pending" || a.Status == "approved") {
			prev := a.Status
			a.Status = "expired"
			m.emit("permission.revoke", a, map[string]any{"previousStatus": prev})
		}
	}
}

// RequestApproval 由 Host 调用：校验 manifest 声明与静态 allowlist 后登记 pending。
// 已被静态允许的能力无需申请；未声明能力仍直接拒绝。runId 来自 Host 当前的 run 作用域。
func (h *Host) RequestApproval(plugin, capabilityName, reason string) (Approval, error) {
	c := Name(strings.TrimSpace(capabilityName))
	if !h.policy.Declared(plugin, c) {
		return Approval{}, fmt.Errorf("%w: 插件 %q 未声明 %q", ErrDenied, plugin, c)
	}
	if h.policy.allowlist == nil || h.policy.allowlist[c] {
		return Approval{}, fmt.Errorf("能力 %q 已由当前权限策略允许，无需申请", c)
	}
	if h.policy.approvals == nil || !h.policy.approvals.Enabled() {
		return Approval{}, fmt.Errorf("运行时权限申请未启用（项目 approvals.enabled=false）")
	}
	return h.policy.approvals.Request(plugin, string(c), reason, h.currentRunID())
}
