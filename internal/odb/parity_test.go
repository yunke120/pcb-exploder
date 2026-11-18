package odb

// golden 对齐测试：Go 解析器 vs 原 React 版 parseOdb（TS）。
//
// fixtures/golden.json 由 web/scripts/gen-golden.ts 用原 TS 解析器对样例 odb.zip
// 生成（完整 JSON，含几何与网络索引）。fixtures 含用户板卡数据，不入 git；
// 缺失时本测试跳过。重新生成：
//   cd web && npx esbuild scripts/gen-golden.ts --bundle --platform=node \
//     --format=esm --external:three --external:jszip \
//     --outfile=scripts/gen-golden.bundle.mjs && node scripts/gen-golden.bundle.mjs

import (
	"bytes"
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"
)

const (
	goldenPath  = "../../fixtures/golden.json"
	sampleZPath = "../../fixtures/odb.zip"
)

// loadSampleZip 读取样例 zip 并展开为 FileEntry（顺序与 jszip 一致：central directory）。
func loadSampleZip(t *testing.T) []FileEntry {
	t.Helper()
	data, err := os.ReadFile(sampleZPath)
	if err != nil {
		t.Skipf("样例 odb.zip 不存在（%v），跳过对齐测试", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("打开样例 zip 失败: %v", err)
	}
	var entries []FileEntry
	for _, zf := range zr.File {
		if zf.FileInfo().IsDir() {
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			t.Fatalf("读取 zip 条目 %s 失败: %v", zf.Name, err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("读取 zip 条目 %s 失败: %v", zf.Name, err)
		}
		entries = append(entries, FileEntry{Path: zf.Name, Bytes: data})
	}
	return entries
}

// nearlyEqual 深度比较两份 JSON（解码后），浮点数允许 1e-9 的绝对/相对误差
// （吸收 Math.hypot 与 math.Hypot 的末位 ulp 差异）。
func nearlyEqual(t *testing.T, path string, a, b interface{}) {
	t.Helper()
	switch av := a.(type) {
	case nil:
		if b != nil {
			t.Fatalf("%s: 期望 null，实际 %v", path, b)
		}
	case float64:
		bv, ok := b.(float64)
		if !ok {
			t.Fatalf("%s: 类型不一致 float64 vs %T", path, b)
		}
		if math.IsNaN(av) && math.IsNaN(bv) {
			return
		}
		diff := math.Abs(av - bv)
		tol := 1e-9 * math.Max(1, math.Abs(av))
		if diff > tol {
			t.Fatalf("%s: 数值不一致 %v vs %v", path, av, bv)
		}
	case string:
		bv, ok := b.(string)
		if !ok || av != bv {
			t.Fatalf("%s: 字符串不一致 %q vs %q", path, av, b)
		}
	case bool:
		bv, ok := b.(bool)
		if !ok || av != bv {
			t.Fatalf("%s: 布尔不一致 %v vs %v", path, av, b)
		}
	case []interface{}:
		bv, ok := b.([]interface{})
		if !ok {
			t.Fatalf("%s: 类型不一致 array vs %T（长度 %d vs ?）", path, b, len(av))
		}
		if len(av) != len(bv) {
			t.Fatalf("%s: 数组长度不一致 %d vs %d", path, len(av), len(bv))
		}
		for i := range av {
			nearlyEqual(t, fmt.Sprintf("%s[%d]", path, i), av[i], bv[i])
		}
	case map[string]interface{}:
		bv, ok := b.(map[string]interface{})
		if !ok {
			t.Fatalf("%s: 类型不一致 object vs %T", path, b)
		}
		for k, avv := range av {
			bvv, ok := bv[k]
			if !ok {
				t.Fatalf("%s.%s: Go 侧有键、golden 缺失", path, k)
			}
			nearlyEqual(t, path+"."+k, avv, bvv)
		}
		for k := range bv {
			if _, ok := av[k]; !ok {
				t.Fatalf("%s.%s: golden 有键、Go 侧缺失", path, k)
			}
		}
	default:
		t.Fatalf("%s: 未支持的类型 %T", path, a)
	}
}

func TestGoldenParity(t *testing.T) {
	goldenRaw, err := os.ReadFile(filepath.Clean(goldenPath))
	if err != nil {
		t.Skipf("fixtures/golden.json 不存在（%v），跳过对齐测试", err)
	}
	entries := loadSampleZip(t)

	design, err := Parse(entries)
	if err != nil {
		t.Fatalf("Go 解析失败: %v", err)
	}
	goRaw, err := json.Marshal(design)
	if err != nil {
		t.Fatalf("Go 结果序列化失败: %v", err)
	}

	var golden, got interface{}
	if err := json.Unmarshal(goldenRaw, &golden); err != nil {
		t.Fatalf("golden.json 解析失败: %v", err)
	}
	if err := json.Unmarshal(goRaw, &got); err != nil {
		t.Fatalf("Go JSON 解析失败: %v", err)
	}
	nearlyEqual(t, "$", golden, got)
}
