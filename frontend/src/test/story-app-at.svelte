<!--
  `AppAt` as a story draws it, with the core alone: Storybook's modules frame
  hands it the toolbar's module selection, and a test has no toolbar.
-->
<script lang="ts">
  import AppAt from '../../test/story/app-at.svelte';
  import { provideModules } from '../../test/story/modules';

  const { path }: { path: string } = $props();

  provideModules({ selection: 'none', modules: [] });
</script>

<AppAt {path} />
