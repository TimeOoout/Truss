# -*- coding: utf-8 -*-
"""Rebuild the Truss application form (申报书) from the newest source copy."""
import copy
import re
import sys

import docx
from docx.table import Table
from docx.text.paragraph import Paragraph

SRC = r"E:\TimeOoout\.Src\Doc\26大创\附件3-1：合肥工业大学大学生创新训练项目申报书.docx"
DST = r"E:\TimeOoout\.Projects\Truss\.doc\附件3-1：合肥工业大学大学生创新训练项目申报书.docx"

W = "{http://schemas.openxmlformats.org/wordprocessingml/2006/main}"


def rewrite(par, segs):
    """Replace every run of `par` with (text, bold) segments, keeping formatting."""
    tmpl_bold = tmpl_norm = tmpl_any = None
    for r in par.runs:
        if tmpl_any is None:
            tmpl_any = r
        if r.bold:
            if tmpl_bold is None:
                tmpl_bold = r
        else:
            if tmpl_norm is None:
                tmpl_norm = r
    for child in list(par._p):
        if child.tag == W + "pPr":
            continue
        par._p.remove(child)
    for text, bold in segs:
        t = tmpl_bold if bold else tmpl_norm
        if t is None:
            t = tmpl_any
        r = par.add_run(text)
        if t is not None and t._element.rPr is not None:
            r._element.insert(0, copy.deepcopy(t._element.rPr))
        r.bold = bold
        rpr = r._element.get_or_add_rPr()
        rf = rpr.find(W + "rFonts")
        if rf is None:
            rf = rpr.makeelement(W + "rFonts", {})
            rpr.insert(0, rf)
        if rf.get(W + "eastAsia") is None:
            rf.set(W + "eastAsia", "宋体")


def set_simple(cell, text):
    par = cell.paragraphs[0]
    if par.runs:
        par.runs[0].text = text
        for r in list(par.runs)[1:]:
            r._element.getparent().remove(r._element)
    else:
        par.add_run(text)


d = docx.Document(SRC)

# ---------------------------------------------------------------- 项目简介
intro = ("本项目针对传统软件开发周期长、功能冗余的问题，提出“轻量化插件组合工作流”新范式。"
         "大语言模型（LLM）生成的插件依赖声明不可信、易引发崩溃，普通用户又无力排查，"
         "为此设计并开发桌面微内核框架 Truss：以 SDK 生成期约束与 TrussGate 安装期修复为双层防线，"
         "结合图论依赖调度与 WASM 沙箱，实现插件按需加载与隔离运行。"
         "项目将交付可运行的框架原型，使大模型生成的插件能被安全安装、组合与运行。")
n_intro = len(re.sub(r"\s", "", intro))
print("INTRO chars(no space) =", n_intro)

basic = d.tables[1]
row = basic.rows[7]
target = None
for c in row.cells:
    tx = c.text.strip()
    if tx and not tx.startswith("项目简介") and tx is not target:
        target = c
        break
if target is None:
    sys.exit("intro cell not found")
pars = target.paragraphs
rewrite(pars[0], [(intro, False)])
for p in pars[1:]:
    if p.text.strip():
        for r in list(p.runs):
            r._element.getparent().remove(r._element)

# ---------------------------------------------------------------- 删除空白成员行
member = d.tables[1]
rows_to_drop = []
for i, r in enumerate(member.rows):
    if i < 9:
        continue
    cells = [c.text.strip() for c in r.cells]
    print("  row", i, [x[:6] for x in cells])
    if all(x == "" for x in cells[2:]):
        rows_to_drop.append(i)
print("BLANK member rows:", rows_to_drop)
trs = [member.rows[i]._tr for i in rows_to_drop]
for tr in trs:
    tr.getparent().remove(tr)

# ---------------------------------------------------------------- 经费预算
budget = d.tables[3]
total_row = budget.rows[2]
print("BUDGET before:", [c.text.strip() for c in total_row.cells])
set_simple(total_row.cells[3], "1950")
set_simple(total_row.cells[4], "2050")

# ---------------------------------------------------------------- 立项依据正文
cell = d.tables[2].rows[0].cells[0]
P = cell.paragraphs

BODY = {
0: [("（1）研究目的", True)],
1: [("随着信息技术的演进，个人与企业的软件需求正变得高度碎片化与个性化。传统的“单体应用"
     "（Monolithic Application）”开发周期长、交付物臃肿，用户常常为使用某一项功能而被迫安装整套庞大的软件。"
     "未来的软件生态，应是由轻量化插件按需组合而成的“工作流（Workflow）”：用户只需描述所需的工作流，"
     "即可由大语言模型（LLM）生成或拼装出对应的插件组合。", False)],
2: [("然而，这种“轻量化插件组合”的愿景面临极大的工程落地挑战：大模型生成的插件在本地运行时，"
     "其依赖声明存在系统性偏差（实证研究显示，生成代码的实际运行时依赖数量平均约为其声明数量的 13.5 倍[1]），"
     "极易引发环境冲突；而普通用户并不具备排查底层配置（如 Manifest）的能力。"
     "现有插件系统（如 VSCode、OSGi）均假设配置由专业开发者编写，缺乏针对“AI 生成物”的兜底治理机制。", False)],
3: [("因此，本项目的核心目的在于：设计并开发一款桌面微内核框架（Truss，核心只保留入口、调度、通信与生命周期管理，业务能力全部外置为插件），"
     "为“轻量化插件工作流”提供底层运行底座。具体目标包括：", False)],
4: [("降低软件开发门槛：通过 SDK 规约限制 LLM 的生成范围，使 LLM 能把自然语言需求转化为安全、标准化的轻量插件，"
     "免去从零开发软件的繁琐。", False)],
5: [("实现动态工作流编排：基于有向无环图（DAG）的依赖调度引擎，实现插件的按需加载、拓扑排序与同层并发，"
     "保障多插件协作的时序正确。", False)],
6: [("提供可信化基础设施：通过 TrussGate 修复算法与 WASM 沙箱，应对 LLM 生成配置不可信的痛点，"
     "确保插件组合工作流的安全运行。", False)],
7: [("（2）研究内容", True)],
8: [("本项目围绕微内核的“规范定义—依赖调度—修复算法—双模式运行时”展开，具体内容包括：", False)],
9: [("(2.1) Truss SDK 规约与 Manifest 解析机制\n", True),
    ("研究如何通过 SDK 屏蔽底层的契约复杂性，设计包含身份、依赖、能力、工具与运行时配置的五段式 Manifest。"
     "通过 SDK 接口，LLM 仅需编写核心业务函数，由 SDK 在编译期自动生成标准 Manifest 与 HTTP 路由，"
     "从源头压缩大模型的幻觉空间，实现“生成即合规”。需要注意的是，SDK 保证的是清单的"
     "结构合法，而非内容完备：LLM 写的业务函数仍可能引用未声明的包，这类偏差留待安装期由 TrussGate 检出。", False)],
10: [("(2.2) 基于 DAG 的微内核依赖调度引擎\n", True),
     ("研究多插件环境下的按需加载机制。将插件系统抽象为有向图，基于 Kahn 算法实现拓扑分层，"
      "确保前置插件通过健康检查（Health Check）后再启动后继插件；基于 Tarjan 算法检测并收缩强连通分量（SCC），"
      "解决循环依赖导致的死锁；研究同层并发控制策略，在资源预算内提升启动效率。", False)],
11: [("(2.3) TrussGate 安装期带预算修复算法（核心算法）\n", True),
     ("将 Manifest 修复形式化为“带预算的图编辑修复问题”。研究三种修复原语（删边、加边、改版本）及其代价评估模型。"
      "在 Native 模式下，SDK 已保证清单结构合法，TrussGate 在此主要承担隐藏依赖的检出：比对代码中实际引用的包与清单声明，"
      "把未声明的引用作为“欠声明边”补入图中。"
      "该问题的决策版本为 NP-complete：单位代价、仅删边的子情形即最小反馈弧集问题，已由 Karp 证明为 NP-complete[2]，"
      "边修改问题族的复杂度分类可参见文献[3]。针对该问题，设计“基于单位代价收益的贪心策略 + 局部搜索优化”"
      "两阶段算法，输出近优的修复计划。TrussGate 最终给出三元判定：无需修复、可修复（输出结构化修复计划）、"
      "不可修复（拒绝安装并给出诊断码与规则 ID）。", False)],
12: [("(2.4) 双模式运行时隔离\n", True),
     ("基于纯 Go 技术栈，实现调度层对底层运行时的解耦。Native 插件由 wazero[4] 运行于 WASM 内存沙箱，"
      "插件侧可用 Extism PDK[5] 编写，具备毫秒级冷启动能力，与宿主进程内通信；External 插件经 os/exec 以独立子进程运行，支持多语言，"
      "通过 localhost HTTP 与微内核通信。两种模式均实现“崩溃不传染、资源不溢出”。", False)],
14: [("（3）国内外研究现状和发展动态", True)],
15: [("(3.1) 国外研究现状\n", True),
     ("国外在插件架构与大模型代码治理方面起步较早。在插件架构上，OSGi（Open Services Gateway initiative）"
      "构建了动态模块系统，但体系体量较大；微软的 VSCode 扩展宿主未提供插件间的依赖解析与调度路径，"
      "其 extensionDependencies 仅为弱约束，实践中很少使用。在 AI 依赖治理方面，部分开源项目（如 agentic-qe 的 ADR-080）"
      "提出在启动前扫描依赖，但定位为 advisory-only（仅告警、不阻塞）[6]；ThemisDB 等自愈架构则侧重运行时的故障恢复。"
      "目前尚无系统在安装阶段对 LLM 生成的 Manifest 实施带预算的自动化图修复。", False)],
16: [("(3.2) 国内研究现状\n", True),
     ("国内在微内核架构与插件生态建设上发展迅速。以 Cordis 为代表的开源框架提供了响应式依赖注入与热重载，"
      "但其核心假设是“Manifest 由人类编写且准确无误”。当前国内针对 AI 辅助编程的研究多集中在提示词（Prompt）优化"
      "与语法纠错，对“代码生成后，本地运行时的依赖配置如何可靠落地”的工程化治理仍较少见。", False)],
17: [("(3.3) 研究现状总结\n", True),
     ("综合来看，现有系统要么缺乏依赖调度（如 VSCode），要么假设输入绝对良构（如 OSGi、Cordis），"
      "要么仅告警而不修复（如 ADR-080）。面对 LLM 生成场景下“配置极易出错且用户无力修复”的结构性缺陷，"
      "上述方案均难以覆盖。本项目将图编辑修复理论引入微内核安装环节，弥补了这一空缺。", False)],
18: [("参考文献：", False)],
25: [("（4）创新点与项目特色", True)],
26: [("(4.1) 创新点", True)],
27: [("机制创新（双层防线协同）：", True),
     ("首次把“SDK 生成期约束”与“TrussGate 安装期图修复”组合成前后衔接的双层防线，并把修复前置到调度链之前。"
      "SDK 约束清单的形态，TrussGate 负责检出隐藏依赖、补齐语义缺口，两者分工明确而非重复劳动。"
      "不同于传统插件框架“只报错、不修复”的做法，本方案在大模型生成到插件落地的链路上形成双层防护。", False)],
28: [("算法场景化：", True),
     ("将经典的带预算图编辑修复问题应用于“插件依赖图”这一特定异构场景（区分硬依赖与软依赖、识别幻影节点），"
      "结合贪心与局部搜索，输出工程可用的近优修复计划。", False)],
29: [("架构创新（轻量运行与并发调度）：", True),
     ("不依赖 WebView，主进程以纯 Go 实现，框架体积控制在 10 MB 以内、上限 15 MB；"
      "双模式运行时统一在同一抽象接口之下，兼顾性能与隔离。", False)],
30: [("(4.2) 项目特色", True)],
31: [("面向未来的工作流范式：", True),
     ("以微内核架构支持插件拼装，践行“软件即工作流”的思路。产品形态上，Truss 是一个面向普通用户的软件中心——"
      "用户按需安装插件，框架自动解析依赖并组合成工作流，用户无需理解清单与依赖图；"
      "生成插件的大模型与 agent 位于框架之外，框架只负责承载与治理。", False)],
32: [("极客原生与极简主义：", True),
     ("核心链路基于纯 Go 语言，无重型运行时依赖；无 GUI 负担，以后台守护进程常驻，通过系统托盘管理，资源占用较低。", False)],
33: [("高扩展的生态视野：", True),
     ("依赖图调度与 WASM 沙箱支持多语言插件混合开发，可作为个人 AI 工具的生态底座；"
      "未来可逐步扩展为开源插件社区与分发市场，本项目暂不涉及。", False)],
35: [("（5）技术路线、拟解决的问题及预期成果"
      "（调研报告、研究论文、申请专利、研制产品、开发软件、竞赛获奖等）", False)],
36: [("(5.1) 技术路线", True)],
37: [("数据与交互层：", True),
     ("基于标准库 net/http 构建轻量 HTTP 入口，对外提供安装、调用与事件流接口，接收外部输入信封，封装后交由核心引擎；"
      "另附演示用单页前端，用于答辩与联调。", False)],
38: [("鉴权与修复层（TrussGate）：", True), ("校验 Manifest 合法性，利用贪心算法剔除幻影边，输出修复计划。", False)],
39: [("调度与通信层（Truss Core）：", True),
     ("维护 DAG 依赖图，进行 Kahn 分层与 Tarjan 缩点；管理实例生命周期，充当插件间通信的微内核总线。", False)],
40: [("执行层（Runtime）：", True),
     ("Native 插件交由 wazero 在进程内加载 WASM 模块；External 插件交由 os/exec 启动独立子进程。", False)],
41: [("(5.2) 拟解决的问题", True)],
42: [("应对 LLM 生成依赖的结构性失真：", True),
     ("通过结构化反馈与 TrussGate 拦截，将无法运行的插件自动修复或明确拒绝安装，保护宿主系统。", False)],
43: [("化解复杂拓扑下的启动时序冲突：", True),
     ("处理循环依赖与启动顺序混乱，确保任务按需、有序、并发执行。", False)],
44: [("保障多语言插件的安全隔离：", True),
     ("避免恶意或存在缺陷的插件直接导致主进程崩溃，实现安全的工作流拼装。", False)],
45: [("(5.3) 预期成果", True)],
46: [("交付一套可运行的 Truss 桌面微内核框架源码，含软件中心演示前端（代码完全开源至 GitHub）。", False)],
47: [("提交软件著作权申请 1 项。", False)],
48: [("撰写并投稿系统/实证类学术论文 1 篇（目标 CCF C 类会议或 EI 收录会议）。", False)],
50: [("（6）项目研究进度安排（查阅资料、开题报告、实验研究、研制开发、中期检查、撰写研究论文和总结报告、"
      "填写结题表、参加结题答辩和成果推广等）", False)],
51: [("2027.01 - 2027.03（架构与规约）：", True),
     ("完成系统总体架构设计，定义 Manifest Schema 与输入/输出数据信封；完成基础 DAG 建图与单元测试。", False)],
52: [("2027.04 - 2027.06（调度与拓扑）：", True),
     ("实现 Kahn 拓扑排序、Tarjan 环检测与调度器骨架；在模拟插件上验证分层启动。", False)],
53: [("2027.07 - 2027.09（TrussGate 与修复算法）：", True),
     ("开发 TrussGate 静态校验规则与带预算图修复算法；验证 External 子进程通信链路；完成中期检查报告。", False)],
54: [("2027.10 - 2027.12（WASM 与实验集成）：", True),
     ("重点攻关 WASM 运行时链路（基于 wazero），完成双模式调度集成；开展 LLM 生成实验，采集可修复率与收敛轮数等数据。", False)],
55: [("2028.01 - 2028.03（论文与结题）：", True),
     ("整理实验数据，撰写学术论文并投稿；整理代码，申请软件著作权。", False)],
56: [("2028.04 - 2028.05（答辩准备）：", True), ("准备结题材料，填写结题表，参加结题答辩。", False)],
58: [("（7）已有基础（选填）", True)],
59: [("1. 与本项目有关的研究积累和已取得的成绩", True)],
60: [("底层架构与进程管理经验：", True),
     ("曾独立设计并开源 Minecraft 启动器（RedStone Launcher）。该项目基于 Golang 与 Gin 框架，"
      "采用“Framework + Core”解耦设计，实现了网络通信层、下载组件与进程调度组件的分离。"
      "其架构思路与 Truss 的“微内核 + 依赖调度”高度一致，为本项目的架构设计积累了直接的实践经验。", False)],
61: [("并发控制与性能调优能力：", True),
     ("在 RedStone Launcher 项目中，针对海量零碎文件下载的痛点，独立完成了下载器的四次迭代"
      "（从单线程、多线程、分片下载到多核优化），掌握了 Go 语言的 goroutine 并发模型、子进程启动与实时日志采集技术，"
      "显著降低了下载失败率与重试率，性能指标接近主流工业级启动器。"
      "这为 Truss 中 WASM 沙箱管理、插件同层并发控制与 External 子进程调度打下了基础。", False)],
62: [("接口封装与数据解析能力：", True),
     ("曾独立开发与维护基于 Python requests 的非官方有道词典接口（TYI），使用 lxml 与 XPath 重构了 32 组数据解析模块，"
      "完成了高内聚、低耦合的接口标准化封装，积累了异常处理与接口规范设计经验，"
      "可应对 TrussGate 中 Manifest 的解析与校验工作。", False)],
63: [("相关成果：", False)],
64: [("[7] 杭嘉宇. 基于 Golang 的 Minecraft 启动器（RedStone Launcher）开发与拓展研究[R]. "
      "开源项目技术报告, 2024. https://github.com/TimeOoout/RedStone-Launcher.", False)],
65: [("[8] 杭嘉宇. 基于 requests 的 TYI（TO's Youdao Interface）开发、维护与拓展研究[R]. "
      "开源项目技术报告, 2024. https://github.com/TimeOoout/TYI.", False)],
67: [("2. 已具备的条件、尚缺少的条件及解决方法", True)],
69: [("（1）技术资源储备：", True),
     ("已具备完整的 Truss 微内核架构设计文档；使用 Go 原生工具链进行模块化开发与单元测试（纯 Go、零 CGO，本地构建简单）；"
      "掌握 Gin 框架进行轻量级 HTTP 服务开发；可配置并调用主流大模型 API 辅助生成测试数据；"
      "具备独立完成从需求分析、架构设计到代码落地、性能压测的全流程能力。", False)],
70: [("（2）缺少大规模 LLM 接口调用资金用于实验：", True),
     ("本项目需要大量调用大模型 API，生成 External 插件的手写配置与 Native 插件的业务代码。"
      "大模型极易产生幻影依赖、版本错乱，或在代码中隐藏未声明的依赖，需要大量此类“病态样本”"
      "来检验 TrussGate 的检测与修复能力。\n", False),
     ("解决方法：前期使用有免费额度或可本地部署的开源模型（如 DeepSeek、Llama 本地量化模型）批量跑通测试管线；"
      "中后期利用大创项目获批的经费购买商业 API 额度，开展更充分的交叉对比实验。", False)],
71: [("（3）WASM（WebAssembly）底层开发经验尚浅：", True),
     ("此前主要基于传统 OS 进程调度，对 wazero 内存沙箱与 WebAssembly 线性内存的交互缺乏实战经验。\n", False),
     ("解决方法：查阅 wazero 官方文档与 Extism PDK 示例，从编写最基础的 WASM 插件 Demo 入手，"
      "先验证“加载 → 初始化 → 宿主函数调用”的最小链路；遇到问题时借助大模型进行代码审查与逻辑纠错，"
      "确保双模式运行时顺利集成。", False)],
72: [("（4）学术论文撰写与发表经验不足：", True),
     ("虽有编写技术报告的经验，但在系统性论文的写作规范与学术表达上缺乏经验。\n", False),
     ("解决方法：在导师指导下精读目标会议（如 CCF C 类会议）的录用论文，学习其问题定义、实验设计与图表规范；"
      "将代码实现与论文撰写同步推进，以扎实的系统数据与实验对比弥补写作经验的不足。", False)],
}

for idx, segs in BODY.items():
    rewrite(P[idx], segs)

# ---------------------------------------------------------------- 参考文献
REFS = [
    "[1] VANGALA B P, ADIBIFAR A, MALIK T, et al. AI-generated code is not reproducible (yet): an empirical "
    "study of dependency gaps in LLM-based coding agents[J/OL]. arXiv preprint arXiv:2512.22387, 2025"
    "[2026-12-09]. https://arxiv.org/abs/2512.22387.",
    "[2] KARP R M. Reducibility among combinatorial problems[M]//MILLER R E, THATCHER J W. "
    "Complexity of Computer Computations. New York: Plenum Press, 1972: 85-103.",
    "[3] NATANZON A, SHAMIR R, SHARAN R. Complexity classification of some edge modification problems[J]. "
    "Discrete Applied Mathematics, 2001, 113(1): 109-128.",
    "[4] TETRATE. wazero: the zero dependency WebAssembly runtime for Go developers[EB/OL]. "
    "[2026-12-09]. https://wazero.io/.",
    "[5] EXTISM. Extism Go PDK: a framework for building WebAssembly plugins[EB/OL]. "
    "[2026-12-09]. https://github.com/extism/go-pdk.",
    "[6] AQE Architecture Team. ADR-080: agent dependency intelligence[EB/OL]. [2026-12-09]. "
    "https://github.com/proffesor-for-testing/agentic-qe/blob/26a2e2bf7e19d6062e833ab1895779a6bad89330/"
    "docs/implementation/adrs/ADR-080-agent-dependency-intelligence.md.",
]

ref_pars = [P[i] for i in range(19, 24)]
orig_last = copy.deepcopy(ref_pars[-1]._p)
ref_pars[-1]._p.addnext(orig_last)
ref_pars.append(Paragraph(orig_last, cell))
for par, txt in zip(ref_pars, REFS):
    rewrite(par, [(txt, False)])

# ---------------------------------------------------------------- 承诺书落款日期
SIGN_RE = re.compile(r"2026\s*年\s*12\s*月\s*7\s*日")
changed = 0
for t in d.tables:
    for row in t.rows:
        for c in row.cells:
            for par in c.paragraphs:
                if SIGN_RE.search(par.text):
                    rewrite(par, [(SIGN_RE.sub("2026 年 12 月 9 日", par.text), False)])
                    changed += 1
print("SIGN date replaced:", changed)

STAGING = r"E:\TimeOoout\.Projects\Truss\scripts\申报书_待替换.docx"

saved = DST
try:
    d.save(DST)
except PermissionError:
    saved = STAGING
    d.save(STAGING)
print("SAVED", saved)

# ---------------------------------------------------------------- verify
chk = docx.Document(saved)
c = chk.tables[2].rows[0].cells[0]
print("PARAS", len(c.paragraphs))
for i, p in enumerate(c.paragraphs):
    if p.text.strip():
        print("[%02d] %s" % (i, p.text.replace("\n", " ⏎ ")[:110]))
print("INTRO", [len(re.sub(r"\s", "", p.text)) for p in chk.tables[1].rows[7].cells[-1].paragraphs])
print("MEMBER ROWS", len(chk.tables[1].rows))
print("BUDGET", [x.text.strip() for x in chk.tables[3].rows[2].cells])
