<script>
  // Shows the photo with every mask as a solid black box, exactly as it will
  // be painted into the upload. Masks can be dragged, resized, added, removed.
  import { clampMask } from '../lib/mask.js';

  let { source, masks = $bindable(), onEdit } = $props();

  let view = $state(null);
  let frame = $state(null);
  let inner = $state(null);
  let zoom = $state(1);
  let selected = $state(null);
  let nextId = 1000;

  // A screen-sized copy for display; the full-size original stays untouched.
  $effect(() => {
    if (!view || !source) return;
    const k = Math.min(1, 1600 / Math.max(source.width, source.height));
    view.width = Math.round(source.width * k);
    view.height = Math.round(source.height * k);
    view.getContext('2d', { alpha: false }).drawImage(source, 0, 0, view.width, view.height);
  });

  function setZoom(z) {
    const cx = frame ? (frame.scrollLeft + frame.clientWidth / 2) / frame.scrollWidth : 0.5;
    const cy = frame ? (frame.scrollTop + frame.clientHeight / 2) / frame.scrollHeight : 0.5;
    zoom = z;
    requestAnimationFrame(() => {
      if (!frame) return;
      frame.scrollLeft = cx * frame.scrollWidth - frame.clientWidth / 2;
      frame.scrollTop = cy * frame.scrollHeight - frame.clientHeight / 2;
    });
  }

  function add() {
    // New masks appear in the middle of what is on screen right now.
    let cx = 0.5;
    let cy = 0.5;
    if (frame && inner) {
      cx = (frame.scrollLeft + frame.clientWidth / 2) / inner.clientWidth;
      cy = (frame.scrollTop + Math.min(frame.clientHeight, inner.clientHeight) / 2) / inner.clientHeight;
    }
    const w = 0.24 / zoom;
    const h = (0.09 / zoom) * (source.width / source.height);
    const m = clampMask({ id: nextId++, x: cx - w / 2, y: cy - h / 2, w, h, auto: false });
    masks = [...masks, m];
    selected = m.id;
    onEdit?.();
  }

  function remove() {
    masks = masks.filter((m) => m.id !== selected);
    selected = null;
    onEdit?.();
  }

  function drag(e, m, resize) {
    e.preventDefault();
    e.stopPropagation();
    selected = m.id;
    const el = e.currentTarget;
    el.setPointerCapture(e.pointerId);
    const start = { px: e.clientX, py: e.clientY, ...m };
    const W = inner.clientWidth;
    const H = inner.clientHeight;
    const move = (ev) => {
      const dx = (ev.clientX - start.px) / W;
      const dy = (ev.clientY - start.py) / H;
      const next = resize
        ? { ...m, x: start.x, y: start.y, w: Math.min(1 - start.x, Math.max(0.02, start.w + dx)), h: Math.min(1 - start.y, Math.max(0.02, start.h + dy)) }
        : clampMask({ ...m, x: start.x + dx, y: start.y + dy, w: start.w, h: start.h });
      masks = masks.map((x) => (x.id === m.id ? next : x));
    };
    const up = () => {
      el.removeEventListener('pointermove', move);
      el.removeEventListener('pointerup', up);
      el.removeEventListener('pointercancel', up);
      onEdit?.();
    };
    el.addEventListener('pointermove', move);
    el.addEventListener('pointerup', up);
    el.addEventListener('pointercancel', up);
  }
</script>

<div class="frame" role="presentation" bind:this={frame} onpointerdown={() => (selected = null)}>
  <div class="inner" bind:this={inner} style:width={zoom * 100 + '%'}>
    <canvas bind:this={view} aria-label="Your photo with plate masks"></canvas>
    {#each masks as m, i (m.id)}
      <div
        class="mask"
        class:on={selected === m.id}
        role="button"
        tabindex="0"
        aria-label="Mask {i + 1}. Drag to move."
        style:left={m.x * 100 + '%'}
        style:top={m.y * 100 + '%'}
        style:width={m.w * 100 + '%'}
        style:height={m.h * 100 + '%'}
        onpointerdown={(e) => drag(e, m, false)}
      >
        <span class="grip" role="button" tabindex="-1" aria-label="Resize mask {i + 1}" onpointerdown={(e) => drag(e, m, true)}></span>
      </div>
    {/each}
  </div>
</div>

<div class="tools">
  <div class="zoom" role="group" aria-label="Zoom">
    {#each [1, 2, 4] as z (z)}
      <button class="btn" class:primary={zoom === z} aria-pressed={zoom === z} onclick={() => setZoom(z)}>{z}×</button>
    {/each}
  </div>
  <button class="btn" onclick={add}>Add mask</button>
  <button class="btn" disabled={selected === null} onclick={remove}>Remove</button>
</div>
<p class="small mute">Drag a black box to move it. Drag its white corner to resize. Zoom in to check small plates in the background.</p>

<style>
  .frame { overflow: auto; max-height: 52dvh; border: 2px solid var(--white); background: var(--panel); -webkit-overflow-scrolling: touch; }
  .inner { position: relative; line-height: 0; }
  canvas { width: 100%; height: auto; display: block; }
  .mask { position: absolute; background: #000; outline: 2px solid #fff; outline-offset: -1px; touch-action: none; cursor: move; }
  .mask.on { outline: 3px dashed #fff; }
  .grip { position: absolute; right: -14px; bottom: -14px; width: 30px; height: 30px; background: #fff; border: 3px solid #000; touch-action: none; cursor: nwse-resize; }
  /* Bigger invisible hit area for thumbs. */
  .grip::after { content: ''; position: absolute; inset: -12px; }
  .tools { display: grid; grid-template-columns: 1.3fr 1fr 1fr; gap: 8px; }
  .zoom { display: grid; grid-template-columns: repeat(3, 1fr); }
  .zoom .btn { padding: 0; border-right-width: 0; }
  .zoom .btn:last-child { border-right-width: 2px; }
  .tools .btn { font-size: 14px; padding: 8px 6px; }
</style>
