# -*- coding: utf-8 -*-
"""按「一、/ 1. / 1.1 / （1）」四级体系重新排版申报书。

只做三件事：改编号、设首行缩进、删空段落。不改正文文字与字体。
"""
import copy
import re
import shutil

import docx
from docx.shared import Pt
from docx.text.paragraph import Paragraph

DOC = r"E:\TimeOoout\.Projects\Truss\.doc\附件3-1：合肥工业大学大学生创新训练项目申报书.docx"
BAK = r"E:\TimeOoout\.Projects\Truss\.doc\附件3-1_排版前备份.docx"
W = "{http://schemas.openxmlformats.org/wordprocessingml/2006/main}"

# 二级标题的识别关键词（原来的「（1）研究目的」这类）
TOP_TITLES = (
    "研究目的",
    "研究内容",
    "国内外研究现状",
    "创新点与项目特色",
    "技术路线",
    "项目研究进度安排",
    "已有基础",
)

# 需要补四级编号「（1）（2）（3）」的并列条目（按出现顺序）
ITEM_GROUPS = [
    ["降低软件开发门槛", "实现动态工作流编排", "提供可信化基础设施"],
    ["交付一套可运行的 Truss", "提交软件著作权申请", "撰写并投稿"],
]

changes = []  # (旧, 新, 类型)


def rewrite(par, text, bold):
    """用单一 run 重写段落，保留原有字体字号，显式设置是否加粗。"""
    tmpl = par.runs[0] if par.runs else None
    for child in list(par._p):
        if child.tag == W + "pPr":
            continue
        par._p.remove(child)

    r = par.add_run(text)
    if tmpl is not None and tmpl._element.rPr is not None:
        r._element.insert(0, copy.deepcopy(tmpl._element.rPr))
    r.bold = bold

    rpr = r._element.get_or_add_rPr()
    rf = rpr.find(W + "rFonts")
    if rf is None:
        rf = rpr.makeelement(W + "rFonts", {})
        rpr.insert(0, rf)
    if rf.get(W + "eastAsia") is None:
        rf.set(W + "eastAsia", "宋体")


def set_indent(par, points):
    par.paragraph_format.first_line_indent = Pt(points)


def classify(head):
    """识别标题并返回新编号文本与层级；不是标题则返回 (原文, None)。"""
    h = head.strip()

    # 二级：（1）研究目的 → 1. 研究目的
    m = re.match(r"^[（(](\d)[）)]\s*(.+)$", h)
    if m and any(m.group(2).startswith(k) for k in TOP_TITLES):
        return f"{m.group(1)}. {m.group(2)}", 2

    # 三级：(2.1) xxx → 2.1 xxx
    m = re.match(r"^[（(](\d)\.(\d)[）)]\s*(.+)$", h)
    if m:
        return f"{m.group(1)}.{m.group(2)} {m.group(3)}", 3

    # 「已有基础」下的两条：1. xxx → 7.1 xxx
    m = re.match(r"^(\d)\.\s*(.+)$", h)
    if m and (m.group(2).startswith("与本项目有关") or m.group(2).startswith("已具备的条件")):
        return f"7.{m.group(1)} {m.group(2)}", 3

    return h, None


def number_item(text):
    """给指定并列条目补上 （1）（2）（3）。"""
    t = text.strip()
    for group in ITEM_GROUPS:
        for i, prefix in enumerate(group, start=1):
            if t.startswith(prefix) and not re.match(r"^[（(]\d[）)]", t):
                return f"（{i}）{t}"
    return text


def main():
    shutil.copy2(DOC, BAK)

    d = docx.Document(DOC)
    cell = d.tables[2].rows[0].cells[0]

    for par in list(cell.paragraphs):
        text = par.text
        if not text.strip():
            continue

        if "\n" in text:
            head, body = text.split("\n", 1)
            new_head, level = classify(head)
            if level:
                rewrite(par, new_head, True)
                set_indent(par, 0)
                changes.append((head.strip(), new_head, "标题"))

                # 标题与正文拆成两个独立段落
                new_el = copy.deepcopy(par._p)
                par._p.addnext(new_el)
                bp = Paragraph(new_el, par._parent)
                rewrite(bp, body.strip(), False)
                set_indent(bp, 24)
            else:
                # 没有标题却带换行的，统一成一段正文
                rewrite(par, text.replace("\n", ""), False)
                set_indent(par, 24)
            continue

        new_head, level = classify(text)
        if level:
            rewrite(par, new_head, True)
            set_indent(par, 0)
            if text.strip() != new_head:
                changes.append((text.strip(), new_head, "标题"))
        else:
            new_text = number_item(text)
            if new_text != text:
                changes.append((text.strip(), new_text.strip(), "补编号"))
                rewrite(par, new_text, False)
            set_indent(par, 24)

    # 删除正文内的空段落
    removed = 0
    for par in list(cell.paragraphs):
        if par.text.strip():
            continue
        par._p.getparent().remove(par._p)
        removed += 1

    d.save(DOC)

    print("=== 编号改动 ===")
    for old, new, kind in changes:
        print(f"[{kind}] {old[:42]}  →  {new[:42]}")
    print(f"\n共 {len(changes)} 处编号调整，删除空段落 {removed} 个。")

    # 保存后重新读取，打印最终结构
    chk = docx.Document(DOC)
    c2 = chk.tables[2].rows[0].cells[0]
    print("\n=== 排版后结构 ===")
    for i, p in enumerate(c2.paragraphs):
        t = p.text.strip()
        if not t:
            continue
        ind = p.paragraph_format.first_line_indent
        ind_pt = int(ind.pt) if ind is not None else 0
        head = t.split("\n")[0][:46]
        print(f"[{i:02d}] 缩进={ind_pt:>2}  {head}")


if __name__ == "__main__":
    main()
