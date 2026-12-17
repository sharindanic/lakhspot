<script>
  let { catalogue, onPick, onCancel } = $props();
  let q = $state('');
  const norm = (s) => s.toLowerCase().replace(/[^a-z0-9]+/g, ' ').trim();
  const list = $derived(catalogue.models.filter((m) => norm(m.make + ' ' + m.model).includes(norm(q))));
</script>

<label class="field"><span>Find the model</span>
  <input type="search" bind:value={q} placeholder="e.g. Yaris" autocomplete="off" autocapitalize="none" />
</label>
<div class="list">
  {#each list as m (m.key)}
    <button class="btn left" onclick={() => onPick(m.key)}>
      <span>{m.make} {m.model}</span>
      <span class="small mute">{m.adCount > 0 ? m.adCount + ' ads' : 'no price data'}</span>
    </button>
  {:else}
    <p class="mute">No supported model matches “{q}”. Only cars in the catalogue can be collected.</p>
  {/each}
</div>
{#if onCancel}<button class="btn quiet" onclick={onCancel}>Back</button>{/if}

<style>
  .list { display: flex; flex-direction: column; gap: 8px; }
</style>
