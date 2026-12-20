// Package odb 解析 ODB++ 目录树（matrix/features/netlist/profile），
// 是 src/lib/odb.ts（pcb-exploder，commit 83c4ee8）的 Go 1.20 直译移植。
//
// JSON 契约与 TS 版完全对齐（camelCase 字段、可选字段缺省时省略），
// 由 /api/odb/parse 返回给 Vue 前端；前端侧对应类型见 web/src/lib/odbTypes.ts。
//
// 移植时保留的隐式约定（与 TS 版逐条对应）：
//   - 坐标按“英寸”×25.4→mm，符号(孔径)尺寸按“mil”×0.0254→mm；
//   - 文本先按 UTF-8 严格解码，失败回退 GBK；
//   - #Layer_Color 十进制整数字节序为 0xBBGGRR；
//   - JS Map 的插入序依赖（网络众数传播/合成网名编号）用有序结构复刻。
package odb

// ViewBox 包围盒（mm），对应 geometry.ts 的 ViewBox。
type ViewBox struct {
	MinX float64 `json:"minX"`
	MinY float64 `json:"minY"`
	W    float64 `json:"w"`
	H    float64 `json:"h"`
}

// OdbSymbol 符号定义，对应 odb.ts OdbSymbol。
// 可选字段用指针：nil 时 JSON 省略，与 TS 的 undefined→省略语义一致。
type OdbSymbol struct {
	Kind  string   `json:"kind"` // rect|round|oval|oct|donut|square|thermal|unknown
	W     float64  `json:"w"`    // mm
	H     float64  `json:"h"`    // mm
	R     *float64 `json:"r,omitempty"`
	D     *float64 `json:"d,omitempty"`
	Inner *float64 `json:"inner,omitempty"`
	Rot   *float64 `json:"rot,omitempty"`
	// Thermal-symbol parameters are retained internally until the relief outline
	// reconstruction is implemented; dimensions are converted using the features-file UNITS directive or an explicit I/M suffix.
	ThermalStyle string  `json:"-"`
	ThermalAngle float64 `json:"-"`
	ThermalSpokes int    `json:"-"`
	ThermalGap float64   `json:"-"`
	ThermalAirGap float64 `json:"-"`
	ThermalLineWidth float64 `json:"-"`
	ThermalCornerRadius float64 `json:"-"`
	ThermalCorners string `json:"-"`
	ThermalCornerStyle string `json:"-"`
}

// OdbContour 表示 Surface 中一个独立的岛或孔轮廓，坐标单位为 mm。
type OdbContour struct {
	Type string `json:"type"` // I=island, H=hole
	Points [][]float64 `json:"points"`
}

// OdbCopperComponent groups one disconnected copper polygon and its inner holes.
type OdbCopperComponent struct {
	Index int `json:"index"`
	Contours []OdbContour `json:"contours"`
	NetName string `json:"netName,omitempty"`
	NetNames []string `json:"netNames,omitempty"`
	NetConflict bool `json:"netConflict,omitempty"`
	NetAssignmentSource string `json:"netAssignmentSource,omitempty"`
}

// OdbFeature 图元，对应 odb.ts OdbFeature。坐标均为 mm。
type OdbFeature struct {
	SourceIndex int `json:"-"` // zero-based feature record index in the original features file
	Kind     string        `json:"kind"` // pad|line|arc|surface
	Symbol   int           `json:"symbol"`
	Polarity string        `json:"polarity"` // P|N
	X        *float64      `json:"x,omitempty"`
	Y        *float64      `json:"y,omitempty"`
	X1       *float64      `json:"x1,omitempty"`
	Y1       *float64      `json:"y1,omitempty"`
	X2       *float64      `json:"x2,omitempty"`
	Y2       *float64      `json:"y2,omitempty"`
	Cx       *float64      `json:"cx,omitempty"`
	Cy       *float64      `json:"cy,omitempty"`
	Rotation *float64      `json:"rotation,omitempty"`
	Mirror bool `json:"mirror,omitempty"`
	ArcCW bool `json:"arcCw,omitempty"`
	DCode int `json:"dcode,omitempty"`
	Attributes map[string]string `json:"attributes,omitempty"`
	DrillType string `json:"drillType,omitempty"`
	Poly     [][]float64   `json:"poly,omitempty"`   // 外轮廓点 [x,y]
	Holes    [][][]float64 `json:"holes,omitempty"`  // 内孔轮廓
	Contours []OdbContour `json:"contours,omitempty"` // 完整 Surface 轮廓集合，包含多岛、孔和嵌套轮廓
	GeometryIncomplete bool `json:"geometryIncomplete,omitempty"` // surface contour contains invalid/unsupported geometry
}

// LayerMeta 图层显示元数据，对应 layers.ts LayerMeta。
type LayerMeta struct {
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Color      string `json:"color"`
	Order      int    `json:"order"`
	Renderable bool   `json:"renderable"`
}

// Net 一层内连通铜图元集合，对应 nets.ts Net。
type Net struct {
	ID            int      `json:"id"`
	Name          string   `json:"name"`
	PrimitiveIdxs []int    `json:"primitiveIdxs"`
	Explicit      bool     `json:"explicit"`
	Conflict      bool     `json:"conflict,omitempty"`
	ConflictNetNames []string `json:"conflictNetNames,omitempty"`
}

// OdbLayer 图层，对应 odb.ts OdbLayer。
type OdbLayer struct {
	Name     string               `json:"name"`
	Type     string               `json:"type"`
	Row      *int                 `json:"row"` // TS 为 number（parseInt 失败时 NaN→JSON null）
	Polarity string               `json:"polarity"`
	StartName string `json:"startName,omitempty"`
	EndName string `json:"endName,omitempty"`
	AddType string `json:"addType,omitempty"`
	Attributes map[string]string `json:"attributes,omitempty"`
	Meta     LayerMeta            `json:"meta"`
	Symbols  map[int]OdbSymbol    `json:"symbols"`
	Features []OdbFeature         `json:"features"`
	VB       ViewBox              `json:"vb"`
	Color    *string              `json:"color,omitempty"`
	Nets     *[]Net               `json:"nets,omitempty"` // 仅正极性铜层设置（含空数组）
	CopperContours []OdbContour `json:"copperContours,omitempty"`
	CopperComponents []OdbCopperComponent `json:"copperComponents,omitempty"`
	SourceFeatureCount int `json:"-"`
	CopperGeometryReconstructed bool `json:"copperGeometryReconstructed,omitempty"`
	CopperGeometryApproximate bool `json:"copperGeometryApproximate,omitempty"`
	CopperGeometryError string `json:"copperGeometryError,omitempty"`
	NetAssignmentSource string `json:"netAssignmentSource,omitempty"`
}

// OdbDesign 顶层解析结果，对应 odb.ts OdbDesign。
type OdbDesign struct {
	Layers   []OdbLayer `json:"layers"`
	EDAData *EDAData `json:"-"`
	EDADataWarnings []string `json:"edaDataWarnings,omitempty"`
	EDADataError string `json:"edaDataError,omitempty"`
	Profile  *ViewBox   `json:"profile,omitempty"`
	ProfileContours []OdbContour `json:"profileContours,omitempty"`
	ProfileGeometryIncomplete bool `json:"profileGeometryIncomplete,omitempty"`
	NetNames []string   `json:"netNames"`
	ViaLinks []ViaConnection `json:"viaLinks,omitempty"`
	ShortCircuits []ShortCircuit `json:"shortCircuits,omitempty"`
}

// FileEntry 输入条目（zip 展开或目录拖入），对应 odb.ts FileEntry
// 的 { path, bytes }；Go 版直接携带字节，Path 统一使用 '/' 分隔。
type FileEntry struct {
	Path  string
	Bytes []byte
}


type ViaPadRef struct {
	LayerName string `json:"layerName"`
	FeatureIndex int `json:"featureIndex"` // -1 when this reference points to a copper component
	ComponentIndex *int `json:"componentIndex,omitempty"`
	NetName string `json:"netName,omitempty"`
	NetNames []string `json:"netNames,omitempty"`
}
type ViaConnection struct {
	DrillLayer string `json:"drillLayer"`
	DrillType string `json:"drillType"`
	X float64 `json:"x"`
	Y float64 `json:"y"`
	StartLayer string `json:"startLayer"`
	EndLayer string `json:"endLayer"`
	Pads []ViaPadRef `json:"pads"`
	HoleNetNames []string `json:"holeNetNames,omitempty"`
}
type ShortCircuit struct {
	DrillLayer string `json:"drillLayer"`
	X float64 `json:"x"`
	Y float64 `json:"y"`
	NetNames []string `json:"netNames"`
	Pads []ViaPadRef `json:"pads"`
}
