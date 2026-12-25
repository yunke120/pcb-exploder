package odb

import (
	"regexp"
	"strings"
)

var (
	reLayerBlock = regexp.MustCompile(`(?i)\}\s*LAYER\s*\{`)
	reRow        = regexp.MustCompile(`(?i)ROW\s*=\s*([^\n]+)`)
	reType       = regexp.MustCompile(`(?i)TYPE\s*=\s*([^\n]+)`)
	reName       = regexp.MustCompile(`(?i)NAME\s*=\s*([^\n]+)`)
	rePolarity   = regexp.MustCompile(`(?i)POLARITY\s*=\s*([^\n]+)`)
	reStartName = regexp.MustCompile(`(?i)START_NAME\s*=\s*([^\n]+)`)
	reEndName = regexp.MustCompile(`(?i)END_NAME\s*=\s*([^\n]+)`)
	reAddType = regexp.MustCompile(`(?i)ADD_TYPE\s*=\s*([^\n]+)`)
)

// MatrixLayer 对应 odb.ts 的 MatrixLayer。
type MatrixLayer struct {
	Row      int // parseInt 失败时为 NaN；这里以 HasRow=false 表示
	HasRow   bool
	Type     string
	Name     string
	Polarity string // POSITIVE | NEGATIVE
	StartName string
	EndName string
	AddType string
}

// parseMatrix 对应 odb.ts 的 parseMatrix（odb.ts:374）。
// 按 `} LAYER {` 分块；第一个块是 STEP，跳过；其余每个是 LAYER。
func parseMatrix(text string) []MatrixLayer {
	out := []MatrixLayer{}
	blocks := reLayerBlock.Split(text, -1)
	for b := 1; b < len(blocks); b++ {
		body := blocks[b]
		get := func(re *regexp.Regexp) string {
			m := re.FindStringSubmatch(body)
			if m == nil {
				return ""
			}
			return strings.TrimSpace(m[1])
		}
		row, hasRow := jsParseInt(get(reRow))
		ltype := get(reType)
		name := get(reName)
		pol := "POSITIVE"
		if strings.EqualFold(get(rePolarity), "NEGATIVE") {
			pol = "NEGATIVE"
		}
		if name != "" {
			out = append(out, MatrixLayer{Row: row, HasRow: hasRow, Type: ltype, Name: name, Polarity: pol, StartName: strings.TrimSpace(get(reStartName)), EndName: strings.TrimSpace(get(reEndName)), AddType: strings.TrimSpace(get(reAddType))})
		}
	}
	return out
}


// parseLayerAttributes reads the simple key=value layer attrlist format.
// Attribute names are normalized to lowercase while values remain literal.
func parseLayerAttributes(text string) map[string]string {
	out:=make(map[string]string)
	for _,raw:=range strings.Split(strings.ReplaceAll(text,"\r\n","\n"),"\n") {
		line:=strings.TrimSpace(raw)
		if line=="" || strings.HasPrefix(line,"#") { continue }
		i:=strings.IndexByte(line,'=')
		if i<=0 { continue }
		key:=strings.ToLower(strings.TrimSpace(line[:i]))
		value:=strings.TrimSpace(line[i+1:])
		if key!="" { out[key]=value }
	}
	return out
}
