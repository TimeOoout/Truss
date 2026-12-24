"""MkDocs hook: add tracked source documents as virtual pages.

``build_site.py`` (bundled with this plugin) only generates the landing pages,
archive metadata and ``.pages`` navigation in ``.site-src/``.  This hook runs
before awesome-pages and adds the original ``ROADMAP.md``, ``.codereview/``,
``.devnote/`` and ``docs/`` files as in-memory
:class:`mkdocs.structure.files.File` objects.

The originals are read directly from their repository paths on every build;
they are never copied into the docs directory.  Links are rewritten in memory
because the renderer expects the same relative structure as the public URLs.
"""

from __future__ import annotations

import sys
from pathlib import Path

from mkdocs.structure.files import File

PLUGIN_DIR = Path(__file__).resolve().parent
if str(PLUGIN_DIR) not in sys.path:
    sys.path.insert(0, str(PLUGIN_DIR))

import build_site  # noqa: E402


def on_files(files, config):
    tracked = build_site.tracked_files()
    sources = build_site.published_sources(tracked)
    revision = build_site.head_revision()
    mapping = {source: build_site.generated_path(source) for source in sources}
    existing = {file.src_uri for file in files}

    for source in sources:
        generated = mapping[source]
        if generated in existing:
            continue
        original = build_site.ROOT / source
        if source.endswith(".md"):
            content, _stats = build_site.rewrite_markdown(
                original.read_text(encoding="utf-8"),
                source,
                generated,
                mapping,
                tracked,
                revision,
            )
        elif source.startswith("docs/") and source.endswith(".html"):
            content = build_site.rewrite_static_html_document(
                original.read_text(encoding="utf-8"),
                generated,
                str(config.get("site_url") or ""),
            )
        else:
            content = original.read_bytes()
        files.append(File.generated(config, generated, content=content))

    return files


# awesome-pages builds the navigation in its own on_files event; add the
# virtual source files before that event runs.
on_files.mkdocs_priority = 100
