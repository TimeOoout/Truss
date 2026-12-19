#!/usr/bin/env python3
"""Build the MkDocs source tree for the Truss documentation site.

The public site is generated from files that are *tracked by git* only:

* ``ROADMAP.md``
* ``.codereview/`` (all review, result and acceptance documents)
* ``.devnote/`` (all development notes)

Runtime/local directories such as ``.debug/``, ``runs/`` and ``.truss/`` are
never read, copied, or linked as site pages. Source-code references in the
archives are rewritten to their GitHub blob URLs so the historical documents
stay useful without exposing runtime artifacts.

Run from the repository root (with the docs requirements installed)::

    python tools/build_site.py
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

ROOT = Path(__file__).resolve().parent.parent
DEFAULT_OUT = ROOT / ".site-src"
REPO_URL = "https://github.com/TimeOoout/Truss"
REPO_BLOB = REPO_URL + "/blob/"
REPO_TREE = REPO_URL + "/tree/"

ROADMAP = "ROADMAP.md"
PUBLISHED_PREFIXES = (".codereview/", ".devnote/")

# The four milestones featured on the home page. Statuses are read from the
# live ROADMAP table; the one-line English descriptions are presentation copy
# from the supplied home-page template.
FEATURED_MILESTONES = [
    (
        "M11",
        "Python SDK",
        "Round out Python execution, environment setup, and dependency handling.",
    ),
    (
        "M10",
        "Wasm runtime",
        "Run WebAssembly plugins through the WASI runtime.",
    ),
    (
        "M25",
        "Dev workflow template",
        "Set up projects with a built-in check, fix, and test workflow.",
    ),
    (
        "M30",
        "Multi-session checkpoints",
        "Track project state and hand off work across development sessions.",
    ),
]

# English presentation metadata for the archive cards. The underlying review
# documents remain the source of truth; a newly added review without an entry
# here gets a sensible generated fallback (the generator never drops it).
REVIEW_PRESENTATION = {
    "2026-12-11": {
        "title": "Round 1: Contract and API",
        "summary": "Reviews the manifest, graph, gate, repair and runtime contracts end to end.",
        "version": "5fb673d",
    },
    "2026-12-13": {
        "title": "Round 2: Build and trust",
        "summary": "Reviews build provenance, install boundaries, capability and scheduler paths.",
        "version": "v1.0.9-beta.1",
    },
    "2026-12-13-02": {
        "title": "Round 3: Install and HTTP auth",
        "summary": "Rechecks Round 2 fixes and reviews capability file boundaries and Gate semantics.",
        "version": "v1.0.9-beta.2",
    },
    "2026-12-13-03": {
        "title": "Round 4: Runtime install and token",
        "summary": "Reviews runtime installation, token handling and residual boundaries.",
        "version": "v1.0.9-beta.4",
    },
    "2026-12-13-04": {
        "title": "Round 5: Install command and build",
        "summary": "Reviews exec commands, toolchains, repair experiments and ledger accuracy.",
        "version": "v1.0.9-beta.5",
    },
    "2026-12-18": {
        "title": "Round 6: Runtime and contract",
        "summary": "The first v2 review: runtime contracts, workspace, workflows, plugin.call and MCP.",
        "version": "v2.0.3-beta.1",
    },
    "2026-12-18-02": {
        "title": "Round 7: Runtime and workflow",
        "summary": "Reviews planner integration, runtimes, templates, and workflow changes.",
        "version": "v2.1.1-beta.1",
    },
    "2026-12-19-01": {
        "title": "Round 8: Checkpoint protocol",
        "summary": "Reviews the multi-session protocol and the Python development workflow.",
        "version": "v2.2.1-beta.1",
    },
    "2026-12-19-02": {
        "title": "Round 9: Review findings",
        "summary": "Archives the review findings and tracks the associated fixes.",
        "version": "v2.3.0-beta.1",
    },
    "2026-12-19-03": {
        "title": "Round 10: Follow-up review",
        "summary": "Rechecks Round 9 fixes and reviews the new WASI file-handle implementation.",
        "version": "v2.3.0-beta.2",
    },
}

STATUS_LABELS = {
    "complete": "Complete",
    "progress": "In progress",
    "planned": "Planned",
    "dropped": "Dropped",
    "other": "Listed",
}

MONTHS = [
    "January",
    "February",
    "March",
    "April",
    "May",
    "June",
    "July",
    "August",
    "September",
    "October",
    "November",
    "December",
]

LINK_RE = re.compile(r"(!?)\[([^\]\n]*)\]\(([^)\n]+)\)")
INLINE_CODE_RE = re.compile(r"(`+)([^`\n]|[^`\n].*?[^`\n])\1")
FENCE_RE = re.compile(r"^[ \t]{0,3}(`{3,}|~{3,})")
MISSING_LINK_TITLE = "Not published on this site / 未随文档站发布"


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


def published_sources(tracked: set[str]) -> list[str]:
    selected = [
        name
        for name in tracked
        if name == ROADMAP or name.startswith(PUBLISHED_PREFIXES)
    ]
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

    overview = raw.split("## 1. 里程碑总览", 1)
    if len(overview) != 2:
        raise SiteBuildError("ROADMAP.md: cannot find '## 1. 里程碑总览'")
    section = overview[1].split("\n## ", 1)[0]
    scratch: dict[str, str] = {}
    for line in section.splitlines():
        if not line.startswith("|"):
            continue
        cells = [cell.strip() for cell in line.strip().strip("|").split("|")]
        if len(cells) >= 3 and re.fullmatch(r"M\d+", cells[0]):
            scratch[cells[0]] = plain_text(cells[2])
    milestones = []
    for milestone_id, title, summary in FEATURED_MILESTONES:
        raw_status = scratch.get(milestone_id)
        if not raw_status:
            raise SiteBuildError(
                f"ROADMAP.md: featured milestone {milestone_id} is missing from the milestone table"
            )
        if raw_status.startswith("已完成"):
            state = "complete"
        elif raw_status.startswith("进行中"):
            state = "progress"
        elif raw_status.startswith("未开始"):
            state = "planned"
        elif raw_status.startswith("已放弃"):
            state = "dropped"
        else:
            state = "other"
        milestones.append(
            {
                "id": milestone_id,
                "status": STATUS_LABELS[state],
                "state": state,
                "title": title,
                "summary": summary,
            }
        )
    return {
        "version": version_match.group(1),
        "as_of": as_of,
        "as_of_display": f"{MONTHS[day.month - 1]} {day.day}, {day.year}",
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


def collect_archive_data(
    tracked: set[str], mapping: dict[str, str]
) -> tuple[list[dict], list[dict]]:
    """Return (devnotes_desc, reviews_desc) with URLs local to the site."""
    devnotes: list[dict] = []
    for source in sorted(tracked):
        if not source.startswith(".devnote/"):
            continue
        name = posixpath.basename(source)
        if not re.match(r"^\d{4}-.*\.md$", name):
            continue
        raw = (ROOT / source).read_text(encoding="utf-8")
        item = devnote_metadata(raw, source)
        item["url"] = public_url(mapping[source])
        devnotes.append(item)
    devnotes.sort(key=lambda item: item["ref"], reverse=True)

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
            h1 = plain_text(first_heading(raw))
            title = re.sub(r"^Truss Code Review\s*[·-]\s*" + re.escape(ref) + r"\s*", "", h1)
            title = title.strip("（）() ") or f"Review {ref}"
            vm = re.search(r"评审版本\s*[：:][^\n`]*`([^`]+)`", raw)
            info = {
                "title": title,
                "summary": "Archived code review from " + ref + ".",
                "version": vm.group(1) if vm else "—",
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

    link_stats: Counter = Counter()
    for source in sources:
        generated = mapping[source]
        target = out / generated
        target.parent.mkdir(parents=True, exist_ok=True)
        if source.endswith(".md"):
            raw = (ROOT / source).read_text(encoding="utf-8")
            rewritten, stats = rewrite_markdown(
                raw, source, generated, mapping, tracked, revision
            )
            link_stats.update(stats)
            target.write_bytes(rewritten.encode("utf-8"))
        else:
            shutil.copyfile(ROOT / source, target)

    home = parse_roadmap()
    devnotes, reviews = collect_archive_data(tracked, mapping)
    home["devnote_count"] = len(devnotes)
    home["review_count"] = len(reviews)
    home["roadmap_url"] = public_url(mapping[ROADMAP])

    # Landing pages (front matter carries data to the custom Jinja templates).
    emit_front_matter(
        out,
        "index.md",
        {
            "title": "Home",
            "description": "Truss helps teams maintain project architecture. It validates workflow contracts and coordinates plugins through a shared runtime.",
            "template": "home.html",
            "hide": ["navigation", "toc"],
            "home": home,
        },
    )
    emit_front_matter(
        out,
        "devnotes/index.md",
        {
            "title": "Devnotes",
            "description": "Notes on how Truss is built: what changed, why it changed, and what we learned.",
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
            "title": "Code Reviews",
            "description": "Walk through proposed changes and the trade-offs discussed during review.",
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

    emit_pages(
        out,
        "",
        {"nav": ["index.md", {"Roadmap": "roadmap.md"}, "devnotes", "codereview"]},
    )
    devnote_nav = ["index.md", {"Devnote guide": "guide.md"}] + [
        posixpath.basename(item["url"].rstrip("/")) + ".md" for item in devnotes
    ]
    emit_pages(out, "devnotes", {"title": "Devnotes", "nav": devnote_nav})
    review_nav = ["index.md", {"Review guide": "guide.md"}]
    for item in reviews:
        review_nav.append(item["ref"])
        folder = f"codereview/{item['ref']}"
        files = sorted(
            source[len(f".codereview/{item['ref']}/") :]
            for source in sources
            if source.startswith(f".codereview/{item['ref']}/")
        )
        others = sorted(
            [name for name in files if name != "README.md"], key=natural_key
        )
        nav = [{item["title"]: "README.md"}] + others
        round_match = re.search(r"Round\s+(\d+)", item["title"])
        folder_title = f"Round {round_match.group(1)}" if round_match else item["ref"]
        emit_pages(out, folder, {"title": folder_title, "nav": nav})
    review_nav.extend(
        [{"Bug ledger": "bugs"}, {"Audit — 2026-12-17": "audit-2026-12-17.md"}]
    )
    emit_pages(out, "codereview", {"title": "Code Reviews", "nav": review_nav})
    bug_files = sorted(
        source[len(".codereview/bugs/") :]
        for source in sources
        if source.startswith(".codereview/bugs/")
    )
    if bug_files:
        emit_pages(out, "codereview/bugs", {"title": "Bug ledger", "nav": bug_files})

    stats = {
        "revision": revision,
        "sources": len(sources),
        "devnotes": len(devnotes),
        "reviews": len(reviews),
        "links": dict(link_stats),
    }
    print(
        "Generated {sources} source documents → {out} "
        "({devnotes} devnotes, {reviews} reviews)".format(
            out=out, **stats
        )
    )
    print(
        "Links: "
        + ", ".join(f"{key}={value}" for key, value in sorted(link_stats.items()))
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
