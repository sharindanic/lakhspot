<script>
  import { onDestroy, onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { flatten, verifyMasked, toJpeg, wipe } from '../lib/mask.js';
  import { detectPlates } from '../lib/plates.js';
  import { requestId } from '../lib/format.js';
  import { play } from '../lib/sound.js';
  import MaskEditor from './MaskEditor.svelte';
  import ModelPicker from './ModelPicker.svelte';
  import PriceCard from './PriceCard.svelte';

  let { catalogue, models, go } = $props();

  // start -> camera -> preview -> detecting -> review -> sending -> result | pick | price -> saved
  let stage = $state('start');
  let error = $state('');
  let cameraNote = $state('');
  let video = $state(null);
  let stream = null;

  // The original photo lives only in this canvas, in memory, on this phone.
  let original = $state.raw(null);
  let masks = $state([]);
  let detector = $state('automatic'); // automatic | manual
  let detectorNote = $state('');
  let edited = $state(false);
  let reviewed = $state(false);

  let scan = $state(null);
  let sentUrl = $state('');
  let choice = $state(null);
  let estimate = $state(null);
  let reqId = '';
  let saving = $state(false);
  let saved = $state(null);

  const makeCanvas = (w, h) => {
    const c = document.createElement('canvas');
    c.width = w;
    c.height = h;
    return c;
  };

  // ---- camera ----

  function stopCamera() {
    if (stream) stream.getTracks().forEach((t) => t.stop());
    stream = null;
    if (video) video.srcObject = null;
  }

  async function openCamera() {
    error = '';
    cameraNote = '';
    if (!navigator.mediaDevices?.getUserMedia) {
      cameraNote = window.isSecureContext
        ? 'This browser has no camera access. Choose a photo instead.'
        : 'The camera needs a trusted HTTPS address. Open the address from the Invite page, or choose a photo instead.';
      return;
    }
    try {
      stream = await navigator.mediaDevices.getUserMedia({
        audio: false,
        video: { facingMode: { ideal: 'environment' }, width: { ideal: 1920 }, height: { ideal: 1080 } },
      });
    } catch (e) {
      cameraNote = e?.name === 'NotAllowedError'
        ? 'Camera access was denied. Allow it in Safari settings for this site, or choose a photo instead.'
        : 'No camera could be opened. Choose a photo instead.';
      return;
    }
    stage = 'camera';
  }

  $effect(() => {
    if (stage === 'camera' && video && stream && video.srcObject !== stream) {
      video.srcObject = stream;
      video.play().catch(() => {});
    }
  });

  function capture() {
    if (!video || !video.videoWidth) return;
    const c = makeCanvas(video.videoWidth, video.videoHeight);
    c.getContext('2d', { alpha: false }).drawImage(video, 0, 0);
    stopCamera();
    original = c;
    stage = 'preview';
    play('shutter');
  }

  async function pickPhoto(e) {
    const file = e.currentTarget.files?.[0];
    e.currentTarget.value = '';
    if (!file) return;
    error = '';
    try {
      // Decode to pixels straight away. The file itself (with its EXIF, GPS
      // and so on) is never uploaded and is not kept.
      const bmp = await createImageBitmap(file, { imageOrientation: 'from-image' });
      const k = Math.min(1, 4096 / Math.max(bmp.width, bmp.height));
      const c = makeCanvas(Math.round(bmp.width * k), Math.round(bmp.height * k));
      c.getContext('2d', { alpha: false }).drawImage(bmp, 0, 0, c.width, c.height);
      bmp.close();
      stopCamera();
      original = c;
      stage = 'preview';
    } catch {
      error = 'That file could not be opened as a photo.';
    }
  }

  function discardOriginal() {
    wipe(original);
    original = null;
  }

  function retake() {
    discardOriginal();
    stage = 'start';
    openCamera();
  }

  // ---- plate masking ----

  async function findPlates() {
    stage = 'detecting';
    error = '';
    masks = [];
    edited = false;
    reviewed = false;
    try {
      const boxes = await Promise.race([
        detectPlates(original, original.width, original.height),
        new Promise((_, reject) => setTimeout(() => reject(new Error('timeout')), 60000)),
      ]);
      masks = boxes.map((b, i) => ({ id: i + 1, x: b.x, y: b.y, w: b.w, h: b.h, auto: true }));
      detector = 'automatic';
      detectorNote = '';
    } catch (e) {
      // Never fall through to an unmasked upload: switch to manual masking.
      detector = 'manual';
      detectorNote = e?.message === 'timeout' ? 'The plate detector took too long on this phone.' : 'The plate detector could not start on this phone.';
    }
    if (stage === 'detecting') stage = 'review';
  }

  const maskMode = $derived(detector === 'manual' ? 'manual' : edited ? 'automatic_edited' : 'automatic');

  async function send() {
    if (!reviewed || !original) return;
    stage = 'sending';
    error = '';
    let out = null;
    try {
      out = flatten(original, original.width, original.height, masks, makeCanvas);
      if (!verifyMasked(out, masks)) throw new Error('Mask check failed, so nothing was sent. Try again.');
      const blob = await toJpeg(out); // fresh encode of the masked pixels only
      const res = await api.scan(blob, maskMode);
      discardOriginal();
      if (sentUrl) URL.revokeObjectURL(sentUrl);
      sentUrl = URL.createObjectURL(blob);
      scan = res;
      play(res.recognition.status === 'identified' || res.recognition.status === 'ambiguous' ? 'reveal' : 'error');
      const r = res.recognition;
      // The recogniser can be wrong and still sound sure, so the player
      // always confirms the model before any price is shown.
      stage = 'result';
    } catch (e) {
      error = e.message;
      stage = original ? 'review' : 'start';
    } finally {
      wipe(out);
    }
  }

  // ---- result ----

  function choose(modelKey, generationId) {
    choice = { modelKey, year: null, generationId: generationId || '', condition: '', trim: '' };
    estimate = null;
    reqId = requestId();
    error = '';
    stage = 'price';
  }

  const badge = $derived.by(() => {
    if (!scan || !choice) return { tag: '', text: '', solid: false };
    const r = scan.recognition;
    const at = r.candidates.findIndex((c) => c.modelKey === choice.modelKey);
    if (at === 0 && r.status === 'identified') return { tag: 'Recognised + confirmed', solid: true, text: `Named by ${r.engine.replace('ollama:', '')} on the Mac from your masked photo, and confirmed by you.` };
    if (at >= 0) return { tag: 'Confirmed by you', solid: false, text: 'The recogniser suggested this model and you confirmed it.' };
    return {
      tag: 'Chosen by you',
      solid: false,
      text: r.status === 'unavailable' || r.status === 'failed' ? 'The recogniser was not available, so you picked the model by hand.' : 'The recogniser did not name this model. You picked it by hand.',
    };
  });

  async function save() {
    saving = true;
    error = '';
    try {
      saved = await api.save({
        scanId: scan.scanId,
        requestId: reqId, // same id on a retry, so a retry never double-counts
        modelKey: choice.modelKey,
        year: choice.year,
        generationId: choice.year ? '' : choice.generationId,
        condition: choice.condition,
        trim: choice.trim,
      });
      stage = 'saved';
      play(saved.newBadges?.length ? 'badge' : 'success');
    } catch (e) {
      error = e.message;
    } finally {
      saving = false;
    }
  }

  function reset() {
    stopCamera();
    discardOriginal();
    if (sentUrl) URL.revokeObjectURL(sentUrl);
    sentUrl = '';
    scan = choice = estimate = saved = null;
    masks = [];
    error = '';
    stage = 'start';
  }

  // Leaving the Scan tab, or sending the browser to the background, turns
  // the camera off.
  onMount(() => {
    const hidden = () => {
      if (document.visibilityState === 'hidden' && stage === 'camera') {
        stopCamera();
        stage = 'start';
      }
    };
    document.addEventListener('visibilitychange', hidden);
    return () => document.removeEventListener('visibilitychange', hidden);
  });
  onDestroy(() => {
    stopCamera();
    discardOriginal();
    if (sentUrl) URL.revokeObjectURL(sentUrl);
  });

  function show(node, source) {
    const k = Math.min(1, 1400 / Math.max(source.width, source.height));
    node.width = Math.round(source.width * k);
    node.height = Math.round(source.height * k);
    node.getContext('2d', { alpha: false }).drawImage(source, 0, 0, node.width, node.height);
  }

  const model = $derived(choice ? models.get(choice.modelKey) : null);
  const plural = (n, w) => `${n} ${w}${n === 1 ? '' : 's'}`;
</script>

{#if stage === 'start'}
  <h1>Spot a car. See its price.</h1>
  <p class="mute">Frame the whole car. Number plates are blacked out on this phone before anything is sent.</p>
  <div class="lane"></div>
  {#if cameraNote}<div class="alert" role="alert"><b>Camera not available</b>{cameraNote}</div>{/if}
  {#if error}<div class="alert" role="alert"><b>Problem</b>{error}</div>{/if}
  <div class="actions">
    <button class="btn primary tall" onclick={openCamera}>Open camera</button>
    <label class="btn">Choose a photo<input class="sr" type="file" accept="image/*" onchange={pickPhoto} /></label>
  </div>

{:else if stage === 'camera'}
  <div class="finder">
    <!-- svelte-ignore a11y_media_has_caption -->
    <video bind:this={video} playsinline muted autoplay></video>
    <div class="corners" aria-hidden="true"><i></i><i></i><i></i><i></i></div>
    <p class="hint">Fit the whole car inside the corners</p>
  </div>
  <div class="actions">
    <button class="btn primary tall" data-sound="none" onclick={capture}>Capture</button>
    <button class="btn quiet" onclick={() => { stopCamera(); stage = 'start'; }}>Cancel</button>
  </div>

{:else if stage === 'preview'}
  <h2>Preview</h2>
  <div class="shot"><canvas use:show={original} aria-label="The photo you just took"></canvas></div>
  <p class="mute small">Still only on this phone. Next step finds and covers number plates.</p>
  <div class="actions">
    <button class="btn primary tall" onclick={findPlates}>Use this photo</button>
    <button class="btn" onclick={retake}>Retake</button>
  </div>

{:else if stage === 'detecting'}
  <h1>Looking for plates</h1>
  <p class="mute pulse" role="status">Running the plate detector on this phone. Nothing has been sent.</p>
  <button class="btn quiet" onclick={() => { detector = 'manual'; detectorNote = 'You skipped automatic detection.'; stage = 'review'; }}>Skip and mask by hand</button>

{:else if stage === 'review'}
  <h2>Check the plate masks</h2>
  <div class="status" role="status">
    {#if detector === 'manual'}
      <span class="tag">Manual masking</span>
      <span>{detectorNote} Nothing is covered yet: add a black box over <b>every</b> plate you can see.</span>
    {:else if edited}
      <span class="tag fill">Automatic + your edits</span>
      <span>{plural(masks.length, 'mask')} on the photo.</span>
    {:else if masks.length > 0}
      <span class="tag fill">Automatic</span>
      <span>The detector covered {plural(masks.length, 'plate')}. Check none was missed, including cars in the background.</span>
    {:else}
      <span class="tag">Automatic: none found</span>
      <span>The detector found no plate. If you can see one, add a mask over it.</span>
    {/if}
  </div>
  <MaskEditor source={original} bind:masks onEdit={() => { edited = true; reviewed = false; }} />
  {#if error}<div class="alert" role="alert"><b>Not sent</b>{error}</div>{/if}
  <label class="confirm">
    <input type="checkbox" bind:checked={reviewed} />
    <span>I checked the photo: every number plate is covered{masks.length === 0 ? ', or none is visible' : ''}.</span>
  </label>
  <div class="actions">
    <button class="btn primary tall" disabled={!reviewed} onclick={send}>Send masked photo</button>
    <button class="btn quiet" onclick={retake}>Retake</button>
  </div>
  <p class="small mute">Only a new, flattened copy with the boxes painted in goes to the Mac on your Wi-Fi. The original is then discarded. No plate text, location or photo details are read or sent.</p>

{:else if stage === 'sending'}
  <h1>Identifying</h1>
  <p class="mute pulse" role="status">Masked photo sent to the Mac. The local model is looking at it. The first scan after start-up can take a minute.</p>

{:else if stage === 'result'}
  {@const r = scan.recognition}
  <div class="shot small-shot"><img src={sentUrl} alt="The masked photo that was sent" /></div>
  {#if r.status === 'not_a_car'}
    <h1>No car found</h1>
    <p>The recogniser did not see a car in this photo, so it cannot be collected.</p>
    <div class="actions"><button class="btn primary tall" onclick={reset}>Scan again</button></div>
  {:else if r.status === 'identified'}
    {@const top = r.candidates[0]}
    <h2>Is this a</h2>
    <h1>{top.make} {top.model}?</h1>
    <div class="status"><span class="tag">Check it</span><span>The recogniser's best guess{top.generation ? ` (${top.generation})` : ''}. It can be wrong, so confirm before the price is shown.</span></div>
    <div class="actions">
      <button class="btn primary tall" onclick={() => choose(top.modelKey, top.generationId)}>Yes, {top.model}</button>
      {#each r.candidates.slice(1) as c (c.modelKey)}
        <button class="btn left" onclick={() => choose(c.modelKey, c.generationId)}>No, it's a {c.make} {c.model}</button>
      {/each}
      <button class="btn" onclick={() => (stage = 'pick')}>No, choose another model</button>
      <button class="btn quiet" onclick={reset}>Scan again</button>
    </div>
  {:else if r.status === 'ambiguous'}
    <h1>Which one is it?</h1>
    <div class="status"><span class="tag">Needs your confirmation</span><span>The recogniser is not sure. Tap the right model.</span></div>
    <div class="stack">
      {#each r.candidates as c (c.modelKey)}
        <button class="btn left" onclick={() => choose(c.modelKey, c.generationId)}>
          <span>{c.make} {c.model}{c.generation ? ` · ${c.generation}` : ''}</span>
          <span class="small mute">{Math.round(c.confidence * 100)}% sure</span>
        </button>
      {/each}
    </div>
    <div class="actions">
      <button class="btn" onclick={() => (stage = 'pick')}>None of these</button>
      <button class="btn quiet" onclick={reset}>Scan again</button>
    </div>
  {:else}
    <h1>{r.status === 'unknown' ? 'Not recognised' : 'Recogniser offline'}</h1>
    <div class="status">
      <span class="tag">{r.status === 'unknown' ? 'Unknown' : 'Unavailable'}</span>
      <span>{r.status === 'unknown' ? 'The local model could not match this car to a supported model.' : (r.detail || 'The local model did not answer.')} You can pick the model yourself; it will be labelled “chosen by you”.</span>
    </div>
    <div class="actions">
      <button class="btn primary tall" onclick={() => (stage = 'pick')}>Choose the model</button>
      <button class="btn quiet" onclick={reset}>Scan again</button>
    </div>
  {/if}

{:else if stage === 'pick'}
  <h1>Choose the model</h1>
  <ModelPicker {catalogue} onPick={(k) => choose(k, '')} onCancel={() => (stage = choice ? 'price' : 'result')} />

{:else if stage === 'price'}
  <PriceCard {model} bind:choice bind:estimate {badge} />
  {#if error}<div class="alert" role="alert"><b>Not saved</b>{error}</div>{/if}
  <div class="actions">
    <button class="btn primary tall" data-sound="tap" disabled={saving || !estimate} onclick={save}>{saving ? 'Saving…' : 'Save to garage'}</button>
    <div class="actions two">
      <button class="btn" onclick={reset}>Scan again</button>
      <button class="btn quiet" onclick={() => (stage = 'pick')}>Wrong car?</button>
    </div>
  </div>

{:else if stage === 'saved'}
  {@const g = saved.garage}
  <div class="shot small-shot"><img src={sentUrl} alt="The masked photo kept in your garage" /></div>
  <h1 class="rise">{saved.newModel ? 'New model in the garage' : 'Seen it before'}</h1>
  <p>
    {#if saved.newModel}
      {model.make} {model.model} is model number <b class="num">{g.uniqueModels}</b> in your garage.
    {:else}
      You already had the {model.make} {model.model}. This sighting is saved and your score stays the same. Garage value only changes if the car had no price before.
    {/if}
  </p>
  <div class="status"><span class="tag fill">{plural(g.uniqueModels, 'model')}</span><span>{g.pricedEntries} of {g.uniqueModels} with a known value. {plural(g.spotPoints, 'spot point')}.</span></div>
  {#each saved.newBadges ?? [] as b (b.id)}
    <div class="status unlocked" role="status"><span class="tag fill">Badge unlocked</span><span><b>{b.name}</b> · {b.how}</span></div>
  {/each}
  <div class="actions">
    <button class="btn primary tall" onclick={reset}>Scan another car</button>
    <div class="actions two">
      <button class="btn" onclick={() => go('garage')}>Garage</button>
      <button class="btn" onclick={() => go('board')}>Board</button>
    </div>
  </div>
{/if}

<style>
  .tall { min-height: 76px; font-size: 19px; }
  .finder { position: relative; background: var(--panel); border: 2px solid var(--edge); line-height: 0; }
  video { width: 100%; max-height: 62dvh; object-fit: contain; background: #000; display: block; }
  .corners i { position: absolute; width: 34px; height: 34px; border: 4px solid #fff; }
  .corners i:nth-child(1) { left: 6%; top: 12%; border-right: 0; border-bottom: 0; }
  .corners i:nth-child(2) { right: 6%; top: 12%; border-left: 0; border-bottom: 0; }
  .corners i:nth-child(3) { left: 6%; bottom: 14%; border-right: 0; border-top: 0; }
  .corners i:nth-child(4) { right: 6%; bottom: 14%; border-left: 0; border-top: 0; }
  .hint { position: absolute; left: 0; right: 0; bottom: 8px; text-align: center; font-size: 13px; font-weight: 800; letter-spacing: 0.08em; text-transform: uppercase; line-height: 1.3; text-shadow: 0 0 6px #000, 0 0 2px #000; }
  .shot { border: 2px solid var(--edge); line-height: 0; background: var(--panel); }
  .shot canvas, .shot img { width: 100%; height: auto; max-height: 56dvh; object-fit: contain; display: block; }
  .small-shot { border-color: var(--line); }
  .unlocked { border: 2px solid var(--edge); padding: 10px; }
  .small-shot img { max-height: 26dvh; }
  .confirm { display: grid; grid-template-columns: 40px 1fr; gap: 12px; align-items: center; border: 2px solid var(--edge); padding: 12px; font-weight: 700; cursor: pointer; }
  .confirm input { appearance: none; width: 36px; height: 36px; margin: 0; border: 3px solid var(--white); border-radius: 0; background: var(--black); display: grid; place-content: center; }
  .confirm input:checked { background: var(--white); }
  .confirm input:checked::after { content: ''; width: 18px; height: 9px; border-left: 5px solid #000; border-bottom: 5px solid #000; transform: translateY(-2px) rotate(-45deg); }
</style>
