# -*- coding: utf-8 -*-
"""精确修正两条二级标题的写法（不碰其他任何段落）。

文档里 `1.研究目的`、`2.研究内容` 在排版前就已是无空格、未加粗的状态。
上一版用通用正则批量处理，误伤了 2027 日期行——这里改为精确文本匹配。
"""
import copy

import docx
from docx.shared import Pt

DOC = r"E:\TimeOoout\.Projects\Truss\.doc\附件3-1：合肥工业大学大学生创新训练项目申报书.docx"
W = "{http://schemas.openxmlformats.org/wordprocessingml/2006/main}"

TARGETS = {
    "1.研究目的": "1. 研究目的",
    "2.研究内容": "2. 研究内容",
}


def rewrite(par, text):
    tmpl = par.runs[0] if par.runs else None
    for child in list(par._p):
        if child.tag == W + "pPr":
            continue
        par._p.remove(child)

    r = par.add_run(text)
    if tmpl is not None and tmpl._element.rPr is not None:
        r._element.insert(0, copy.deepcopy(tmpl._element.rPr))
    r.bold = True

    rpr = r._element.get_or_add_rPr()
    rf = rpr.find(W + "rFonts")
    if rf is None:
        rf = rpr.makeelement(W + "rFonts", {})
        rpr.insert(0, rf)
    if rf.get(W + "eastAsia") is None:
        rf.set(W + "eastAsia", "宋体")


def main():
    d = docx.Document(DOC)
    cell = d.tables[2].rows[0].cells[0]

    fixed = []
    for par in cell.paragraphs:
        t = par.text.strip()
        if t in TARGETS:
            rewrite(par, TARGETS[t])
            par.paragraph_format.first_line_indent = Pt(0)
            fixed.append((t, TARGETS[t]))

    d.save(DOC)

    print("=== 精确修正 ===")
    for old, new in fixed:
        print(f"  {old}  →  {new}")
    print(f"共 {len(fixed)} 处。")

    chk = docx.Document(DOC)
    c2 = chk.tables[2].rows[0].cells[0]
    print("\n=== 全部标题检查 ===")
    for i, p in enumerate(c2.paragraphs):
        t = p.text.strip()
        if not t:
            continue
        first = t.split("）")[0][:12]
        # 只打印看起来像标题的：以数字点开头且较短
        if len(t) < 60 and (t[0].isdigit() and "." in t[:4] and not t[:4].startswith("20")):
            ind = p.paragraph_format.first_line_indent
            print(f"[{i:02d}] 缩进={int(ind.pt) if ind else 0:>2} 加粗={p.runs[0].bold if p.runs else None} | {t[:44]}")
    print("\n=== 日期行检查（应保持缩进 24）===")
    for i, p in enumerate(c2.paragraphs):
        t = p.text.strip()
        if t.startswith("20") and "." in t[:6]:
            ind = p.paragraph_format.first_line_indent
            print(f"[{i:02d}] 缩进={int(ind.pt) if ind else 0:>2} | {t[:40]}")


if __name__ == "__main__":
    main()
