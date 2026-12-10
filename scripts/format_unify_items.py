# -*- coding: utf-8 -*-
"""统一四级编号为「（1）（2）（3）」。

文档里剩余的 Word 自动编号格式不统一：
  - numId 3/4/6/9 → "1." 十进制
  - numId 5/8     → "•" 项目符号
  - numId 11      → "(%1)" 已在上一脚本处理

处理方式：一律去掉自动编号，改为显式文本编号；进度安排（numId 8）
保留日期作为标签，不加数字编号（日期本身已经是顺序标记）。
"""
import copy
import re

import docx
from docx.oxml.ns import qn
from docx.shared import Pt

DOC = r"E:\TimeOoout\.Projects\Truss\.doc\附件3-1：合肥工业大学大学生创新训练项目申报书.docx"

Q_PPR = qn("w:pPr")
Q_NUMPR = qn("w:numPr")
Q_NUMID = qn("w:numId")
Q_VAL = qn("w:val")

# 进度安排：不加数字编号
NO_NUMBER_GROUP = {"8"}


def rewrite(par, text):
    tmpl = par.runs[0] if par.runs else None
    for child in list(par._p):
        if child.tag == Q_PPR:
            continue
        par._p.remove(child)

    r = par.add_run(text)
    if tmpl is not None and tmpl._element.rPr is not None:
        r._element.insert(0, copy.deepcopy(tmpl._element.rPr))
    r.bold = False

    rpr = r._element.get_or_add_rPr()
    rf = rpr.find(qn("w:rFonts"))
    if rf is None:
        rf = rpr.makeelement(qn("w:rFonts"), {})
        rpr.insert(0, rf)
    if rf.get(qn("w:eastAsia")) is None:
        rf.set(qn("w:eastAsia"), "宋体")


def main():
    d = docx.Document(DOC)
    cell = d.tables[2].rows[0].cells[0]

    groups = {}
    for par in cell.paragraphs:
        pPr = par._p.find(Q_PPR)
        if pPr is None:
            continue
        numPr = pPr.find(Q_NUMPR)
        if numPr is None:
            continue
        numId = numPr.find(Q_NUMID)
        nid = numId.get(Q_VAL) if numId is not None else ""
        groups.setdefault(nid, []).append(par)

    numbered = []
    for nid, pars in groups.items():
        for i, par in enumerate(pars, start=1):
            pPr = par._p.find(Q_PPR)
            pPr.remove(pPr.find(Q_NUMPR))

            text = par.text.strip()
            if nid in NO_NUMBER_GROUP:
                if text.startswith("•"):
                    rewrite(par, text.lstrip("• ").strip())
                par.paragraph_format.first_line_indent = Pt(24)
                continue

            if not re.match(r"^[（(]\d[）)]", text):
                rewrite(par, f"（{i}）{text}")
                numbered.append((nid, i, text[:34]))
            par.paragraph_format.first_line_indent = Pt(24)

    d.save(DOC)

    print("=== 补充的四级编号 ===")
    for nid, i, t in numbered:
        print(f"  numId={nid} （{i}）{t}")
    print(f"共 {len(numbered)} 处。")


if __name__ == "__main__":
    main()
