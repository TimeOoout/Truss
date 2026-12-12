// 本文件（uuid.go）：生成 UUIDv7 作为插件安装标识。
//
// 自己实现而不引第三方库：零依赖是硬约束；v7 的高 48 位是时间戳，按字符串排序即按安装顺序。
//
// truss: v1.0.9-beta.2

package registry

import (
	"crypto/rand"
	"fmt"
	"time"
)

// newUUIDv7 生成一个 v7 UUID。
//
// 为什么用 v7 而不是 v4：v7 的高 48 位是毫秒时间戳，按字符串排序即按时间排序。
// 注册表按 ID 排序时天然是「安装顺序」，排查问题、做分页都方便；
// v4 完全随机，排序没有意义。
//
// 布局（RFC 9562）：
//
//	48 bit  unix_ts_ms
//	 4 bit  version = 7
//	12 bit  rand_a
//	 2 bit  variant = 0b10
//	62 bit  rand_b
func newUUIDv7(now time.Time) (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("registry: 生成 UUID 失败: %w", err)
	}

	ms := uint64(now.UnixMilli())
	b[0] = byte(ms >> 40)
	b[1] = byte(ms >> 32)
	b[2] = byte(ms >> 24)
	b[3] = byte(ms >> 16)
	b[4] = byte(ms >> 8)
	b[5] = byte(ms)

	b[6] = 0x70 | (b[6] & 0x0f) // version 7
	b[8] = 0x80 | (b[8] & 0x3f) // variant 10

	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
