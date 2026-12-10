export type View = { scale: number; x: number; y: number };

export const minScale = 0.1;
export const maxScale = 8;

export function clampScale(s: number) {
  return Math.min(maxScale, Math.max(minScale, s));
}

export function fit(imgW: number, imgH: number, boxW: number, boxH: number, pad = 48): View {
  const scale = clampScale(Math.min((boxW - pad * 2) / imgW, (boxH - pad * 2) / imgH, 1));
  return center(imgW, imgH, boxW, boxH, scale);
}

export function center(imgW: number, imgH: number, boxW: number, boxH: number, scale: number): View {
  return { scale, x: (boxW - imgW * scale) / 2, y: (boxH - imgH * scale) / 2 };
}

export function zoomAt(v: View, nextScale: number, cx: number, cy: number): View {
  const scale = clampScale(nextScale);
  const k = scale / v.scale;
  return { scale, x: cx - (cx - v.x) * k, y: cy - (cy - v.y) * k };
}
