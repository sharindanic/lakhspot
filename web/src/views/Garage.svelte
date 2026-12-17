<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { lakh, yearSpan, rarityLabel } from '../lib/format.js';

  let { models, go } = $props();
  let garage = $state(null);
  let error = $state('');

  onMount(async () => {
    try {
      garage = await api.garage();
    } catch (e) {
      error = e.message;
    }
  });

  const name = (key) => {
    const m = models.get(key);
    return m ? `${m.make} ${m.model}` : key;
  };
</script>

<h1>Your garage</h1>
{#if error}
  <div class="alert" role="alert"><b>Not loaded</b>{error}</div>
{:else if !garage}
  <p class="mute pulse">Opening the garage…</p>
{:else}
  <div class="totals">
    <div><span class="big num">{garage.uniqueModels}</span><h2>{garage.uniqueModels === 1 ? 'Model' : 'Models'}</h2></div>
    <div>
      <span class="big num">{garage.pricedEntries > 0 ? lakh(garage.garageValueLkr) : '—'}</span>
      <h2>Lakh, asking value</h2>
    </div>
  </div>
  <p class="small mute">
    {garage.pricedEntries} of {garage.uniqueModels} {garage.uniqueModels === 1 ? 'entry has' : 'entries have'} a known value.
    {garage.sightingCount} {garage.sightingCount === 1 ? 'sighting' : 'sightings'} in total. Values are the asking-price estimates saved at scan time. A car saved with no price takes it from your next scan of that model.
  </p>
  <div class="status"><span class="tag fill">{garage.spotPoints} spot {garage.spotPoints === 1 ? 'point' : 'points'}</span><span class="small">Common 1, uncommon 2, rare 3, exotic 5. Points and badges are extras: rank is by models.</span></div>
  <details class="badges">
    <summary class="btn quiet">Badges: {garage.badgesEarned} of {garage.badges.length}</summary>
    <ul>
      {#each garage.badges as b (b.id)}
        <li class:got={b.earned}>
          <span class="tag" class:fill={b.earned} class:dim={!b.earned}>{b.earned ? 'Earned' : `${b.have}/${b.need}${b.unit ? ' ' + b.unit : ''}`}</span>
          <span><b>{b.name}</b><span class="small mute"> · {b.how}</span></span>
        </li>
      {/each}
    </ul>
  </details>
  <div class="lane"></div>
  {#if garage.entries.length === 0}
    <div class="panel stack"><p>Empty. Go and spot a car.</p></div>
    <button class="btn primary" onclick={() => go('scan')}>Scan a car</button>
  {/if}
  <ul class="cars">
    {#each [...garage.entries].reverse() as e (e.modelKey)}
      {@const from = e.valued ?? e.scoring}
      {@const est = from.estimate}
      <li>
        <img src={'/api/images/' + e.scoring.image} alt="Your plate-masked photo of the {name(e.modelKey)}" loading="lazy" />
        <div class="info">
          <b>{name(e.modelKey)}</b>
          <span class="tag" class:fill={e.rarity === 'rare' || e.rarity === 'exotic'} class:dim={e.rarity === 'common'}>{rarityLabel(e.rarity)} · {e.points} pt</span>
          <span class="small mute">
            {from.year ?? 'Year not given'}{e.sightings.length > 1 ? ` · seen ${e.sightings.length} times` : ''}
          </span>
          {#if e.valueLkr != null}
            <span><span class="num price">Rs {lakh(e.valueLkr)}</span> lakh
              <span class="small mute"> · {est.sampleCount} ads{yearSpan(est) ? ', ' + yearSpan(est) : ''}</span></span>
          {:else}
            <span class="tag dim">{est.sampleCount > 0 ? 'Insufficient price data' : 'Price unavailable'}</span>
          {/if}
          {#if e.scoring.identifiedBy === 'manual'}<span class="small mute">Model chosen by you</span>{/if}
        </div>
      </li>
    {/each}
  </ul>
{/if}

<style>
  .totals { display: grid; grid-template-columns: 1fr 1.4fr; gap: 10px; }
  .totals > div { border: 2px solid var(--white); padding: 12px 14px; }
  .big { display: block; font-size: 40px; font-weight: 800; line-height: 1.05; }
  .cars { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 10px; }
  .cars li { display: grid; grid-template-columns: 112px 1fr; gap: 12px; border: 2px solid var(--line); }
  .badges summary { list-style: none; }
  .badges summary::-webkit-details-marker { display: none; }
  .badges ul { list-style: none; margin: 10px 0 0; padding: 0; display: flex; flex-direction: column; gap: 8px; }
  .badges li { display: grid; grid-template-columns: 132px 1fr; gap: 10px; align-items: center; }
  .badges li .tag { text-align: center; white-space: nowrap; letter-spacing: 0.04em; padding-inline: 4px; }
  .badges li:not(.got) b { color: var(--mute); }
  img { width: 112px; height: 100%; min-height: 96px; object-fit: cover; display: block; background: var(--panel); }
  .info { display: flex; flex-direction: column; align-items: flex-start; gap: 3px; padding: 10px 10px 10px 0; min-width: 0; }
  .info b { font-size: 19px; line-height: 1.15; }
  .price { font-size: 20px; font-weight: 800; }
</style>
