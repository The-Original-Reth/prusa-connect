<script module lang="ts">
  import { defineMeta } from '@storybook/addon-svelte-csf';
  import CameraSettingsPanel from './camera-settings-panel.svelte';
  import { Field, Input } from '../../primitives';
  const { Story } = defineMeta({
    title: 'Screens/Printer Detail/Camera Settings Panel',
    component: CameraSettingsPanel,
  });
</script>

<Story name="Inside Camera Frame" asChild>
  <div class="@container/camera relative">
    <div class="demo-frame relative aspect-video bg-muted">
      <p
        class="absolute inset-0 flex items-center justify-center text-muted-foreground"
      >
        Camera preview
      </p>
      <CameraSettingsPanel
        open
        title="Camera settings"
        description="Bed camera"
      >
        <Field
          label="Snapshot address"
          control={Input}
          controlProps={{ value: 'http://camera.local/snapshot.jpg' }}
        />
      </CameraSettingsPanel>
    </div>
  </div>
</Story>

<style>
  @container camera (width < 48rem) {
    .demo-frame {
      margin-block-end: calc(
        min(var(--spacing-camera-settings-panel), 80dvh) + var(--spacing) * 3
      );
    }
  }
</style>
