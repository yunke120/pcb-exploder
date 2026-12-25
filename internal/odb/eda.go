package odb

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// EDAData is the connectivity-oriented <step>/eda/data model.
type EDAData struct {
	Units string `json:"units,omitempty"`
	LayerNames []string `json:"layerNames"`
	Nets []EDANet `json:"nets"`
	NetAttributeNames map[int]string `json:"netAttributeNames,omitempty"`
	NetAttributeText map[int]string `json:"netAttributeText,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}

type EDANet struct {
	Index int `json:"index"`
	Name string `json:"name"`
	ID string `json:"id,omitempty"`
	Attributes string `json:"attributes,omitempty"`
	Subnets []EDASubnet `json:"subnets,omitempty"`
}

type EDASubnet struct {
	Type string `json:"type"`
	Parameters []string `json:"parameters,omitempty"`
	Features []EDAFeatureRef `json:"features,omitempty"`
}

type EDAFeatureRef struct {
	Type string `json:"type"` // C=copper, L=laminate, H=hole
	LayerIndex int `json:"layerIndex"`
	LayerName string `json:"layerName,omitempty"`
	FeatureIndex int `json:"featureIndex"`
}

type EDAFeatureAssignment struct {
	NetIndex int `json:"netIndex"`
	NetName string `json:"netName"`
	SubnetType string `json:"subnetType"`
	FeatureType string `json:"featureType"`
}

// PlaneFeatureAssignments returns FID L features referenced by PLN subnets.
// On negative copper layers these laminate features can identify the surrounding
// background-copper component, but only when geometric containment is unambiguous.
func (d *EDAData) PlaneFeatureAssignments(layerName string) map[int][]EDAFeatureAssignment {
	out:=map[int][]EDAFeatureAssignment{}
	if d==nil { return out }
	for _,net:=range d.Nets {
		for _,subnet:=range net.Subnets {
			if !strings.EqualFold(subnet.Type,"PLN") { continue }
			for _,ref:=range subnet.Features {
				if !strings.EqualFold(ref.LayerName,layerName) || !strings.EqualFold(ref.Type,"L") { continue }
				out[ref.FeatureIndex]=append(out[ref.FeatureIndex],EDAFeatureAssignment{NetIndex:net.Index,NetName:net.Name,SubnetType:subnet.Type,FeatureType:ref.Type})
			}
		}
	}
	return out
}

// FeatureAssignments returns the EDA net/subnet owners for feature indexes on
// one layer. The caller must respect FeatureType: L references laminate, not copper.
func (d *EDAData) FeatureAssignments(layerName, featureType string) map[int][]EDAFeatureAssignment {
	out := map[int][]EDAFeatureAssignment{}
	if d == nil { return out }
	for _, net := range d.Nets {
		for _, subnet := range net.Subnets {
			for _, ref := range subnet.Features {
				if !strings.EqualFold(ref.LayerName, layerName) { continue }
				if featureType != "" && !strings.EqualFold(ref.Type, featureType) { continue }
				out[ref.FeatureIndex] = append(out[ref.FeatureIndex], EDAFeatureAssignment{
					NetIndex: net.Index, NetName: net.Name, SubnetType: subnet.Type, FeatureType: ref.Type,
				})
			}
		}
	}
	return out
}

func parseEDAData(text string) (*EDAData, error) {
	data := &EDAData{LayerNames: []string{}, Nets: []EDANet{}, NetAttributeNames: map[int]string{}, NetAttributeText: map[int]string{}}
	currentNet, currentSubnet := -1, -1
	inLayerList := false
	for lineNo, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" { continue }
		if strings.HasPrefix(line, "#@") || strings.HasPrefix(line, "#&") {
			fields := strings.Fields(strings.TrimPrefix(line, "#"))
			if len(fields) >= 2 {
				prefix := fields[0][:1]
				idx, err := strconv.Atoi(fields[0][1:])
				if err == nil {
					if prefix == "@" { data.NetAttributeNames[idx] = strings.Join(fields[1:], " ") } else { data.NetAttributeText[idx] = strings.Join(fields[1:], " ") }
				}
			}
			inLayerList = false
			continue
		}
		if strings.HasPrefix(line, "#") { continue }
		fields := strings.Fields(line)
		if len(fields) == 0 { continue }
		if inLayerList && !isEDARecord(fields[0]) {
			data.LayerNames = append(data.LayerNames, fields...)
			continue
		}
		inLayerList = false
		switch {
		case strings.HasPrefix(strings.ToUpper(fields[0]), "UNITS="):
			data.Units = strings.TrimSpace(strings.SplitN(fields[0], "=", 2)[1])
		case strings.EqualFold(fields[0], "LYR"):
			data.LayerNames = append(data.LayerNames, fields[1:]...)
			inLayerList = true
		case strings.HasPrefix(fields[0], "@"):
			idx, err := strconv.Atoi(strings.TrimPrefix(fields[0], "@"))
			if err != nil || len(fields) < 2 { data.Warnings = append(data.Warnings, fmt.Sprintf("line %d: malformed net attribute name", lineNo+1)); continue }
			data.NetAttributeNames[idx] = strings.Join(fields[1:], " ")
		case strings.HasPrefix(fields[0], "&"):
			idx, err := strconv.Atoi(strings.TrimPrefix(fields[0], "&"))
			if err != nil || len(fields) < 2 { data.Warnings = append(data.Warnings, fmt.Sprintf("line %d: malformed net attribute text", lineNo+1)); continue }
			data.NetAttributeText[idx] = strings.Join(fields[1:], " ")
		case strings.EqualFold(fields[0], "NET"):
			parts := strings.Split(line, ";")
			nameFields := strings.Fields(strings.TrimSpace(strings.TrimPrefix(parts[0], fields[0])))
			if len(nameFields) == 0 { return nil, fmt.Errorf("eda/data line %d: NET record has no name", lineNo+1) }
			net := EDANet{Index: len(data.Nets), Name: nameFields[0], Subnets: []EDASubnet{}}
			if len(parts) > 1 { net.Attributes = strings.TrimSpace(parts[1]) }
			for _, part := range parts[1:] {
				for _, token := range strings.Fields(part) {
					if strings.HasPrefix(strings.ToUpper(token), "ID=") { net.ID = token[3:] }
				}
			}
			data.Nets = append(data.Nets, net)
			currentNet, currentSubnet = len(data.Nets)-1, -1
		case strings.EqualFold(fields[0], "SNT"):
			if currentNet < 0 || len(fields) < 2 { data.Warnings = append(data.Warnings, fmt.Sprintf("line %d: SNT without NET or type", lineNo+1)); continue }
			sub := EDASubnet{Type: strings.ToUpper(fields[1]), Parameters: append([]string(nil), fields[2:]...), Features: []EDAFeatureRef{}}
			data.Nets[currentNet].Subnets = append(data.Nets[currentNet].Subnets, sub)
			currentSubnet = len(data.Nets[currentNet].Subnets)-1
		case strings.EqualFold(fields[0], "FID"):
			if currentNet < 0 || currentSubnet < 0 || len(fields) < 4 { data.Warnings = append(data.Warnings, fmt.Sprintf("line %d: FID without SNT or incomplete fields", lineNo+1)); continue }
			kind := strings.ToUpper(fields[1])
			if kind != "C" && kind != "L" && kind != "H" { data.Warnings = append(data.Warnings, fmt.Sprintf("line %d: unsupported FID type %q", lineNo+1, fields[1])); continue }
			layerIndex, e1 := strconv.Atoi(fields[2]); featureIndex, e2 := strconv.Atoi(fields[3])
			if e1 != nil || e2 != nil || layerIndex < 0 || featureIndex < 0 { data.Warnings = append(data.Warnings, fmt.Sprintf("line %d: invalid FID indexes", lineNo+1)); continue }
			ref := EDAFeatureRef{Type: kind, LayerIndex: layerIndex, FeatureIndex: featureIndex}
			if layerIndex >= len(data.LayerNames) {
				data.Warnings = append(data.Warnings, fmt.Sprintf("line %d: FID layer index %d is outside LYR table", lineNo+1, layerIndex))
			} else { ref.LayerName = data.LayerNames[layerIndex] }
			data.Nets[currentNet].Subnets[currentSubnet].Features = append(data.Nets[currentNet].Subnets[currentSubnet].Features, ref)
		}
	}
	if len(data.LayerNames) == 0 { data.Warnings = append(data.Warnings, "eda/data has no LYR layer table") }
	return data, nil
}

func isEDARecord(token string) bool {
	switch strings.ToUpper(token) {
	case "HDR", "LYR", "PRP", "NET", "SNT", "FID", "PKG", "PIN", "TOP", "BOT", "UNITS":
		return true
	}
	return strings.HasPrefix(token, "@") || strings.HasPrefix(token, "&") || strings.HasPrefix(strings.ToUpper(token), "UNITS=")
}


// ComputeEDANets builds explicit per-feature net assignments from EDA FID records.
// It returns ok=false when the EDA table is incomplete or feature indexes do not
// cover every positive-polarity copper feature; callers should then use the
// existing geometric/netlist seed reconstruction rather than mixing sources.
func ComputeEDANets(layer *OdbLayer, data *EDAData) ([]Net, bool) {
	if layer == nil || data == nil { return nil, false }
	assignments := data.FeatureAssignments(layer.Name, "C")
	if len(assignments) == 0 { return nil, false }
	byNet := map[int]map[int]bool{}
	featureNets := map[int]map[int]bool{}
	sourceToFeature := map[int]int{}
	for i, feature := range layer.Features {
		if _, exists := sourceToFeature[feature.SourceIndex]; exists { return nil, false }
		sourceToFeature[feature.SourceIndex] = i
	}
	for sourceIndex, refs := range assignments {
		featureIndex, exists := sourceToFeature[sourceIndex]
		if !exists { return nil, false }
		if layer.Features[featureIndex].Polarity == "N" { continue }
		for _, ref := range refs {
			if ref.NetIndex < 0 || ref.NetIndex >= len(data.Nets) { return nil, false }
			if byNet[ref.NetIndex] == nil { byNet[ref.NetIndex] = map[int]bool{} }
			byNet[ref.NetIndex][featureIndex] = true
			if featureNets[sourceIndex] == nil { featureNets[sourceIndex] = map[int]bool{} }
			featureNets[sourceIndex][ref.NetIndex] = true
		}
	}
	for _, feature := range layer.Features {
		if feature.Polarity != "N" && len(featureNets[feature.SourceIndex]) == 0 { return nil, false }
	}
	nets := make([]Net, 0)
	for _, sourceNet := range data.Nets {
		indices := byNet[sourceNet.Index]
		if len(indices) == 0 { continue }
		idxs := make([]int, 0, len(indices))
		for idx := range indices { idxs = append(idxs, idx) }
		sort.Ints(idxs)
		conflictNames := map[string]bool{}
		for _, fi := range idxs {
			for other := range featureNets[fi] {
				if other != sourceNet.Index && other >= 0 && other < len(data.Nets) { conflictNames[data.Nets[other].Name] = true }
			}
		}
		conflicts := make([]string, 0, len(conflictNames))
		for name := range conflictNames { conflicts = append(conflicts, name) }
		sort.Strings(conflicts)
		nets = append(nets, Net{ID: len(nets), Name: sourceNet.Name, PrimitiveIdxs: idxs, Explicit: true, Conflict: len(conflicts)>0, ConflictNetNames: conflicts})
	}
	if len(nets) == 0 { return nil, false }
	return nets, true
}

func mergeNetNames(primary []string, data *EDAData) []string {
	out := make([]string, 0, len(primary))
	seen := map[string]bool{}
	add := func(name string) {
		name = strings.TrimSpace(name)
		key := strings.ToLower(name)
		if name == "" || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, name)
	}
	for _, name := range primary {
		add(name)
	}
	if data != nil {
		for _, net := range data.Nets {
			add(net.Name)
		}
	}
	return out
}
