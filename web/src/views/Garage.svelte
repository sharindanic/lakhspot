<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { lakh, yearSpan } from '../lib/format.js';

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
    {garage.sightingCount} {garage.sightingCount === 1 ? 'sighting' : 'sightings'} in total. Values are the asking-price estimates saved at scan time.
  </p>
  <div class="lane"></div>
  {#if garage.entries.length === 0}
    <div class="panel stack"><p>Empty. Go and spot a car.</p></div>
    <button class="btn primary" onclick={() => go('scan')}>Scan a car</button>
  {/if}
  <ul class="cars">
    {#each [...garage.entries].reverse() as e (e.modelKey)}
      {@const est = e.scoring.estimate}
      <li>
        <img src={'/api/images/' + e.scoring.image} alt="Your plate-masked photo of the {name(e.modelKey)}" loading="lazy" />
        <div class="info">
          <b>{name(e.modelKey)}</b>
          <span class="small mute">
            {e.scoring.year ?? 'Year not given'}{e.sightings.length > 1 ? ` · seen ${e.sightings.length} times` : ''}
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
  li { display: grid; grid-template-columns: 112px 1fr; gap: 12px; border: 2px solid var(--line); }
  img { width: 112px; height: 100%; min-height: 96px; object-fit: cover; display: block; background: var(--panel); }
  .info { display: flex; flex-direction: column; align-items: flex-start; gap: 3px; padding: 10px 10px 10px 0; min-width: 0; }
  .info b { font-size: 19px; line-height: 1.15; }
  .price { font-size: 20px; font-weight: 800; }
</style>
