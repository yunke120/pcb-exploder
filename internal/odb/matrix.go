package odb

import (
	"regexp"
	"strings"
)

var (
	reLayerBlock = regexp.MustCompile(`(?i)\}\s*LAYER\s*\{`)
	reLayerField = func(key string) *regexp.Regexp {
		return regexp.MustCompile(`(?i)` + key + `\s*=\s*([^\n]+)`)
	}
)

// MatrixLayer 对应 odb.ts 的 MatrixLayer。
type MatrixLayer struct {
	Row      int // parseInt 失败时为 NaN；这里以 HasRow=false 表示
	HasRow   bool
	Type     string
	Name     string
	Polarity string // POSITIVE | NEGATIVE
}

// parseMatrix 对应 odb.ts 的 parseMatrix（odb.ts:374）。
// 按 `} LAYER {` 分块；第一个块是 STEP，跳过；其余每个是 LAYER。
func parseMatrix(text string) []MatrixLayer {
	out := []MatrixLayer{}
	blocks := reLayerBlock.Split(text, -1)
	for b := 1; b < len(blocks); b++ {
		body := blocks[b]
		get := func(k string) string {
			m := reLayerField(k).FindStringSubmatch(body)
			if m == nil {
				return ""
			}
			return strings.TrimSpace(m[1])
		}
		row, hasRow := jsParseInt(get("ROW"))
		ltype := get("TYPE")
		name := get("NAME")
		pol := "POSITIVE"
		if get("POLARITY") == "NEGATIVE" {
			pol = "NEGATIVE"
		}
		if name != "" {
			out = append(out, MatrixLayer{Row: row, HasRow: hasRow, Type: ltype, Name: name, Polarity: pol})
		}
	}
	return out
}
