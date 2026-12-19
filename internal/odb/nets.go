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
	// 走线中心线采样点（用于判断走线是否“穿过”铜箔内部）
	traceSamples := func(f *OdbFeature) [][2]float64 {
		if f.X1 == nil {
			return nil
		}
		if f.Kind == "line" {
			x0, y0, x1, y1 := *f.X1, *f.Y1, *f.X2, *f.Y2
			length := math.Hypot(x1-x0, y1-y0)
			steps := int(math.Max(1, math.Min(48, math.Ceil(length/1.5))))
			pts := make([][2]float64, 0, steps+1)
			for s := 0; s <= steps; s++ {
				t := float64(s) / float64(steps)
				pts = append(pts, [2]float64{x0 + (x1-x0)*t, y0 + (y1-y0)*t})
			}
			return pts
		}
		if f.Kind == "arc" && f.Cx != nil {
			r := math.Hypot(*f.X1-*f.Cx, *f.Y1-*f.Cy)
			a1 := math.Atan2(*f.Y1-*f.Cy, *f.X1-*f.Cx)
			a2 := math.Atan2(*f.Y2-*f.Cy, *f.X2-*f.Cx)
			da := a2 - a1
			for da > math.Pi {
				da -= 2 * math.Pi
			}
			for da < -math.Pi {
				da += 2 * math.Pi
			}
			const steps = 24
			pts := make([][2]float64, 0, steps+1)
			for s := 0; s <= steps; s++ {
				a := a1 + (da*float64(s))/steps
				pts = append(pts, [2]float64{*f.Cx + math.Cos(a)*r, *f.Cy + math.Sin(a)*r})
			}
			return pts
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
			featBox[i] = box{minX: *f.X, minY: *f.Y, maxX: *f.X, maxY: *f.Y}
			continue
		}
		ends := traceEnds(f)
		if len(ends) > 0 {
			bx := box{minX: math.Inf(1), minY: math.Inf(1), maxX: math.Inf(-1), maxY: math.Inf(-1)}
			for _, e := range ends {
				bx.minX = math.Min(bx.minX, e[0])
				bx.minY = math.Min(bx.minY, e[1])
				bx.maxX = math.Max(bx.maxX, e[0])
				bx.maxY = math.Max(bx.maxY, e[1])
			}
			const m = 0.5 // 线宽余量
			featBox[i] = box{minX: bx.minX - m, minY: bx.minY - m, maxX: bx.maxX + m, maxY: bx.maxY + m}
			continue
		}
		featBox[i] = box{minX: math.Inf(1), minY: math.Inf(1), maxX: math.Inf(-1), maxY: math.Inf(-1)}
	}

	// 走线中心线采样点与各 surface 无关，预计算一次，避免在 2b 双层循环中重复生成。
	tracePts := make([][][2]float64, n)
	for i := range feats {
		if isTrace(&feats[i]) {
			tracePts[i] = traceSamples(&feats[i])
		}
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
		if f.Kind == "pad" && f.X != nil {
			addPoint(*f.X, *f.Y, i)
		} else if isTrace(f) {
			for _, e := range traceEnds(f) {
				addPoint(e[0], e[1], i)
			}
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

	const endTol = 0.1 // mm，端点重合容差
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
						if g.Kind == "pad" && g.X != nil {
							if math.Hypot(*g.X-x, *g.Y-y) <= endTol {
								union(i, j)
							}
						} else if isTrace(g) {
							for _, ge := range traceEnds(g) {
								if math.Hypot(ge[0]-x, ge[1]-y) <= endTol {
									union(i, j)
									break
								}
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

	// 2b) 图元落在铜箔内部 → 与该铜箔同网（焊盘中心 / 走线中心线采样点）
	for i := range feats {
		sf := &feats[i]
		if sf.Kind != "surface" {
			continue
		}
		bx := featBox[i]
		for j := range feats {
			if j == i {
				continue
			}
			g := &feats[j]
			if g.Kind != "pad" && !isTrace(g) {
				continue
			}
			gb := featBox[j]
			if gb.maxX < bx.minX || gb.minX > bx.maxX || gb.maxY < bx.minY || gb.minY > bx.maxY {
				continue
			}
			joined := false
			if g.Kind == "pad" && g.X != nil {
				if pointInSurface(sf, *g.X, *g.Y) {
					joined = true
				}
			} else if isTrace(g) {
				if g.Kind == "line" && g.X1 != nil && g.Y1 != nil && g.X2 != nil && g.Y2 != nil {
					joined = segmentTouchesSurface(sf, *g.X1, *g.Y1, *g.X2, *g.Y2)
				} else {
					// 圆弧仍使用采样；其方向/长弧语义需先确认 ODB++ 记录字段后再替换。
					for _, sp := range tracePts[j] {
						if sp[0] < bx.minX || sp[0] > bx.maxX || sp[1] < bx.minY || sp[1] > bx.maxY { continue }
						if pointInSurface(sf, sp[0], sp[1]) { joined = true; break }
					}
				}
			}
			if joined {
				union(i, j)
			}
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
