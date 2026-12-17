import { mount } from 'svelte';
import './app.css';
import App from './App.svelte';
import { initSound } from './lib/sound.js';

initSound();

mount(App, { target: document.getElementById('app') });
