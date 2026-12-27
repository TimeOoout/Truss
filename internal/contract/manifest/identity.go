// 本文件（identity.go）：插件身份键（publisher/name 与 publisher/name@version）。
//
// publisher 是命名空间的一部分：不同发布者可以发布同名插件。没有 publisher 的
// 旧测试/手工清单继续退回纯 name，保持无发布者场景的既有 ID 不变。
//
// truss: v2.7.1-alpha

package manifest

import "strings"

// PluginID 返回发布者限定的插件身份：publisher/name；publisher 为空时退回 name。
func PluginID(m *Manifest) string {
	if m == nil {
		return ""
	}
	return PluginIDFrom(m.Declared.Publisher, m.Declared.Name)
}

// PluginIDFrom 返回小写、去空白的 publisher/name 身份键。
func PluginIDFrom(publisher, name string) string {
	publisher = strings.ToLower(strings.TrimSpace(publisher))
	name = strings.TrimSpace(name)
	if publisher == "" {
		return name
	}
	return publisher + "/" + name
}

// NodeIDFor 返回运行时/依赖图使用的发布者限定节点 ID：publisher/name@version。
// 这是 graph、scheduler、repair 与 queue/status 共享的规范身份。
func NodeIDFor(m *Manifest) string {
	if m == nil {
		return ""
	}
	return NodeID(PluginID(m), m.Declared.Version)
}
