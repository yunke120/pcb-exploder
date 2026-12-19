// Canvas 渲染层 —— 从原 src/lib/odb.ts（commit 83c4ee8）的渲染部分原样抽出：
// drawSymbolPath（odb.ts:838）、drawFeature（odb.ts:896）、renderOdbToTexture（odb.ts:986）。
// 解析已移至 Go 后端，此处只负责把几何数据画成 three.js 纹理。

import * as THREE from 'three'
import type { GlobalBox } from './geometry'
import type { OdbFeature, OdbLayer, OdbSymbol } from './odbTypes'

function drawSymbolPath(ctx: CanvasRenderingContext2D, sym: OdbSymbol, x: number, y: number) {
  ctx.beginPath()
  switch (sym.kind) {
    case 'round':
    case 'unknown': {
      const r = (sym.d ?? sym.w) / 2
      ctx.arc(x, y, r, 0, Math.PI * 2)
      break
    }
    case 'square':
    case 'rect': {
      const w = sym.w
      const h = sym.h
      const r = Math.min(sym.r ?? 0, w / 2, h / 2)
      const x0 = x - w / 2
      const y0 = y - h / 2
      if (r <= 0) {
        ctx.rect(x0, y0, w, h)
      } else {
        ctx.moveTo(x0 + r, y0)
        ctx.arcTo(x0 + w, y0, x0 + w, y0 + h, r)
        ctx.arcTo(x0 + w, y0 + h, x0, y0 + h, r)
        ctx.arcTo(x0, y0 + h, x0, y0, r)
        ctx.arcTo(x0, y0, x0 + w, y0, r)
        ctx.closePath()
      }
      break
    }
    case 'oval': {
      ctx.ellipse(x, y, sym.w / 2, sym.h / 2, 0, 0, Math.PI * 2)
      break
    }
    case 'oct': {
      const w = sym.w / 2
      const h = sym.h / 2
      const cw = w * 0.7071
      const ch = h * 0.7071
      ctx.moveTo(-w + cw, -h)
      ctx.lineTo(w - cw, -h)
      ctx.lineTo(w, -h + ch)
      ctx.lineTo(w, h - ch)
      ctx.lineTo(w - cw, h)
      ctx.lineTo(-w + cw, h)
      ctx.lineTo(-w, h - ch)
      ctx.lineTo(-w, -h + ch)
      ctx.closePath()
      break
    }
    case 'donut': {
      const outer = (sym.d ?? sym.w) / 2
      const inner = (sym.inner ?? outer * 0.5) / 2
      ctx.arc(x, y, outer, 0, Math.PI * 2)
      ctx.arc(x, y, inner, 0, Math.PI * 2, true)
      break
    }
  }
}

function drawFeature(
  ctx: CanvasRenderingContext2D,
  f: OdbFeature,
  syms: Record<number, OdbSymbol>,
  color: string,
) {
  const neg = f.polarity === 'N'
  ctx.save()
  if (neg) ctx.globalCompositeOperation = 'destination-out'
  else {
    ctx.globalCompositeOperation = 'source-over'
    ctx.fillStyle = color
    ctx.strokeStyle = color
  }

  if (f.kind === 'pad' && f.x != null && f.y != null) {
    const sym = syms[f.symbol]
    if (sym) {
      ctx.save()
      ctx.translate(f.x, f.y)
      // 符号自带旋转（如 oval…_216）：绕符号中心旋转。
      // 画布 y 轴向下，ODB++ 角度为逆时针（数学正向），故取负角。
      if (sym.rot) ctx.rotate((-sym.rot * Math.PI) / 180)
      drawSymbolPath(ctx, sym, 0, 0)
      ctx.restore()
      if (sym.kind === 'donut') ctx.fill('evenodd')
      else ctx.fill()
    }
  } else if (f.kind === 'line' && f.x1 != null) {
    const sym = syms[f.symbol]
    const w = sym?.d ?? Math.min(sym?.w ?? 1, sym?.h ?? 1)
    ctx.lineWidth = w
    ctx.lineCap = sym?.kind === 'round' || sym?.kind === 'oval' ? 'round' : 'butt'
    ctx.beginPath()
    ctx.moveTo(f.x1, f.y1!)
    ctx.lineTo(f.x2!, f.y2!)
    ctx.stroke()
  } else if (f.kind === 'arc' && f.x1 != null && f.cx != null) {
    const sym = syms[f.symbol]
    const w = sym?.d ?? Math.min(sym?.w ?? 1, sym?.h ?? 1)
    const r = Math.hypot(f.x1 - f.cx, f.y1! - f.cy!)
    if (r < 1e-6) {
      drawFeature(ctx, { kind: 'pad', symbol: f.symbol, polarity: f.polarity, x: f.x1, y: f.y1 }, syms, color)
    } else if (
      // 起点与终点重合 → 整圆（ODB++ 用「起终同点」表示 360° 圆），整圈描边
      Math.abs(f.x1 - f.x2!) < 1e-9 &&
      Math.abs(f.y1! - f.y2!) < 1e-9
    ) {
      ctx.lineWidth = w
      ctx.beginPath()
      ctx.arc(f.cx, f.cy!, r, 0, Math.PI * 2)
      ctx.stroke()
    } else {
      const a1 = Math.atan2(f.y1! - f.cy!, f.x1 - f.cx!)
      const a2 = Math.atan2(f.y2! - f.cy!, f.x2! - f.cx!)
      let da = a2 - a1
      while (da > Math.PI) da -= 2 * Math.PI
      while (da < -Math.PI) da += 2 * Math.PI
      const steps = 32
      ctx.lineWidth = w
      ctx.lineCap = 'round'
      ctx.beginPath()
      for (let s = 0; s <= steps; s++) {
        const a = a1 + (da * s) / steps
        const px = f.cx + Math.cos(a) * r
        const py = f.cy! + Math.sin(a) * r
        if (s === 0) ctx.moveTo(px, py)
        else ctx.lineTo(px, py)
      }
      ctx.stroke()
    }
  } else if (f.kind === 'surface' && (f.contours?.length || (f.poly && f.poly.length >= 3))) {
    ctx.beginPath()
    if (f.contours?.length) {
      // ODB++ may contain multiple islands, holes, and nested islands. Canvas even-odd
      // filling preserves the topology without assuming that every ring is a hole.
      for (const contour of f.contours) {
        const points = contour.points
        if (points.length < 3) continue
        ctx.moveTo(points[0][0], points[0][1])
        for (let k = 1; k < points.length; k++) ctx.lineTo(points[k][0], points[k][1])
        ctx.closePath()
      }
      ctx.fill('evenodd')
    } else if (f.poly && f.poly.length >= 3) {
      // Backward compatibility for older API payloads that only contain poly/holes.
      ctx.moveTo(f.poly[0][0], f.poly[0][1])
      for (let k = 1; k < f.poly.length; k++) ctx.lineTo(f.poly[k][0], f.poly[k][1])
      ctx.closePath()
      if (f.holes?.length) {
        for (const h of f.holes) {
          if (h.length < 3) continue
          ctx.moveTo(h[0][0], h[0][1])
          for (let k = 1; k < h.length; k++) ctx.lineTo(h[k][0], h[k][1])
          ctx.closePath()
        }
        ctx.fill('evenodd')
      } else ctx.fill()
    }
  }
  ctx.restore()
}

function drawCopperContours(ctx: CanvasRenderingContext2D, contours: { points: number[][] }[], color: string) {
  ctx.beginPath()
  for (const contour of contours) {
    if (contour.points.length < 3) continue
    ctx.moveTo(contour.points[0][0], contour.points[0][1])
    for (let i = 1; i < contour.points.length; i++) {
      ctx.lineTo(contour.points[i][0], contour.points[i][1])
    }
    ctx.closePath()
  }
  ctx.fillStyle = color
  ctx.fill('evenodd')
}

/**
 * 将 ODB++ 图层渲染为 three.js 纹理。
 * 画布尺寸与坐标变换逻辑与原版一致，保证同一全局板框内精准对齐。
 * indices 指定时仅渲染这些图元（用于网络高亮叠加层）。
 */
export function renderOdbToTexture(
  layer: OdbLayer,
  g: GlobalBox,
  aspect: number,
  color: string,
  indices?: Set<number>,
  maxTexSize = 4096,
): THREE.Texture {
  // 纹理分辨率按板框长边自适应：保证每毫米足够像素密度，放大后细节依然清晰。
  // 上限 4096 兼顾显存占用与老 GPU（Win7 常见集成显卡）的 MAX_TEXTURE_SIZE 兼容性。
  const PX_PER_MM = 40
  const maxTex = Math.min(
    maxTexSize,
    Math.max(1024, Math.round(Math.max(g.w, g.h) * PX_PER_MM)),
  )
  const cw = aspect >= 1 ? maxTex : Math.round(maxTex * aspect)
  const ch = aspect >= 1 ? Math.round(maxTex / aspect) : maxTex
  const canvas = document.createElement('canvas')
  canvas.width = cw
  canvas.height = ch
  const ctx = canvas.getContext('2d')!
  ctx.clearRect(0, 0, cw, ch)

  const scale = cw / g.w
  const dx = (layer.vb.minX - g.minX) * scale
  const dy = (layer.vb.minY - g.minY) * scale
  const dw = layer.vb.w * scale
  const dh = layer.vb.h * scale

  ctx.save()
  ctx.translate(dx, dy + dh)
  ctx.scale(dw / layer.vb.w, -dh / layer.vb.h)
  ctx.translate(-layer.vb.minX, -layer.vb.minY)

  if (layer.polarity === 'NEGATIVE') {
    // Negative-layer source features describe laminate, not copper. Render only
    // the reconstructed board-profile-minus-laminate copper region.
    if (layer.copperGeometryReconstructed && layer.copperContours?.length) {
      drawCopperContours(ctx, layer.copperContours, color)
    }
  } else {
    const feats = indices ? layer.features.filter((_, i) => indices.has(i)) : layer.features
    for (const f of feats) drawFeature(ctx, f, layer.symbols, color)
  }
  ctx.restore()

  const tex = new THREE.CanvasTexture(canvas)
  tex.colorSpace = THREE.SRGBColorSpace
  tex.anisotropy = 8
  tex.needsUpdate = true
  return tex
}
