import { afterAll } from 'vitest';

import { collectChromiumGarbage } from './chromium-gc';

// The theme, compiled by Tailwind through the Vite plugin, so a component
// under test has the same utilities it has in a page. Without it a container
// query test measures nothing.
import '../styles/index.css';

// A live view starts by itself in the app. These tests cover what a person's
// press on play does, so the page has it off (printer-cameras/autoplay.ts).
document.documentElement.dataset.cameraAutoplay = 'off';

// A setup file runs once for each test file, and this collects Chromium's
// garbage on every tenth call (chromium-gc.ts).
afterAll(collectChromiumGarbage);
