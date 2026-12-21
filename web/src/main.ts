// web/src/main.ts
import './styles/tokens.css';
import { mount } from 'svelte';
// @ts-ignore Svelte component modules are resolved by the build tool.
import App from './App.svelte';

mount(App, { target: document.getElementById('app')! });