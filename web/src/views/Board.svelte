<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { lakh } from '../lib/format.js';

  let rows = $state(null);
  let error = $state('');

  async function load() {
    try {
      rows = (await api.leaderboard()).rows;
      error = '';
    } catch (e) {
      error = e.message;
    }
  }

  onMount(() => {
    load();
    const t = setInterval(() => document.visibilityState === 'visible' && load(), 8000);
    return () => clearInterval(t);
  });
</script>

<h1>Leaderboard</h1>
<p class="mute">Ranked by different models spotted. Garage value, spot points and badges are shown beside it and do not change rank.</p>
{#if error}<div class="alert" role="alert"><b>Not updated</b>{error}</div>{/if}
{#if rows}
  {#if rows.every((r) => r.uniqueModels === 0)}
    <div class="panel"><p>No cars yet. The first scan takes the lead.</p></div>
  {/if}
  <ol class="board">
    {#each rows as r (r.playerId)}
      <li class:you={r.isYou}>
        <span class="rank num">{r.rank}</span>
        <span class="who">
          <b>{r.nickname}</b>
          {#if r.isYou}<span class="tag fill">You</span>{/if}
          <span class="small mute">
            {#if r.pricedEntries > 0}Rs {lakh(r.garageValueLkr)} lakh from {r.pricedEntries} priced{:else}No priced cars yet{/if}
            · {r.spotPoints} pts · {r.badgesEarned} {r.badgesEarned === 1 ? 'badge' : 'badges'}
          </span>
        </span>
        <span class="count"><span class="num">{r.uniqueModels}</span><span class="small mute">{r.uniqueModels === 1 ? 'model' : 'models'}</span></span>
      </li>
    {/each}
  </ol>
  <button class="btn quiet" onclick={load}>Refresh</button>
{:else if !error}
  <p class="mute pulse">Loading…</p>
{/if}

<style>
  .board { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; }
  li { display: grid; grid-template-columns: 52px 1fr auto; align-items: center; gap: 12px; border: 2px solid var(--line); padding: 12px 14px 12px 0; }
  li.you { border-color: var(--white); }
  .rank { font-size: 30px; font-weight: 800; text-align: center; }
  .who { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 8px; min-width: 0; }
  .who b { font-size: 19px; overflow-wrap: anywhere; }
  .who .small { flex-basis: 100%; }
  .count { display: flex; flex-direction: column; align-items: flex-end; line-height: 1.1; }
  .count .num { font-size: 30px; font-weight: 800; }
</style>
