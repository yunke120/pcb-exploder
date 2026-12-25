package odb

import (
	"fmt"
	"math"
	"sort"
)

// jsRound 对应 JS 的 Math.round：floor(x + 0.5)。
// 与 Go 的 math.Round（四舍五入远离零）在 ±0.5 边界不同，网格键必须用这个。
func jsRound(x float64) float64 { return math.Floor(x + 0.5) }

// pointInPoly 射线法判断点是否在多边形内（偶奇规则），对应 odb.ts:495。
func pointInPoly(poly [][]float64, x, y float64) bool {
	inside := false
	j := len(poly) - 1
	for i := 0; i < len(poly); i++ {
		xi := poly[i][0]
		yi := poly[i][1]
		xj := poly[j][0]
		yj := poly[j][1]
		intersect := (yi > y) != (yj > y) && x < ((xj-xi)*(y-yi))/(yj-yi)+xi
		if intersect {
			inside = !inside
		}
		j = i
	}
	return inside
}

// pointInSurface 点落在铜箔内部：在外部轮廓内、且不在任何内孔内。对应 odb.ts:509。
func pointInSurface(f *OdbFeature, x, y float64) bool {
	if f.Poly == nil || len(f.Poly) < 3 {
		return false
	}
	if !pointInPoly(f.Poly, x, y) {
		return false
	}
	for _, h := range f.Holes {
		if len(h) >= 3 && pointInPoly(h, x, y) {
			return false
		}
	}
	return true
}

// box 图元包围盒。
type box struct {
	minX, minY, maxX, maxY float64
}

// gridCell 空间网格键（替代 fmt.Sprintf 字符串键，避免热点循环里反复分配）。
type gridCell struct{ x, y int }

// pointSegmentDistance 返回点到有限线段的最短距离。
func pointSegmentDistance(px, py, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	l2 := dx*dx + dy*dy
	if l2 <= 1e-24 {
		return math.Hypot(px-ax, py-ay)
	}
	t := ((px-ax)*dx + (py-ay)*dy) / l2
	t = math.Max(0, math.Min(1, t))
	return math.Hypot(px-(ax+t*dx), py-(ay+t*dy))
}

func orient2D(ax, ay, bx, by, cx, cy float64) float64 {
	return (bx-ax)*(cy-ay) - (by-ay)*(cx-ax)
}

func segmentsIntersect(ax, ay, bx, by, cx, cy, dx, dy float64) bool {
	const eps = 1e-12
	o1 := orient2D(ax, ay, bx, by, cx, cy)
	o2 := orient2D(ax, ay, bx, by, dx, dy)
	o3 := orient2D(cx, cy, dx, dy, ax, ay)
	o4 := orient2D(cx, cy, dx, dy, bx, by)
	if ((o1 > eps && o2 < -eps) || (o1 < -eps && o2 > eps)) &&
		((o3 > eps && o4 < -eps) || (o3 < -eps && o4 > eps)) {
		return true
	}
	if math.Abs(o1) <= eps && pointSegmentDistance(cx, cy, ax, ay, bx, by) <= eps { return true }
	if math.Abs(o2) <= eps && pointSegmentDistance(dx, dy, ax, ay, bx, by) <= eps { return true }
	if math.Abs(o3) <= eps && pointSegmentDistance(ax, ay, cx, cy, dx, dy) <= eps { return true }
	if math.Abs(o4) <= eps && pointSegmentDistance(bx, by, cx, cy, dx, dy) <= eps { return true }
	return false
}

// segmentDistance 两条有限线段的最短距离，包含交叉、T 形连接和共线重叠。
func segmentDistance(ax, ay, bx, by, cx, cy, dx, dy float64) float64 {
	if segmentsIntersect(ax, ay, bx, by, cx, cy, dx, dy) {
		return 0
	}
	return math.Min(
		math.Min(pointSegmentDistance(ax, ay, cx, cy, dx, dy), pointSegmentDistance(bx, by, cx, cy, dx, dy)),
		math.Min(pointSegmentDistance(cx, cy, ax, ay, bx, by), pointSegmentDistance(dx, dy, ax, ay, bx, by)),
	)
}

// segmentTouchesSurface 检查中心线是否进入或穿过 Surface 铜区。
// 除端点/中点外还检查轮廓边相交，避免长线段跨过窄铜区时被固定采样漏掉。
func segmentTouchesSurface(f *OdbFeature, ax, ay, bx, by float64) bool {
	if pointInSurface(f, ax, ay) || pointInSurface(f, bx, by) ||
		pointInSurface(f, (ax+bx)/2, (ay+by)/2) {
		return true
	}
	check := func(poly [][]float64) bool {
		if len(poly) < 2 { return false }
		for i := range poly {
			j := (i + 1) % len(poly)
			if segmentsIntersect(ax, ay, bx, by, poly[i][0], poly[i][1], poly[j][0], poly[j][1]) {
				return true
			}
		}
		return false
	}
	if check(f.Poly) { return true }
	for _, hole := range f.Holes {
		if check(hole) { return true }
	}
	return false
}

// featureTraceRadius 返回走线/圆弧的铜半宽；符号缺失时返回 0，不猜测尺寸。
func featureTraceRadius(f *OdbFeature, symbols map[int]OdbSymbol) float64 {
	sym, ok := symbols[f.Symbol]
	if !ok { return 0 }
	w := math.Min(sym.W, sym.H)
	if sym.D != nil { w = *sym.D }
	if w <= 0 || math.IsNaN(w) || math.IsInf(w, 0) { return 0 }
	return w / 2
}


// countMap 保序计数器：复刻 JS Map 的插入序（众数平票时先插入者胜）。
type countMap struct {
	order []int
	m     map[int]int
}

func newCountMap() *countMap { return &countMap{m: make(map[int]int)} }

func (c *countMap) inc(k int) {
	if _, ok := c.m[k]; !ok {
		c.order = append(c.order, k)
	}
	c.m[k]++
}

func (c *countMap) get(k int) int { return c.m[k] }

// orderedIntMap 保序 int → []int 映射：复刻 JS Map 的插入序遍历。
type orderedIntMap struct {
	order []int
	m     map[int][]int
}

func newOrderedIntMap() *orderedIntMap { return &orderedIntMap{m: make(map[int][]int)} }

func (o *orderedIntMap) append(k, v int) {
	if _, ok := o.m[k]; !ok {
		o.order = append(o.order, k)
	}
	o.m[k] = append(o.m[k], v)
}

// ComputeOdbNets 对应 odb.ts 的 computeOdbNets（odb.ts:523）。
//
// 网络重建（种子点直接绑定，不做邻近容差连通，避免跨安全间距误连）：
//  1) 焊盘      —— netlist 种子点中心匹配（0.15mm 容差）直接绑定网名；
//  2) 铜箔      —— 由落在其内部(不含内孔)的焊盘/种子点众数确定网名；
//  3) 走线      —— 按“端点精确重合”(0.1mm)连通到焊盘/走线/铜箔后传播网名。
func ComputeOdbNets(layer *OdbLayer, nl *Netlist) []Net {
	feats := layer.Features
	n := len(feats)
	if n == 0 {
		return []Net{}
	}
	netNames := nl.NetNames
	seeds := make([]NetlistSeed, 0, len(nl.Seeds))
	for _, s := range nl.Seeds {
		if s.Netref > 0 {
			seeds = append(seeds, s)
		}
	}
	featNet := make([]int, n)
	for i := range featNet {
		featNet[i] = -1
	}

	isTrace := func(f *OdbFeature) bool { return f.Kind == "line" || f.Kind == "arc" }
	traceEnds := func(f *OdbFeature) [][2]float64 {
		if f.X1 == nil {
			return nil
		}
		if f.Kind == "line" || f.Kind == "arc" {
			return [][2]float64{{*f.X1, *f.Y1}, {*f.X2, *f.Y2}}
		}
		return nil
	}

	// ---- 1) 焊盘：种子点中心匹配直接绑定网名 ----
	const sc = 1.0 // mm，种子网格粒度
	seedGrid := make(map[gridCell][]int)
	for i, s := range seeds {
		k := gridCell{int(math.Floor(s.X / sc)), int(math.Floor(s.Y / sc))}
		seedGrid[k] = append(seedGrid[k], i)
	}
	findSeedNet := func(x, y, tol float64) int {
		best := -1
		bestD := tol
		cx := int(math.Floor(x / sc))
		cy := int(math.Floor(y / sc))
		for gx := -1; gx <= 1; gx++ {
			for gy := -1; gy <= 1; gy++ {
				bucket, ok := seedGrid[gridCell{cx + gx, cy + gy}]
				if !ok {
					continue
				}
				for _, si := range bucket {
					s := seeds[si]
					d := math.Hypot(s.X-x, s.Y-y)
					if d < bestD {
						bestD = d
						best = s.Netref
					}
				}
			}
		}
		return best
	}
	for i := range feats {
		f := &feats[i]
		if f.Kind == "pad" && f.X != nil {
			nr := findSeedNet(*f.X, *f.Y, 0.15)
			if nr > 0 {
				featNet[i] = nr
			}
		}
	}

	// 各图元包围盒（铜箔=多边形 bbox，走线=端点 bbox±0.5，焊盘=点）
	featBox := make([]box, n)
	for i := range feats {
		f := &feats[i]
		if f.Kind == "surface" && f.Poly != nil {
			bx := box{minX: math.Inf(1), minY: math.Inf(1), maxX: math.Inf(-1), maxY: math.Inf(-1)}
			for _, p := range f.Poly {
				bx.minX = math.Min(bx.minX, p[0])
				bx.minY = math.Min(bx.minY, p[1])
				bx.maxX = math.Max(bx.maxX, p[0])
				bx.maxY = math.Max(bx.maxY, p[1])
			}
			featBox[i] = bx
			continue
		}
		if f.Kind == "pad" && f.X != nil {
			if sym, ok := layer.Symbols[f.Symbol]; ok { featBox[i] = padBounds(*f, sym) } else { featBox[i] = box{minX:*f.X,minY:*f.Y,maxX:*f.X,maxY:*f.Y} }
			continue
		}
		ends := traceEnds(f)
		if len(ends) > 0 {
			bx := box{minX: math.Inf(1), minY: math.Inf(1), maxX: math.Inf(-1), maxY: math.Inf(-1)}
			points := ends
			if f.Kind == "arc" { if arc := arcPolyline(f, layer.Symbols); len(arc)>0 { points=arc } }
			for _, e := range points { bx.minX=math.Min(bx.minX,e[0]); bx.minY=math.Min(bx.minY,e[1]); bx.maxX=math.Max(bx.maxX,e[0]); bx.maxY=math.Max(bx.maxY,e[1]) }
			r := featureTraceRadius(f, layer.Symbols)
			featBox[i] = box{minX: bx.minX-r, minY: bx.minY-r, maxX: bx.maxX+r, maxY: bx.maxY+r}
			continue
		}
		featBox[i] = box{minX: math.Inf(1), minY: math.Inf(1), maxX: math.Inf(-1), maxY: math.Inf(-1)}
	}


	// ---- 2) 连通图（并查集） ----
	const pc = 0.5 // mm，端点网格粒度
	pointGrid := make(map[gridCell][]int)
	addPoint := func(x, y float64, fi int) {
		k := gridCell{int(jsRound(x / pc)), int(jsRound(y / pc))}
		pointGrid[k] = append(pointGrid[k], fi)
	}
	for i := range feats {
		f := &feats[i]
		if isTrace(f) && f.Polarity != "N" {
			for _, e := range traceEnds(f) { addPoint(e[0], e[1], i) }
		}
	}

	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	var find func(x int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			parent[ra] = rb
		}
	}

	// Endpoint snapping is only a floating-point guard. Copper width is handled
	// by the geometric line/arc contact tests below; a 0.1 mm endpoint snap can
	// bridge a real clearance gap and falsely merge unrelated nets.
	const endTol = 1e-6 // mm，数值误差容差，不作为几何吸附距离
	// 2a) 走线端点 ↔ 焊盘/走线（精确重合）
	for i := range feats {
		f := &feats[i]
		if !isTrace(f) {
			continue
		}
		for _, e := range traceEnds(f) {
			x, y := e[0], e[1]
			cx := int(jsRound(x / pc))
			cy := int(jsRound(y / pc))
			for gx := -1; gx <= 1; gx++ {
				for gy := -1; gy <= 1; gy++ {
					bucket, ok := pointGrid[gridCell{cx + gx, cy + gy}]
					if !ok {
						continue
					}
					for _, j := range bucket {
						if j == i {
							continue
						}
						g := &feats[j]
						if isTrace(g) && g.Polarity != "N" {
							for _, ge := range traceEnds(g) {
								if math.Hypot(ge[0]-x, ge[1]-y) <= endTol { union(i, j); break }
							}
						}
					}
				}
			}
		}
	}
	// 2a-2) 走线中心线相交/接触：补齐端点规则无法识别的 X 形交叉、T 形连接。
	// 采用按 minX 排序的 sweep-and-prune，先用铜宽扩张后的 AABB 剔除大部分不相交线段。
	type traceBox struct {
		fi int
		minX, minY, maxX, maxY float64
		r float64
	}
	traceBoxes := make([]traceBox, 0)
	for i := range feats {
		f := &feats[i]
		if f.Kind != "line" || f.Polarity == "N" || f.X1 == nil || f.Y1 == nil || f.X2 == nil || f.Y2 == nil {
			continue
		}
		r := featureTraceRadius(f, layer.Symbols)
		traceBoxes = append(traceBoxes, traceBox{
			fi: i,
			minX: math.Min(*f.X1, *f.X2)-r, minY: math.Min(*f.Y1, *f.Y2)-r,
			maxX: math.Max(*f.X1, *f.X2)+r, maxY: math.Max(*f.Y1, *f.Y2)+r, r: r,
		})
	}
	sort.Slice(traceBoxes, func(i, j int) bool { return traceBoxes[i].minX < traceBoxes[j].minX })
	for i := 0; i < len(traceBoxes); i++ {
		a := traceBoxes[i]
		fa := &feats[a.fi]
		for j := i+1; j < len(traceBoxes) && traceBoxes[j].minX <= a.maxX; j++ {
			b := traceBoxes[j]
			if b.minY > a.maxY || b.maxY < a.minY { continue }
			fb := &feats[b.fi]
			if segmentDistance(*fa.X1, *fa.Y1, *fa.X2, *fa.Y2, *fb.X1, *fb.Y1, *fb.X2, *fb.Y2) <= a.r+b.r+1e-9 {
				union(a.fi, b.fi)
			}
		}
	}

	// 2a-3) 焊盘实际外形连接：线段/圆弧触碰焊盘铜形状才建立连接。
	// 使用焊盘轮廓和线宽膨胀判定；Donut 的内孔作为独立负轮廓保留。
	padIdxs := make([]int, 0)
	for i := range feats { if feats[i].Kind == "pad" && feats[i].Polarity != "N" && feats[i].X != nil { padIdxs = append(padIdxs, i) } }
	traceIdxs := make([]int, 0)
	tracePaths := make(map[int][][2]float64)
	for i := range feats {
		f := &feats[i]
		if f.Polarity == "N" { continue }
		if f.Kind == "line" && f.X1 != nil && f.Y1 != nil && f.X2 != nil && f.Y2 != nil {
			traceIdxs = append(traceIdxs, i)
			tracePaths[i] = [][2]float64{{*f.X1,*f.Y1},{*f.X2,*f.Y2}}
		} else if f.Kind == "arc" {
			if p := arcPolyline(f, layer.Symbols); len(p) >= 2 { traceIdxs = append(traceIdxs, i); tracePaths[i] = p }
		}
	}
	for _, pi := range padIdxs {
		pad := &feats[pi]
		sym, ok := layer.Symbols[pad.Symbol]; if !ok { continue }
		for _, ti := range traceIdxs {
			path := tracePaths[ti]
			if len(path)==0 { continue }
			pb, tb := featBox[pi], featBox[ti]
			if pb.maxX < tb.minX || pb.minX > tb.maxX || pb.maxY < tb.minY || pb.minY > tb.maxY { continue }
			radius := featureTraceRadius(&feats[ti], layer.Symbols)
			if padTouchesPolyline(*pad, sym, path, radius) { union(pi, ti) }
		}
	}
	// 焊盘之间也按真实轮廓接触判断，避免只凭中心点距离造成误连。
	for a := 0; a < len(padIdxs); a++ {
		ia := padIdxs[a]; sa, oka := layer.Symbols[feats[ia].Symbol]; if !oka { continue }
		for b := a+1; b < len(padIdxs); b++ {
			ib := padIdxs[b]; sb, okb := layer.Symbols[feats[ib].Symbol]; if !okb { continue }
			ba, bb := featBox[ia], featBox[ib]
			if ba.maxX < bb.minX || ba.minX > bb.maxX || ba.maxY < bb.minY || ba.minY > bb.maxY { continue }
			if padTouchesPad(feats[ia], sa, feats[ib], sb) { union(ia, ib) }
		}
	}


	// 2a-4) 圆弧与走线/圆弧的中段连通性。弧段先按弓高误差细分，
	// 再计算折线段间距并计入两者实际铜半宽。
	for ai, aidx := range traceIdxs {
		for bi := ai+1; bi < len(traceIdxs); bi++ {
			bidx := traceIdxs[bi]
			if feats[aidx].Kind != "arc" && feats[bidx].Kind != "arc" { continue }
			ba, bb := featBox[aidx], featBox[bidx]
			if ba.maxX < bb.minX || ba.minX > bb.maxX || ba.maxY < bb.minY || ba.minY > bb.maxY { continue }
			ra := featureTraceRadius(&feats[aidx], layer.Symbols)
			rb := featureTraceRadius(&feats[bidx], layer.Symbols)
			if polylineDistance(tracePaths[aidx],tracePaths[bidx]) <= ra+rb+1e-9 { union(aidx,bidx) }
		}
	}

	// 2b) 正极性焊盘/走线/圆弧触碰正极性 Surface 铜区时建立连接。
	for i := range feats {
		sf := &feats[i]
		if sf.Kind != "surface" || sf.Polarity == "N" { continue }
		bx := featBox[i]
		for j := range feats {
			if j == i || feats[j].Polarity == "N" { continue }
			g := &feats[j]
			if g.Kind != "pad" && !isTrace(g) { continue }
			gb := featBox[j]
			if gb.maxX < bx.minX || gb.minX > bx.maxX || gb.maxY < bx.minY || gb.minY > bx.maxY { continue }
			joined := false
			if g.Kind == "pad" && g.X != nil {
				if sym, ok := layer.Symbols[g.Symbol]; ok { joined = padTouchesSurface(*g, sym, sf) }
			} else if g.Kind == "line" && g.X1 != nil && g.Y1 != nil && g.X2 != nil && g.Y2 != nil {
				joined = segmentTouchesSurfaceWithRadius(sf, *g.X1, *g.Y1, *g.X2, *g.Y2, featureTraceRadius(g, layer.Symbols))
			} else if g.Kind == "arc" {
				path := arcPolyline(g, layer.Symbols)
				for k:=0;k+1<len(path);k++ { if segmentTouchesSurfaceWithRadius(sf,path[k][0],path[k][1],path[k+1][0],path[k+1][1],featureTraceRadius(g, layer.Symbols)) { joined=true; break } }
			}
			if joined { union(i,j) }
		}
	}

	// ---- 按物理连通分量汇总显式网名 ----
	// 一个物理连通分量若包含多个不同 netref，必须报告冲突，不能用众数
	// 把短路网络静默归并成其中一个网名。
	componentMembers := make(map[int][]int)
	var componentOrder []int
	componentRefs := make(map[int][]int)
	componentRefSeen := make(map[int]map[int]bool)
	for i := 0; i < n; i++ {
		r := find(i)
		if _, ok := componentMembers[r]; !ok {
			componentOrder = append(componentOrder, r)
		}
		componentMembers[r] = append(componentMembers[r], i)
		if nr := featNet[i]; nr > 0 {
			if componentRefSeen[r] == nil {
				componentRefSeen[r] = make(map[int]bool)
			}
			if !componentRefSeen[r][nr] {
				componentRefSeen[r][nr] = true
				componentRefs[r] = append(componentRefs[r], nr)
			}
		}
	}

	// 保留现有前端契约：同一个显式网名的多个物理分量仍聚合为一个 Net。
	byNet := newOrderedIntMap()
	conflicts := make([]Net, 0)
	unassignedByRoot := newOrderedIntMap()
	for _, r := range componentOrder {
		idxs := componentMembers[r]
		refs := componentRefs[r]
		switch len(refs) {
		case 0:
			for _, idx := range idxs {
				unassignedByRoot.append(r, idx)
			}
		case 1:
			for _, idx := range idxs {
				byNet.append(refs[0], idx)
			}
		default:
			conflictNames := make([]string, 0, len(refs))
			for _, nr := range refs {
				name := ""
				if nr < len(netNames) {
					name = netNames[nr]
				}
				if name == "" {
					name = fmt.Sprintf("$%d", nr)
				}
				conflictNames = append(conflictNames, name)
			}
			conflicts = append(conflicts, Net{
				Name: "网名冲突",
				PrimitiveIdxs: append([]int(nil), idxs...),
				Explicit: false,
				Conflict: true,
				ConflictNetNames: conflictNames,
			})
		}
	}

	nets := []Net{}
	id := 0
	for _, nr := range byNet.order {
		idxs := byNet.m[nr]
		name := ""
		if nr < len(netNames) {
			name = netNames[nr]
		}
		if name == "" {
			name = fmt.Sprintf("Net %d", nr)
		}
		nets = append(nets, Net{ID: id, Name: name, PrimitiveIdxs: idxs, Explicit: true})
		id++
	}
	for _, conflict := range conflicts {
		conflict.ID = id
		nets = append(nets, conflict)
		id++
	}
	synth := 1
	for _, r := range unassignedByRoot.order {
		idxs := unassignedByRoot.m[r]
		nets = append(nets, Net{ID: id, Name: fmt.Sprintf("Net %d", synth), PrimitiveIdxs: idxs, Explicit: false})
		id++
		synth++
	}
	sort.SliceStable(nets, func(a, b int) bool {
		return len(nets[a].PrimitiveIdxs) > len(nets[b].PrimitiveIdxs)
	})
	return nets
}
