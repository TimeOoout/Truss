// 本文件（templates.go）：Truss 标准记录模板（单一内嵌源，new project / workflow add / 文档示例共用）。
//
// truss: v2.5.8-alpha

package records

import "strings"

func fence(s string) string { return strings.ReplaceAll(s, "[[F]]", "```") }

var roadmapTemplate = fence(`# ROADMAP — {{name}}

[[F]]truss-meta
{
  "schema": "truss.roadmap/v1",
  "updatedAt": "{{date}}",
  "currentVersion": "v0.1.0-alpha",
  "latestRound": "",
  "latestCommit": ""
}
[[F]]

> 本文件是项目状态的唯一事实来源：里程碑状态只在这里维护；决策/轮次表与顶部元数据由 index-build 从结构化记录生成。

- 当前版本：**v0.1.0-alpha**
- 阶段：**alpha**
- 当前目标：填写这一阶段要达成的结果与验证方式

## 里程碑

| id | title | status | targetVersion | crIds | devnoteIds | evidence |
|---|---|---|---|---|---|---|
| M0 | 项目起步 | doing | v0.1.0-alpha | — | — | 填写目标与验收标准 |

## Workflows

| workflow | 用途 |
|---|---|
| [default](truss.project/workflows/default.json) | project-check 契约校验 |

## 决策索引

<!-- BEGIN RECORDS:ROADMAP-DECISIONS -->
| devnoteId | date | title | status | roundId | crIds | milestones |
|---|---|---|---|---|---|---|
<!-- END RECORDS:ROADMAP-DECISIONS -->

## 轮次表

<!-- BEGIN RECORDS:ROADMAP-ROUNDS -->
| roundId | date | resultStatus | crIds | devnoteIds | runId/evidence | roadmapChanges |
|---|---|---|---|---|---|---|
<!-- END RECORDS:ROADMAP-ROUNDS -->

## CR / 验收

CR 轮次以 .codereview/<roundId>/round.json 为唯一事实源；README/RESULT/acceptance 为视图；验收通过后由 index-build 重建轮次表。

## 变更记录

| 日期 | 变更 |
|---|---|
| {{date}} | truss new project 创建标准记录骨架 |
`)

var devnoteReadmeTemplate = fence(`# devnote — {{name}}

记录影响架构、数据模型或兼容性的决策：只写理由、取舍与后果。

## 索引（按时间）

<!-- BEGIN RECORDS:DEVNOTE-INDEX -->
| devnoteId | date | title | status | roundId | crIds | milestones |
|---|---|---|---|---|---|---|
<!-- END RECORDS:DEVNOTE-INDEX -->

## 什么时候不写这里

- CR findings / 修复清单写 .codereview/<roundId>/round.json 与 RESULT.md；
- 纯 bug fix、文档同步、测试补充写提交说明或 ROADMAP 变更记录。
`)

var devnoteTemplate = fence(`# 0000 决策标题

[[F]]truss-meta
{
  "schema": "truss.devnote/v1",
  "id": "0000",
  "title": "决策标题",
  "date": "YYYY-MM-DD",
  "status": "draft",
  "milestones": ["M0"],
  "roundId": "",
  "crIds": [],
  "supersedes": [],
  "supersededBy": []
}
[[F]]

## 背景

要解决什么问题，约束是什么。

## 备选方案

A / B / C，各自的优劣。

## 决策

选了什么，以及为什么。

## 后果

需要接受什么代价；什么情况下重新考虑。
`)

var codeReviewReadmeTemplate = fence(`# Code Review — {{name}}

轮次与结果状态从 .codereview/<roundId>/round.json 重建索引；README/RESULT/acceptance 只作人类可读视图。

## 轮次索引

<!-- BEGIN RECORDS:ROUND-INDEX -->
| roundId | date | resultStatus | crIds | devnoteIds | runId/evidence | roadmapChanges |
|---|---|---|---|---|---|---|
<!-- END RECORDS:ROUND-INDEX -->
`)

var crTemplateReadme = fence(`# CR round README

- round: <roundId>
- date: YYYY-MM-DD
- baseCommit: <base>
- headCommit: <head>
- notesFile: README.md

## 评审范围与发现

说明评审范围、方法，并列出 round.json findings 的说明。
`)

var crTemplateResult = `# CR RESULT

- round: <roundId>

## 逐项 disposition

每条 finding 的 disposition / evidence 必须与 round.json 一致。

## 验证

- go test ./...
`

var crTemplateAcceptance = `# 验收

- round: <roundId>
- acceptedByRole:
- outcome:
- evidence:
- date:
`

const RoundJSONTemplate = `{
  "schema": "truss.cr-round/v1",
  "roundId": "YYYY-MM-DD-01",
  "date": "YYYY-MM-DD",
  "baseCommit": "",
  "headCommit": "",
  "status": "open",
  "reviewer": "",
  "verifier": "",
  "notesFile": "README.md",
  "findings": [],
  "acceptance": null
}
`

func RoadmapTemplate(name, date string) []byte {
	r := strings.NewReplacer("{{name}}", name, "{{date}}", date)
	return []byte(r.Replace(roadmapTemplate))
}

// GovernanceFiles returns the standard record skeleton for a new project.
func GovernanceFiles(name, date string) map[string][]byte {
	r := strings.NewReplacer("{{name}}", name, "{{date}}", date)
	return map[string][]byte{
		".devnote/README.md":                  []byte(r.Replace(devnoteReadmeTemplate)),
		".devnote/_TEMPLATE.md":               []byte(devnoteTemplate),
		".codereview/README.md":               []byte(r.Replace(codeReviewReadmeTemplate)),
		".codereview/_TEMPLATE/README.md":     []byte(crTemplateReadme),
		".codereview/_TEMPLATE/RESULT.md":     []byte(crTemplateResult),
		".codereview/_TEMPLATE/acceptance.md": []byte(crTemplateAcceptance),
		".codereview/_TEMPLATE/round.json":    []byte(RoundJSONTemplate),
	}
}

const (
	DevnoteIndexStart     = "<!-- BEGIN RECORDS:DEVNOTE-INDEX -->"
	DevnoteIndexEnd       = "<!-- END RECORDS:DEVNOTE-INDEX -->"
	RoadmapDecisionsStart = "<!-- BEGIN RECORDS:ROADMAP-DECISIONS -->"
	RoadmapDecisionsEnd   = "<!-- END RECORDS:ROADMAP-DECISIONS -->"
	RoadmapRoundsStart    = "<!-- BEGIN RECORDS:ROADMAP-ROUNDS -->"
	RoadmapRoundsEnd      = "<!-- END RECORDS:ROADMAP-ROUNDS -->"
	RoundIndexStart       = "<!-- BEGIN RECORDS:ROUND-INDEX -->"
	RoundIndexEnd         = "<!-- END RECORDS:ROUND-INDEX -->"
)
