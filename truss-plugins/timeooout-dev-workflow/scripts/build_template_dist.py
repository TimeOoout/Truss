#!/usr/bin/env python3
"""Build the local Truss distribution bundle (binary + licenses + embedded templates).

Usage: python truss-plugins/timeooout-dev-workflow/scripts/build_template_dist.py [version]
Requires bin/truss(.exe) already built for the version. Version defaults to ROADMAP's current version.
dist/ is gitignored: this script is the reproducible source of the bundle layout.
"""
import os
import pathlib
import re
import shutil
import stat
import sys
import zipfile

ROOT = next(
    parent
    for parent in pathlib.Path(__file__).resolve().parents
    if (parent / "truss.project").is_dir()
)
if len(sys.argv) > 1:
    V = sys.argv[1]
else:
    roadmap = (ROOT / "ROADMAP.md").read_text(encoding="utf-8")
    m = re.search(r"^- 当前版本：\*\*([^*]+)\*\*", roadmap, re.M)
    if not m:
        raise SystemExit("cannot read current version from ROADMAP.md; pass [version] explicitly")
    V = m.group(1).strip()
out = ROOT / "dist" / V


def remove_previous_bundle(path):
    """Remove a stale bundle even when copied files are read-only (Windows).

    LICENSE/NOTICE copied by shutil.copy2 inherit the source's read-only
    attribute; a plain rmtree(ignore_errors=True) then leaves them behind and
    the next copy2 fails to overwrite them. Add owner-write before removing.
    """
    if path.exists():
        for item in [path, *path.rglob("*")]:
            try:
                os.chmod(item, item.stat().st_mode | stat.S_IWUSR)
            except OSError:
                pass
    shutil.rmtree(path, ignore_errors=True)


remove_previous_bundle(out)
(out / "templates").mkdir(parents=True, exist_ok=True)
exe_name = "truss.exe" if os.name == "nt" else "truss"
shutil.copy2(ROOT / "bin" / exe_name, out / exe_name)
for name in ["LICENSE", "NOTICE", "THIRD_PARTY_NOTICES.md"]:
    shutil.copy2(ROOT / name, out / name)
if (ROOT / "LICENSES").is_dir():
    shutil.copytree(ROOT / "LICENSES", out / "LICENSES", dirs_exist_ok=True)
shutil.copy2(ROOT / "docs" / "project-templates.md", out / "PROJECT-TEMPLATES.md")
demo = ROOT / "templates" / "demo-web"
if demo.is_dir():
    shutil.copytree(demo, out / "templates" / "demo-web", dirs_exist_ok=True)
for tpl in ["dev-workflow", "minimal"]:
    src = ROOT / "cmd" / "truss" / "templates" / tpl
    dst = out / "templates" / tpl
    (dst / "truss.project").mkdir(parents=True, exist_ok=True)
    (dst / "truss.project" / "project.json").write_text(
        (src / "truss.project" / "project.json.tmpl").read_text(encoding="utf-8").replace("{{name}}", "my-project"),
        encoding="utf-8",
    )
    (dst / "truss.project" / "workflows").mkdir(parents=True, exist_ok=True)
    shutil.copy2(src / "truss.project" / "workflows" / "default.json", dst / "truss.project" / "workflows" / "default.json")
    if (src / "README.md").exists():
        shutil.copy2(src / "README.md", dst / "README.md")
zp = ROOT / "dist" / (V + ".zip")
with zipfile.ZipFile(zp, "w", zipfile.ZIP_DEFLATED) as z:
    for p in sorted(out.rglob("*")):
        if p.is_file():
            z.write(p, str(p.relative_to(ROOT / "dist")))
print("dist:", out)
print("zip:", zp, zp.stat().st_size)
