<script>
  import { api } from '../lib/api.js';

  let { onDone } = $props();
  let mode = $state('login');
  let email = $state('');
  let password = $state('');
  let nickname = $state('');
  let busy = $state(false);
  let error = $state('');

  async function submit(e) {
    e.preventDefault();
    busy = true;
    error = '';
    try {
      onDone(mode === 'signup' ? await api.signup(email, password, nickname) : await api.login(email, password));
    } catch (err) {
      error = err.message;
    } finally {
      busy = false;
    }
  }
</script>

<main class="shell">
  <div class="brand"><span class="wordmark"><i>Lakh</i><b>Spot</b></span></div>
  <h1>{mode === 'signup' ? 'Create your player' : 'Sign in to play'}</h1>
  <p class="mute">Spot cars on Sri Lankan roads, see what they are advertised for, and fill your garage. Free.</p>
  <div class="lane"></div>
  <form class="stack" onsubmit={submit}>
    {#if mode === 'signup'}
      <label class="field"><span>Nickname</span>
        <input type="text" bind:value={nickname} maxlength="20" required autocomplete="nickname" />
      </label>
    {/if}
    <label class="field"><span>Email</span>
      <input type="email" bind:value={email} required autocomplete="email" autocapitalize="none" />
    </label>
    <label class="field"><span>Password (8 or more characters)</span>
      <input type="password" bind:value={password} minlength="8" required autocomplete={mode === 'signup' ? 'new-password' : 'current-password'} />
    </label>
    {#if error}<div class="alert" role="alert"><b>Could not continue</b>{error}</div>{/if}
    <button class="btn primary" disabled={busy}>{busy ? 'Please wait…' : mode === 'signup' ? 'Create player' : 'Sign in'}</button>
  </form>
  <button class="btn quiet" onclick={() => { mode = mode === 'signup' ? 'login' : 'signup'; error = ''; }}>
    {mode === 'signup' ? 'I already have a player' : 'New here? Create a player'}
  </button>
</main>
