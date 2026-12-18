// Package bus 提供宿主内的轻量 topic 发布/订阅注册表（SDK 事件总线，M22）。
//
// 职责：维护 topic → 订阅插件名的集合；不序列化事件、不保存历史事件。
// 投递由 app 层通过 scheduler.CallByName 调订阅插件的保留工具（EventToolName）完成；
// 能力声明（bus.publish / bus.subscribe）与白名单由 capability 网关检查。
//
// 本文件（bus.go）：Broker 与 topic 校验。
//
// truss: v2.1.0-alpha
package bus

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

// EventToolName 是 SDK 自动注册的保留工具名；宿主用它把事件投递给订阅插件。
const EventToolName = "__truss_event"

// MaxTopicLen 是 topic 的最大长度。
const MaxTopicLen = 128

// ValidateTopic 校验 topic：非空、无空白/控制字符、长度不超过 128。
// 不支持通配符（* / # 也不允许）；订阅与发布都用同一个 topic 字符串精确匹配。
func ValidateTopic(topic string) error {
	if strings.TrimSpace(topic) == "" {
		return fmt.Errorf("bus: topic 不能为空")
	}
	if len(topic) > MaxTopicLen {
		return fmt.Errorf("bus: topic 超过 %d 字节", MaxTopicLen)
	}
	for _, r := range topic {
		if r == '*' || r == '#' || r <= ' ' || r == 0x7f {
			return fmt.Errorf("bus: topic 含不允许的字符 %q", r)
		}
	}
	return nil
}

// Broker 是并发安全的订阅注册表。
type Broker struct {
	mu   sync.Mutex
	subs map[string]map[string]bool // topic → 插件短名集合
}

// New 创建一个空 Broker。
func New() *Broker { return &Broker{subs: map[string]map[string]bool{}} }

// Subscribe 记录插件对 topic 的订阅（幂等）。
func (b *Broker) Subscribe(plugin, topic string) error {
	if strings.TrimSpace(plugin) == "" {
		return fmt.Errorf("bus: 插件名不能为空")
	}
	if err := ValidateTopic(topic); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.subs == nil {
		b.subs = map[string]map[string]bool{}
	}
	set := b.subs[topic]
	if set == nil {
		set = map[string]bool{}
		b.subs[topic] = set
	}
	set[plugin] = true
	return nil
}

// Subscribers 返回 topic 的订阅插件短名（排序后返回副本）。
func (b *Broker) Subscribers(topic string) []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []string
	for p := range b.subs[topic] {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// Retain 只保留仍在安装集合里的插件订阅（安装/卸载重建栈后清理已卸载插件）。
func (b *Broker) Retain(installed map[string]bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for topic, set := range b.subs {
		for p := range set {
			if !installed[p] {
				delete(set, p)
			}
		}
		if len(set) == 0 {
			delete(b.subs, topic)
		}
	}
}
