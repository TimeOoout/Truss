// Command truss 是 Truss 桌面微内核框架的入口。
//
// 设计约束见 CONVENTIONS.md：核心只保留入口、调度、通信与生命周期管理，
// 业务能力全部外置为插件。
package main

import (
	"fmt"
	"runtime"
)

// version 由构建时通过 -ldflags "-X main.version=..." 注入。
var version = "dev"

func main() {
	fmt.Printf("truss %s (%s/%s, %s)\n", version, runtime.GOOS, runtime.GOARCH, runtime.Version())
}
