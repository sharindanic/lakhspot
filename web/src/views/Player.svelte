<script>
  import { onMount, untrack } from 'svelte';
  import { api } from '../lib/api.js';
  import { day } from '../lib/format.js';
  import { prefs, setPref, play } from '../lib/sound.js';

  let { me, catalogue, onChange, music = $bindable(), sfx = $bindable() } = $props();
  let theme = $state(prefs.theme);
  const pick = (k, v) => {
    setPref(k, v);
    if (k === 'theme') theme = v;
    if (k === 'music') music = v;
    if (k === 'sfx') { sfx = v; if (v) play('confirm'); }
  };
  let nickname = $state(untrack(() => me.player.nickname));
  let saved = $state('');
  let error = $state('');
  let health = $state(null);

  onMount(async () => {
    try {
      health = await api.health();
    } catch {
      health = null;
    }
  });

  async function save(e) {
    e.preventDefault();
    error = saved = '';
    try {
      const r = await api.setNickname(nickname);
      onChange({ ...me, player: r.player });
      nickname = r.player.nickname;
      saved = 'Nickname saved.';
    } catch (err) {
      error = err.message;
    }
  }

  async function signOut() {
    await api.logout();
    location.reload();
  }
</script>

<h1>Your player</h1>
<form class="stack" onsubmit={save}>
  <label class="field"><span>Nickname on the board</span>
    <input type="text" bind:value={nickname} maxlength="20" required autocomplete="nickname" />
  </label>
  <button class="btn primary">Save nickname</button>
  {#if saved}<p role="status">{saved}</p>{/if}
  {#if error}<div class="alert" role="alert"><b>Not saved</b>{error}</div>{/if}
</form>

<div class="lane"></div>
<h2>Look and sound</h2>
<div class="stack">
  <div class="field"><span>Theme</span>
    <div class="choice">
      <button class="btn" class:primary={theme === 'sunset'} aria-pressed={theme === 'sunset'} onclick={() => pick('theme', 'sunset')}>Sunset</button>
      <button class="btn" class:primary={theme === 'classic'} aria-pressed={theme === 'classic'} onclick={() => pick('theme', 'classic')}>Classic</button>
    </div>
  </div>
  <div class="field"><span>Music</span>
    <div class="choice">
      <button class="btn" class:primary={music} aria-pressed={music} onclick={() => pick('music', true)}>On</button>
      <button class="btn" class:primary={!music} aria-pressed={!music} onclick={() => pick('music', false)}>Off</button>
    </div>
  </div>
  <div class="field"><span>Button sounds</span>
    <div class="choice">
      <button class="btn" class:primary={sfx} aria-pressed={sfx} onclick={() => pick('sfx', true)}>On</button>
      <button class="btn" class:primary={!sfx} aria-pressed={!sfx} onclick={() => pick('sfx', false)}>Off</button>
    </div>
  </div>
  <p class="small mute">Music and sounds are made inside the app (no files). On an iPhone they follow the ring/silent switch.</p>
</div>

<div class="lane"></div>
<h2>System</h2>
<div class="stack">
  {#if health}
    <div class="status">
      <span class="tag" class:fill={health.ollama.ok} class:dim={!health.ollama.ok}>{health.ollama.ok ? 'Ready' : 'Offline'}</span>
      <span>Car recogniser: {health.ollama.model} on the Mac.{health.ollama.ok ? '' : ' ' + health.ollama.detail + '. You can still pick the model by hand.'}</span>
    </div>
    <div class="status">
      <span class="tag" class:fill={health.catalogue.observations > 0} class:dim={health.catalogue.observations === 0}>{health.catalogue.observations > 0 ? 'Loaded' : 'Empty'}</span>
      <span>{health.catalogue.observations > 0
        ? `Prices: ${health.catalogue.observations.toLocaleString()} asking-price ads, collected ${day(health.catalogue.dataAsOf)}.`
        : 'Prices: no data imported yet. Every car will show “Price unavailable”.'}</span>
    </div>
    <div class="status">
      <span class="tag">{me.authMode === 'supabase' ? 'Account' : 'This phone'}</span>
      <span>{me.authMode === 'supabase' ? 'Signed in. Your garage follows your account.' : 'No login. Your garage belongs to this browser on this phone.'}</span>
    </div>
  {:else}
    <p class="mute">Checking…</p>
  {/if}
  <p class="small mute">{catalogue.models.length} car models supported. Photos are plate-masked on this phone before upload and stay on the Mac.</p>
</div>
{#if me.authMode === 'supabase'}
  <button class="btn quiet" onclick={signOut}>Sign out</button>
{/if}
