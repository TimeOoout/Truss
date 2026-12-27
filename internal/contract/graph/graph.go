// Package graph 把一组插件清单构造成有向依赖图，并提供拓扑分层、环检测与幻影节点检测。
//
// 这一层是整个项目的算法底座，设计上刻意保持「纯」：
//   - 不 import 任何网络、进程、WASM、文件系统包；
//   - 输入只是内存中的 manifest.Manifest 切片，输出只是字符串/切片；
//   - 因此 go test 能在毫秒级跑完几百个用例，论文实验也全部在这一层出数据。
//
// 图的语义约定（很重要，后续 Gate 的修复算法依赖它）：
//
//	节点 = 插件，标识为 "publisher/name@version"（无 publisher 时退回 "name@version"）
//	边   = 依赖声明，方向是「依赖方 → 被依赖方」
//
// 也就是说，A 依赖 B 时，边是 A→B，而拓扑分层时 B 必须排在 A 前面。
// 本文件（graph.go）：把清单建成有向图，实现拓扑分层、环检测、幻影节点检测。
//
// truss: v1.0.9-beta.2
package graph

import (
	"fmt"
	"sort"

	"github.com/TimeOoout/truss/internal/contract/manifest"
)

// Kind 是边的类型。
//
// 硬依赖缺失会导致插件无法启动，软依赖缺失只是功能降级。
// 这个区别既影响调度（软依赖不阻塞启动），也影响修复代价（删硬边比删软边贵）。
type Kind int

const (
	// Hard 表示硬依赖：不满足就不能装/不能启动。
	Hard Kind = iota
	// Soft 表示软依赖：不满足时降级运行。
	Soft
)

func (k Kind) String() string {
	if k == Hard {
		return "hard"
	}
	return "soft"
}

// Node 是图上的一个插件节点。
type Node struct {
	ID       string
	Name     string
	Version  manifest.Version
	Manifest *manifest.Manifest
}

// Edge 是一条依赖边。
type Edge struct {
	From string // 依赖方
	To   string // 被依赖方
	Kind Kind

	// Range 是原始声明的版本范围，保留下来供修复算法判断「能不能改版本」。
	Range manifest.Range
}

// Phantom 描述一条指向不存在节点的边（也就是「幻影节点」）。
//
// 之所以不把它直接丢掉，是因为修复算法需要知道：从哪个节点、删哪条边、
// 或者补装哪个插件。丢掉了就没法生成修复计划。
type Phantom struct {
	From  string
	Name  string
	Range string
	Kind  Kind

	// OnFailure 是声明里的降级策略，原样带出来给 Gate 判定严重级别用。
	//
	// 图这一层不解释它（那是 Gate 的职责），但必须传递：否则 Gate 只能
	// 按 Kind 猜，而 soft+ignore 和 soft+degrade 的严重级别不同。
	OnFailure string

	// NameExists 表示「这个名字的插件存在，只是版本不满足」。
	//
	// 这个区分对修复算法很关键：
	//   - NameExists == false → 幻影节点，只能删边或补装，属于 G-002；
	//   - NameExists == true  → 版本不匹配，优先考虑改版本声明，属于 G-003。
	// 二者的修复代价和操作完全不同，所以必须在建图时就记下来。
	NameExists bool
}

// Graph 是构造好的依赖图。
type Graph struct {
	nodes  map[string]*Node
	byName map[string][]*Node
	edges  map[string]map[string]Edge // from -> to -> edge
	rev    map[string][]string        // to -> [from]，用于拓扑分层
	phant  []Phantom
}

// Build 从清单列表构造依赖图。
//
// 同一名字允许多个版本同时存在（节点按 name@version 区分），但依赖解析时
// 会挑选满足版本范围的最高版本——这样即使安装了两个版本，行为也是确定的。
func Build(manifests []*manifest.Manifest) (*Graph, error) {
	g := &Graph{
		nodes:  make(map[string]*Node, len(manifests)),
		byName: make(map[string][]*Node, len(manifests)),
		edges:  make(map[string]map[string]Edge, len(manifests)),
		rev:    make(map[string][]string, len(manifests)),
	}

	// 先建节点，再连边：依赖解析要求所有节点都已存在，否则无法区分
	// 「幻影节点」和「顺序问题」。
	for _, m := range manifests {
		v, err := manifest.ParseVersion(m.Declared.Version)
		if err != nil {
			return nil, fmt.Errorf("构建依赖图: 插件 %q 版本号非法: %w", m.Declared.Name, err)
		}
		id := manifest.NodeIDFor(m)
		if _, dup := g.nodes[id]; dup {
			return nil, fmt.Errorf("构建依赖图: 插件 %s 重复出现", id)
		}
		n := &Node{ID: id, Name: m.Declared.Name, Version: v, Manifest: m}
		g.nodes[id] = n
		g.byName[n.Name] = append(g.byName[n.Name], n)
		if pid := manifest.PluginID(m); pid != n.Name {
			// Dependency short names keep working; a publisher-qualified
			// reference (publisher/name) resolves to the exact provider.
			g.byName[pid] = append(g.byName[pid], n)
		}
	}

	for _, m := range manifests {
		from := manifest.NodeIDFor(m)
		if err := g.link(from, m.Declared.Dependencies.Hard, Hard); err != nil {
			return nil, err
		}
		if err := g.link(from, m.Declared.Dependencies.Soft, Soft); err != nil {
			return nil, err
		}
	}

	return g, nil
}

// link 把一类依赖挂到图上；解析不到的记为幻影。
func (g *Graph) link(from string, deps []manifest.Dependency, kind Kind) error {
	for _, dep := range deps {
		r, err := manifest.ParseRange(dep.VersionRange)
		if err != nil {
			return fmt.Errorf("构建依赖图: %s 的依赖 %q 版本范围非法: %w", from, dep.Name, err)
		}

		target, ok := g.resolve(dep.Name, r)
		if !ok {
			// 解析不到不是错误——这正是缺陷本身，交给 Gate 去修。
			// 但要区分「没这个插件」和「有插件但版本不满足」：
			// 后者修的是版本号，前者修的是边，代价和操作都不一样。
			_, nameExists := g.byName[dep.Name]
			g.phant = append(g.phant, Phantom{
				From: from, Name: dep.Name, Range: dep.VersionRange, Kind: kind,
				OnFailure: dep.OnFailure, NameExists: nameExists,
			})
			continue
		}
		// 自依赖不在这里悄悄丢掉：manifest.Validate 已经拒绝过（M-010），
		// 但图这一层必须如实反映「声明了什么」。丢掉它会让 Gate 看不到缺陷，
		// 而保留它则会让 Layers/Cycles 正常报出这个环。
		g.addEdge(Edge{From: from, To: target, Kind: kind, Range: r})
	}
	return nil
}

// addEdge 加一条边；同一对节点间的硬依赖优先于软依赖（硬依赖蕴含软依赖）。
func (g *Graph) addEdge(e Edge) {
	adj, ok := g.edges[e.From]
	if !ok {
		adj = make(map[string]Edge)
		g.edges[e.From] = adj
	}
	if old, exists := adj[e.To]; exists && old.Kind == Hard {
		return // 已经是硬边，软边不再覆盖
	}
	adj[e.To] = e
	g.rev[e.To] = append(g.rev[e.To], e.From)
}

// resolve 在已安装的节点里挑一个满足版本范围的最高版本。
//
// 之所以挑最高版本而不是随便挑一个：依赖声明的语义是「至少这个版本」，
// 装了的插件里版本越高越可能满足。
func (g *Graph) resolve(name string, r manifest.Range) (string, bool) {
	var best *Node
	for _, n := range g.byName[name] {
		if !r.Contains(n.Version) {
			continue
		}
		if best == nil || n.Version.Compare(best.Version) > 0 {
			best = n
		}
	}
	if best == nil {
		return "", false
	}
	return best.ID, true
}

// Nodes 返回全部节点，按 ID 排序以保证遍历顺序稳定（测试依赖这一点）。
func (g *Graph) Nodes() []*Node {
	out := make([]*Node, 0, len(g.nodes))
	for _, n := range g.nodes {
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Edges 返回全部边，按 (From, To) 排序。
func (g *Graph) Edges() []Edge {
	out := make([]Edge, 0)
	for _, adj := range g.edges {
		for _, e := range adj {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].From != out[j].From {
			return out[i].From < out[j].From
		}
		return out[i].To < out[j].To
	})
	return out
}

// InnerEdges 返回两端都落在给定节点集合内的边，按 (From, To) 排序。
//
// 用途是「破环候选」：一个强连通分量内部的任意一条边都可能是破环的切口。
// 之所以需要它，是因为 SCC 只告诉我们「哪些点互相可达」，不告诉我们
// 它们之间具体有哪些边——按节点顺序去猜边会猜错。
func (g *Graph) InnerEdges(nodes []string) []Edge {
	in := make(map[string]bool, len(nodes))
	for _, n := range nodes {
		in[n] = true
	}
	var out []Edge
	for _, e := range g.Edges() {
		if in[e.From] && in[e.To] {
			out = append(out, e)
		}
	}
	return out
}

// Phantoms 返回所有幻影边，按 (From, Name) 排序。
func (g *Graph) Phantoms() []Phantom {
	out := append([]Phantom(nil), g.phant...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].From != out[j].From {
			return out[i].From < out[j].From
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Dependencies 返回某节点在指定类型下的直接依赖 ID。
func (g *Graph) Dependencies(id string, kind Kind) []string {
	var out []string
	for to, e := range g.edges[id] {
		if e.Kind == kind {
			out = append(out, to)
		}
	}
	sort.Strings(out)
	return out
}

// Layers 用 Kahn 算法做拓扑分层，返回按依赖顺序排列的层。
//
// 同一层内的节点互不依赖，可以并发启动——这是调度层「同层并发」的依据。
// 只考虑硬依赖：软依赖不应该阻塞启动顺序。
//
// 如果图中存在环，返回已分出的层 + 一个错误（错误里带剩余节点），
// 而不是直接返回 nil——修复算法需要知道「卡住的是哪几个」。
func (g *Graph) Layers() ([][]string, error) {
	indeg := make(map[string]int, len(g.nodes))
	for id := range g.nodes {
		indeg[id] = 0
	}
	for from, adj := range g.edges {
		for _, e := range adj {
			if e.Kind == Hard {
				indeg[from]++
			}
		}
	}

	// 第 0 层：没有硬依赖的节点。
	var cur []string
	for id, d := range indeg {
		if d == 0 {
			cur = append(cur, id)
		}
	}
	sort.Strings(cur)

	var layers [][]string
	processed := 0
	for len(cur) > 0 {
		layers = append(layers, cur)
		processed += len(cur)

		var next []string
		for _, u := range cur {
			// u 完成后，依赖 u 的节点入度减一。
			for _, dependent := range g.rev[u] {
				e, ok := g.edges[dependent][u]
				if !ok || e.Kind != Hard {
					continue
				}
				indeg[dependent]--
				if indeg[dependent] == 0 {
					next = append(next, dependent)
				}
			}
		}
		sort.Strings(next)
		cur = next
	}

	if processed != len(g.nodes) {
		var stuck []string
		for id, d := range indeg {
			if d > 0 {
				stuck = append(stuck, id)
			}
		}
		sort.Strings(stuck)
		return layers, fmt.Errorf("依赖图存在环，%d 个节点无法分层: %v", len(stuck), stuck)
	}
	return layers, nil
}

// SCC 返回强连通分量，用 Tarjan 算法。
//
// 分量按内部节点数降序、再按字典序排列，保证输出稳定。
// 一个强连通分量就代表一组互相依赖（成环）的插件。
func (g *Graph) SCC() [][]string {
	index := 0
	idx := make(map[string]int, len(g.nodes))
	low := make(map[string]int, len(g.nodes))
	onStack := make(map[string]bool, len(g.nodes))
	var stack []string
	var out [][]string

	// 用显式栈而不是递归：递归在极端情况下会爆栈，
	// 虽然插件图不会很大，但这是纯算法层，多加一层保险不亏。
	type frame struct {
		node string
		next int
		succ []string
	}

	for _, root := range g.sortedNodeIDs() {
		if _, seen := idx[root]; seen {
			continue
		}

		work := []frame{{node: root, succ: g.sortedSuccessors(root)}}
		idx[root] = index
		low[root] = index
		index++
		stack = append(stack, root)
		onStack[root] = true

		for len(work) > 0 {
			f := &work[len(work)-1]
			if f.next < len(f.succ) {
				w := f.succ[f.next]
				f.next++
				if _, seen := idx[w]; !seen {
					idx[w] = index
					low[w] = index
					index++
					stack = append(stack, w)
					onStack[w] = true
					work = append(work, frame{node: w, succ: g.sortedSuccessors(w)})
				} else if onStack[w] {
					if idx[w] < low[f.node] {
						low[f.node] = idx[w]
					}
				}
				continue
			}

			// 所有后继处理完，回退。
			v := f.node
			work = work[:len(work)-1]
			if len(work) > 0 {
				parent := work[len(work)-1].node
				if low[v] < low[parent] {
					low[parent] = low[v]
				}
			}
			if low[v] == idx[v] {
				var comp []string
				for {
					w := stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					onStack[w] = false
					comp = append(comp, w)
					if w == v {
						break
					}
				}
				sort.Strings(comp)
				out = append(out, comp)
			}
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if len(out[i]) != len(out[j]) {
			return len(out[i]) > len(out[j])
		}
		return out[i][0] < out[j][0]
	})
	return out
}

// Cycles 只返回真正的环：节点数 ≥2 的强连通分量，或带自环的单节点。
//
// 单独一个节点且没有自环不算环——绝大多数插件都是这种，过滤掉才有意义。
func (g *Graph) Cycles() [][]string {
	var out [][]string
	for _, comp := range g.SCC() {
		if len(comp) > 1 {
			out = append(out, comp)
			continue
		}
		id := comp[0]
		if _, self := g.edges[id][id]; self {
			out = append(out, comp)
		}
	}
	return out
}

// sortedSuccessors 返回某节点的后继（它依赖的节点），已排序。
func (g *Graph) sortedSuccessors(id string) []string {
	adj := g.edges[id]
	out := make([]string, 0, len(adj))
	for to := range adj {
		out = append(out, to)
	}
	sort.Strings(out)
	return out
}

// sortedNodeIDs 返回排序后的全部节点 ID。
func (g *Graph) sortedNodeIDs() []string {
	out := make([]string, 0, len(g.nodes))
	for id := range g.nodes {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// nodeID 生成 "name@version" 形式的节点标识。
func nodeID(name string, v manifest.Version) string {
	return name + "@" + v.String()
}

// mustVersion 只用于已经过 ParseVersion 校验的字符串。
func mustVersion(s string) manifest.Version {
	v, err := manifest.ParseVersion(s)
	if err != nil {
		panic("graph: 内部错误，版本号未经校验: " + s)
	}
	return v
}
