package odb

import (
	"errors"
	"math"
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
	var profileContours []OdbContour
	profileGeometryIncomplete := false
	profileText := ""
	if hasProfile {
		profileText = decodeText(profileEntry.Bytes)
		if vb, ok := parseProfile(profileText); ok { profile = &vb }
		var profileComplete bool
		profileContours, profileComplete = parseProfileContours(profileText)
		profileGeometryIncomplete = !profileComplete
	}

	var edaData *EDAData
	var edaDataError string
	if edaEntry, ok := m.find(step + "/eda/data"); ok {
		var err error
		edaData, err = parseEDAData(decodeText(edaEntry.Bytes))
		if err != nil { edaDataError = err.Error() }
	}

	layers := []OdbLayer{}
	matrixCopper := make([]MatrixLayer, 0)
	for _, ml := range matrix { if isMatrixCopper(ml.Type) && ml.HasRow { matrixCopper = append(matrixCopper, ml) } }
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
		if strings.EqualFold(ml.Type, "DRILL") {
			toolsEntry, found := m.find(strings.ToLower(step + "/layers/" + ml.Name + "/tools"))
			if found {
				toolTypes := parseDrillTools(decodeText(toolsEntry.Bytes))
				for fi := range parsed.features {
					f := &parsed.features[fi]
					if f.DrillType == "" { f.DrillType = toolTypes[f.DCode] }
				}
			}
		}
		// 注意：meta.color 保持内置预设色（供 3D 爆炸图与图层色块使用）；
		// ODB++ 数据中定义的颜色单独存放在 layer.color，仅在导出图纸 PDF 时使用。
		layer := OdbLayer{
			Name:     ml.Name,
			Type:     ml.Type,
			Row:      nil,
			Polarity: ml.Polarity,
			StartName: ml.StartName, EndName: ml.EndName, AddType: ml.AddType,
			Meta:     meta,
			Symbols:  parsed.symbols,
			Features: parsed.features,
			SourceFeatureCount: parsed.sourceFeatureCount,
			VB:       parsed.vb,
		}
		if attrEntry, found := m.find(strings.ToLower(step + "/layers/" + ml.Name + "/attrlist")); found {
			layer.Attributes = parseLayerAttributes(decodeText(attrEntry.Bytes))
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
		if (meta.Kind == "topCopper" || meta.Kind == "bottomCopper" || meta.Kind == "innerCopper") && !strings.EqualFold(strings.TrimSpace(ml.Polarity), "NEGATIVE") {
			if nets, ok := ComputeEDANets(&layer, edaData); ok {
				layer.Nets = &nets
				layer.NetAssignmentSource = "eda-fid"
			} else {
				nets := ComputeOdbNets(&layer, &netlist)
				layer.Nets = &nets
				layer.NetAssignmentSource = "netlist-seed"
			}
		}
		layers = append(layers, layer)
	}

	// Negative copper layers encode laminate features; reconstruct their copper
	// image only when the board profile is complete. Net attribution remains separate.
	for i := range layers {
		layer := &layers[i]
		if !isMatrixCopper(layer.Type) || !strings.EqualFold(strings.TrimSpace(layer.Polarity), "NEGATIVE") { continue }
		if !hasProfile {
			layer.CopperGeometryError = "未找到 step profile 文件，无法确定负极性层背景铜边界"
			continue
		}
		if len(profileContours) == 0 {
			layer.CopperGeometryError = "step profile 未解析出有效闭合轮廓"
			continue
		}
		if profileGeometryIncomplete {
			layer.CopperGeometryError = "step profile 轮廓不完整或包含不支持的结构"
			continue
		}
		region, err := ReconstructCopperRegion(*layer, profileContours)
		if err != nil {
			layer.CopperGeometryError = err.Error()
			continue
		}
		layer.CopperContours = region.Contours
		layer.CopperComponents = region.Components
		layer.CopperGeometryReconstructed = true
		layer.CopperGeometryApproximate = region.Approximate
		if edaData!=nil {
			mappingWarnings:=AssignNegativeCopperNets(layer,edaData)
			edaData.Warnings=append(edaData.Warnings,mappingWarnings...)
		}
	}
	// Positive copper layers may also contain N-polarity clearance features.
	// Reconstruct only those layers, preserving the legacy fast path for ordinary
	// positive layers without negative features.
	for i := range layers {
		layer := &layers[i]
		if !isMatrixCopper(layer.Type) || strings.EqualFold(strings.TrimSpace(layer.Polarity), "NEGATIVE") { continue }
		hasNegativeFeature := false
		for _, feature := range layer.Features {
			if strings.EqualFold(strings.TrimSpace(feature.Polarity), "N") { hasNegativeFeature = true; break }
		}
		if !hasNegativeFeature { continue }
		region, err := ReconstructCopperRegion(*layer, nil)
		if err != nil {
			layer.CopperGeometryError = err.Error()
			continue
		}
		layer.CopperContours = region.Contours
		layer.CopperComponents = region.Components
		layer.CopperGeometryReconstructed = true
		layer.CopperGeometryApproximate = region.Approximate
		AssignPositiveCopperNets(layer)
	}

	viaLinks, shortCircuits := buildViaConnectivity(layers, matrixCopper, edaData)
	edaWarnings:=[]string{}
	if edaData!=nil { edaWarnings=append(edaWarnings,edaData.Warnings...) }
	return &OdbDesign{Layers: layers, EDAData: edaData, EDADataWarnings:edaWarnings, EDADataError: edaDataError, Profile: profile, ProfileContours: profileContours, ProfileGeometryIncomplete: profileGeometryIncomplete, NetNames: mergeNetNames(netlist.NetNames, edaData), ViaLinks: viaLinks, ShortCircuits: shortCircuits}, nil
}


func isMatrixCopper(t string) bool {
	switch strings.ToUpper(t) {
	case "SIGNAL", "POWER_GROUND", "MIXED", "PLANE":
		return true
	}
	return false
}

func parseDrillTools(text string) map[int]string {
	out := make(map[int]string)
	num := -1
	typ := ""
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		upper := strings.ToUpper(line)
		if strings.HasPrefix(upper, "NUM=") {
			num, _ = jsParseInt(strings.TrimSpace(line[4:]))
			typ = ""
		}
		if strings.HasPrefix(upper, "TYPE=") {
			typ = strings.ToLower(strings.TrimSpace(line[5:]))
		}
		if line == "}" && num >= 0 && typ != "" {
			out[num] = typ
			num, typ = -1, ""
		}
	}
	return out
}

// buildViaConnectivity only accepts explicitly plated or VIA drill features.
// Drill span comes from matrix START_NAME/END_NAME; empty span means outermost copper layers.
func buildSlotViaRefs(drill OdbLayer,hole OdbFeature,lo,hi int,copper []MatrixLayer,byName map[string]*OdbLayer,edaData *EDAData) ([]ViaPadRef,[]string) {
	diameter,ok:=viaDrillDiameter(drill.Symbols,hole.Symbol)
	if !ok { return nil,nil }
	var path [][2]float64
	if hole.Kind=="line" {
		if hole.X1==nil || hole.Y1==nil || hole.X2==nil || hole.Y2==nil { return nil,nil }
		path=[][2]float64{{*hole.X1,*hole.Y1},{*hole.X2,*hole.Y2}}
	} else {
		path=arcPolyline(&hole,drill.Symbols)
	}
	if len(path)<2 { return nil,nil }
	pads:=make([]ViaPadRef,0)
	holeNetNames:=make([]string,0)
	if edaData!=nil && hole.SourceIndex>=0 {
		for _,assignment:=range edaData.FeatureAssignments(drill.Name,"H")[hole.SourceIndex] {
			if assignment.FeatureType=="H" && assignment.NetName!="" { holeNetNames=append(holeNetNames,assignment.NetName) }
		}
		holeNetNames=uniqueSortedStrings(holeNetNames)
	}
	for _,ml:=range copper {
		if ml.Row<lo || ml.Row>hi { continue }
		cl:=byName[strings.ToLower(ml.Name)]
		if cl==nil { continue }
		if cl.CopperGeometryReconstructed {
			for ci,component:=range cl.CopperComponents {
				if !CopperComponentTouchesPolyline(component,path,diameter/2) { continue }
				componentIndex:=ci
				names:=append([]string(nil),component.NetNames...)
				if component.NetName!="" { names=append(names,component.NetName) }
				names=uniqueSortedStrings(names)
				netName:=""; if len(names)==1 { netName=names[0] }
				pads=append(pads,ViaPadRef{LayerName:cl.Name,FeatureIndex:-1,ComponentIndex:&componentIndex,NetName:netName,NetNames:names})
			}
			continue
		}
		if strings.EqualFold(strings.TrimSpace(cl.Polarity),"NEGATIVE") { continue }
		for fi,feature:=range cl.Features {
			if strings.EqualFold(strings.TrimSpace(feature.Polarity),"N") { continue }
			if !CopperFeatureTouchesPolyline(feature,cl.Symbols,path,diameter/2) { continue }
			names:=make([]string,0)
			if cl.Nets!=nil {
				for _,net:=range *cl.Nets {
					contains:=false
					for _,idx:=range net.PrimitiveIdxs { if idx==fi { contains=true; break } }
					if !contains { continue }
					if net.Conflict { names=append(names,net.ConflictNetNames...) } else if net.Explicit { names=append(names,net.Name) }
				}
			}
			names=uniqueSortedStrings(names)
			netName:=""; if len(names)==1 { netName=names[0] }
			pads=append(pads,ViaPadRef{LayerName:cl.Name,FeatureIndex:fi,NetName:netName,NetNames:names})
		}
	}
	return pads,holeNetNames
}

func slotAnchorX(hole OdbFeature) float64 {
	if hole.X1!=nil { return *hole.X1 }
	return 0
}
func slotAnchorY(hole OdbFeature) float64 {
	if hole.Y1!=nil { return *hole.Y1 }
	return 0
}

func buildViaConnectivity(layers []OdbLayer, copper []MatrixLayer, edaData *EDAData) ([]ViaConnection, []ShortCircuit) {
	byName := make(map[string]*OdbLayer)
	for i := range layers { byName[strings.ToLower(layers[i].Name)] = &layers[i] }
	rows := make(map[string]int)
	for _, ml := range copper { rows[strings.ToLower(ml.Name)] = ml.Row }
	links := make([]ViaConnection, 0)
	shorts := make([]ShortCircuit, 0)
	for _, drill := range layers {
		if !strings.EqualFold(drill.Type, "DRILL") || strings.EqualFold(drill.AddType, "BACKDRILL") { continue }
		start, end := drill.StartName, drill.EndName
		if len(copper) == 0 { continue }
		if start == "" { start = copper[0].Name }
		if end == "" { end = copper[len(copper)-1].Name }
		r1, ok1 := rows[strings.ToLower(start)]
		r2, ok2 := rows[strings.ToLower(end)]
		if !ok1 || !ok2 { continue }
		lo, hi := r1, r2
		if lo > hi { lo, hi = hi, lo }
		holeAssignments:=map[int][]EDAFeatureAssignment{}
		if edaData!=nil { holeAssignments=edaData.FeatureAssignments(drill.Name,"H") }
		for _, hole := range drill.Features {
			typ := strings.ToLower(strings.TrimSpace(hole.DrillType))
			typ = strings.ReplaceAll(strings.ReplaceAll(typ,"_",""),"-","")
			if typ=="pth" { typ="plated" }
			if typ != "plated" && typ != "via" { continue }
			if (hole.Kind=="line" || hole.Kind=="arc") && (typ=="plated" || typ=="via") {
				pads,holeNetNames:=buildSlotViaRefs(drill,hole,lo,hi,copper,byName,edaData)
				seenLayers:=map[string]bool{}
				seenNames:=map[string]bool{}
				names:=make([]string,0)
				for _,name:=range holeNetNames { if name!="" && !seenNames[name] { seenNames[name]=true; names=append(names,name) } }
				for _,pad:=range pads {
					seenLayers[strings.ToLower(pad.LayerName)]=true
					candidates:=pad.NetNames
					if len(candidates)==0 && pad.NetName!="" { candidates=[]string{pad.NetName} }
					for _,name:=range candidates { if name!="" && !seenNames[name] { seenNames[name]=true; names=append(names,name) } }
				}
				if len(seenLayers)>=2 {
					links=append(links,ViaConnection{DrillLayer:drill.Name,DrillType:typ,X:slotAnchorX(hole),Y:slotAnchorY(hole),StartLayer:start,EndLayer:end,Pads:pads,HoleNetNames:holeNetNames})
				}
				if len(names)>1 {
					shorts=append(shorts,ShortCircuit{DrillLayer:drill.Name,X:slotAnchorX(hole),Y:slotAnchorY(hole),NetNames:names,Pads:pads})
				}
				continue
			}
			if hole.Kind != "pad" || hole.X == nil || hole.Y == nil { continue }
			pads := make([]ViaPadRef, 0)
			seenLayers := make(map[string]bool)
			for _, ml := range copper {
				if ml.Row < lo || ml.Row > hi { continue }
				cl := byName[strings.ToLower(ml.Name)]
				if cl == nil { continue }
				if cl.CopperGeometryReconstructed {
					drillDiameter,valid:=viaDrillDiameter(drill.Symbols,hole.Symbol)
					if !valid { continue }
					for ci,component:=range cl.CopperComponents {
						if !copperComponentTouchesDrillBarrel(component,*hole.X,*hole.Y,drillDiameter/2) { continue }
						componentIndex:=ci
						names:=append([]string(nil),component.NetNames...)
						if component.NetName!="" { names=append(names,component.NetName) }
						names=uniqueSortedStrings(names)
						netName:=""; if len(names)==1 { netName=names[0] }
						pads=append(pads,ViaPadRef{LayerName:cl.Name,FeatureIndex:-1,ComponentIndex:&componentIndex,NetName:netName,NetNames:names})
						seenLayers[strings.ToLower(cl.Name)]=true
					}
					continue
				}
				if strings.EqualFold(strings.TrimSpace(cl.Polarity),"NEGATIVE") { continue }
				for fi, pad := range cl.Features {
					if pad.Kind != "pad" || pad.Polarity == "N" || pad.X == nil || pad.Y == nil || math.Hypot(*pad.X-*hole.X, *pad.Y-*hole.Y) > 0.02 { continue }
					netName := ""
					netNames := make([]string, 0)
					if cl.Nets != nil {
						for _, net := range *cl.Nets {
							contains := false
							for _, idx := range net.PrimitiveIdxs { if idx == fi { contains = true; break } }
							if !contains { continue }
							if net.Conflict { netNames = append(netNames, net.ConflictNetNames...) } else if net.Explicit { netNames = append(netNames, net.Name) }
						}
					}
					if len(netNames) == 1 { netName = netNames[0] }
					pads = append(pads, ViaPadRef{LayerName: cl.Name, FeatureIndex: fi, NetName: netName, NetNames: netNames})
					seenLayers[strings.ToLower(cl.Name)] = true
				}
			}
			seenNames := make(map[string]bool)
			names := make([]string, 0)
			holeNetNames:=make([]string,0)
			if edaData!=nil && hole.SourceIndex>=0 {
				for _,assignment:=range holeAssignments[hole.SourceIndex] {
					if assignment.NetName!="" && !seenNames[assignment.NetName] { seenNames[assignment.NetName]=true; names=append(names,assignment.NetName); holeNetNames=append(holeNetNames,assignment.NetName) }
				}
			}
			for _, pad := range pads {
				candidates := pad.NetNames
				if len(candidates) == 0 && pad.NetName != "" { candidates = []string{pad.NetName} }
				for _, name := range candidates { if name != "" && !seenNames[name] { seenNames[name] = true; names = append(names, name) } }
			}
			if len(seenLayers)>=2 { links=append(links,ViaConnection{DrillLayer:drill.Name,DrillType:typ,X:*hole.X,Y:*hole.Y,StartLayer:start,EndLayer:end,Pads:pads,HoleNetNames:holeNetNames}) }
			if len(names) > 1 { shorts = append(shorts, ShortCircuit{DrillLayer: drill.Name, X: *hole.X, Y: *hole.Y, NetNames: names, Pads: pads}) }
		}
	}
	return links, shorts
}
