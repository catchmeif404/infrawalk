import type { WebGLRenderer } from 'three';

// Three's CSS2D labels live outside the WebGL framebuffer. Use their final
// screen coordinates and computed theme, including nested chips and dots.
function paintLabel(ctx: CanvasRenderingContext2D, el: HTMLElement) {
  const r = el.getBoundingClientRect();
  const style = getComputedStyle(el);
  if (!r.width || style.visibility === 'hidden' || el.classList.contains('clutter')) return;
  ctx.save();
  ctx.globalAlpha *= Number(style.opacity);
  ctx.fillStyle = style.backgroundColor;
  ctx.beginPath();
  ctx.roundRect(r.x, r.y, r.width, r.height, parseFloat(style.borderRadius) || 0);
  ctx.fill();
  if (style.borderTopStyle !== 'none') {
    ctx.strokeStyle = style.borderTopColor;
    ctx.stroke();
  }
  if (style.outlineStyle !== 'none') {
    ctx.strokeStyle = style.outlineColor;
    ctx.lineWidth = parseFloat(style.outlineWidth);
    if (style.outlineStyle === 'dashed') ctx.setLineDash([4, 3]);
    ctx.stroke();
  }
  ctx.clip();
  for (const child of el.childNodes) {
    if (child instanceof HTMLElement) {
      paintLabel(ctx, child);
    } else if (child instanceof Text && child.data.trim()) {
      const range = document.createRange();
      range.selectNodeContents(child);
      const rect = range.getBoundingClientRect();
      ctx.fillStyle = style.color;
      ctx.font = style.fontWeight + ' ' + style.fontSize + ' ' + style.fontFamily;
      ctx.textBaseline = 'middle';
      const text = style.textTransform === 'uppercase' ? child.data.toUpperCase() : child.data;
      const y = rect.y + rect.height / 2;
      ctx.fillText(text, rect.x, y);
      if (style.textDecorationLine.includes('line-through')) ctx.fillRect(rect.x, y, rect.width, 1);
    }
  }
  ctx.restore();
}

export function captureMap(renderer: WebGLRenderer, labels: HTMLElement, render: () => void) {
  const bounds = labels.getBoundingClientRect();
  const canvas = document.createElement('canvas');
  const ctx = canvas.getContext('2d');
  if (!ctx || !bounds.width || !bounds.height || renderer.getContext().isContextLost())
    throw new Error('Missing canvas');
  const ratio = renderer.getPixelRatio();
  const scale = Math.min(2, 4096 / Math.max(bounds.width, bounds.height));
  try {
    if (scale !== ratio) renderer.setPixelRatio(scale);
    render();
    canvas.width = renderer.domElement.width;
    canvas.height = renderer.domElement.height;
    ctx.drawImage(renderer.domElement, 0, 0);
  } finally {
    if (scale !== ratio) {
      renderer.setPixelRatio(ratio);
      render();
    }
  }
  ctx.scale(canvas.width / bounds.width, canvas.height / bounds.height);
  ctx.translate(-bounds.x, -bounds.y);
  for (const label of labels.querySelectorAll<HTMLElement>('.bl,.nl,.bundle,.ekind')) paintLabel(ctx, label);
  return canvas;
}

export function download(blob: Blob, name: string) {
  const a = document.createElement('a');
  a.href = URL.createObjectURL(blob);
  a.download = name.replace(/[^\p{L}\p{N}_.-]+/gu, '_');
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 30000);
}
