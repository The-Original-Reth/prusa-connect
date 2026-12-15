/**
 * Whether a camera's live view starts by itself. It does, unless the page says
 * `data-camera-autoplay="off"` on its root element. The component tests say so,
 * because they cover what a person's press on play does.
 */
export const camerasAutoplay = (): boolean =>
  document.documentElement.dataset.cameraAutoplay !== 'off';
