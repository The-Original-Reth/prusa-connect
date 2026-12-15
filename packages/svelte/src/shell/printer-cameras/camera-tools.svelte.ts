import { createContext, type Snippet } from 'svelte';

interface CameraProblem {
  id: string;
  severity: 'error' | 'warning';
  message: string;
}
class CameraTools {
  #problemSource = $state<(() => readonly CameraProblem[]) | undefined>();
  get problems(): readonly CameraProblem[] {
    return this.#problemSource?.() ?? [];
  }
  get problemSource(): (() => readonly CameraProblem[]) | undefined {
    return this.#problemSource;
  }
  set problemSource(value: (() => readonly CameraProblem[]) | undefined) {
    this.#problemSource = value;
  }
  #pictureFailed = $state(false);
  get pictureFailed(): boolean {
    return this.#pictureFailed;
  }
  set pictureFailed(value: boolean) {
    this.#pictureFailed = value;
  }
  #liveFailed = $state(false);
  get liveFailed(): boolean {
    return this.#liveFailed;
  }
  set liveFailed(value: boolean) {
    this.#liveFailed = value;
  }

  readonly #overview: () => boolean;
  readonly #focus: () => void;
  constructor(overview: () => boolean, focus: () => void) {
    this.#overview = overview;
    this.#focus = focus;
  }
  get overview(): boolean {
    return this.#overview();
  }
  /** Moves focus to the camera's own control, for a module whose control went away. */
  focus(): void {
    this.#focus();
  }
  #content = $state<Snippet | undefined>();
  get content(): Snippet | undefined {
    return this.#content;
  }
  set content(value: Snippet | undefined) {
    if (value !== undefined && typeof value !== 'function')
      throw new TypeError('Camera tools require a snippet');
    this.#content = value;
  }
}
const [read, write] = createContext<CameraTools>();
/** A camera owns its dock; module controls join the host playback control. */
export const provideCameraTools = (
  overview: () => boolean = () => false,
  focus: () => void = () => undefined,
): CameraTools => write(new CameraTools(overview, focus));
export const cameraTools = (): CameraTools | undefined => {
  try {
    return read();
  } catch {
    return undefined;
  }
};
