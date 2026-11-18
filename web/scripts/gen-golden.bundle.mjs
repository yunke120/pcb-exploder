// scripts/gen-golden.ts
import { writeFileSync, mkdirSync } from "node:fs";
import { resolve } from "node:path";
import JSZip from "jszip";

// ../../pcb-exploder/src/lib/odb.ts
import * as THREE from "three";

// ../../pcb-exploder/src/lib/layers.ts
var COLOR = {
  topCopper: "#e08a3c",
  bottomCopper: "#c97a30",
  innerCopper: "#b06a28",
  topSolderMask: "#2f9e54",
  bottomSolderMask: "#278a48",
  topSilkscreen: "#eaeaea",
  bottomSilkscreen: "#dcdcdc",
  topPaste: "#cfcfcf",
  bottomPaste: "#bcbcbc",
  keepout: "#e8556a",
  mechanical: "#8c9aa6",
  component: "#7fd1e0",
  outline: "#ffffff",
  drill: "#8aa0b4",
  unknown: "#9aa7b4"
};
function layerColor(kind) {
  return COLOR[kind] ?? "#9aa7b4";
}

// ../../pcb-exploder/src/lib/odb.ts
var INCH_TO_MM = 25.4;
var MIL_TO_MM = 0.0254;
var utf8Strict = new TextDecoder("utf-8", { fatal: true });
var utf8Loose = new TextDecoder("utf-8");
var gbkdec = (() => {
  try {
    return new TextDecoder("gbk");
  } catch {
    return null;
  }
})();
function decodeText(bytes) {
  try {
    return utf8Strict.decode(bytes);
  } catch {
    if (gbkdec) return gbkdec.decode(bytes);
    return utf8Loose.decode(bytes);
  }
}
function parseSymbol(def) {
  let s = def.trim();
  let rot = 0;
  const rotMatch = s.match(/^(.*)_([\d.]+)$/);
  if (rotMatch) {
    const base = rotMatch[1];
    const angle = parseFloat(rotMatch[2]);
    if (isFinite(angle) && /^[a-z]/i.test(base)) {
      s = base;
      rot = (angle % 360 + 360) % 360;
    }
  }
  const withRot = (sym) => rot ? { ...sym, rot } : sym;
  let m = s.match(/^rect([\d.]+)x([\d.]+)(?:xr([\d.]+))?$/i);
  if (m) {
    return withRot({
      kind: "rect",
      w: parseFloat(m[1]) * MIL_TO_MM,
      h: parseFloat(m[2]) * MIL_TO_MM,
      r: m[3] ? parseFloat(m[3]) * MIL_TO_MM : 0
    });
  }
  m = s.match(/^square([\d.]+)(?:x([\d.]+))?$/i);
  if (m) {
    const w = parseFloat(m[1]) * MIL_TO_MM;
    return withRot({ kind: "square", w, h: m[2] ? parseFloat(m[2]) * MIL_TO_MM : w });
  }
  m = s.match(/^oval([\d.]+)x([\d.]+)$/i);
  if (m) {
    return withRot({
      kind: "oval",
      w: parseFloat(m[1]) * MIL_TO_MM,
      h: parseFloat(m[2]) * MIL_TO_MM
    });
  }
  m = s.match(/^oct([\d.]+)x([\d.]+)(?:x([\d.]+))?$/i);
  if (m) {
    return withRot({
      kind: "oct",
      w: parseFloat(m[1]) * MIL_TO_MM,
      h: parseFloat(m[2]) * MIL_TO_MM
    });
  }
  m = s.match(/^donut([\d.]+)(?:x([\d.]+))?$/i);
  if (m) {
    const d2 = parseFloat(m[1]) * MIL_TO_MM;
    return withRot({
      kind: "donut",
      w: d2,
      h: d2,
      d: d2,
      inner: m[2] ? parseFloat(m[2]) * MIL_TO_MM : d2 * 0.5
    });
  }
  m = s.match(/^r([\d.]+)$/i);
  if (m) {
    const d2 = parseFloat(m[1]) * MIL_TO_MM;
    return withRot({ kind: "round", w: d2, h: d2, d: d2 });
  }
  const num = s.match(/[\d.]+/);
  const d = num ? parseFloat(num[0]) * MIL_TO_MM : 1;
  return withRot({ kind: "unknown", w: d, h: d, d });
}
function parseLayerColor(raw) {
  const n = parseInt(raw.trim(), 10);
  if (!Number.isFinite(n) || n < 0 || n > 16777215) return void 0;
  const r = n & 255;
  const g = n >> 8 & 255;
  const b = n >> 16 & 255;
  const hex = (v) => v.toString(16).padStart(2, "0");
  return `#${hex(r)}${hex(g)}${hex(b)}`;
}
function parseFeatures(text) {
  const symbols = {};
  const features = [];
  let minX = Infinity;
  let minY = Infinity;
  let maxX = -Infinity;
  let maxY = -Infinity;
  let color;
  const touch = (x, y, r = 0) => {
    minX = Math.min(minX, x - r);
    minY = Math.min(minY, y - r);
    maxX = Math.max(maxX, x + r);
    maxY = Math.max(maxY, y + r);
  };
  const lines = text.split(/\r?\n/);
  let i = 0;
  const n = lines.length;
  while (i < n) {
    let line = lines[i];
    const semi = line.indexOf(";");
    if (semi >= 0) line = line.slice(0, semi);
    line = line.trim();
    if (!line) {
      i++;
      continue;
    }
    let m = line.match(/^\$(\d+)\s+(.+)$/);
    if (m) {
      symbols[parseInt(m[1], 10)] = parseSymbol(m[2]);
      i++;
      continue;
    }
    if (line[0] === "@" || line[0] === "&" || line[0] === "#") {
      if (line[0] === "#" && color === void 0) {
        const mc = line.match(/Layer_Color\s*=\s*(\d+)/i);
        if (mc) color = parseLayerColor(mc[1]);
      }
      i++;
      continue;
    }
    const parts = line.split(/\s+/);
    const code = parts[0];
    if (code === "P" && parts.length >= 5) {
      const x = parseFloat(parts[1]) * INCH_TO_MM;
      const y = parseFloat(parts[2]) * INCH_TO_MM;
      const sym = parseInt(parts[3], 10);
      const pol = parts[4] === "N" ? "N" : "P";
      features.push({ kind: "pad", symbol: sym, polarity: pol, x, y });
      const sy = symbols[sym];
      const r = (sy?.d ?? sy?.w ?? 1) / 2;
      touch(x, y, r);
      i++;
      continue;
    }
    if (code === "L" && parts.length >= 7) {
      const x1 = parseFloat(parts[1]) * INCH_TO_MM;
      const y1 = parseFloat(parts[2]) * INCH_TO_MM;
      const x2 = parseFloat(parts[3]) * INCH_TO_MM;
      const y2 = parseFloat(parts[4]) * INCH_TO_MM;
      const sym = parseInt(parts[5], 10);
      const pol = parts[6] === "N" ? "N" : "P";
      features.push({ kind: "line", symbol: sym, polarity: pol, x1, y1, x2, y2 });
      const sy = symbols[sym];
      const r = (sy?.d ?? Math.min(sy?.w ?? 1, sy?.h ?? 1)) / 2;
      touch(x1, y1, r);
      touch(x2, y2, r);
      i++;
      continue;
    }
    if (code === "A" && parts.length >= 9) {
      const x1 = parseFloat(parts[1]) * INCH_TO_MM;
      const y1 = parseFloat(parts[2]) * INCH_TO_MM;
      const x2 = parseFloat(parts[3]) * INCH_TO_MM;
      const y2 = parseFloat(parts[4]) * INCH_TO_MM;
      const cx = parseFloat(parts[5]) * INCH_TO_MM;
      const cy = parseFloat(parts[6]) * INCH_TO_MM;
      const sym = parseInt(parts[7], 10);
      const pol = parts[8] === "N" ? "N" : "P";
      features.push({ kind: "arc", symbol: sym, polarity: pol, x1, y1, x2, y2, cx, cy });
      const sy = symbols[sym];
      const r = (sy?.d ?? Math.min(sy?.w ?? 1, sy?.h ?? 1)) / 2;
      touch(x1, y1, r);
      touch(x2, y2, r);
      touch(cx, cy, r);
      i++;
      continue;
    }
    if (code === "S") {
      const pol = parts[1] === "N" ? "N" : "P";
      const contours = [];
      let cur = null;
      i++;
      while (i < n) {
        let l2 = lines[i];
        const semi2 = l2.indexOf(";");
        if (semi2 >= 0) l2 = l2.slice(0, semi2);
        l2 = l2.trim();
        if (!l2) {
          i++;
          continue;
        }
        if (l2.startsWith("OB") || l2.startsWith("OH")) {
          const pp = l2.split(/\s+/);
          const x = parseFloat(pp[1]) * INCH_TO_MM;
          const y = parseFloat(pp[2]) * INCH_TO_MM;
          const c = [[x, y]];
          contours.push(c);
          cur = c;
          i++;
          continue;
        }
        if (l2.startsWith("OS")) {
          const pp = l2.split(/\s+/);
          const x = parseFloat(pp[1]) * INCH_TO_MM;
          const y = parseFloat(pp[2]) * INCH_TO_MM;
          if (cur) cur.push([x, y]);
          i++;
          continue;
        }
        if (l2.startsWith("OE")) {
          cur = null;
          i++;
          continue;
        }
        if (l2.startsWith("SE")) {
          i++;
          break;
        }
        i++;
      }
      if (contours.length > 0 && contours[0].length >= 3) {
        const f = { kind: "surface", symbol: 0, polarity: pol, poly: contours[0] };
        if (contours.length > 1) f.holes = contours.slice(1);
        features.push(f);
        for (const c of contours) for (const p of c) touch(p[0], p[1]);
      }
      continue;
    }
    i++;
  }
  if (!isFinite(minX)) return { symbols, features, vb: { minX: 0, minY: 0, w: 1, h: 1 }, color };
  return { symbols, features, vb: { minX, minY, w: maxX - minX, h: maxY - minY }, color };
}
function parseMatrix(text) {
  const out = [];
  const blocks = text.split(/\}\s*LAYER\s*\{/i);
  for (let b = 1; b < blocks.length; b++) {
    const body = blocks[b];
    const get = (k) => {
      const m = body.match(new RegExp(k + "\\s*=\\s*([^\\n]+)", "i"));
      return m ? m[1].trim() : "";
    };
    const row = parseInt(get("ROW"), 10);
    const type = get("TYPE");
    const name = get("NAME");
    const pol = get("POLARITY") === "NEGATIVE" ? "NEGATIVE" : "POSITIVE";
    if (name) out.push({ row, type, name, polarity: pol });
  }
  return out;
}
function parseNetlist(text) {
  const netNames = [];
  const seeds = [];
  const lines = text.split(/\r?\n/);
  let inPoints = false;
  for (const raw of lines) {
    const line = raw.trim();
    if (line.startsWith("#")) {
      if (/netlist points/i.test(line)) inPoints = true;
      continue;
    }
    if (/^\$\d+/.test(line)) {
      const idx = parseInt(line.slice(1).trim(), 10);
      const name = line.replace(/^\$\d+\s+/, "").trim();
      netNames[idx] = name;
      continue;
    }
    if (inPoints) {
      const p = line.split(/\s+/);
      if (p.length < 4) continue;
      const netref = parseInt(p[0], 10);
      const x = parseFloat(p[2]) * INCH_TO_MM;
      const y = parseFloat(p[3]) * INCH_TO_MM;
      if (!isFinite(x) || !isFinite(y)) continue;
      seeds.push({ netref, x, y });
    }
  }
  return { netNames, seeds };
}
function parseProfile(text) {
  const pts = [];
  for (const raw of text.split(/\r?\n/)) {
    const line = raw.trim();
    if (line.startsWith("OS") || line.startsWith("OB")) {
      const p = line.split(/\s+/);
      if (p.length >= 3) pts.push([parseFloat(p[1]) * INCH_TO_MM, parseFloat(p[2]) * INCH_TO_MM]);
    }
  }
  if (pts.length < 3) return void 0;
  let minX = Infinity;
  let minY = Infinity;
  let maxX = -Infinity;
  let maxY = -Infinity;
  for (const [x, y] of pts) {
    minX = Math.min(minX, x);
    minY = Math.min(minY, y);
    maxX = Math.max(maxX, x);
    maxY = Math.max(maxY, y);
  }
  return { minX, minY, w: maxX - minX, h: maxY - minY };
}
function odbMeta(type, name, row, polarity) {
  const lower = name.toLowerCase();
  const isBot = /bot|comp_\+_bot|overlay_bot/i.test(lower);
  const make = (kind, label, order, renderable = true) => ({
    kind,
    name: label,
    color: layerColor(kind),
    order,
    renderable
  });
  switch (type.toUpperCase()) {
    case "SIGNAL":
      if (/top/.test(lower)) return make("topCopper", "\u9876\u5C42\u94DC\u7B94 (Top Copper)", 100);
      if (/bot/.test(lower)) return make("bottomCopper", "\u5E95\u5C42\u94DC\u7B94 (Bottom Copper)", 30);
      return make("innerCopper", `\u5185\u5C42\u94DC\u7B94 ${name}`, 40 + row % 20);
    case "POWER_GROUND":
    case "PLANE":
      return make("innerCopper", `\u5185\u5C42\u94DC\u7B94 ${name}`, 40 + row % 20);
    case "SOLDER_MASK":
      return make(isBot ? "bottomSolderMask" : "topSolderMask", isBot ? "\u5E95\u5C42\u963B\u710A (Bottom Solder Mask)" : "\u9876\u5C42\u963B\u710A (Top Solder Mask)", isBot ? 20 : 110);
    case "SOLDER_PASTE":
      return make(isBot ? "bottomPaste" : "topPaste", isBot ? "\u5E95\u5C42\u94A2\u7F51 (Bottom Paste)" : "\u9876\u5C42\u94A2\u7F51 (Top Paste)", isBot ? 25 : 130);
    case "SILK_SCREEN":
      return make(isBot ? "bottomSilkscreen" : "topSilkscreen", isBot ? "\u5E95\u5C42\u4E1D\u5370 (Bottom Silkscreen)" : "\u9876\u5C42\u4E1D\u5370 (Top Silkscreen)", isBot ? 10 : 120);
    case "COMPONENT":
      return make("component", `\u5143\u4EF6\u5C42 ${name}`, 135);
    case "DRILL":
      return make("drill", "\u94BB\u5B54 (Drill)", -1, false);
    case "DOCUMENT":
      if (/keepout/i.test(lower)) return make("keepout", "\u7981\u6B62\u5E03\u7EBF\u5C42 (Keep-out)", 60);
      return make("mechanical", `\u673A\u68B0\u5C42 ${name}`, 140, false);
    default:
      return make("unknown", name, 150);
  }
}
function pointInPoly(poly, x, y) {
  let inside = false;
  for (let i = 0, j = poly.length - 1; i < poly.length; j = i++) {
    const xi = poly[i][0];
    const yi = poly[i][1];
    const xj = poly[j][0];
    const yj = poly[j][1];
    const intersect = yi > y !== yj > y && x < (xj - xi) * (y - yi) / (yj - yi) + xi;
    if (intersect) inside = !inside;
  }
  return inside;
}
function pointInSurface(f, x, y) {
  if (!f.poly || f.poly.length < 3) return false;
  if (!pointInPoly(f.poly, x, y)) return false;
  if (f.holes) {
    for (const h of f.holes) if (h.length >= 3 && pointInPoly(h, x, y)) return false;
  }
  return true;
}
function computeOdbNets(layer, netlist) {
  const feats = layer.features;
  const n = feats.length;
  if (n === 0) return [];
  const netNames = netlist.netNames;
  const seeds = netlist.seeds.filter((s) => s.netref > 0);
  const featNet = new Int32Array(n).fill(-1);
  const isTrace = (f) => f.kind === "line" || f.kind === "arc";
  const traceEnds = (f) => {
    if (f.kind === "line" && f.x1 != null) return [[f.x1, f.y1], [f.x2, f.y2]];
    if (f.kind === "arc" && f.x1 != null) return [[f.x1, f.y1], [f.x2, f.y2]];
    return [];
  };
  const traceSamples = (f) => {
    if (f.kind === "line" && f.x1 != null) {
      const x0 = f.x1;
      const y0 = f.y1;
      const x1 = f.x2;
      const y1 = f.y2;
      const len = Math.hypot(x1 - x0, y1 - y0);
      const steps = Math.max(1, Math.min(48, Math.ceil(len / 1.5)));
      const pts = [];
      for (let s = 0; s <= steps; s++) {
        const t = s / steps;
        pts.push([x0 + (x1 - x0) * t, y0 + (y1 - y0) * t]);
      }
      return pts;
    }
    if (f.kind === "arc" && f.x1 != null && f.cx != null) {
      const r = Math.hypot(f.x1 - f.cx, f.y1 - f.cy);
      const a1 = Math.atan2(f.y1 - f.cy, f.x1 - f.cx);
      const a2 = Math.atan2(f.y2 - f.cy, f.x2 - f.cx);
      let da = a2 - a1;
      while (da > Math.PI) da -= 2 * Math.PI;
      while (da < -Math.PI) da += 2 * Math.PI;
      const steps = 24;
      const pts = [];
      for (let s = 0; s <= steps; s++) {
        const a = a1 + da * s / steps;
        pts.push([f.cx + Math.cos(a) * r, f.cy + Math.sin(a) * r]);
      }
      return pts;
    }
    return [];
  };
  const SC = 1;
  const seedGrid = /* @__PURE__ */ new Map();
  seeds.forEach((s, i) => {
    const k = `${Math.floor(s.x / SC)},${Math.floor(s.y / SC)}`;
    if (!seedGrid.has(k)) seedGrid.set(k, []);
    seedGrid.get(k).push(i);
  });
  const findSeedNet = (x, y, tol) => {
    let best = -1;
    let bestD = tol;
    const cx = Math.floor(x / SC);
    const cy = Math.floor(y / SC);
    for (let gx = -1; gx <= 1; gx++)
      for (let gy = -1; gy <= 1; gy++) {
        const bucket = seedGrid.get(`${cx + gx},${cy + gy}`);
        if (!bucket) continue;
        for (const si of bucket) {
          const s = seeds[si];
          const d = Math.hypot(s.x - x, s.y - y);
          if (d < bestD) {
            bestD = d;
            best = s.netref;
          }
        }
      }
    return best;
  };
  for (let i = 0; i < n; i++) {
    const f = feats[i];
    if (f.kind === "pad" && f.x != null) {
      const nr = findSeedNet(f.x, f.y, 0.15);
      if (nr > 0) featNet[i] = nr;
    }
  }
  const featBox = feats.map((f) => {
    if (f.kind === "surface" && f.poly) {
      let minX = Infinity;
      let minY = Infinity;
      let maxX = -Infinity;
      let maxY = -Infinity;
      for (const [px, py] of f.poly) {
        minX = Math.min(minX, px);
        minY = Math.min(minY, py);
        maxX = Math.max(maxX, px);
        maxY = Math.max(maxY, py);
      }
      return { minX, minY, maxX, maxY };
    }
    if (f.kind === "pad" && f.x != null) return { minX: f.x, minY: f.y, maxX: f.x, maxY: f.y };
    const ends = traceEnds(f);
    if (ends.length) {
      let minX = Infinity;
      let minY = Infinity;
      let maxX = -Infinity;
      let maxY = -Infinity;
      for (const [x, y] of ends) {
        minX = Math.min(minX, x);
        minY = Math.min(minY, y);
        maxX = Math.max(maxX, x);
        maxY = Math.max(maxY, y);
      }
      const m = 0.5;
      return { minX: minX - m, minY: minY - m, maxX: maxX + m, maxY: maxY + m };
    }
    return { minX: Infinity, minY: Infinity, maxX: -Infinity, maxY: -Infinity };
  });
  const PC = 0.5;
  const pointGrid = /* @__PURE__ */ new Map();
  const addPoint = (x, y, fi) => {
    const k = `${Math.round(x / PC)},${Math.round(y / PC)}`;
    if (!pointGrid.has(k)) pointGrid.set(k, []);
    pointGrid.get(k).push(fi);
  };
  for (let i = 0; i < n; i++) {
    const f = feats[i];
    if (f.kind === "pad" && f.x != null) addPoint(f.x, f.y, i);
    else if (isTrace(f)) for (const [x, y] of traceEnds(f)) addPoint(x, y, i);
  }
  const parent = new Array(n).fill(0).map((_, i) => i);
  const find = (x) => {
    while (parent[x] !== x) {
      parent[x] = parent[parent[x]];
      x = parent[x];
    }
    return x;
  };
  const union = (a, b) => {
    const ra = find(a);
    const rb = find(b);
    if (ra !== rb) parent[ra] = rb;
  };
  const END_TOL = 0.1;
  for (let i = 0; i < n; i++) {
    const f = feats[i];
    if (!isTrace(f)) continue;
    for (const [x, y] of traceEnds(f)) {
      const cx = Math.round(x / PC);
      const cy = Math.round(y / PC);
      for (let gx = -1; gx <= 1; gx++)
        for (let gy = -1; gy <= 1; gy++) {
          const bucket = pointGrid.get(`${cx + gx},${cy + gy}`);
          if (!bucket) continue;
          for (const j of bucket) {
            if (j === i) continue;
            const g = feats[j];
            if (g.kind === "pad" && g.x != null) {
              if (Math.hypot(g.x - x, g.y - y) <= END_TOL) union(i, j);
            } else if (isTrace(g)) {
              for (const [ex, ey] of traceEnds(g)) if (Math.hypot(ex - x, ey - y) <= END_TOL) {
                union(i, j);
                break;
              }
            }
          }
        }
    }
  }
  for (let i = 0; i < n; i++) {
    const sf = feats[i];
    if (sf.kind !== "surface") continue;
    const box = featBox[i];
    for (let j = 0; j < n; j++) {
      if (j === i) continue;
      const g = feats[j];
      const gb = featBox[j];
      if (gb.maxX < box.minX || gb.minX > box.maxX || gb.maxY < box.minY || gb.minY > box.maxY) continue;
      let joined = false;
      if (g.kind === "pad" && g.x != null) {
        if (pointInSurface(sf, g.x, g.y)) joined = true;
      } else if (isTrace(g)) {
        for (const [x, y] of traceSamples(g)) {
          if (x < box.minX || x > box.maxX || y < box.minY || y > box.maxY) continue;
          if (pointInSurface(sf, x, y)) {
            joined = true;
            break;
          }
        }
      }
      if (joined) union(i, j);
    }
  }
  const compCounts = /* @__PURE__ */ new Map();
  for (let i = 0; i < n; i++) {
    const nr = featNet[i];
    if (nr <= 0) continue;
    const r = find(i);
    if (!compCounts.has(r)) compCounts.set(r, /* @__PURE__ */ new Map());
    const m = compCounts.get(r);
    m.set(nr, (m.get(nr) || 0) + 1);
  }
  const compFinal = /* @__PURE__ */ new Map();
  for (const [r, m] of compCounts) {
    let bestNr = -1;
    let bestC = -1;
    for (const [nr, c] of m) if (c > bestC) {
      bestC = c;
      bestNr = nr;
    }
    compFinal.set(r, bestNr);
  }
  for (let i = 0; i < n; i++) {
    if (featNet[i] > 0) continue;
    const nr = compFinal.get(find(i));
    if (nr != null && nr > 0) featNet[i] = nr;
  }
  const byNet = /* @__PURE__ */ new Map();
  for (let i = 0; i < n; i++) {
    const nr = featNet[i];
    if (nr <= 0) continue;
    if (!byNet.has(nr)) byNet.set(nr, []);
    byNet.get(nr).push(i);
  }
  const nets = [];
  let id = 0;
  for (const [nr, idxs] of byNet) {
    nets.push({ id: id++, name: netNames[nr] || `Net ${nr}`, primitiveIdxs: idxs, explicit: true });
  }
  const unassignedByRoot = /* @__PURE__ */ new Map();
  for (let i = 0; i < n; i++) {
    if (featNet[i] > 0) continue;
    const r = find(i);
    if (!unassignedByRoot.has(r)) unassignedByRoot.set(r, []);
    unassignedByRoot.get(r).push(i);
  }
  let synth = 1;
  for (const [, idxs] of unassignedByRoot) {
    nets.push({ id: id++, name: `Net ${synth++}`, primitiveIdxs: idxs, explicit: false });
  }
  nets.sort((a, b) => b.primitiveIdxs.length - a.primitiveIdxs.length);
  return nets;
}
async function parseOdb(entries) {
  const map = /* @__PURE__ */ new Map();
  for (const e of entries) {
    map.set(e.path.replace(/\\/g, "/").toLowerCase(), e);
  }
  const find = (suffix) => {
    for (const [k, v] of map) if (k.endsWith(suffix.toLowerCase())) return v;
    return void 0;
  };
  const findFirst = (re) => {
    for (const [k, v] of map) if (re.test(k)) return v;
    return void 0;
  };
  const matrixEntry = find("matrix/matrix");
  if (!matrixEntry) throw new Error("\u672A\u627E\u5230 ODB++ matrix/matrix\uFF0C\u53EF\u80FD\u4E0D\u662F ODB++ \u6587\u4EF6");
  const stepMatch = findFirst(/\/steps\/([^/]+)\/layers\//);
  const step = stepMatch ? stepMatch.path.replace(/\\/g, "/").match(/\/steps\/([^/]+)\/layers\//)[1] : "pcb";
  const layerFeatures = (name) => {
    const re = new RegExp(`/${step}/layers/${name.toLowerCase()}/features$`);
    return findFirst(re);
  };
  const netlistEntry = findFirst(/\/netlists\/[^/]+\/netlist$/);
  const profileEntry = find(`${step}/profile`);
  const matrix = parseMatrix(decodeText(await matrixEntry.bytes()));
  const netlist = netlistEntry ? parseNetlist(decodeText(await netlistEntry.bytes())) : { netNames: [], seeds: [] };
  const profile = profileEntry ? parseProfile(decodeText(await profileEntry.bytes())) : void 0;
  const layers = [];
  for (const ml of matrix) {
    const fe = layerFeatures(ml.name);
    if (!fe) continue;
    const parsed = parseFeatures(decodeText(await fe.bytes()));
    const meta = odbMeta(ml.type, ml.name, ml.row, ml.polarity);
    const layer = {
      name: ml.name,
      type: ml.type,
      row: ml.row,
      polarity: ml.polarity,
      meta,
      symbols: parsed.symbols,
      features: parsed.features,
      vb: parsed.vb,
      color: parsed.color
    };
    if (meta.kind === "topCopper" || meta.kind === "bottomCopper" || meta.kind === "innerCopper") {
      layer.nets = computeOdbNets(layer, netlist);
    }
    layers.push(layer);
  }
  return { layers, profile, netNames: netlist.netNames };
}

// scripts/gen-golden.ts
var ZIP = resolve(import.meta.dirname, "../../../pcb-exploder/odb.zip");
var OUT = resolve(import.meta.dirname, "../../fixtures/golden.json");
async function main() {
  const data = new Uint8Array(await (await import("node:fs/promises")).readFile(ZIP));
  const zip = await JSZip.loadAsync(data);
  const entries = [];
  zip.forEach((path, entry) => {
    if (!entry.dir) {
      entries.push({ path: path.replace(/\\/g, "/"), bytes: () => entry.async("uint8array") });
    }
  });
  console.error(`\u6837\u4F8B zip \u6761\u76EE\u6570: ${entries.length}`);
  const design = await parseOdb(entries);
  mkdirSync(resolve(OUT, ".."), { recursive: true });
  writeFileSync(OUT, JSON.stringify(design), "utf8");
  console.error(
    `golden \u5DF2\u5199\u5165: ${OUT}\uFF08${design.layers.length} \u5C42\uFF0CnetNames ${design.netNames.length} \u6761\uFF09`
  );
}
void main();
