package odb

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// entryMap 复刻 JS Map 的语义：键为小写化路径；set 对已存在键只覆盖值、
// 保持首次插入的遍历位置；find/findFirst 按插入序遍历。
type entryMap struct {
	order []string
	vals  map[string]FileEntry
}

func newEntryMap() *entryMap { return &entryMap{vals: make(map[string]FileEntry)} }

func (m *entryMap) set(path string, e FileEntry) {
	k := strings.ToLower(strings.ReplaceAll(path, "\\", "/"))
	e.Path = strings.ReplaceAll(e.Path, "\\", "/")
	if _, ok := m.vals[k]; !ok {
		m.order = append(m.order, k)
	}
	m.vals[k] = e
}

func (m *entryMap) find(suffix string) (FileEntry, bool) {
	suffix = strings.ToLower(suffix)
	for _, k := range m.order {
		if strings.HasSuffix(k, suffix) {
			return m.vals[k], true
		}
	}
	return FileEntry{}, false
}

func (m *entryMap) findFirst(re *regexp.Regexp) (FileEntry, bool) {
	for _, k := range m.order {
		if re.MatchString(k) {
			return m.vals[k], true
		}
	}
	return FileEntry{}, false
}

var (
	reStepsLayers = regexp.MustCompile(`/steps/([^/]+)/layers/`)
	reNetlistPath = regexp.MustCompile(`/netlists/[^/]+/netlist$`)
)

// Parse 对应 odb.ts 的 parseOdb（odb.ts:777）。
// 定位 matrix/features/netlist/profile 四类文件并逐层解析；
// 铜层（顶层/底层/内层铜箔）执行网络重建。
func Parse(entries []FileEntry) (*OdbDesign, error) {
	m := newEntryMap()
	for _, e := range entries {
		m.set(e.Path, e)
	}

	matrixEntry, ok := m.find("matrix/matrix")
	if !ok {
		return nil, errors.New("未找到 ODB++ matrix/matrix，可能不是 ODB++ 文件")
	}

	stepMatch, hasStep := m.findFirst(reStepsLayers)
	step := "pcb"
	if hasStep {
		mm := reStepsLayers.FindStringSubmatch(strings.ReplaceAll(stepMatch.Path, "\\", "/"))
		if mm == nil {
			// TS 版此处会因 match()[1] 解引用 null 抛 TypeError；Go 显式报错
			return nil, errors.New("无法从路径解析 step 名称: " + stepMatch.Path)
		}
		step = mm[1]
	}

	// layerFeatures 用「与 TS 版相同的正则语义」匹配（odb.ts:797）：
	// new RegExp(`/${step}/layers/${name.toLowerCase()}/features$`) 对小写化键做匹配。
	// 注意必须真的编译成正则——层名中的 `+`（如 comp_+bot）会被解释为量词，
	// 导致与字面后缀匹配不同的结果（golden 对齐测试曾因此暴露 21 vs 23 层差异）。
	layerFeatures := func(name string) (FileEntry, bool, error) {
		re, err := regexp.Compile("/" + step + "/layers/" + strings.ToLower(name) + "/features$")
		if err != nil {
			// TS 版此处 new RegExp 会抛 TypeError 使整个解析失败；Go 显式报错
			return FileEntry{}, false, fmt.Errorf("层名 %q 无法构建匹配正则: %w", name, err)
		}
		fe, ok := m.findFirst(re)
		return fe, ok, nil
	}
	netlistEntry, hasNetlist := m.findFirst(reNetlistPath)
	profileEntry, hasProfile := m.find(step + "/profile")

	matrix := parseMatrix(decodeText(matrixEntry.Bytes))
	netlist := Netlist{NetNames: []string{}, Seeds: []NetlistSeed{}}
	if hasNetlist {
		netlist = parseNetlist(decodeText(netlistEntry.Bytes))
	}
	var profile *ViewBox
	if hasProfile {
		if vb, ok := parseProfile(decodeText(profileEntry.Bytes)); ok {
			profile = &vb
		}
	}

	layers := []OdbLayer{}
	for _, ml := range matrix {
		fe, ok, err := layerFeatures(ml.Name)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		parsed := parseFeatures(decodeText(fe.Bytes))
		meta := odbMeta(strings.ToUpper(ml.Type), ml.Name, ml.Row)
		// 注意：meta.color 保持内置预设色（供 3D 爆炸图与图层色块使用）；
		// ODB++ 数据中定义的颜色单独存放在 layer.color，仅在导出图纸 PDF 时使用。
		layer := OdbLayer{
			Name:     ml.Name,
			Type:     ml.Type,
			Row:      nil,
			Polarity: ml.Polarity,
			Meta:     meta,
			Symbols:  parsed.symbols,
			Features: parsed.features,
			VB:       parsed.vb,
		}
		if ml.HasRow {
			row := ml.Row
			layer.Row = &row
		}
		if parsed.color != "" {
			c := parsed.color
			layer.Color = &c
		}
		// 铜层重建网络（种子点直接绑定网名）
		if meta.Kind == "topCopper" || meta.Kind == "bottomCopper" || meta.Kind == "innerCopper" {
			nets := ComputeOdbNets(&layer, &netlist)
			layer.Nets = &nets
		}
		layers = append(layers, layer)
	}

	return &OdbDesign{Layers: layers, Profile: profile, NetNames: netlist.NetNames}, nil
}
