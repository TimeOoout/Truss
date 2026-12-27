// 本文件（roadmap_repo_test.go）：仓库自身 ROADMAP 的结构回归。
//
// 背景：根 ROADMAP 曾长期沿用旧版式，缺少 `truss roadmap check` 要求的标题与章节；
// 2026-12-27 重排后用本测试锁住“唯一事实来源”的结构，避免再次漂移。
//
// truss: v2.7.2-alpha

package main

import "testing"

func TestRepositoryRoadmapCheck(t *testing.T) {
	if errs := checkRoadmapDir("../.."); len(errs) > 0 {
		t.Fatalf("仓库 ROADMAP 未通过 roadmap check: %v", errs)
	}
}
