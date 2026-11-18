package odb

import (
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// decodeText 对应 odb.ts 的 decodeText（odb.ts:28）：
// 先按 UTF-8 严格解码；若字节序列非法（很可能实际是 GBK，常见于 netlist 的中文网名），
// 再改用 GBK 解码；仍失败则按 UTF-8 宽松处理。
// TextDecoder 会剥掉开头的 UTF-8 BOM，这里保持一致。
func decodeText(b []byte) string {
	if len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF {
		b = b[3:]
	}
	if utf8.Valid(b) {
		return string(b)
	}
	if out, err := simplifiedchinese.GBK.NewDecoder().Bytes(b); err == nil {
		return string(out)
	}
	return string(b)
}

// jsParseInt 对应 JS 的 parseInt(s, 10)：取前导十进制数字，
// 非数字开头返回 NaN——这里以 ok=false 表示（NaN 的 JSON 表现为 null）。
func jsParseInt(s string) (int, bool) {
	s = strings.TrimSpace(s)
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	start := i
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == start {
		return 0, false
	}
	neg := false
	val := 0
	for _, c := range s[start:i] {
		if c == '-' {
			neg = true
			continue
		}
		if c == '+' {
			continue
		}
		val = val*10 + int(c-'0')
	}
	if neg {
		val = -val
	}
	return val, true
}

// jsParseFloat 对应 JS 的 parseFloat：取前导十进制浮点字面量（含指数），
// 非数字开头返回 NaN——这里以 ok=false 表示。
func jsParseFloat(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	start := i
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
	if !digits { // ".x" 或无数字（".e5" 不合法）
		return 0, false
	}
	// 指数部分：e/E 后跟可选符号与整数，且小数点前必须有数字
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') && i > start {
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
	// JS parseFloat("1.")=1、"1.2.3"=1.2：截掉尾部多余的 '.'/字符由 ParseFloat 拒绝时退化处理
	n, err := parseLeadingFloat(s[:i])
	if err != nil {
		return 0, false
	}
	return n, true
}

// parseLeadingFloat 解析形如 12、12.、12.34 的前导数字（不含指数）。
func parseLeadingFloat(s string) (float64, error) {
	// Go 的 ParseFloat 不接受 "12."，先去掉孤立的小数点
	if strings.HasSuffix(s, ".") {
		s = s[:len(s)-1]
	}
	return strconvParseFloat(s)
}
