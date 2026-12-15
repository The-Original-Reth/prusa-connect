<!--
  What an app other than PrusaSlicer shows while it signs the person in, drawn
  in the frame the app gives it.
-->
<script module lang="ts">
  import { defineMeta } from '@storybook/addon-svelte-csf';

  import AppWaiting from './app-waiting.svelte';
  import EmbedFrame from './embed-frame.svelte';

  const { Story } = defineMeta({
    title: 'Parts/App/Waiting',
    component: AppWaiting,
  });
</script>

<Story name="Waiting" asChild>
  <EmbedFrame><AppWaiting /></EmbedFrame>
</Story>

<Story name="Sign in again" asChild>
  <EmbedFrame><AppWaiting stale /></EmbedFrame>
</Story>
