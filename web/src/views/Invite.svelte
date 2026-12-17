<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';

  let info = $state(null);
  let error = $state('');
  let copied = $state('');

  onMount(async () => {
    try {
      info = await api.join();
    } catch (e) {
      error = e.message;
    }
  });

  async function copy(url) {
    try {
      await navigator.clipboard.writeText(url);
      copied = url;
    } catch {
      copied = '';
      window.prompt('Copy this address', url);
    }
  }
</script>

<h1>Bring a phone in</h1>
{#if error}
  <div class="alert" role="alert"><b>Not available</b>{error}</div>
{:else if !info}
  <p class="mute pulse">Finding this Mac's address…</p>
{:else if !info.primary}
  <div class="alert"><b>No Wi-Fi address</b>
    {info.https ? 'The Mac is not on a Wi-Fi network. Connect it, then reload.' : 'The server is running in local test mode (plain HTTP), which phones cannot join. Start it with HTTPS to invite phones.'}
  </div>
{:else}
  <div class="join">
    <div class="qr"><img src="/api/qr.png" alt="QR code that opens {info.primary}" width="320" height="320" /></div>
    <div class="stack">
      <p>Phones on the <b>same Wi-Fi as this Mac</b> scan the code with the Camera app. It opens the game: there is no app to install and no sticker for any car.</p>
      <div class="lane"></div>
      {#each info.urls.filter((u) => u.kind !== 'localhost') as u (u.url)}
        <div class="stack">
          <code class="url">{u.url}</code>
          {#if !u.certOk}
            <div class="status"><span class="tag">Not trusted</span><span>The HTTPS certificate does not cover this address. Run <code>./scripts/setup-certs.sh</code> on the Mac and restart.</span></div>
          {/if}
          <button class="btn" onclick={() => copy(u.url)}>{copied === u.url ? 'Copied' : 'Copy address'}</button>
        </div>
      {/each}
      {#if info.setupUrl}
        <div class="panel stack">
          <h2>First time on an iPhone</h2>
          <p class="small">The phone must trust this Mac once, or Safari blocks the camera. On the phone open:</p>
          <code class="url">{info.setupUrl}</code>
          <p class="small mute">It walks through installing the certificate (about a minute).</p>
        </div>
      {/if}
    </div>
  </div>
{/if}

<style>
  .join { display: grid; gap: 22px; }
  .qr { background: #fff; padding: 14px; width: min(100%, 360px); justify-self: center; }
  .qr img { display: block; width: 100%; height: auto; image-rendering: pixelated; }
  .url { font-family: var(--mono); font-size: 17px; word-break: break-all; border: 2px solid var(--line); padding: 12px; display: block; user-select: all; }
  code { font-family: var(--mono); }
  @media (min-width: 900px) {
    .join { grid-template-columns: 380px 1fr; align-items: start; }
    .qr { width: 380px; }
  }
</style>
