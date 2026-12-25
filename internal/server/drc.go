package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"

	"pcb-exploder/internal/drc"
	"pcb-exploder/internal/odb"
)

const companyRulesPath = "config/drc-rules.company.json"

func loadCompanyRules() drc.Rules {
	rules := drc.DefaultRules()
	paths := []string{}
	if exe, err := os.Executable(); err == nil {
		paths = append(paths, filepath.Join(filepath.Dir(exe), companyRulesPath))
	}
	paths = append(paths, companyRulesPath)
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil { continue }
		if err := json.Unmarshal(raw, &rules); err != nil { return drc.DefaultRules() }
		if rules.Name == "" { rules.Name = "company" }
		return rules
	}
	return rules
}

func handleDrcRules(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	writeJSON(w, http.StatusOK, loadCompanyRules())
}

func handleDrcRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize)
	var design odb.OdbDesign
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&design); err != nil {
		writeError(w, http.StatusBadRequest, "DRC 输入数据无效："+err.Error())
		return
	}
	report := drc.Run(&design, loadCompanyRules())
	writeJSON(w, http.StatusOK, report)
}

const drcHTML = `<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>PCB DRC 审查</title>
<style>
:root{color-scheme:dark;font-family:Segoe UI,Microsoft YaHei,sans-serif;background:#101722;color:#e7edf5}body{margin:0;padding:28px}.wrap{max-width:1180px;margin:auto}.top{display:flex;align-items:center;justify-content:space-between;gap:16px}.muted{color:#91a0b4}.panel{background:#192536;border:1px solid #30445e;border-radius:12px;padding:18px;margin:18px 0}.btn{background:#3478d4;color:white;border:0;border-radius:7px;padding:10px 18px;cursor:pointer}.btn:disabled{opacity:.5}.stats{display:flex;gap:12px;flex-wrap:wrap}.stat{background:#22344a;border-radius:8px;padding:12px 18px;min-width:100px}.stat b{font-size:24px;display:block}.error{color:#ff7373}.warning{color:#ffc66d}table{width:100%;border-collapse:collapse;font-size:14px}th,td{text-align:left;padding:10px;border-bottom:1px solid #30445e}th{color:#a9bad0}code{color:#9dc4ff}a{color:#8dbdff}input{margin:12px 0}#status{white-space:pre-wrap}.scroll{overflow:auto}
</style></head><body><div class="wrap">
<div class="top"><div><h1>PCB DRC 审查</h1><div class="muted">ODB++ · 企业规则集 · 第一阶段</div></div><a href="/">返回 PCB 查看器</a></div>
<div class="panel"><h3>1. 导入 Altium Designer 导出的 ODB++</h3><input id="file" type="file" accept=".zip,application/zip"><br><button class="btn" id="run">解析并执行 DRC</button><p id="status" class="muted">请选择 ODB++ ZIP 文件。当前仅支持 ZIP 上传。</p></div>
<div id="report" hidden><div class="panel"><h3>2. 审查摘要</h3><div class="stats"><div class="stat"><b id="errors">0</b>错误</div><div class="stat"><b id="warnings">0</b>警告</div><div class="stat"><b id="info">0</b>提示</div></div><p id="notes" class="muted"></p></div>
<div class="panel"><h3>3. 违规明细</h3><p class="muted">直线下界用于保守风险筛查；二维绕行路径仅为板框/槽孔约束下的候选路径估算，可能未覆盖槽壁/其他铜障碍、阻焊/涂覆及材料条件，不得据此判定安规合格。</p><div class="scroll"><table><thead><tr><th>级别</th><th>规则</th><th>图层</th><th>网络 / 类别</th><th>实际值 / 规则要求</th><th>二维绕行估算</th><th>位置 (mm)</th><th>表面路径</th><th>说明</th></tr></thead><tbody id="rows"></tbody></table></div></div></div>
<script>
const $=id=>document.getElementById(id);
function esc(s){return String(s??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));}
function pathCell(path){
 if(!Array.isArray(path)||path.length<2)return '—';
 const pts=path.filter(p=>Array.isArray(p)&&p.length>=2&&Number.isFinite(Number(p[0]))&&Number.isFinite(Number(p[1])));
 if(pts.length<2)return '—';
 const xs=pts.map(p=>Number(p[0])),ys=pts.map(p=>Number(p[1]));
 const minX=Math.min(...xs),maxX=Math.max(...xs),minY=Math.min(...ys),maxY=Math.max(...ys);
 const scale=Math.min(112/(maxX-minX||1),40/(maxY-minY||1));
 const ox=(120-(maxX-minX)*scale)/2,oy=(48-(maxY-minY)*scale)/2;
 const coords=pts.map(p=>(ox+(Number(p[0])-minX)*scale).toFixed(2)+','+(48-oy-(Number(p[1])-minY)*scale).toFixed(2)).join(' ');
 const first=coords.split(' ')[0].split(','),last=coords.split(' ').slice(-1)[0].split(',');
 const svg='<svg viewBox="0 0 120 48" width="120" height="48" role="img" aria-label="爬电路径示意"><polyline points="'+coords+'" fill="none" stroke="#ffc66d" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/><circle cx="'+first[0]+'" cy="'+first[1]+'" r="2.8" fill="#62d6a5"/><circle cx="'+last[0]+'" cy="'+last[1]+'" r="2.8" fill="#ff7373"/></svg>';
 const detail=pts.map(p=>'('+Number(p[0]).toFixed(3)+', '+Number(p[1]).toFixed(3)+')').join(' → ');
 return '<details><summary>'+pts.length+' 点</summary>'+svg+'<small>'+esc(detail)+'</small></details>';
}
$('run').onclick=async()=>{const f=$('file').files[0];if(!f){$('status').textContent='请先选择 ODB++ ZIP 文件';return;}
$('run').disabled=true;$('status').textContent='正在上传并解析 ODB++…';$('report').hidden=true;
try{const fd=new FormData();fd.append('file',f,f.name);const p=await fetch('/api/odb/parse',{method:'POST',body:fd});const design=await p.json();if(!p.ok)throw Error(design.error||'ODB++ 解析失败');
$('status').textContent='ODB++ 解析完成，正在执行企业 DRC 规则…';const d=await fetch('/api/drc/run',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(design)});const report=await d.json();if(!d.ok)throw Error(report.error||'DRC 执行失败');
$('errors').textContent=report.summary.errors;$('warnings').textContent=report.summary.warnings;$('info').textContent=report.summary.info;$('notes').innerHTML=(report.notes||[]).map(esc).join('<br>');
$('rows').innerHTML=(report.findings||[]).map(x=>'<tr><td class="'+(x.severity==='error'?'error':x.severity==='warning'?'warning':'')+'">'+esc(x.severity)+'</td><td><code>'+esc(x.rule)+'</code></td><td>'+esc(x.layer)+'</td><td>'+esc([x.netA?x.netA+(x.netClassA?' ['+x.netClassA+']':''):'',x.netB?x.netB+(x.netClassB?' ['+x.netClassB+']':''):''].filter(Boolean).join(' / '))+'</td><td>'+(x.actualCount!=null?Number(x.actualCount)+' / '+Number(x.requiredCount):(x.actualMm!=null?Number(x.actualMm).toFixed(4)+' / ':'')+(x.requiredMm!=null?Number(x.requiredMm).toFixed(4):''))+'</td><td>'+(x.pathLengthMm!=null?Number(x.pathLengthMm).toFixed(4):'—')+'</td><td>'+Number(x.x||0).toFixed(3)+', '+Number(x.y||0).toFixed(3)+'</td><td>'+pathCell(x.path)+'</td><td>'+esc(x.message)+'</td></tr>').join('')||'<tr><td colspan="9">未发现已启用规则覆盖范围内的违规项。</td></tr>';
$('report').hidden=false;$('status').textContent='审查完成。规则集：'+report.ruleSet;
}catch(e){$('status').textContent='审查失败：'+e.message;}finally{$('run').disabled=false;}};
</script></div></body></html>`;

func handleDrcPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(drcHTML))
}
