package drc

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"pcb-exploder/internal/odb"
)

func TestPrimitiveSurfaceEndpointsUseCopperBoundary(t *testing.T) {
	a:=primitive{kind:"line",x1:0,y1:0,x2:2,y2:0,r:0.1}
	b:=primitive{kind:"line",x1:0,y1:0.4,x2:2,y2:0.4,r:0.1}
	p,q,ok:=primitiveSurfaceEndpoints(a,b)
	if !ok { t.Fatal("expected copper boundary endpoints") }
	if math.Abs(p[1]-0.1)>1e-8 || math.Abs(q[1]-0.3)>1e-8 {
		t.Fatalf("expected track edges y=0.1 and 0.3, got %v and %v",p,q)
	}
}

func TestRunUsesBoardSurfacePathForCreepageLowerBound(t *testing.T) {
	nets:=[]odb.Net{
		{ID:1,Name:"HV",Explicit:true,PrimitiveIdxs:[]int{0}},
		{ID:2,Name:"RETURN",Explicit:true,PrimitiveIdxs:[]int{1}},
	}
	layer:=odb.OdbLayer{
		Name:"TOP",Meta:odb.LayerMeta{Kind:"topCopper"},
		Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.1,H:0.1}},
		Features:[]odb.OdbFeature{
			{Kind:"line",Symbol:1,Polarity:"P",X1:ptr(0),Y1:ptr(0),X2:ptr(2),Y2:ptr(0)},
			{Kind:"line",Symbol:1,Polarity:"P",X1:ptr(0),Y1:ptr(0.3),X2:ptr(2),Y2:ptr(0.3)},
		},
		Nets:&nets,
	}
	profile:=[]odb.OdbContour{{Type:"I",Points:[][]float64{{-1,-1},{3,-1},{3,1},{-1,1}}}}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{layer},ProfileContours:profile},Rules{
		Name:"test",NetClassAssignments:map[string]string{"HV":"high","RETURN":"return"},
		NetClasses:map[string]NetClassRule{"high":{MinCreepageMM:0.25}},
	})
	found:=false
	for _,f:=range report.Findings {
		if f.Rule=="PCB-CREEPAGE-STRAIGHT-LINE-LOWER-BOUND" {
			found=true
			if math.Abs(f.ActualMM-0.2)>1e-6 { t.Fatalf("expected Euclidean lower bound 0.2 mm, got %.6f",f.ActualMM) }
			if math.Abs(f.PathLengthMM-0.2)>1e-6 { t.Fatalf("expected 2D path estimate 0.2 mm, got %.6f",f.PathLengthMM) }
		}
	}
	if !found { t.Fatalf("expected surface creepage lower-bound warning, got %+v",report.Findings) }
}

func TestRunRoutesCreepageLowerBoundAroundMilledSlot(t *testing.T) {
	nets:=[]odb.Net{
		{ID:1,Name:"HV",Explicit:true,PrimitiveIdxs:[]int{0}},
		{ID:2,Name:"RETURN",Explicit:true,PrimitiveIdxs:[]int{1}},
	}
	layer:=odb.OdbLayer{
		Name:"TOP",Meta:odb.LayerMeta{Kind:"topCopper"},
		Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.1,H:0.1}},
		Features:[]odb.OdbFeature{
			{Kind:"line",Symbol:1,Polarity:"P",X1:ptr(0.49),Y1:ptr(0),X2:ptr(0.51),Y2:ptr(0)},
			{Kind:"line",Symbol:1,Polarity:"P",X1:ptr(0.49),Y1:ptr(1),X2:ptr(0.51),Y2:ptr(1)},
		},
		Nets:&nets,
	}
	profile:=[]odb.OdbContour{
		{Type:"I",Points:[][]float64{{0,-1},{1,-1},{1,2},{0,2}}},
		{Type:"H",Points:[][]float64{{0.4,0.1},{0.6,0.1},{0.6,0.9},{0.4,0.9}}},
	}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{layer},ProfileContours:profile},Rules{
		Name:"test",NetClassAssignments:map[string]string{"HV":"high","RETURN":"return"},
		NetClasses:map[string]NetClassRule{"high":{MinCreepageMM:1.0}},
	})
	for _,f:=range report.Findings {
		if f.Rule=="PCB-CREEPAGE-STRAIGHT-LINE-LOWER-BOUND" {
			want:=0.8+2*math.Hypot(0.09,0.05)
			if math.Abs(f.ActualMM-0.9)>1e-5 { t.Fatalf("expected Euclidean lower bound 0.9 mm, got %.6f",f.ActualMM) }
			if math.Abs(f.PathLengthMM-want)>1e-5 { t.Fatalf("expected slot detour estimate %.6f mm, got %.6f",want,f.PathLengthMM) }
			if f.PathLengthMM<=f.RequiredMM { t.Fatalf("test requires the 2D detour estimate to exceed the configured threshold, got %.6f <= %.6f",f.PathLengthMM,f.RequiredMM) }
			if len(f.Path)<3 { t.Fatalf("expected route coordinates around slot, got %v",f.Path) }
			return
		}
	}
	t.Fatalf("expected a surface-path lower-bound warning around the slot: %+v",report.Findings)
}

func TestReconstructedCopperCreepageOnlyAppliesToOuterLayers(t *testing.T) {
	components:=[]odb.OdbCopperComponent{
		{Index:0,NetName:"HV",Contours:[]odb.OdbContour{{Type:"I",Points:[][]float64{{0,0},{1,0},{1,1},{0,1}}}}},
		{Index:1,NetName:"RETURN",Contours:[]odb.OdbContour{{Type:"I",Points:[][]float64{{1.2,0},{2.2,0},{2.2,1},{1.2,1}}}}},
	}
	profile:=[]odb.OdbContour{{Type:"I",Points:[][]float64{{-1,-1},{3,-1},{3,2},{-1,2}}}}
	rules:=Rules{Name:"test",NetClassAssignments:map[string]string{"HV":"high","RETURN":"return"},NetClasses:map[string]NetClassRule{"high":{MinCreepageMM:0.3}}}
	run:=func(kind string) Report {
		layer:=odb.OdbLayer{Name:"COPPER",Meta:odb.LayerMeta{Kind:kind},Polarity:"NEGATIVE",CopperGeometryReconstructed:true,CopperComponents:components}
		design:=&odb.OdbDesign{Layers:[]odb.OdbLayer{layer},ProfileContours:profile}
		raw,err:=json.Marshal(design)
		if err!=nil { t.Fatal(err) }
		var decoded odb.OdbDesign
		if err:=json.Unmarshal(raw,&decoded); err!=nil { t.Fatal(err) }
		return Run(&decoded,rules)
	}
	outer:=run("topCopper")
	found:=false
	for _,f:=range outer.Findings {
		if f.Rule=="PCB-CREEPAGE-STRAIGHT-LINE-LOWER-BOUND" {
			found=true
			if math.Abs(f.ActualMM-0.2)>1e-6 || math.Abs(f.PathLengthMM-0.2)>1e-6 {
				t.Fatalf("unexpected reconstructed-plane creepage values: %+v",f)
			}
		}
	}
	if !found { t.Fatalf("expected outer reconstructed plane creepage warning, got %+v",outer.Findings) }
	inner:=run("innerCopper")
	for _,f:=range inner.Findings {
		if strings.HasPrefix(f.Rule,"PCB-CREEPAGE-") { t.Fatalf("inner copper must not be treated as an exposed creepage surface: %+v",f) }
	}
}

func TestRunUsesSymmetricCreepageMatrix(t *testing.T) {
	nets:=[]odb.Net{
		{ID:1,Name:"HV",Explicit:true,PrimitiveIdxs:[]int{0}},
		{ID:2,Name:"CHASSIS",Explicit:true,PrimitiveIdxs:[]int{1}},
	}
	layer:=odb.OdbLayer{
		Name:"TOP",
		Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.1,H:0.1}},
		Features:[]odb.OdbFeature{
			{Kind:"line",Symbol:1,Polarity:"P",X1:ptr(0),Y1:ptr(0),X2:ptr(2),Y2:ptr(0)},
			{Kind:"line",Symbol:1,Polarity:"P",X1:ptr(0),Y1:ptr(0.3),X2:ptr(2),Y2:ptr(0.3)},
		},
		Nets:&nets,
	}
	rules:=Rules{
		Name:"test",
		NetClassAssignments:map[string]string{"HV":"PRIMARY_HV","CHASSIS":"CHASSIS"},
		NetClasses:map[string]NetClassRule{"PRIMARY_HV":{WorkingVoltageV:200,OvervoltageCategory:"II",PollutionDegree:2,MaterialGroup:"IIIa",AltitudeM:ptr(0),InsulationType:"reinforced",CoatingCondition:"uncoated",MinElectricalClearanceMM:0.5},"CHASSIS":{WorkingVoltageV:200,OvervoltageCategory:"II",PollutionDegree:2,MaterialGroup:"IIIa",AltitudeM:ptr(0),InsulationType:"reinforced",CoatingCondition:"uncoated",MinElectricalClearanceMM:0.5}},
		CreepageMatrix:map[string]map[string]float64{"CHASSIS":{"PRIMARY_HV":0.25}},
	}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{layer}},rules)
	found:=false
	for _,f:=range report.Findings {
		if f.Rule=="PCB-CREEPAGE-STRAIGHT-LINE-LOWER-BOUND" {
			found=true
			if math.Abs(f.RequiredMM-0.25)>1e-9 || math.Abs(f.ActualMM-0.2)>1e-6 {
				t.Fatalf("unexpected pair-specific creepage matrix finding: %+v",f)
			}
		}
		if f.Rule=="PCB-HV-INSULATION-RULE-INCOMPLETE" {
			t.Fatalf("a configured creepage matrix should satisfy class creepage coverage: %+v",f)
		}
	}
	if !found { t.Fatalf("expected pair-specific creepage matrix warning: %+v",report.Findings) }
}

func TestRunDoesNotApplySurfaceCreepageToPositiveInnerCopper(t *testing.T) {
	nets:=[]odb.Net{
		{ID:1,Name:"HV",Explicit:true,PrimitiveIdxs:[]int{0}},
		{ID:2,Name:"RETURN",Explicit:true,PrimitiveIdxs:[]int{1}},
	}
	layer:=odb.OdbLayer{
		Name:"IN1",Meta:odb.LayerMeta{Kind:"innerCopper"},
		Symbols:map[int]odb.OdbSymbol{1:{Kind:"round",W:0.1,H:0.1}},
		Features:[]odb.OdbFeature{
			{Kind:"line",Symbol:1,Polarity:"P",X1:ptr(0),Y1:ptr(0),X2:ptr(2),Y2:ptr(0)},
			{Kind:"line",Symbol:1,Polarity:"P",X1:ptr(0),Y1:ptr(0.3),X2:ptr(2),Y2:ptr(0.3)},
		},
		Nets:&nets,
	}
	profile:=[]odb.OdbContour{{Type:"I",Points:[][]float64{{-1,-1},{3,-1},{3,1},{-1,1}}}}
	report:=Run(&odb.OdbDesign{Layers:[]odb.OdbLayer{layer},ProfileContours:profile},Rules{
		Name:"test",NetClassAssignments:map[string]string{"HV":"high","RETURN":"return"},
		NetClasses:map[string]NetClassRule{"high":{MinCreepageMM:0.25}},
	})
	for _,f:=range report.Findings {
		if strings.HasPrefix(f.Rule,"PCB-CREEPAGE-") { t.Fatalf("inner copper must use electrical clearance, not surface creepage: %+v",f) }
	}
}
