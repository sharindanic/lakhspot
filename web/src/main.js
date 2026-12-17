import { mount } from 'svelte';
import './app.css';
import App from './App.svelte';
import { initSound } from './lib/sound.js';

initSound();

// Installable app (PWA): the service worker needs the trusted HTTPS address.
if ('serviceWorker' in navigator && window.isSecureContext) {
  window.addEventListener('load', () => navigator.serviceWorker.register('/sw.js').catch(() => {}));
}

mount(App, { target: document.getElementById('app') });
