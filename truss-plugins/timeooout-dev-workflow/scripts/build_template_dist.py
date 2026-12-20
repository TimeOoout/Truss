#!/usr/bin/env python3
"""Build the local Truss distribution bundle (binary + licenses + embedded templates).

Usage: python truss-plugins/timeooout-dev-workflow/scripts/build_template_dist.py [version]
Requires bin/truss.exe already built for the version. Outputs dist/<version>/ and dist/<version>.zip.
dist/ is gitignored: this script is the reproducible source of the bundle layout.
"""
import pathlib
import shutil
import zipfile

ROOT = next(
    parent
    for parent in pathlib.Path(__file__).resolve().parents
    if (parent / "truss.project").is_dir()
)
V = __import__("sys").argv[1] if len(__import__("sys").argv) > 1 else "v2.1.1-alpha"
out = ROOT / "dist" / V
shutil.rmtree(out, ignore_errors=True)  # permission leftovers are overwritten below
(out / "templates").mkdir(parents=True, exist_ok=True)
shutil.copy2(ROOT / "bin" / "truss.exe", out / "truss.exe")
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
