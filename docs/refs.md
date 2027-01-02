# 外部引用与数据来源

> 对应版本：v2.7.11-alpha（最后核对 2027-01-02）

> 本文件只记录**不是本项目实测**的数据，以及它们各自支撑哪句结论。
> 目的是防止“引用”和“实测”在文档里混着写。

## 1. LLM 生成代码的依赖缺口

- **标题**：AI-Generated Code Is Not Reproducible (Yet): An Empirical Study of Dependency Gaps in LLM-Based Coding Agents
- **编号**：[arXiv:2512.22387](https://arxiv.org/abs/2512.22387)（cs.SE，2025-12；另有 ACM 版 DOI [10.1145/3820002.3828581](https://doi.org/10.1145/3820002.3828581)，同文 ACM 版副标题为 “Execution Reliability”）
- **规模**：3 个编码 agent（Claude Code、OpenAI Codex、Gemini）× 300 个项目（100 个标准 prompt，Python / JavaScript / Java）
- **被引用的两个数**：
  - 只有 **68.3%** 的项目能在干净环境用声明的依赖跑通（Python 89.2%，Java 44.0%）；
  - 从“声明依赖”到“实际运行时依赖”平均膨胀 **13.5 倍**。
- **支撑的结论**：`docs/positioning.md` §二“AI 生成的插件/项目声明系统性不可信”（13.5 倍、68.3%）。

## 2. 包幻觉（package hallucination）

- **标题**：We Have a Package for You! A Comprehensive Analysis of Package Hallucinations by Code Generating LLMs
- **编号**：[arXiv:2406.10279](https://arxiv.org/abs/2406.10279)（2024-06）
- **规模**：16 个代码生成模型（Python 16 个 / JavaScript 14 个，共 30 组测试）× 576,000 个生成样本
- **关键数字**：总体 **19.7%** 的生成包是幻觉；闭源模型平均 **5.2%**，开源模型平均 **21.7%**。
- **支撑的结论**：申报书里“包幻觉是生成范式的结构性问题，不是换个强模型就能解决”。

## 3. 本项目自己的实验（可复现）

- **消融实验**：`go test -tags eval -run TestAblation -v ./internal/contract/repair`
  → 190 组样本，183 组三策略交集；贪心均值 6.311、加局部搜索后 6.262，**0 组劣于穷举最优**。
  详见 `docs/repair-eval.md`。
- **能力证据**：Go 目标的 `truss build` 扫源码写 `observed.capabilitiesUsed`，安装期由 Gate 用 G-006 校验。
  这部分没有“论文数字”，只有机制；演示见 `docs/demo.md` 第 3 步。

## 使用约定

写论文时：

- 引用第 1、2 节的数字 → 必须带编号，且**不要**写成“我们实测”；
- 引用第 3 节 → 必须给出可复现命令；
- 新加外部数据 → 先在本文件登记，再引用。
