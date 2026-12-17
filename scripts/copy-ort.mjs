// Copies the ONNX Runtime Web WASM files into web/public/ort so the plate
// detector's runtime is served by this app and never fetched from a CDN.
import { cpSync, mkdirSync, readdirSync, existsSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', 'web');
const from = join(root, 'node_modules', 'onnxruntime-web', 'dist');
const to = join(root, 'public', 'ort');
if (!existsSync(from)) {
  console.error('onnxruntime-web is not installed. Run: npm --prefix web install');
  process.exit(1);
}
mkdirSync(to, { recursive: true });
const wanted = readdirSync(from).filter((f) => /^ort-wasm-simd-threaded\.(wasm|mjs)$/.test(f));
if (wanted.length !== 2) {
  console.error('Unexpected onnxruntime-web layout; found: ' + wanted.join(', '));
  process.exit(1);
}
for (const f of wanted) cpSync(join(from, f), join(to, f));
console.log('Copied ' + wanted.join(', ') + ' to web/public/ort');
