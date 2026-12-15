<!-- An open dialog with a copy button, which the copy button tests drive. The
     dialog traps focus inside itself. -->
<script lang="ts">
  import CopyButton from '../primitives/copy-button/copy-button.svelte';
  import { Dialog, DialogContent, DialogTitle } from '../primitives/dialog';
</script>

<Dialog open={true}>
  <DialogContent>
    <DialogTitle>New API credential</DialogTitle>
    <CopyButton value="pcl_test_7Hq2" />
  </DialogContent>
</Dialog>
