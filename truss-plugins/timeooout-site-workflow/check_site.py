#!/usr/bin/env python3
"""Validate the built documentation site before it is uploaded to Pages.

Checks performed:
* every tracked ROADMAP / .codereview / .devnote / docs document has a rendered page;
* the generated home page carries the live ROADMAP version and milestone state,
  and its footer links to the repository and the author's email;
* both archive landing pages list local (not GitHub) pages for every entry;
* the Docs tab includes every Markdown document and asset from docs/;
* every page carries Open Graph / Twitter metadata and the local 1200×630
  sharing image, with no external Google Fonts dependency;
* local links and images inside the built HTML resolve to files in the site;
* runtime/local-only trees (.debug, runs, .truss, …) never reach the artifact.

Run after ``mkdocs build``: ``python truss-plugins/timeooout-site-workflow/check_site.py``.
"""

from __future__ import annotations

import argparse
import re
import struct
import sys
from html.parser import HTMLParser
from pathlib import Path
from urllib.parse import unquote, urlparse

sys.path.insert(0, str(Path(__file__).resolve().parent))
from build_site import (  # noqa: E402
    ROOT,
    generated_path,
    parse_devnote_index,
    parse_roadmap,
    public_url,
    published_sources,
    tracked_files,
)

RUNTIME_ONLY = {
    ".debug",
    "runs",
    ".truss",
    ".git",
    ".venv",
    ".temp",
    ".site-src",
    ".doc",
    ".scripts",
    ".cache",
    ".goSDK",
    ".idea",
}
SKIP_LINK_SCHEMES = {"http", "https", "mailto", "tel", "javascript", "data"}
SITE_URL_MATCH = re.search(
    r"^site_url:\s*(\S+)", (ROOT / "mkdocs.yml").read_text(encoding="utf-8"), re.MULTILINE
)
SITE_BASE_PATH = (
    urlparse(SITE_URL_MATCH.group(1)).path if SITE_URL_MATCH else "/"
)
if not SITE_BASE_PATH.endswith("/"):
    SITE_BASE_PATH += "/"


class PageScan(HTMLParser):
    """Collect links and ids without pulling in a third-party HTML parser."""

    def __init__(self) -> None:
        super().__init__(convert_charrefs=True)
        self.links: list[tuple[str, str, str]] = []
        self.ids: set[str] = set()
        self.meta: dict[str, str] = {}
        self.entries: list[tuple[str, str, str]] = []
        self.doc_cards: list[str] = []
        self._entry_stack: list[tuple[str, list[str]]] = []

    def handle_starttag(self, tag: str, attrs: list[tuple[str, str | None]]) -> None:
        values = {name: (value or "") for name, value in attrs}
        if values.get("id"):
            self.ids.add(values["id"])
        if tag == "a" and values.get("name"):
            self.ids.add(values["name"])
        if tag == "meta":
            meta_key = values.get("property") or values.get("name")
            if meta_key and values.get("content"):
                self.meta[meta_key] = values["content"]
        for key in ("href", "src"):
            if values.get(key):
                self.links.append((tag, key, values[key]))
        if tag == "a" and "truss-entry" in values.get("class", "").split():
            self._entry_stack.append((values.get("href", ""), []))
        if tag == "a" and "truss-doc-card" in values.get("class", "").split():
            self.doc_cards.append(values.get("href", ""))
        elif self._entry_stack:
            # Nested tags are fine; text is collected by handle_data.
            pass

    def handle_endtag(self, tag: str) -> None:
        if tag == "a" and self._entry_stack:
            href, chunks = self._entry_stack.pop()
            self.entries.append((href, " ".join("".join(chunks).split()), ""))

    def handle_data(self, data: str) -> None:
        if self._entry_stack:
            self._entry_stack[-1][1].append(data)


def target_for_path(site: Path, html_file: Path, raw_path: str) -> Path | None:
    if not raw_path:
        return html_file
    decoded = unquote(raw_path)
    if decoded.startswith("/"):
        # The deployed site lives below site_url's path (e.g. /Truss/). The
        # stock 404.html is the one place Material emits root-absolute links.
        if SITE_BASE_PATH != "/":
            base_without_slash = SITE_BASE_PATH.rstrip("/")
            if decoded == base_without_slash:
                decoded = ""
            elif decoded.startswith(SITE_BASE_PATH):
                decoded = decoded[len(SITE_BASE_PATH) :]
            else:
                return None
        candidate = site / decoded.lstrip("/")
    else:
        candidate = html_file.parent / decoded
    candidate = candidate.resolve()
    try:
        candidate.relative_to(site.resolve())
    except ValueError:
        return None
    if candidate.is_dir():
        candidate = candidate / "index.html"
    return candidate


def png_dimensions(path: Path) -> tuple[int, int] | None:
    data = path.read_bytes()[:24]
    if len(data) < 24 or data[:8] != b"\x89PNG\r\n\x1a\n":
        return None
    return struct.unpack(">II", data[16:24])


def check_site(site_dir: Path) -> tuple[list[str], dict[str, int]]:
    errors: list[str] = []
    site_dir = site_dir.resolve()
    if not (site_dir / "index.html").is_file():
        return [f"missing site entry: {site_dir / 'index.html'}"], {}

    tracked = tracked_files()
    sources = published_sources(tracked)
    pages: dict[Path, PageScan] = {}
    all_html = sorted(site_dir.rglob("*.html"))
    for path in all_html:
        parser = PageScan()
        try:
            parser.feed(path.read_text(encoding="utf-8"))
        except Exception as exc:  # pragma: no cover - diagnostics
            errors.append(f"cannot parse {path.relative_to(site_dir)}: {exc}")
            continue
        pages[path.resolve()] = parser

    # 1. Every tracked source document has a non-empty rendered page.
    checked_sources = 0
    for source in sources:
        generated = generated_path(source)
        if generated.endswith(".md"):
            rel = public_url(generated)
            out = (site_dir / rel / "index.html") if rel else (site_dir / "index.html")
        else:
            out = site_dir / generated
        if not out.is_file():
            errors.append(f"source document was not rendered: {source} → {out.relative_to(site_dir)}")
            continue
        checked_sources += 1
        if generated.endswith(".md"):
            parser = pages.get(out.resolve())
            if parser is not None and len(parser.entries) == 0 and out.name == "index.html":
                # A missing-link check above is stronger; page exists is the
                # important bit. Only make sure the document did not come out
                # as an empty file.
                if out.stat().st_size < 500:
                    errors.append(f"rendered page looks empty: {out.relative_to(site_dir)}")
    if checked_sources != len(sources):
        errors.append(f"only {checked_sources}/{len(sources)} source documents are rendered")

    # Original source documents must be served via the MkDocs hook, not
    # duplicated into the generated docs directory.
    docs_stage = ROOT / ".site-src"
    if docs_stage.is_dir():
        for source in sources:
            generated = generated_path(source)
            if (docs_stage / generated).exists():
                errors.append(
                    f"source document is copied into docs_dir instead of linked in place: {generated}"
                )

    # 2. Runtime/local trees never enter the artifact.
    for path in site_dir.rglob("*"):
        parts = set(path.relative_to(site_dir).parts)
        bad = parts & RUNTIME_ONLY
        if bad:
            errors.append(f"runtime/local path leaked into site: {path.relative_to(site_dir)}")
    for path in site_dir.rglob("*.md"):
        errors.append(f"raw Markdown leaked into site artifact: {path.relative_to(site_dir)}")

    # 2b. Sharing metadata, local-only fonts and the OG image.
    required_meta = (
        "description",
        "og:title",
        "og:description",
        "og:url",
        "og:image",
        "twitter:card",
    )
    site_url = SITE_URL_MATCH.group(1).strip().strip("\"'") if SITE_URL_MATCH else ""
    expected_og_image = site_url.rstrip("/") + "/assets/images/og-image.png"
    pages_with_seo = 0
    for html_file, parser in pages.items():
        missing = [key for key in required_meta if not parser.meta.get(key)]
        if missing:
            errors.append(
                f"{html_file.relative_to(site_dir)} is missing SEO meta: {', '.join(missing)}"
            )
            continue
        pages_with_seo += 1
        if parser.meta["og:image"] != expected_og_image:
            errors.append(
                f"{html_file.relative_to(site_dir)} has unexpected og:image: {parser.meta['og:image']}"
            )
        if parser.meta.get("twitter:card") != "summary_large_image":
            errors.append(
                f"{html_file.relative_to(site_dir)} twitter:card should be summary_large_image"
            )
    for asset in site_dir.rglob("*"):
        if asset.suffix in {".html", ".css", ".js"}:
            content = asset.read_text(encoding="utf-8", errors="ignore")
            if "fonts.googleapis.com" in content or "fonts.gstatic.com" in content:
                errors.append(
                    f"external Google Fonts reference leaked into site: {asset.relative_to(site_dir)}"
                )
    og_image = site_dir / "assets" / "images" / "og-image.png"
    if not og_image.is_file():
        errors.append("og:image file is missing: assets/images/og-image.png")
    elif png_dimensions(og_image) != (1200, 630):
        errors.append(f"og-image.png is not 1200x630: {png_dimensions(og_image)}")

    # 3. Home page content and required bottom links.
    home_html = (site_dir / "index.html").read_text(encoding="utf-8")
    home_parser = pages.get((site_dir / "index.html").resolve())
    roadmap = parse_roadmap()
    footer_match = re.search(
        r'<footer class="truss-footer">.*?</footer>', home_html, re.DOTALL
    )
    footer_html = footer_match.group(0) if footer_match else ""
    footer_links = re.findall(r'href="([^"]+)"', footer_html)
    if "https://github.com/TimeOoout/Truss" not in footer_links:
        errors.append("home footer is missing the project GitHub link")
    if "mailto:TimeOoout@outlook.com" not in footer_links:
        errors.append("home footer is missing the author email link")
    if "Repair, Schedule, Isolate." not in footer_html:
        errors.append("home footer tagline is missing 'Repair, Schedule, Isolate.'")
    if roadmap["version"].upper() not in home_html.upper():
        errors.append("home page does not show the ROADMAP current version")
    if roadmap["as_of_display"] not in home_html:
        errors.append("home page does not show the ROADMAP as-of date")
    for milestone in roadmap["milestones"]:
        if milestone["id"] not in home_html or milestone["summary"] not in home_html:
            errors.append(f"home page is missing milestone {milestone['id']}")
    if home_parser is None:
        errors.append("home page could not be parsed")
    for retired in ("Inside Truss", "GET INVOLVED", "truss-contact", "Project &amp; contact"):
        if retired in home_html:
            errors.append(f"home page still contains retired block: {retired}")
    if home_parser is not None:
        if not any(href.startswith("docs/") for _tag, _key, href in home_parser.links):
            errors.append("home page is missing the Docs tab link")
    if home_html.count('class="truss-component"') < 4:
        errors.append("home page is missing the Truss components section")
    for component in ("Core", "TWC"):
        if component not in home_html:
            errors.append(f"home components section is missing {component}")
    if ">Contents</h2>" not in home_html:
        errors.append("home components heading should be 'Contents'")
    blueprint_match = re.search(
        r'<figure class="truss-blueprint".*?</figure>', home_html, re.DOTALL
    )
    if blueprint_match is None:
        errors.append("home blueprint figure is missing")
    else:
        blueprint = blueprint_match.group(0)
        if f"TRUSS / {roadmap['version'].upper()}" not in blueprint:
            errors.append("home blueprint does not show the current ROADMAP version")
        for corner in ("Schedule.", "Repair.", "Isolate."):
            if corner not in blueprint:
                errors.append(f"home blueprint is missing corner label {corner}")

    # 4. Archive landing pages: counts, all-local links, expected refs.
    devnote_count = sum(
        1
        for path in tracked
        if re.match(r"^\.devnote/\d{4}-.*\.md$", path)
    )
    review_refs = sorted(
        {
            path.split("/")[1]
            for path in tracked
            if path.startswith(".codereview/")
            and len(path.split("/")) >= 3
            and f".codereview/{path.split('/')[1]}/README.md" in tracked
        }
    )
    devnote_index = parse_devnote_index(
        (ROOT / ".devnote" / "README.md").read_text(encoding="utf-8")
    )
    for kind, expected in (("devnotes", devnote_count), ("codereview", len(review_refs))):
        landing = site_dir / kind / "index.html"
        parser = pages.get(landing.resolve())
        if parser is None:
            errors.append(f"missing /{kind}/ landing page")
            continue
        if len(parser.entries) != expected:
            errors.append(
                f"/{kind}/ lists {len(parser.entries)} entries, expected {expected}"
            )
        for href, text, _ in parser.entries:
            if href.startswith(("http://", "https://", "//")):
                errors.append(f"/{kind}/ entry redirects to external site: {href}")
            if not href or not href.endswith("/"):
                errors.append(f"/{kind}/ entry is not a directory page: {href!r}")
        if kind == "codereview":
            found = {text.split(" ", 1)[0] for _, text, _ in parser.entries}
            for ref in review_refs:
                if ref not in found:
                    errors.append(f"code review archive is missing {ref}")
            landing_html = landing.read_text(encoding="utf-8")
            if re.search(r'class="truss-chip"[^>]*>\s*—\s*<', landing_html):
                errors.append("code review archive has entries without a review version")
            if "的代码评审归档。" in landing_html:
                errors.append(
                    "code review archive uses fallback presentation metadata; add REVIEW_PRESENTATION entries"
                )
        else:
            found = {text.split(" ", 1)[0] for _, text, _ in parser.entries}
            for ref in ("0001", "0072"):
                if ref not in found:
                    errors.append(f"devnote archive is missing {ref}")
            if devnote_index:
                by_ref = {text.split(" ", 1)[0]: text for _, text, _ in parser.entries}
                for ref, row in devnote_index.items():
                    text = by_ref.get(ref)
                    if text is None:
                        errors.append(f"devnote index row is not linked: {ref}")
                        continue
                    if row["title"] not in text:
                        errors.append(f"devnote archive title differs from README: {ref}")
                    if row["status"] not in text:
                        errors.append(f"devnote archive status differs from README: {ref}")
                    milestone = row["milestone"]
                    if milestone not in ("", "—", "-") and milestone not in text:
                        errors.append(
                            f"devnote archive milestone differs from README: {ref}"
                        )
                expected_order = [
                    ref
                    for ref, _row in sorted(
                        devnote_index.items(),
                        key=lambda pair: (pair[1]["date"], pair[0]),
                        reverse=True,
                    )
                ]
                actual_order = [text.split(" ", 1)[0] for _, text, _ in parser.entries]
                if actual_order != expected_order:
                    errors.append(
                        "devnote archive is not ordered newest-first by README date"
                    )

    # 5. Docs tab: all Markdown documents from docs/ plus graph asset are live.
    docs_pages = sorted(
        path for path in tracked if path.startswith("docs/") and path.endswith(".md")
    )
    docs_assets = sorted(
        path for path in tracked if path.startswith("docs/") and not path.endswith(".md")
    )
    docs_landing = site_dir / "docs" / "index.html"
    docs_parser = pages.get(docs_landing.resolve())
    if docs_parser is None:
        errors.append("missing /docs/ landing page")
    else:
        if len(docs_parser.doc_cards) != len(docs_pages):
            errors.append(
                f"/docs/ lists {len(docs_parser.doc_cards)} documents, expected {len(docs_pages)}"
            )
        for href in docs_parser.doc_cards:
            if href.startswith(("http://", "https://", "//")):
                errors.append(f"/docs/ entry redirects to external site: {href}")
        for asset in docs_assets:
            href = public_url(generated_path(asset))
            if not (site_dir / href).is_file():
                errors.append(f"docs asset was not published: {asset}")
            basename = href.rsplit("/", 1)[-1]
            if not any(
                item_href.split("#", 1)[0].endswith(basename)
                for _tag, _key, item_href in docs_parser.links
            ):
                errors.append(f"/docs/ landing page does not link to asset: {asset}")

    # 6. Every local href/src in the built HTML must resolve inside the site.
    checked_links = 0
    anchors_to_check: list[tuple[Path, str, Path]] = []
    for html_file, parser in pages.items():
        for _tag, _key, raw in parser.links:
            raw = raw.strip()
            if not raw or raw.startswith("#"):
                if raw.startswith("#") and raw[1:]:
                    anchors_to_check.append((html_file, unquote(raw[1:]), html_file))
                continue
            parsed = urlparse(raw)
            if parsed.scheme.lower() in SKIP_LINK_SCHEMES or raw.startswith("//"):
                continue
            if parsed.scheme:
                continue
            target = target_for_path(site_dir, html_file, parsed.path)
            if target is None or not target.is_file():
                errors.append(
                    f"broken local link in {html_file.relative_to(site_dir)}: {raw}"
                )
                continue
            checked_links += 1
            if parsed.fragment and target.suffix == ".html":
                anchors_to_check.append((html_file, unquote(parsed.fragment), target))

    # Heading anchors were already validated by MkDocs strict mode; this cheap
    # extra pass catches raw-HTML anchors that validation does not see.
    unchecked_anchors = 0
    for _source, fragment, target in anchors_to_check:
        parser = pages.get(target.resolve())
        if parser is not None and fragment not in parser.ids:
            unchecked_anchors += 1
    # Raw fragments such as "#L12" are deliberately stripped by the generator;
    # missing ids remaining here would be a real regression.
    if unchecked_anchors:
        errors.append(f"{unchecked_anchors} local anchor target(s) have no matching id")

    if not (site_dir / "search" / "search_index.json").is_file():
        errors.append("search index is missing")

    stats = {
        "source_documents": len(sources),
        "rendered_html_pages": len(all_html),
        "pages_with_seo_meta": pages_with_seo,
        "local_links_checked": checked_links,
        "devnote_entries": devnote_count,
        "review_rounds": len(review_refs),
        "docs_pages": len(docs_pages),
    }
    return errors, stats


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("site_dir", nargs="?", type=Path, default=ROOT / "site")
    args = parser.parse_args(argv)
    site_dir = args.site_dir if args.site_dir.is_absolute() else (ROOT / args.site_dir)
    errors, stats = check_site(site_dir)
    if errors:
        print(f"site check failed with {len(errors)} error(s):", file=sys.stderr)
        for error in errors[:60]:
            print("  - " + error, file=sys.stderr)
        if len(errors) > 60:
            print(f"  … and {len(errors) - 60} more", file=sys.stderr)
        return 1
    print(
        "site check OK: "
        + ", ".join(f"{key}={value}" for key, value in stats.items())
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
