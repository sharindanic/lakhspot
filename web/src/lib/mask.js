// Plate masking: the only code that produces pixels allowed to leave the
// phone. Masks are rectangles in 0..1 coordinates of the photo.
//
// The geometry helpers are pure so they can be unit-tested in Node; the
// canvas functions take the canvas factory from the caller's document.

export const OUTPUT_MAX_SIDE = 1280;
export const JPEG_QUALITY = 0.85;

export function outputSize(w, h, maxSide = OUTPUT_MAX_SIDE) {
  const k = Math.min(1, maxSide / Math.max(w, h));
  return { width: Math.max(1, Math.round(w * k)), height: Math.max(1, Math.round(h * k)) };
}

export function clampMask(m) {
  const w = Math.min(1, Math.max(0.02, m.w));
  const h = Math.min(1, Math.max(0.02, m.h));
  const x = Math.min(1 - w, Math.max(0, m.x));
  const y = Math.min(1 - h, Math.max(0, m.y));
  return { ...m, x, y, w, h };
}

// Pixel rectangle for a mask, rounded OUTWARD so no plate edge survives.
export function maskRect(m, width, height) {
  const x0 = Math.max(0, Math.floor(m.x * width));
  const y0 = Math.max(0, Math.floor(m.y * height));
  const x1 = Math.min(width, Math.ceil((m.x + m.w) * width));
  const y1 = Math.min(height, Math.ceil((m.y + m.h) * height));
  return { x: x0, y: y0, w: Math.max(0, x1 - x0), h: Math.max(0, y1 - y0) };
}

// Grows a detected box so the mask also hides the plate frame and edges.
export function padBox(b, pad = 0.2) {
  const px = b.w * pad;
  const py = b.h * pad;
  return clampMask({ x: b.x - px, y: b.y - py, w: b.w + 2 * px, h: b.h + 2 * py });
}

// Merges boxes that overlap, so tiled detections of one plate become one mask.
export function mergeBoxes(boxes) {
  const out = boxes.map((b) => ({ ...b }));
  let merged = true;
  while (merged) {
    merged = false;
    outer: for (let i = 0; i < out.length; i++) {
      for (let j = i + 1; j < out.length; j++) {
        const a = out[i];
        const b = out[j];
        const overlap = a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h;
        if (!overlap) continue;
        const x = Math.min(a.x, b.x);
        const y = Math.min(a.y, b.y);
        out[i] = {
          x,
          y,
          w: Math.max(a.x + a.w, b.x + b.w) - x,
          h: Math.max(a.y + a.h, b.y + b.h) - y,
          score: Math.max(a.score ?? 0, b.score ?? 0),
        };
        out.splice(j, 1);
        merged = true;
        break outer;
      }
    }
  }
  return out;
}

// Draws the photo, scaled down, onto a NEW canvas and paints every mask as
// an opaque black rectangle into the pixels themselves. The result has no
// link to the original: no layers, no metadata, no hidden pixels.
export function flatten(source, sourceWidth, sourceHeight, masks, makeCanvas) {
  const { width, height } = outputSize(sourceWidth, sourceHeight);
  const canvas = makeCanvas(width, height);
  const ctx = canvas.getContext('2d', { alpha: false });
  ctx.drawImage(source, 0, 0, width, height);
  ctx.globalAlpha = 1;
  ctx.globalCompositeOperation = 'source-over';
  ctx.fillStyle = '#000';
  for (const m of masks) {
    const r = maskRect(m, width, height);
    ctx.fillRect(r.x, r.y, r.w, r.h);
  }
  return canvas;
}

// Reads the flattened canvas back and confirms that every masked pixel is
// really black. Upload is refused if this ever fails.
//
// "Black" allows a few levels of slack: Brave, and Safari with fingerprinting
// protection, add +/-1 of noise to canvas readback on purpose. A surviving
// plate pixel is far brighter than this.
export const BLACK_TOLERANCE = 8;

export function verifyMasked(canvas, masks) {
  const ctx = canvas.getContext('2d', { alpha: false });
  for (const m of masks) {
    const r = maskRect(m, canvas.width, canvas.height);
    if (r.w === 0 || r.h === 0) continue;
    const px = ctx.getImageData(r.x, r.y, r.w, r.h).data;
    for (let i = 0; i < px.length; i += 4) {
      if (px[i] > BLACK_TOLERANCE || px[i + 1] > BLACK_TOLERANCE || px[i + 2] > BLACK_TOLERANCE) return false;
    }
  }
  return true;
}

export function toJpeg(canvas) {
  return new Promise((resolve, reject) => {
    canvas.toBlob((b) => (b ? resolve(b) : reject(new Error('Could not encode the photo.'))), 'image/jpeg', JPEG_QUALITY);
  });
}

// Releases a canvas's pixel memory straight away.
export function wipe(canvas) {
  if (!canvas) return;
  canvas.width = 0;
  canvas.height = 0;
}
