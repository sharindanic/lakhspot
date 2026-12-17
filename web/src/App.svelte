<script>
  import { onMount } from 'svelte';
  import { api } from './lib/api.js';
  import { prefs, setPref } from './lib/sound.js';
  import Scan from './views/Scan.svelte';
  import Garage from './views/Garage.svelte';
  import Board from './views/Board.svelte';
  import Invite from './views/Invite.svelte';
  import Player from './views/Player.svelte';
  import SignIn from './views/SignIn.svelte';

  const TABS = [
    { id: 'scan', label: 'Scan' },
    { id: 'garage', label: 'Garage' },
    { id: 'board', label: 'Board' },
    { id: 'invite', label: 'Invite' },
    { id: 'player', label: 'Me' },
  ];

  // A wide screen with a mouse is the Mac: open on the invite page with the QR.
  const isDesk = window.matchMedia('(min-width: 900px) and (pointer: fine)').matches;
  const fromHash = () => {
    const h = location.hash.replace('#', '');
    return TABS.some((t) => t.id === h) ? h : isDesk ? 'invite' : 'scan';
  };

  let tab = $state(fromHash());
  let me = $state(null);
  let catalogue = $state(null);
  let error = $state('');
  let music = $state(prefs.music);
  let sfx = $state(prefs.sfx);
  const soundOn = $derived(music || sfx);
  function toggleSound() {
    const on = !soundOn;
    setPref('sfx', on);
    setPref('music', on);
    music = sfx = on;
  }

  const models = $derived(new Map((catalogue?.models ?? []).map((m) => [m.key, m])));

  async function boot() {
    error = '';
    try {
      me = await api.me();
      catalogue = await api.catalogue();
    } catch (e) {
      error = e.message;
    }
  }

  function go(id) {
    tab = id;
    history.replaceState(null, '', '#' + id);
    window.scrollTo(0, 0);
  }

  onMount(() => {
    boot();
    const onHash = () => (tab = fromHash());
    window.addEventListener('hashchange', onHash);
    return () => window.removeEventListener('hashchange', onHash);
  });
</script>

{#if error}
  <main class="shell">
    <div class="brand"><span class="wordmark"><i>Lakh</i><b>Spot</b></span></div>
    <div class="alert" role="alert"><b>Not connected</b>{error}</div>
    <button class="btn primary" onclick={boot}>Try again</button>
  </main>
{:else if !me || !catalogue}
  <main class="shell"><p class="mute pulse" role="status">Starting…</p></main>
{:else if !me.authenticated}
  <SignIn onDone={(m) => (me = m)} />
{:else}
  <main class="shell" class:wide={tab === 'invite' && isDesk}>
    <header class="brand">
      <span class="wordmark"><i>Lakh</i><b>Spot</b></span>
      <span class="row">
        <span class="small mute">{me.player.nickname}</span>
        <button class="sound-toggle" data-sound="none" aria-pressed={soundOn} onclick={toggleSound}>Sound {soundOn ? 'on' : 'off'}</button>
      </span>
    </header>
    {#if tab === 'scan'}
      <Scan {catalogue} {models} {go} />
    {:else if tab === 'garage'}
      <Garage {models} {go} />
    {:else if tab === 'board'}
      <Board />
    {:else if tab === 'invite'}
      <Invite />
    {:else}
      <Player {me} {catalogue} onChange={(m) => (me = m)} bind:music bind:sfx />
    {/if}
  </main>
  <nav class="nav" aria-label="Sections">
    <div class="nav-inner">
      {#each TABS as t (t.id)}
        <button aria-current={tab === t.id ? 'page' : undefined} onclick={() => go(t.id)}>{t.label}</button>
      {/each}
    </div>
  </nav>
{/if}
