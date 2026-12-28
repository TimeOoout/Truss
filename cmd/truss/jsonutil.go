// 本文件（jsonutil.go）：CLI 读取 JSON 输入文件时的公共处理。
//
// Windows PowerShell 5 的 `Set-Content -Encoding UTF8` 会写 UTF-8 BOM；
// JSON 解析前统一剥掉，避免 inputs-file / plugin call 因 BOM 失败。
//
// truss: v2.7.2-alpha

package main

import "bytes"

func trimUTF8BOM(raw []byte) []byte {
	return bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
}
