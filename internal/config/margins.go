// Package config 移植 electron/pdf-config.cjs：从程序目录旁的
// pdf-config.json 读取图纸 PDF 页边距，供前端导出时使用。
//
// 查找顺序（取第一个存在的文件）：
//  1. PORTABLE_EXECUTABLE_DIR 环境变量 —— 便携版 exe 所在目录（用户可直接修改）
//  2. os.Executable() 所在目录 —— exe 同级
//  3. 当前工作目录 —— 开发态
// 若均不存在，EnsureDefaultConfig 在首选可写目录写入一份默认配置。
package config

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// DEFAULT_MARGIN_PT 四向默认留白（PDF 用户空间坐标 pt，1pt = 1/72 英寸）
const DEFAULT_MARGIN_PT = 8.0

// Margins 边距（pt）。
type Margins struct {
	Top    float64 `json:"top"`
	Bottom float64 `json:"bottom"`
	Left   float64 `json:"left"`
	Right  float64 `json:"right"`
}

func defaults() Margins {
	return Margins{Top: DEFAULT_MARGIN_PT, Bottom: DEFAULT_MARGIN_PT, Left: DEFAULT_MARGIN_PT, Right: DEFAULT_MARGIN_PT}
}

// candidateDirs 候选配置目录，按优先级从高到低，去重保序。
func candidateDirs() []string {
	var dirs []string
	seen := map[string]bool{}
	add := func(d string) {
		if d == "" || seen[d] {
			return
		}
		seen[d] = true
		dirs = append(dirs, d)
	}
	// 便携版兼容：沿用 electron-builder 便携版的约定环境变量
	add(os.Getenv("PORTABLE_EXECUTABLE_DIR"))
	if exe, err := os.Executable(); err == nil {
		add(filepath.Dir(exe))
	}
	if wd, err := os.Getwd(); err == nil {
		add(wd)
	}
	return dirs
}

// normalizeValue 把任意输入规整为非负有限数，非法值回退到默认。
// JSON 数字为 float64；兼容字符串数字（对应 JS parseFloat 的宽松语义）。
func normalizeValue(v interface{}, fallback float64) float64 {
	switch t := v.(type) {
	case float64:
		if math.IsNaN(t) || math.IsInf(t, 0) || t < 0 {
			return fallback
		}
		return t
	case string:
		n := lenientParseFloat(t)
		if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 {
			return fallback
		}
		return n
	default:
		return fallback
	}
}

// lenientParseFloat 按 JS parseFloat 语义解析前导十进制数（支持指数），失败返回 NaN。
func lenientParseFloat(s string) float64 {
	s = strings.TrimSpace(s)
	start := 0
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	digits := false
	dot := false
	for i < len(s) {
		c := s[i]
		if c >= '0' && c <= '9' {
			digits = true
			i++
			continue
		}
		if c == '.' && !dot {
			dot = true
			i++
			continue
		}
		break
	}
	if !digits {
		return math.NaN()
	}
	// 可选指数部分：仅当 e/E 后确有数字时纳入前缀
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		j := i + 1
		if j < len(s) && (s[j] == '+' || s[j] == '-') {
			j++
		}
		k := j
		for k < len(s) && s[k] >= '0' && s[k] <= '9' {
			k++
		}
		if k > j {
			i = k
		}
	}
	num := s[start:i]
	// Go ParseFloat 不接受 "12." / "12.e3"：去掉紧邻指数或位于末尾的孤立小数点
	if e := strings.IndexAny(num, "eE"); e >= 0 {
		if dot := strings.IndexByte(num[:e], '.'); dot >= 0 && dot == e-1 {
			num = num[:dot] + num[dot+1:]
		}
	} else if strings.HasSuffix(num, ".") {
		num = num[:len(num)-1]
	}
	f, err := strconv.ParseFloat(num, 64)
	if err != nil {
		// 溢出时 ParseFloat 返回 ±Inf 与 ErrRange；交给调用方按非法值回退
		if n, ok := err.(*strconv.NumError); ok && n.Err == strconv.ErrRange {
			return f
		}
		return math.NaN()
	}
	return f
}

// normalizeMargins 把部分/未知结构规整为完整边距对象，
// 兼容 { margins: {...} } 包裹写法（对应 pdf-config.cjs 的 normalize）。
func normalizeMargins(src map[string]interface{}) Margins {
	if inner, ok := src["margins"].(map[string]interface{}); ok {
		src = inner
	}
	d := defaults()
	if src == nil {
		return d
	}
	return Margins{
		Top:    normalizeValue(src["top"], d.Top),
		Bottom: normalizeValue(src["bottom"], d.Bottom),
		Left:   normalizeValue(src["left"], d.Left),
		Right:  normalizeValue(src["right"], d.Right),
	}
}

// ReadMargins 读取边距配置。返回实际生效的边距与配置文件路径（未找到为 ""）。
func ReadMargins() (Margins, string) {
	for _, dir := range candidateDirs() {
		file := filepath.Join(dir, "pdf-config.json")
		raw, err := os.ReadFile(file)
		if err != nil {
			continue // 文件不存在 → 尝试下一个候选目录
		}
		cfg, err := parseConfigJSON(raw)
		if err != nil {
			continue // 解析失败 → 尝试下一个候选目录
		}
		return normalizeMargins(cfg), file
	}
	return defaults(), ""
}

// EnsureDefaultConfig 在首选可写目录写入默认配置（仅在缺省时调用）。
// 返回实际写入/已存在的文件路径，失败返回 ""。
func EnsureDefaultConfig() string {
	for _, dir := range candidateDirs() {
		file := filepath.Join(dir, "pdf-config.json")
		if _, err := os.Stat(file); err == nil {
			return file
		}
		body := map[string]interface{}{
			"_说明":   "图纸 PDF 四周留白，单位为 PDF 用户空间坐标 pt（1pt = 1/72 英寸 ≈ 0.3528mm）。",
			"_说明_2": "页面尺寸恒等于板框实际尺寸；图形按 (1-(left+right)/W)、(1-(top+bottom)/H) 内缩，四周留出对应宽度。",
			"_说明_3": "此文件可手工修改，保存后重新导出 PDF 即生效。",
			"top":    DEFAULT_MARGIN_PT,
			"bottom": DEFAULT_MARGIN_PT,
			"left":   DEFAULT_MARGIN_PT,
			"right":  DEFAULT_MARGIN_PT,
		}
		raw, err := marshalConfigJSON(body)
		if err != nil {
			continue
		}
		if err := os.WriteFile(file, append(raw, '\n'), 0o644); err != nil {
			continue // 目录不可写 → 尝试下一个
		}
		return file
	}
	return ""
}
