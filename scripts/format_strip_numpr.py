# -*- coding: utf-8 -*-
"""去掉「研究目的具体目标」与「预期成果」两组段落的 Word 自动编号。

这两组同时存在两种编号：模板遗留的自动编号（numPr）和本脚本补的文本编号，
渲染时会显示成「（1）（1）」。保留文本编号（可被纯文本提取识别），
删除自动编号。
"""
import docx
from docx.oxml.ns import qn

DOC = r"E:\TimeOoout\.Projects\Truss\.doc\附件3-1：合肥工业大学大学生创新训练项目申报书.docx"

Q_PPR = qn("w:pPr")
Q_NUMPR = qn("w:numPr")

# 需要清理的段落下标（写作前已核对）
TARGETS = {4, 5, 6, 51, 52, 53}


def main():
    d = docx.Document(DOC)
    cell = d.tables[2].rows[0].cells[0]

    removed = []
    for i, par in enumerate(cell.paragraphs):
        if i not in TARGETS:
            continue
        pPr = par._p.find(Q_PPR)
        if pPr is None:
            continue
        numPr = pPr.find(Q_NUMPR)
        if numPr is None:
            continue
        pPr.remove(numPr)
        removed.append((i, par.text.strip()[:32]))

    d.save(DOC)

    print("=== 已移除自动编号 ===")
    for i, t in removed:
        print(f"  [{i:02d}] {t}")
    print(f"共 {len(removed)} 处。")


if __name__ == "__main__":
    main()
