//go:build !windows

// 本文件（ensure_other.go）：非 Windows 上不做平台级创建/ACL 修复，由通用流程处理。
//
// truss: v2.7.4-alpha

package datadir

func ensureForOS(string) (bool, bool, error) { return false, false, nil }
