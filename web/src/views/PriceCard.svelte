<script>
  import { api } from '../lib/api.js';
  import { lakh, day, yearSpan, conditionLabel, CONDITIONS, rarityLabel, rarityPoints } from '../lib/format.js';

  // choice = { modelKey, year, generationId, condition, trim } (bindable);
  // estimate is the server's answer for exactly that choice.
  let { model, choice = $bindable(), estimate = $bindable(), badge } = $props();
  let loading = $state(false);
  let error = $state('');
  let seq = 0;

  const thisYear = new Date().getFullYear();
  const years = Array.from({ length: thisYear + 1 - 1989 }, (_, i) => thisYear + 1 - i);

  $effect(() => {
    const q = { modelKey: choice.modelKey, year: choice.year, generationId: choice.year ? '' : choice.generationId, condition: choice.condition, trim: choice.trim };
    const mine = ++seq;
    loading = true;
    error = '';
    api.price(q).then(
      (e) => {
        if (mine !== seq) return;
        estimate = e;
        loading = false;
      },
      (err) => {
        if (mine !== seq) return;
        estimate = null;
        error = err.message;
        loading = false;
      },
    );
  });

  const gen = (id) => model.generations.find((g) => g.id === id);
  const genLabel = (g) => `${g.label}, ${g.yearFrom}–${g.yearTo ?? 'now'}`;
</script>

<article class="card rise" aria-busy={loading}>
  <header>
    <h2>{model.make}</h2>
    <h1>{model.model}</h1>
    <div class="status"><span class="tag" class:fill={model.rarity === 'rare' || model.rarity === 'exotic'}>{rarityLabel(model.rarity)}</span><span class="small">{rarityPoints(model.rarity)} spot {rarityPoints(model.rarity) === 1 ? 'point' : 'points'} for a new model</span></div>
    <div class="status"><span class="tag" class:fill={badge.solid}>{badge.tag}</span><span class="small">{badge.text}</span></div>
  </header>
  <div class="lane"></div>

  {#if error}
    <div class="alert" role="alert"><b>Price lookup failed</b>{error}</div>
  {:else if !estimate}
    <p class="mute pulse" role="status">Looking up Sri Lankan ads…</p>
  {:else if estimate.status === 'ok'}
    <div>
      <h2>Typical asking price</h2>
      <p class="price"><span class="rs">Rs</span> <span class="num">{lakh(estimate.medianLkr)}</span> <span class="unit">lakh</span></p>
      <p>Middle half of ads: <b class="num">{lakh(estimate.lowLkr)} – {lakh(estimate.highLkr)}</b> lakh</p>
    </div>
    <dl>
      <div><dt>Year</dt><dd>{yearSpan(estimate) || 'not stated'}{estimate.fallback === 'all_years' ? ' (all years together)' : ''}</dd></div>
      <div><dt>Ads compared</dt><dd><span class="num">{estimate.sampleCount}</span>, {conditionLabel(estimate.condition)}</dd></div>
      <div><dt>Source</dt><dd>{estimate.sources.join(', ')}</dd></div>
      <div><dt>Data from</dt><dd>{day(estimate.dataAsOf)}</dd></div>
    </dl>
    {#if estimate.fallback === 'generation' && !estimate.year}
      <div class="status"><span class="tag">Whole generation</span><span class="small">Year not given, so this covers one body generation{gen(estimate.generationId) ? ` (${genLabel(gen(estimate.generationId))})` : ''}. Pick the year below to narrow it.</span></div>
    {:else if estimate.fallback === 'generation'}
      <div class="status"><span class="tag">Wider group</span><span class="small">Fewer than {estimate.minSample} ads for {estimate.year}, so this covers the same generation{gen(estimate.generationId) ? ` (${genLabel(gen(estimate.generationId))})` : ''}.</span></div>
    {:else if estimate.fallback === 'all_years' && estimate.year}
      <div class="status"><span class="tag">Wider group</span><span class="small">Fewer than {estimate.minSample} ads for {estimate.year}, so this covers every year of this model. Treat it as a rough guide.</span></div>
    {:else if estimate.fallback === 'all_years'}
      <div class="status"><span class="tag">Broad range</span><span class="small">Year not given, so old and new cars are mixed. Pick the year below to narrow it.</span></div>
    {/if}
    {#if !estimate.conditionAsked && estimate.cohorts.length > 1}
      <p class="small mute">Other groups in the same ads: {estimate.cohorts.filter((c) => c.condition !== estimate.condition).map((c) => `${conditionLabel(c.condition)} (${c.sampleCount})`).join('; ')}. Groups are never blended.</p>
    {/if}
    {#if choice.trim && !estimate.trimApplied}
      <p class="small mute">Trim “{choice.trim}” is noted on your card. The ads do not have enough trim detail to price it separately.</p>
    {/if}
  {:else if estimate.sampleCount === 0}
    <div>
      <p class="verdict">Price unavailable</p>
      <p>No usable Sri Lankan ads for this {choice.year || choice.condition ? 'choice' : 'model'} in the data from {day(estimate.dataAsOf)}. No other model's or country's price is shown in its place.</p>
    </div>
  {:else}
    <div>
      <p class="verdict">Insufficient price data</p>
      <p>Only <b class="num">{estimate.sampleCount}</b> comparable {estimate.sampleCount === 1 ? 'ad' : 'ads'} (at least {estimate.minSample} needed), data from {day(estimate.dataAsOf)}.</p>
    </div>
  {/if}
  {#if estimate && estimate.status !== 'ok'}
    <p class="small mute">You can still add this car to your garage. It counts as a model, with no value.</p>
  {/if}

  <details open={estimate?.status === 'ok' && !estimate.year}>
    <summary class="btn quiet">Know the year or condition?</summary>
    <div class="stack refine">
      <label class="field"><span>Model year</span>
        <select value={choice.year ?? ''} onchange={(e) => (choice = { ...choice, year: e.currentTarget.value ? Number(e.currentTarget.value) : null })}>
          <option value="">I don't know</option>
          {#each years as y (y)}<option value={y}>{y}{model.years.includes(y) ? '' : ' (no ads)'}</option>{/each}
        </select>
      </label>
      {#if model.generations.length > 0 && !choice.year}
        <label class="field"><span>Body generation</span>
          <select value={choice.generationId} onchange={(e) => (choice = { ...choice, generationId: e.currentTarget.value })}>
            <option value="">I don't know</option>
            {#each model.generations as g (g.id)}<option value={g.id}>{genLabel(g)}</option>{/each}
          </select>
        </label>
      {/if}
      <label class="field"><span>Condition group</span>
        <select value={choice.condition} onchange={(e) => (choice = { ...choice, condition: e.currentTarget.value })}>
          {#each CONDITIONS as c (c.id)}<option value={c.id}>{c.label}</option>{/each}
        </select>
      </label>
      <label class="field"><span>Trim or grade (optional)</span>
        <input type="text" maxlength="40" value={choice.trim} placeholder="e.g. G, FX, Z" onchange={(e) => (choice = { ...choice, trim: e.currentTarget.value.trim() })} />
      </label>
    </div>
  </details>
  <p class="small mute foot">Asking prices from classified ads. Not verified sale prices. The recogniser never sets a price.</p>
</article>

<style>
  .card { border: 2px solid var(--edge); padding: 16px; display: flex; flex-direction: column; gap: 14px; }
  header { display: flex; flex-direction: column; gap: 6px; }
  header .status { flex-wrap: wrap; }
  header .status .small { flex: 1 1 180px; }
  .price { font-size: 22px; font-weight: 800; line-height: 1; margin: 6px 0 8px; display: flex; align-items: baseline; gap: 8px; flex-wrap: wrap; }
  .price .num { font-size: clamp(56px, 19vw, 84px); font-weight: 800; letter-spacing: -0.05em; }
  .rs, .unit { text-transform: uppercase; letter-spacing: 0.06em; }
  .verdict { font-size: 30px; font-weight: 900; text-transform: uppercase; line-height: 1.05; letter-spacing: -0.01em; margin-bottom: 8px; }
  dl { margin: 0; display: grid; gap: 0; border-top: 2px solid var(--line); }
  dl > div { display: grid; grid-template-columns: 118px 1fr; gap: 10px; padding: 8px 0; border-bottom: 2px solid var(--line); }
  dt { font-size: 12px; font-weight: 800; letter-spacing: 0.12em; text-transform: uppercase; color: var(--mute); padding-top: 3px; }
  dd { margin: 0; }
  summary { list-style: none; }
  summary::-webkit-details-marker { display: none; }
  details[open] summary { border-color: var(--white); color: var(--white); }
  .refine { padding-top: 12px; }
  .foot { border-top: 2px solid var(--line); padding-top: 10px; }
</style>
