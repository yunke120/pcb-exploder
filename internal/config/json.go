package config

import (
	"bytes"
	"encoding/json"
)

// parseConfigJSON 解析配置文件为对象。JSON 数字默认解码为 float64，
// 与 JS JSON.parse 的数值语义一致（对应 pdf-config.cjs 的 JSON.parse）。
func parseConfigJSON(raw []byte) (map[string]interface{}, error) {
	var m map[string]interface{}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	return m, nil
}

// marshalConfigJSON 序列化默认配置（两空格缩进、不转义中文，与 electron 版写出的格式一致）。
func marshalConfigJSON(v interface{}) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
