#!/usr/bin/env python3
"""Prepare the generated MkDocs pages for the Truss documentation site.

The public site is built from files that are *tracked by git* only:

* ``ROADMAP.md``
* ``.codereview/`` (all review, result and acceptance documents)
* ``.devnote/`` (all development notes)
* ``docs/`` (specifications, architecture, SDK references and the graph asset)

The original documents are NOT copied into ``.site-src/``.  This script only
writes the generated landing pages, archive metadata and ``.pages`` navigation;
the MkDocs hook in ``truss-plugins/timeooout-site-workflow/site_sources.py`` then adds the
tracked originals as virtual pages while the site is rendered.

Runtime/local directories such as ``.debug/``, ``runs/`` and ``.truss/`` are
never read, copied, or linked as site pages. Source-code references in the
archives are rewritten to their GitHub blob URLs so the historical documents
stay useful without exposing runtime artifacts.

Run from the repository root (with the docs requirements installed)::

    python truss-plugins/timeooout-site-workflow/build_site.py
    mkdocs build --strict

The generated ``.site-src/`` directory is disposable and ignored by git.
"""

from __future__ import annotations

import argparse
import datetime as dt
import html
import json
import os
import posixpath
import re
import shutil
import subprocess
import sys
from collections import Counter
from pathlib import Path
from urllib.parse import quote, unquote

try:
    import yaml
except ModuleNotFoundError:  # pragma: no cover - docs environment always has PyYAML
    yaml = None

def _repository_root() -> Path:
    """Locate the repository from the source tree, installed plugin or explicit override."""
    starts = []
    override = os.environ.get("TRUSS_SITE_ROOT", "").strip()
    if override:
        starts.append(Path(override).resolve())
    starts.extend((Path(__file__).resolve().parent, Path.cwd().resolve()))
    for start in starts:
        for candidate in (start, *start.parents):
            if (
                (candidate / "truss.project").is_dir()
                and (candidate / "mkdocs.yml").is_file()
            ):
                return candidate
    raise RuntimeError("cannot locate the Truss repository root for the documentation site")


ROOT = _repository_root()
DEFAULT_OUT = ROOT / ".site-src"
REPO_URL = "https://github.com/TimeOoout/Truss"
REPO_BLOB = REPO_URL + "/blob/"
REPO_TREE = REPO_URL + "/tree/"

ROADMAP = "ROADMAP.md"
PUBLISHED_PREFIXES = (".codereview/", ".devnote/", "docs/")

# Four milestones from the current stage, featured on the home page. Their
# statuses are read from the milestone tables in ROADMAP.md; the short titles
# and one-line Chinese descriptions are presentation copy.
FEATURED_STAGE_ITEMS = [
    (
        "v2-15",
        "插件 Web UI",
        "插件自带页面接入单端口沙箱，以 ticket 换 cookie，并记录调用。",
    ),
    (
        "v2-16",
        "round 锁与惰性 access",
        "round 锁迁入 dataDir；只读与纯问答无需 round，write/read access 分离。",
    ),
    (
        "v2-17",
        "只读工作台",
        "内嵌式管理控制台：登录会话、中英文切换与只读排障视图。",
    ),
    (
        "v2-18",
        "工作台受控控制台",
        "审批、停止 run、插件 / Hooks / Goals 与 SSE 快照。",
    ),
]

# Curated Chinese presentation overrides for archive cards. New reviews without
# an entry derive their title, summary and version from their README (the first
# heading, 结论 line and 评审/评审时版本 field) so adding a round needs no map edit.
REVIEW_PRESENTATION = {
    "2026-12-11": {
        "title": "第 1 轮：契约与 API",
        "summary": "端到端评审 manifest、graph、gate、repair 与 runtime 契约。",
        "version": "5fb673d",
    },
    "2026-12-13": {
        "title": "第 2 轮：构建与信任",
        "summary": "评审构建来源、安装边界、能力网关与调度链路。",
        "version": "v1.0.9-beta.1",
    },
    "2026-12-13-02": {
        "title": "第 3 轮：安装与 HTTP 鉴权",
        "summary": "复核第 2 轮修复，并评审能力文件边界与 Gate observed 语义。",
        "version": "v1.0.9-beta.2",
    },
    "2026-12-13-03": {
        "title": "第 4 轮：运行期安装与令牌",
        "summary": "评审运行期安装、令牌处理与遗留边界。",
        "version": "v1.0.9-beta.4",
    },
    "2026-12-13-04": {
        "title": "第 5 轮：安装命令与构建",
        "summary": "评审 exec 命令、工具链、repair 实验与台账准确性。",
        "version": "v1.0.9-beta.5",
    },
    "2026-12-18": {
        "title": "第 6 轮：运行时与契约",
        "summary": "v2 首轮评审：运行时契约、工作区、工作流、plugin.call、MCP 与 planner。",
        "version": "v2.0.3-beta.1",
    },
    "2026-12-18-02": {
        "title": "第 7 轮：运行时与工作流",
        "summary": "评审 planner 集成、运行时、模板与工作流变更。",
        "version": "v2.1.1-beta.1",
    },
    "2026-12-19-01": {
        "title": "第 8 轮：检查点协议",
        "summary": "评审多会话协议与 Python 开发工作流。",
        "version": "v2.2.1-beta.1",
    },
    "2026-12-19-02": {
        "title": "第 9 轮：评审发现",
        "summary": "归档评审发现并跟踪对应修复。",
        "version": "v2.3.0-beta.1",
    },
    "2026-12-19-03": {
        "title": "第 10 轮：复评跟进",
        "summary": "复核第 9 轮修复，并评审新的 WASI 文件句柄实现。",
        "version": "v2.3.0-beta.2",
    },
    "2026-12-20": {
        "title": "第 11 轮：多工作流与页面流",
        "summary": "评审多 workflow、runs 命名空间、truss-plugins 改名、page 流与 site-workflow，以及 M11 Python 收尾。",
        "version": "v2.4.0-beta.1",
    },
    "2026-12-20-02": {
        "title": "第 12 轮：v2.4.0 独立复验",
        "summary": "复验 v2.4.0 第一轮修复并评审增量改动。",
        "version": "v2.4.0-beta.1",
    },
    "2026-12-21-01": {
        "title": "第 13 轮：M31–M35 功能面评审",
        "summary": "评审项目起步、权限审批、REPL、多项目共享宿主与项目级 runtime。",
        "version": "v2.5.6-beta.1",
    },
    "2026-12-21-02": {
        "title": "第 14 轮：v2.5.6-beta 独立复验",
        "summary": "复验第十三轮修复并增量评审（TRAE）。",
        "version": "v2.5.6-beta",
    },
    "2026-12-22-01": {
        "title": "第 15 轮：Goal 循环独立 CR",
        "summary": "独立评审 0084 Goal 循环切片 1–3 的状态机、Host 治理与验收。",
        "version": "v2.5.7-alpha",
    },
    "2026-12-22-02": {
        "title": "RoundJournal 独立验收与复验",
        "summary": "0088 RoundJournal 验收与复验记录（CR-334～CR-354 原文补录）。",
        "version": "v2.5.7-alpha → v2.5.8-alpha",
    },
    "2026-12-23": {
        "title": "第 16 轮：0092 接线与行为回归",
        "summary": "0092 拆分后的接线与行为回归专项评审（CR-355～CR-360）。",
        "version": "v2.5.8-alpha",
    },
    "2026-12-23-02": {
        "title": "第 17 轮：全仓独立 CR",
        "summary": "全仓独立评审（CR-361～CR-370），覆盖运行时、SDK 与插件。",
        "version": "v2.5.9-alpha",
    },
    "2026-12-24": {
        "title": "第 18 轮：全仓独立 CR",
        "summary": "全仓独立评审（CR-371～CR-374），覆盖工作台会话、鉴权与异步启动。",
        "version": "v2.7.0-alpha",
    },
}

# Presentation metadata for the project's docs/ folder. Every tracked Markdown
# file in docs/ is published; a new file not listed here still gets included
# automatically with its H1 and first paragraph.
DOCS_PRESENTATION = {
    "architecture.md": {
        "title": "架构总览",
        "summary": "系统由什么组成、每个包负责什么、状态存在哪，以及一次操作如何流转。",
        "category": "架构",
    },
    "twc-schemas.md": {
        "title": "TWC 规格",
        "summary": "项目、工作区与工作流的 twc/v1 契约、目录结构与 P-*/W-* 诊断规则。",
        "category": "契约",
    },
    "manifest.md": {
        "title": "Manifest 规格",
        "summary": "插件清单的完整字段、校验规则、能力鉴权模型与修复代价模型。",
        "category": "契约",
    },
    "sdk-capabilities.md": {
        "title": "SDK 能力清单",
        "summary": "Go SDK（exec / wasm）与 Python SDK 的能力矩阵、运行时限制和安全边界。",
        "category": "SDK",
    },
    "project-templates.md": {
        "title": "项目工作流模板",
        "summary": "truss project init 的模板契约、来源优先级、内置模板与失败边界。",
        "category": "工作流",
    },
    "repair-eval.md": {
        "title": "Repair 评估",
        "summary": "修复算法相对穷举最优解的实验设置、结果、失败模式与局限。",
        "category": "研究",
    },
    "positioning.md": {
        "title": "项目定位",
        "summary": "AI 写代码与维护大项目的落差，以及 Truss 的回答、边界与版本。",
        "category": "背景",
    },
    "notes.md": {
        "title": "随笔：未规划的想法",
        "summary": "临时想法池：未排期、未承诺；成熟后才升级为 ROADMAP 里的里程碑。",
        "category": "参考",
    },
    "demo.md": {
        "title": "演示动线",
        "summary": "从结构校验、图修复、能力越权到安装、调用与卸载的完整演示脚本。",
        "category": "上手",
    },
    "rc-checklist.md": {
        "title": "跨机验证清单",
        "summary": "在干净的 Windows x64 上验证发布包的页面、校验、安装与卸载流程。",
        "category": "验证",
    },
    "licenses.md": {
        "title": "许可证与依赖",
        "summary": "项目许可证、第三方依赖、外部工具链来源与资产使用规则。",
        "category": "参考",
    },
    "refs.md": {
        "title": "外部引用与数据来源",
        "summary": "外部研究、数据来源，以及它们各自支撑的结论。",
        "category": "参考",
    },
}

DOCS_ASSET_PRESENTATION = {
    "graph.svg": {
        "title": "调度器分层图示",
        "summary": "Kahn 分层与缺陷图：健康依赖图和环检测示意。",
        "category": "图示",
    },
}

STATUS_LABELS = {
    "complete": "已完成",
    "progress": "进行中",
    "planned": "未开始",
    "dropped": "已放弃",
    "other": "其他",
}

LINK_RE = re.compile(r"(!?)\[([^\]\n]*)\]\(([^)\n]+)\)")
INLINE_CODE_RE = re.compile(r"(`+)([^`\n]|[^`\n].*?[^`\n])\1")
FENCE_RE = re.compile(r"^[ \t]{0,3}(`{3,}|~{3,})")
MISSING_LINK_TITLE = "未随文档站发布"


class SiteBuildError(RuntimeError):
    """A fatal site-generation input problem."""


# ---------------------------------------------------------------------------
# Git inputs
# ---------------------------------------------------------------------------


def git_output(*args: str) -> str:
    completed = subprocess.run(
        ["git", "-c", "core.quotepath=false", *args],
        cwd=str(ROOT),
        check=True,
        stdout=subprocess.PIPE,
    )
    return completed.stdout.decode("utf-8")


def tracked_files() -> set[str]:
    raw = git_output("ls-files", "-z")
    return {item for item in raw.split("\0") if item}


def head_revision() -> str:
    return (os.environ.get("GITHUB_SHA") or git_output("rev-parse", "HEAD")).strip()


def is_docs_asset(source: str) -> bool:
    """Return whether a non-Markdown docs/ file is a public web asset.

    ``docs/embed.go`` is Go source for the binary's embedded documentation
    (it uses ``//go:embed *.md``); copying it into ``site/docs`` would make
    ``go test ./...`` compile the generated tree and fail.
    """
    return (
        source.startswith("docs/")
        and not source.endswith(".md")
        and not source.endswith(".go")
    )


def published_sources(tracked: set[str]) -> list[str]:
    selected = []
    for name in tracked:
        if name != ROADMAP and not name.startswith(PUBLISHED_PREFIXES):
            continue
        if name.startswith("docs/") and not name.endswith(".md") and not is_docs_asset(name):
            continue
        selected.append(name)
    return sorted(selected)


def generated_path(source: str) -> str:
    """Map a tracked repository path to its public page path."""
    if source == ROADMAP:
        return "roadmap.md"
    if source.startswith(".codereview/"):
        rest = source[len(".codereview/") :]
        return "codereview/guide.md" if rest == "README.md" else "codereview/" + rest
    if source.startswith(".devnote/"):
        rest = source[len(".devnote/") :]
        return "devnotes/guide.md" if rest == "README.md" else "devnotes/" + rest
    if source.startswith("docs/"):
        return source
    raise SiteBuildError(f"not a published source: {source}")


def public_url(generated: str) -> str:
    """Directory-style URL path (relative to the site root) for a docs page."""
    if generated in ("index.md", "README.md"):
        return ""
    if generated.endswith("/index.md") or generated.endswith("/README.md"):
        return generated.rsplit("/", 1)[0] + "/"
    if generated.endswith(".md"):
        return generated[:-3] + "/"
    return generated


def source_url(generated: str) -> str:
    return public_url(generated)


# ---------------------------------------------------------------------------
# Metadata extraction
# ---------------------------------------------------------------------------


def plain_text(value: str) -> str:
    """Strip the small amount of inline Markdown used in headings/labels."""
    value = re.sub(r"!\[([^\]]*)\]\([^)]*\)", r"\1", value)
    value = re.sub(r"\[([^\]]+)\]\([^)]*\)", r"\1", value)
    value = re.sub(r"<[^>]+>", "", value)
    value = value.replace("`", "")
    value = re.sub(r"\*\*([^*]+)\*\*", r"\1", value)
    value = re.sub(r"__([^_]+)__", r"\1", value)
    value = re.sub(r"(?<!\w)[*_]([^*_]+)[*_](?!\w)", r"\1", value)
    value = value.replace("\\", "")
    return re.sub(r"\s+", " ", value).strip()


def first_heading(raw: str) -> str:
    for line in raw.splitlines():
        if line.startswith("# "):
            return line[2:].strip()
    return ""


def first_paragraph(raw: str) -> str:
    """Find a short, readable excerpt (first prose paragraph or list item)."""
    lines = raw.splitlines()
    i = 1 if lines and lines[0].startswith("# ") else 0
    in_fence = False
    fence = ""
    while i < len(lines):
        line = lines[i]
        stripped = line.strip()
        if stripped.startswith(("```", "~~~")):
            marker = stripped[:3]
            if not in_fence:
                in_fence, fence = True, marker
            elif marker == fence:
                in_fence = False
            i += 1
            continue
        if in_fence or not stripped:
            i += 1
            continue
        if stripped in ("---", "***", "___"):
            i += 1
            continue
        if stripped.startswith("#"):
            i += 1
            continue
        if stripped.startswith("|"):
            i += 1
            continue
        if stripped.startswith("<!--"):
            i += 1
            continue
        # The metadata block at the top of a devnote uses bullets/blockquotes.
        meta = re.match(
            r"^(?:>\s*)?(?:[-*]\s+)?(?:\*\*)?"
            r"(?:日期|状态|里程碑|对应里程碑|前置|背景|决策|参考)\b",
            stripped,
        )
        if meta and ("：" in stripped or ":" in stripped):
            i += 1
            continue
        if stripped.startswith(">"):
            # A notice or metadata blockquote is not a reliable summary.
            i += 1
            continue
        if stripped.startswith(("- ", "* ", "+ ")):
            candidate = plain_text(re.sub(r"^[-*+]\s+", "", stripped))
            if len(candidate) >= 16:
                return trim_summary(candidate)
            i += 1
            continue
        para = [stripped]
        i += 1
        while i < len(lines):
            nxt = lines[i].strip()
            if not nxt or nxt.startswith(("#", "```", "~~~", "|", ">", "- ", "* ", "+ ")):
                break
            para.append(nxt)
            i += 1
        candidate = plain_text(" ".join(para))
        if candidate:
            return trim_summary(candidate)
    return ""


def trim_summary(text: str, limit: int = 148) -> str:
    text = re.sub(r"\s+", " ", text).strip()
    if len(text) <= limit:
        return text
    cut = text[:limit]
    ends = [cut.rfind(ch) for ch in ("。", "！", "？", ". ", "；")]
    best = max(ends)
    if best >= 48:
        cut = cut[: best + 1]
    else:
        cut = cut.rstrip(" ,;:，；：") + "…"
    return cut


def devnote_metadata(raw: str, source: str) -> dict:
    name = posixpath.basename(source)
    ref_match = re.match(r"^(\d{4})", name)
    ref = ref_match.group(1) if ref_match else ""
    heading = plain_text(first_heading(raw))
    if ref:
        heading = re.sub(r"^\d{4}\s*[·:：.\-]?\s*", "", heading)
    title = heading or name[:-3]

    head = "\n".join(raw.splitlines()[:36])
    dm = re.search(r"日期\s*[：:]\s*(\d{4}-\d{2}-\d{2})", head)
    date = dm.group(1) if dm else ""
    sm = re.search(r"状态\s*[：:]\s*([^·\n|]+)", head)
    status = ""
    if sm:
        status = plain_text(sm.group(1)).strip(" 。；;，,")
    return {
        "ref": ref,
        "title": title,
        "summary": first_paragraph(raw) or plain_text(status) or "Development note.",
        "date": date,
        "status": status,
    }


def parse_devnote_index(raw: str) -> dict[str, dict]:
    """Parse the curated index table in ``.devnote/README.md`` keyed by ref.

    The README is the hand-maintained index for the devnote directory. Its
    title, date, status and milestone columns are authoritative for the
    archive listing; individual notes remain the source for page content and
    the detailed implementation status (``status_detail``).
    """
    rows: dict[str, dict] = {}
    for line in raw.splitlines():
        if not line.startswith("|"):
            continue
        cells = [cell.strip() for cell in line.strip().strip("|").split("|")]
        if len(cells) != 5:
            continue
        link = re.search(r"\[(\d{4})\]\(([^)]+)\)", cells[1])
        if not link:
            continue
        rows[link.group(1)] = {
            "file": link.group(2),
            "date": plain_text(cells[0]),
            "title": plain_text(cells[2]),
            "status": plain_text(cells[3]),
            "milestone": plain_text(cells[4]),
        }
    return rows


def parse_roadmap() -> dict:
    raw = (ROOT / ROADMAP).read_text(encoding="utf-8")
    version_match = re.search(
        r"^-\s*当前版本[：:]\s*\*\*(v[^*\s]+)\*\*", raw, re.MULTILINE
    )
    if not version_match:
        raise SiteBuildError("ROADMAP.md: cannot find '- 当前版本：**v…**'")
    date_match = re.search(
        r"^-\s*最后核对[：:]\s*(\d{4}-\d{2}-\d{2})", raw, re.MULTILINE
    )
    if not date_match:
        raise SiteBuildError("ROADMAP.md: cannot find '- 最后核对：YYYY-MM-DD'")
    as_of = date_match.group(1)
    day = dt.date.fromisoformat(as_of)

    statuses: dict[str, str] = {}
    in_milestones = False
    for line in raw.splitlines():
        if line.startswith("## "):
            in_milestones = line.strip() == "## 里程碑"
            continue
        if not in_milestones or not line.startswith("|"):
            continue
        cells = [cell.strip() for cell in line.strip().strip("|").split("|")]
        if len(cells) < 3:
            continue
        milestone_id = plain_text(cells[0]).strip()
        if re.fullmatch(r"v\d+(?:\.\d+)?-\d{2}", milestone_id):
            statuses[milestone_id] = plain_text(cells[2]).strip()

    phase_match = re.search(r"^-\s*阶段[：:]\s*(.+)$", raw, re.MULTILINE)
    phase_label = plain_text(phase_match.group(1)).strip() if phase_match else ""
    milestones = []
    for milestone_id, title, summary in FEATURED_STAGE_ITEMS:
        status_text = statuses.get(milestone_id)
        if status_text is None:
            raise SiteBuildError(
                f"ROADMAP.md: featured milestone {milestone_id} is missing from the milestone table"
            )
        state = next(
            (key for key, label in STATUS_LABELS.items() if label == status_text),
            "other",
        )
        milestones.append(
            {
                "id": milestone_id,
                "status": status_text,
                "state": state,
                "title": title,
                "summary": summary,
            }
        )
    return {
        "version": version_match.group(1),
        "as_of": as_of,
        "as_of_display": f"{day.year}年{day.month}月{day.day}日",
        "phase_label": phase_label,
        "milestones": milestones,
    }


def natural_key(value: str):
    return [int(part) if part.isdigit() else part.lower() for part in re.split(r"(\d+)", value)]


# ---------------------------------------------------------------------------
# Markdown link rewriting
# ---------------------------------------------------------------------------


def rewrite_markdown(
    raw: str,
    source: str,
    generated: str,
    mapping: dict[str, str],
    tracked: set[str],
    revision: str,
) -> tuple[str, Counter]:
    """Rewrite relative links so every public and source link still works."""
    stats: Counter = Counter()
    out: list[str] = []
    lines = raw.splitlines(keepends=True)
    fence_char = ""
    fence_len = 0

    for line in lines:
        if fence_char:
            out.append(line)
            stripped = line.lstrip(" \t")
            if stripped.startswith(fence_char * fence_len) and not stripped[
                fence_len:
            ].strip(" \t\r\n"):
                fence_char = ""
            continue
        opening = FENCE_RE.match(line)
        if opening:
            marker = opening.group(1)
            fence_char, fence_len = marker[0], len(marker)
            out.append(line)
            continue

        code_spans = [(m.start(), m.end()) for m in INLINE_CODE_RE.finditer(line)]

        def replace(match: re.Match) -> str:
            # Skip link-like text that is itself inside an inline code span,
            # but still rewrite links whose *label* contains `code` (a common
            # form in these reviews: [install.go `authorized`](...)).
            if any(start <= match.start() < end for start, end in code_spans):
                return match.group(0)
            image, label, raw_destination = match.groups()
            destination = raw_destination.strip()
            if destination.startswith("<") and destination.endswith(">"):
                destination = destination[1:-1]
            # No titles or spaces are used by the archive, but keep them intact
            # if a future document adds one ("path.md 'title'").
            dest_parts = destination.split(None, 1)
            path_part = dest_parts[0]
            title_suffix = destination[len(path_part) :]
            if (
                not path_part
                or path_part.startswith(("#", "/"))
                or re.match(r"^[a-zA-Z][a-zA-Z0-9+.-]*:", path_part)
            ):
                stats["unchanged"] += 1
                return match.group(0)

            path, hash_mark, fragment = path_part.partition("#")
            decoded = unquote(path)
            joined = posixpath.normpath(posixpath.join(posixpath.dirname(source), decoded))

            if joined.startswith("../") or joined == ".." or joined.startswith("/"):
                stats["outside"] += 1
                return match.group(0)

            if joined in mapping:
                new_path = posixpath.relpath(
                    mapping[joined], start=posixpath.dirname(generated) or "."
                )
                # GitHub-style line anchors (#L12, #L12-L18) have no target
                # in a rendered MkDocs page. Keep the reader on the local
                # page instead of producing a dead fragment.
                local_fragment = fragment
                if hash_mark and re.fullmatch(r"L\d+(?:-L\d+)?", fragment):
                    local_fragment = ""
                    stats["local_line_anchor_dropped"] += 1
                new_dest = quote(new_path, safe="/-._~") + (
                    "#" + local_fragment if hash_mark and local_fragment else ""
                )
                stats["local"] += 1
                return f"{image}[{label}]({new_dest}{title_suffix})"

            # The docs/ directory now has a generated landing page. Links that
            # pointed at the directory itself should stay on the site too.
            if joined == "docs":
                new_path = posixpath.relpath(
                    "docs/index.md", start=posixpath.dirname(generated) or "."
                )
                new_dest = quote(new_path, safe="/-._~") + (
                    "#" + fragment if hash_mark else ""
                )
                stats["local"] += 1
                return f"{image}[{label}]({new_dest}{title_suffix})"

            if joined in tracked:
                if title_suffix.strip():
                    # A Markdown link title is not valid on a raw URL in this
                    # form; the archives have none, so keep the path only.
                    stats["github_title_dropped"] += 1
                target = REPO_BLOB + revision + "/" + quote(joined, safe="/") + (
                    "#" + fragment if hash_mark else ""
                )
                stats["github"] += 1
                return f"{image}[{label}]({target})"

            # A tracked directory (e.g. docs/) is still a useful source link.
            prefix = joined.rstrip("/") + "/"
            if any(item.startswith(prefix) for item in tracked):
                target = REPO_TREE + revision + "/" + quote(joined.rstrip("/"), safe="/") + (
                    "#" + fragment if hash_mark else ""
                )
                stats["github_tree"] += 1
                return f"{image}[{label}]({target})"

            # Paths that are intentionally not published (.debug/, .doc/,
            # runtime-only files or files removed from history) must not turn
            # into dead links or redirect readers away from the archive.
            if image:
                stats["missing_image"] += 1
                return html.escape(label, quote=False)
            if label:
                stats["unpublished"] += 1
                return (
                    f'<span class="truss-unpublished" title="{MISSING_LINK_TITLE}">'
                    f"{label}</span>"
                )
            stats["missing_empty"] += 1
            return match.group(0)

        rewritten = LINK_RE.sub(replace, line)
        out.append(rewritten)

    return "".join(out), stats


# ---------------------------------------------------------------------------
# Front matter and .pages helpers
# ---------------------------------------------------------------------------


def front_matter(metadata: dict) -> str:
    if yaml is not None:
        dumped = yaml.safe_dump(
            metadata, allow_unicode=True, sort_keys=False, width=4096
        )
    else:  # JSON is valid YAML; fallback for stripped-down local environments.
        dumped = json.dumps(metadata, ensure_ascii=False, indent=2) + "\n"
    return "---\n" + dumped + "---\n\n"


def emit_front_matter(out: Path, path: str, metadata: dict, body: str = "") -> None:
    target = out / path
    target.parent.mkdir(parents=True, exist_ok=True)
    target.write_bytes((front_matter(metadata) + body).encode("utf-8"))


def emit_pages(out: Path, directory: str, data: dict) -> None:
    target = out / directory / ".pages" if directory else out / ".pages"
    target.parent.mkdir(parents=True, exist_ok=True)
    if yaml is None:
        raise SiteBuildError("PyYAML is required to write .pages files")
    target.write_bytes(
        yaml.safe_dump(data, allow_unicode=True, sort_keys=False, width=4096).encode(
            "utf-8"
        )
    )


# ---------------------------------------------------------------------------
# Archive metadata
# ---------------------------------------------------------------------------


_CN_DIGITS = {
    "零": 0, "一": 1, "二": 2, "三": 3, "四": 4, "五": 5,
    "六": 6, "七": 7, "八": 8, "九": 9,
}


def _round_number(token: str) -> int | None:
    digits = token.strip()
    if digits.isdigit():
        return int(digits)
    if "十" in digits:
        left, right = digits.split("十", 1)
        if (left and left not in _CN_DIGITS) or (right and right not in _CN_DIGITS):
            return None
        return (10 * _CN_DIGITS[left] if left else 10) + (_CN_DIGITS[right] if right else 0)
    if len(digits) == 1 and digits in _CN_DIGITS:
        return _CN_DIGITS[digits]
    return None


def _review_title_from_readme(raw: str, ref: str) -> str:
    heading = plain_text(first_heading(raw))
    heading = re.sub(
        r"^Truss Code Review\s*[·-]\s*" + re.escape(ref) + r"\s*", "", heading
    ).strip()
    if heading.startswith(("（", "(")) and heading.endswith(("）", ")")):
        heading = heading[1:-1].strip()
    match = re.match(
        r"^第\s*([0-9零一二三四五六七八九十]+)\s*轮\s*[：:]\s*(.+)$", heading
    )
    if match:
        number = _round_number(match.group(1))
        if number is not None:
            rest = re.sub(
                r"\s*[（(][^（）()]*CR-\d+[^（）()]*[）)]\s*$", "", match.group(2)
            ).strip()
            return f"第 {number} 轮：{rest}"
    return heading or f"代码评审 {ref}"


def _review_version_from_readme(raw: str) -> str:
    match = re.search(
        r"评审(?:时)?版本[^\n：:]{0,16}[：:][^\n`]*`([^`]+)`", raw
    )
    if match:
        return match.group(1).strip()
    match = re.search(
        r"(?m)^\s*(?:[-*+]\s+)?(?:\*\*)?基线(?:\*\*)?\s*[：:][^\n]*?`(v[^`]+)`",
        raw,
    )
    return match.group(1).strip() if match else "—"


def _review_summary_from_readme(raw: str, title: str) -> str:
    candidate = ""
    match = re.search(
        r"(?m)^\s*(?:[-*+]\s+)?(?:\*\*)?结论(?:\*\*)?\s*[：:]\s*(.+?)\s*$", raw
    )
    if match:
        candidate = plain_text(match.group(1))
    if not candidate:
        block = re.search(
            r"(?ms)^#{2,4}\s*结论(?:摘要)?\s*\n+(.+?)(?=^#{1,4}\s|\Z)", raw
        )
        if block:
            for paragraph in re.split(r"\n\s*\n", block.group(1)):
                candidate = plain_text(paragraph)
                if candidate:
                    break
    if not candidate:
        candidate = plain_text(first_paragraph(raw))
    if not candidate:
        candidate = f"{title}的评审记录与验收归档。"
    lead, separator, _tail = candidate.partition("：")
    if separator and 12 <= len(lead) <= 64 and len(candidate) > 100:
        candidate = lead
    return trim_summary(candidate)


def collect_archive_data(
    tracked: set[str], mapping: dict[str, str]
) -> tuple[list[dict], list[dict]]:
    """Return (devnotes_desc, reviews_desc) with URLs local to the site."""
    devnote_index: dict[str, dict] = {}
    devnote_readme = ".devnote/README.md"
    if devnote_readme in tracked:
        devnote_index = parse_devnote_index(
            (ROOT / devnote_readme).read_text(encoding="utf-8")
        )

    devnotes: list[dict] = []
    for source in sorted(tracked):
        if not source.startswith(".devnote/"):
            continue
        name = posixpath.basename(source)
        if not re.match(r"^\d{4}-.*\.md$", name):
            continue
        raw = (ROOT / source).read_text(encoding="utf-8")
        item = devnote_metadata(raw, source)
        item["status_detail"] = item["status"]
        indexed = devnote_index.get(item["ref"])
        if indexed is not None:
            if indexed["title"]:
                item["title"] = indexed["title"]
            if indexed["date"]:
                item["date"] = indexed["date"]
            if indexed["status"]:
                item["status"] = indexed["status"]
            item["milestone"] = (
                "" if indexed["milestone"] in ("", "—", "-") else indexed["milestone"]
            )
        else:
            item["milestone"] = ""
        item["url"] = public_url(mapping[source])
        devnotes.append(item)
    # Newest date first; ref breaks ties. This mirrors the README table in
    # reverse chronological order (the README lists 0020 before 0019 because
    # their dates differ, so sorting by ref alone would be wrong).
    devnotes.sort(key=lambda item: (item["date"], item["ref"]), reverse=True)

    reviews: list[dict] = []
    review_dirs = sorted(
        {
            source.split("/")[1]
            for source in tracked
            if source.startswith(".codereview/") and len(source.split("/")) >= 3
        },
        reverse=True,
    )
    for ref in review_dirs:
        readme = f".codereview/{ref}/README.md"
        if readme not in tracked:
            continue
        raw = (ROOT / readme).read_text(encoding="utf-8")
        info = REVIEW_PRESENTATION.get(ref)
        if info is None:
            title = _review_title_from_readme(raw, ref)
            info = {
                "title": title,
                "summary": _review_summary_from_readme(raw, title),
                "version": _review_version_from_readme(raw),
            }
        files = sorted(
            source[len(f".codereview/{ref}/") :]
            for source in tracked
            if source.startswith(f".codereview/{ref}/")
        )
        reviews.append(
            {
                "ref": ref,
                "title": info["title"],
                "summary": info["summary"],
                "version": info["version"],
                "url": public_url(mapping[readme]),
                "files": len(files),
                "results": sum(1 for f in files if f.startswith("RESULT")),
                "acceptances": sum(
                    1 for f in files if "acceptance" in f.lower()
                ),
            }
        )
    reviews.sort(key=lambda item: item["ref"], reverse=True)
    return devnotes, reviews


def _html_document_title(content: str, fallback: str) -> str:
    match = re.search(r"<title\b[^>]*>(.*?)</title\s*>", content, re.I | re.S)
    if not match:
        return fallback
    title = re.sub(r"\s+", " ", html.unescape(re.sub(r"<[^>]+>", " ", match.group(1)))).strip()
    return title or fallback


def rewrite_static_html_document(content: str, generated: str, site_url: str) -> str:
    """Give a raw HTML document in docs/ the site SEO contract and local fonts.

    The workbench prototypes are exported static HTML, kept verbatim in the
    repository.  The site copy adds the same sharing metadata as rendered
    MkDocs pages and drops their remote Google Fonts links; the CSS font
    fallback chains continue to work with locally installed/system fonts.
    """
    site = (site_url or "").rstrip("/")
    title = html.escape(_html_document_title(content, generated.rsplit("/", 1)[-1]), quote=True)
    description = html.escape(
        f"Truss Workbench 工作台静态设计原型：{html.unescape(title)}。", quote=True
    )
    absolute = lambda path: f"{site}/{path.lstrip('/')}" if site else f"/{path.lstrip('/')}"
    head = re.search(r"<head\b[^>]*>", content, re.I)
    if head and not re.search(r'<meta\b[^>]*\bname=["\']description["\']', content, re.I):
        meta = "\n".join(
            [
                '  <!-- Truss docs: standard sharing metadata for a static HTML document. -->',
                f'  <meta name="description" content="{description}">',
                f'  <meta property="og:title" content="{title}">',
                f'  <meta property="og:description" content="{description}">',
                f'  <meta property="og:url" content="{html.escape(absolute(generated), quote=True)}">',
                f'  <meta property="og:image" content="{html.escape(absolute("assets/images/og-image.png"), quote=True)}">',
                '  <meta name="twitter:card" content="summary_large_image">',
                "",
            ]
        )
        content = content[: head.end()] + "\n" + meta + content[head.end() :]
    content = re.sub(
        r"[ \t]*<link\b[^>]*(?:fonts\.googleapis\.com|fonts\.gstatic\.com)[^>]*>[ \t]*\r?\n?",
        "",
        content,
        flags=re.I,
    )
    return content


def collect_docs_data(
    tracked: set[str], mapping: dict[str, str]
) -> tuple[list[dict], list[dict]]:
    """Return (docs_entries, docs_assets) with local site URLs."""
    entries: list[dict] = []
    for source in sorted(tracked):
        if not source.startswith("docs/") or not source.endswith(".md"):
            continue
        name = source[len("docs/") :]
        raw = (ROOT / source).read_text(encoding="utf-8")
        info = DOCS_PRESENTATION.get(name)
        if info is None:
            info = {
                "title": plain_text(first_heading(raw)) or name[:-3],
                "summary": first_paragraph(raw) or "项目文档。",
                "category": "文档",
            }
        entries.append(
            {
                "file": name,
                "title": info["title"],
                "summary": info["summary"],
                "category": info["category"],
                "url": public_url(mapping[source]),
            }
        )
    order = {name: index for index, name in enumerate(DOCS_PRESENTATION)}
    entries.sort(key=lambda item: (order.get(item["file"], len(order)), item["file"]))

    assets: list[dict] = []
    for source in sorted(tracked):
        if not is_docs_asset(source):
            continue
        name = source[len("docs/") :]
        info = DOCS_ASSET_PRESENTATION.get(name)
        if (
            info is None
            and name.startswith("workbench/prototypes/")
            and name.endswith(".html")
        ):
            raw = (ROOT / source).read_text(encoding="utf-8")
            title = _html_document_title(raw, name)
            title = re.sub(r"^Truss Workbench\s*/\s*", "", title)
            title = " · ".join(part.strip() for part in title.split("/"))
            info = {
                "title": title,
                "summary": "Truss Workbench 工作台静态设计原型（HTML 存档）。",
                "category": "工作台原型",
            }
        if info is None:
            info = {"title": name, "summary": "docs/ 目录中的资源文件。", "category": "资源"}
        assets.append(
            {
                "file": name,
                "title": info["title"],
                "summary": info["summary"],
                "category": info["category"],
                "kind": name.rsplit(".", 1)[-1].upper() if "." in name else "FILE",
                "url": public_url(mapping[source]),
            }
        )
    return entries, assets


# ---------------------------------------------------------------------------
# Generation
# ---------------------------------------------------------------------------


def build_site_source(out: Path, revision: str | None = None) -> dict:
    tracked = tracked_files()
    revision = revision or head_revision()
    sources = published_sources(tracked)
    missing = [source for source in sources if not (ROOT / source).is_file()]
    if missing:
        raise SiteBuildError("tracked documentation file is missing on disk: " + missing[0])
    mapping = {source: generated_path(source) for source in sources}
    if len(set(mapping.values())) != len(mapping):
        raise SiteBuildError("generated documentation paths collide")

    if out.exists():
        shutil.rmtree(out)
    out.mkdir(parents=True)

    home = parse_roadmap()
    devnotes, reviews = collect_archive_data(tracked, mapping)
    docs, doc_assets = collect_docs_data(tracked, mapping)
    home["devnote_count"] = len(devnotes)
    home["review_count"] = len(reviews)
    home["doc_count"] = len(docs)
    home["roadmap_url"] = public_url(mapping[ROADMAP])

    # Landing pages (front matter carries data to the custom Jinja templates).
    emit_front_matter(
        out,
        "index.md",
        {
            "title": "首页",
            "description": "Truss 帮助团队维护项目架构。它校验工作流契约，并通过共享运行时协调插件。",
            "template": "home.html",
            "hide": ["navigation", "toc"],
            "home": home,
        },
    )
    emit_front_matter(
        out,
        "devnotes/index.md",
        {
            "title": "开发笔记",
            "description": "记录 Truss 如何构建：改了什么、为什么改，以及从中学到了什么。",
            "template": "archive.html",
            "hide": ["navigation", "toc"],
            "archive": {
                "kind": "devnotes",
                "entries": devnotes,
                "count": len(devnotes),
                "guide_url": public_url(mapping[".devnote/README.md"]),
            },
        },
    )
    emit_front_matter(
        out,
        "codereview/index.md",
        {
            "title": "代码评审",
            "description": "逐项查看提议的变更、取舍，以及评审中的反馈。",
            "template": "archive.html",
            "hide": ["navigation", "toc"],
            "archive": {
                "kind": "reviews",
                "entries": reviews,
                "count": len(reviews),
                "guide_url": public_url(mapping[".codereview/README.md"]),
            },
        },
    )
    emit_front_matter(
        out,
        "docs/index.md",
        {
            "title": "文档",
            "description": "Truss 的架构、契约、SDK 与验证文档。",
            "template": "docs.html",
            "hide": ["navigation", "toc"],
            "docs": {
                "entries": docs,
                "assets": doc_assets,
                "count": len(docs),
            },
        },
    )

    emit_pages(
        out,
        "",
        {
            "nav": [
                "index.md",
                {"路线图": "roadmap.md"},
                "devnotes",
                "codereview",
                {"文档": "docs"},
            ]
        },
    )
    devnote_nav = ["index.md", {"笔记说明": "guide.md"}] + [
        posixpath.basename(item["url"].rstrip("/")) + ".md" for item in devnotes
    ]
    emit_pages(out, "devnotes", {"title": "开发笔记", "nav": devnote_nav})
    review_nav = ["index.md", {"评审说明": "guide.md"}]
    for item in reviews:
        review_nav.append(item["ref"])
        folder = f"codereview/{item['ref']}"
        files = sorted(
            source[len(f".codereview/{item['ref']}/") :]
            for source in sources
            if source.startswith(f".codereview/{item['ref']}/")
            and source.endswith(".md")
        )
        others = sorted(
            [name for name in files if name != "README.md"], key=natural_key
        )
        nav = [{item["title"]: "README.md"}] + others
        round_match = re.search(r"第\s*(\d+)\s*轮", item["title"]) or re.search(
            r"Round\s+(\d+)", item["title"]
        )
        folder_title = f"第 {round_match.group(1)} 轮" if round_match else item["ref"]
        emit_pages(out, folder, {"title": folder_title, "nav": nav})
    review_nav.extend(
        [{"缺陷台账": "bugs"}, {"审计记录 — 2026-12-17": "audit-2026-12-17.md"}]
    )
    emit_pages(out, "codereview", {"title": "代码评审", "nav": review_nav})
    bug_files = sorted(
        source[len(".codereview/bugs/") :]
        for source in sources
        if source.startswith(".codereview/bugs/")
    )
    if bug_files:
        emit_pages(out, "codereview/bugs", {"title": "缺陷台账", "nav": bug_files})
    emit_pages(
        out,
        "docs",
        {"title": "文档", "nav": ["index.md"] + [{item["title"]: item["file"]} for item in docs]},
    )

    stats = {
        "revision": revision,
        "sources": len(sources),
        "devnotes": len(devnotes),
        "reviews": len(reviews),
        "docs": len(docs),
    }
    print(
        "Generated landing pages and navigation → {out} "
        "({devnotes} devnotes, {reviews} reviews, {docs} docs; "
        "{sources} source documents are linked in place)".format(
            out=out, **stats
        )
    )
    return stats


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--out",
        type=Path,
        default=DEFAULT_OUT,
        help="output docs directory (default: .site-src)",
    )
    args = parser.parse_args(argv)
    out = args.out if args.out.is_absolute() else (ROOT / args.out)
    out = out.resolve()
    if out == ROOT or ROOT not in out.parents:
        parser.error("--out must be a directory inside the repository")
    if out.name not in (".site-src", "site-src-test"):
        parser.error("--out must be named .site-src (or site-src-test for tests)")
    try:
        build_site_source(out)
    except SiteBuildError as error:
        print(f"error: {error}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    if hasattr(sys.stdout, "reconfigure"):
        sys.stdout.reconfigure(encoding="utf-8", errors="replace")
        sys.stderr.reconfigure(encoding="utf-8", errors="replace")
    raise SystemExit(main())
