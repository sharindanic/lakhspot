// On-device licence-plate detector.
//
// Model: YOLOv9-t 640 "license-plates-end2end" from ankandrew/open-image-models.
// Input  "images":  float32 [1,3,640,640], RGB, 0..1, letterboxed with grey 114.
// Output "output0": float32 [N,7] = [batch, x1, y1, x2, y2, class, score],
//                   coordinates in the 640x640 letterboxed frame.
// The model and the ONNX Runtime WASM files are served by this app; nothing
// is downloaded from the internet and no photo leaves the phone here.
import { mergeBoxes, padBox } from './mask.js';

const SIZE = 640;
const SCORE = 0.25; // low on purpose: an extra mask is cheap, a missed plate is not
const MODEL_URL = '/models/plate-detector.onnx';

let loading = null;

export function loadDetector() {
  if (!loading) {
    loading = (async () => {
      const ort = await import('onnxruntime-web/wasm');
      ort.env.wasm.wasmPaths = '/ort/';
      ort.env.wasm.numThreads = 1;
      ort.env.logLevel = 'error';
      const session = await ort.InferenceSession.create(MODEL_URL, { executionProviders: ['wasm'] });
      return { ort, session };
    })();
    loading.catch(() => {
      loading = null; // allow a retry on the next scan
    });
  }
  return loading;
}

// Letterboxes one region of the photo into the model's input tensor.
function tensorFor(ort, ctx, source, sx, sy, sw, sh) {
  const r = Math.min(SIZE / sw, SIZE / sh);
  const nw = Math.round(sw * r);
  const nh = Math.round(sh * r);
  const dx = (SIZE - nw) / 2;
  const dy = (SIZE - nh) / 2;
  ctx.fillStyle = 'rgb(114,114,114)';
  ctx.fillRect(0, 0, SIZE, SIZE);
  ctx.drawImage(source, sx, sy, sw, sh, Math.round(dx - 0.1), Math.round(dy - 0.1), nw, nh);
  const px = ctx.getImageData(0, 0, SIZE, SIZE).data;
  const plane = SIZE * SIZE;
  const data = new Float32Array(3 * plane);
  for (let i = 0; i < plane; i++) {
    data[i] = px[i * 4] / 255;
    data[plane + i] = px[i * 4 + 1] / 255;
    data[2 * plane + i] = px[i * 4 + 2] / 255;
  }
  return { tensor: new ort.Tensor('float32', data, [1, 3, SIZE, SIZE]), r, dx, dy };
}

// Returns plate boxes in 0..1 photo coordinates, already padded and merged.
// The whole photo is checked, then four overlapping quarters so that small
// plates on background vehicles are found too.
export async function detectPlates(source, width, height) {
  const { ort, session } = await loadDetector();
  const canvas = document.createElement('canvas');
  canvas.width = SIZE;
  canvas.height = SIZE;
  const ctx = canvas.getContext('2d', { willReadFrequently: true, alpha: false });

  const tiles = [[0, 0, width, height]];
  if (Math.max(width, height) > SIZE * 1.5) {
    const tw = Math.round(width * 0.6);
    const th = Math.round(height * 0.6);
    for (const x of [0, width - tw]) for (const y of [0, height - th]) tiles.push([x, y, tw, th]);
  }
  const found = [];
  for (const [sx, sy, sw, sh] of tiles) {
    const { tensor, r, dx, dy } = tensorFor(ort, ctx, source, sx, sy, sw, sh);
    const out = (await session.run({ images: tensor })).output0;
    const d = out.data;
    for (let i = 0; i + 6 < d.length; i += 7) {
      const score = d[i + 6];
      if (!(score >= SCORE)) continue;
      const x1 = (d[i + 1] - dx) / r + sx;
      const y1 = (d[i + 2] - dy) / r + sy;
      const x2 = (d[i + 3] - dx) / r + sx;
      const y2 = (d[i + 4] - dy) / r + sy;
      if (!(x2 > x1 && y2 > y1)) continue;
      found.push(padBox({ x: x1 / width, y: y1 / height, w: (x2 - x1) / width, h: (y2 - y1) / height, score }));
    }
  }
  canvas.width = 0;
  return mergeBoxes(found);
}
