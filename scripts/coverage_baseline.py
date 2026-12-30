#!/usr/bin/env python3
"""校验 `go test -cover ./...` 的包级语句覆盖率是否低于 0114 基线。

用法:
    go test -cover ./... > coverage.txt 2>&1
    python scripts/coverage_baseline.py coverage.txt

规则（见 .devnote/0114-maintainability-baseline.md）:
- 基线表中登记的包不得低于下限（允许 tolerance 浮点误差）；
- 基线表中登记但输出里缺失的包视为失败（防止包被误删/测试被跳过）；
- 未登记的新包默认要求 >= newPackageFloor（50%），除非命中 exemptPrefixes；
- phaseTargets 是阶段目标；未达到只输出告警（不阻塞），避免把基线通过误解为覆盖充分；
- dist/、truss-plugins/ 下的自包含样例与脚本前缀豁免。
"""

from __future__ import annotations

import json
import re
import sys
from pathlib import Path

MODULE_PREFIX = "github.com/TimeOoout/truss/"
LINE_RE = re.compile(r"(github\.com/\S+)\s+.*?coverage:\s*([0-9.]+)% of statements")
BASELINE_PATH = Path(__file__).with_name("coverage-baseline.json")


def parse_coverage(path: Path) -> dict[str, float]:
    """解析 go test -cover 输出；兼容 UTF-16（Windows 重定向）与 UTF-8。"""
    raw = path.read_bytes()
    if raw[:2] in (b"\xff\xfe", b"\xfe\xff"):
        text = raw.decode("utf-16")
    elif raw[:3] == b"\xef\xbb\xbf":
        text = raw.decode("utf-8-sig")
    else:
        text = raw.decode("utf-8", errors="replace")
    packages: dict[str, float] = {}
    for line in text.splitlines():
        match = LINE_RE.search(line)
        if not match:
            continue
        pkg = match.group(1)
        if pkg.startswith(MODULE_PREFIX):
            pkg = pkg[len(MODULE_PREFIX) :]
        packages[pkg] = float(match.group(2))
    return packages


def main(argv: list[str]) -> int:
    if len(argv) > 2:
        print("用法: coverage_baseline.py [coverage.txt]", file=sys.stderr)
        return 2
    cov_path = Path(argv[1]) if len(argv) == 2 else Path("coverage.txt")
    if not cov_path.exists():
        print(f"coverage_baseline: 找不到覆盖率输出 {cov_path}", file=sys.stderr)
        return 2
    try:
        baseline = json.loads(BASELINE_PATH.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as exc:
        print(f"coverage_baseline: 读取基线失败: {exc}", file=sys.stderr)
        return 2

    measured = parse_coverage(cov_path)
    if not measured:
        print(f"coverage_baseline: 未能从 {cov_path} 解析到任何包覆盖率", file=sys.stderr)
        return 2

    floors: dict[str, float] = baseline.get("packages", {})
    phase_targets: dict[str, float] = baseline.get("phaseTargets", {})
    exempt = tuple(baseline.get("exemptPrefixes", []))
    tolerance = float(baseline.get("tolerance", 0.05))
    new_floor = float(baseline.get("newPackageFloor", 50.0))

    violations: list[str] = []
    checked = 0
    for pkg, floor in sorted(floors.items()):
        if pkg not in measured:
            violations.append(f"{pkg}: 未在覆盖率输出中找到（基线 {float(floor):.1f}%）")
            continue
        checked += 1
        cov = measured[pkg]
        if cov + tolerance < float(floor):
            violations.append(f"{pkg}: {cov:.1f}% < 基线 {float(floor):.1f}%")

    unregistered: list[str] = []
    for pkg, cov in sorted(measured.items()):
        if pkg in floors or pkg.startswith(exempt):
            continue
        unregistered.append(f"{pkg} {cov:.1f}%")
        if cov + tolerance < new_floor:
            violations.append(
                f"{pkg}: 新增包 {cov:.1f}% < 新包下限 {new_floor:.1f}%（补测或在 coverage-baseline.json 登记豁免）"
            )

    print(
        f"coverage baseline: 已登记 {checked}/{len(floors)} 个包，"
        f"实测 {len(measured)} 个包，未登记 {len(unregistered)} 个"
    )
    if unregistered:
        print("未登记包（>= 新包下限即可）: " + ", ".join(unregistered))
    if phase_targets:
        unmet = []
        for pkg, target in sorted(phase_targets.items()):
            cov = measured.get(pkg)
            if cov is not None and cov + tolerance < float(target):
                unmet.append(f"{pkg}: {cov:.1f}% < 阶段目标 {float(target):.1f}%")
        if unmet:
            print("覆盖阶段目标未达（不阻塞基线；基线只防回退，不代表覆盖充分）:")
            for item in unmet:
                print("  - " + item)
        else:
            print("覆盖阶段目标: 全部达到")
    if violations:
        print("覆盖率基线违规:")
        for item in violations:
            print("  - " + item)
        return 1
    print("coverage baseline: OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
