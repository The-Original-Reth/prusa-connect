/**
 * Puts text on the clipboard. `navigator.clipboard` exists only in a secure
 * context, and the product is usually opened over plain `http://<lan-ip>`, so
 * without it the text goes through a hidden textarea and `execCommand`.
 *
 * The textarea goes next to `from`, the control that was pressed, so it sits
 * inside any dialog that holds that control. A dialog traps focus inside
 * itself, and a textarea outside it loses focus, and with it the selection,
 * before the copy runs. `execCommand` returns `true` on an empty selection,
 * so the selection is checked first.
 *
 * Rejects when neither route works.
 */
export const copyText = async (text: string, from: Element): Promise<void> => {
  const api = (navigator as { clipboard?: Clipboard }).clipboard;
  if (api !== undefined) {
    await api.writeText(text);
    return;
  }
  // Selecting the textarea takes focus from the element that held it.
  const pressed = document.activeElement;
  const field = document.createElement('textarea');
  field.value = text;
  field.setAttribute('readonly', '');
  field.style.position = 'fixed';
  field.style.opacity = '0';
  (from.parentElement ?? document.body).append(field);
  try {
    // iOS Safari's `select()` can leave the text unselected, so focus and
    // range are set apart. `preventScroll` keeps a scrolled dialog still.
    field.focus({ preventScroll: true });
    field.setSelectionRange(0, field.value.length);
    // A textarea stores `\r\n` as `\n`, so the length to compare is its own.
    if (
      document.activeElement !== field ||
      field.selectionStart !== 0 ||
      field.selectionEnd !== field.value.length
    ) {
      throw new Error('the selection did not hold');
    }
    // eslint-disable-next-line @typescript-eslint/no-deprecated -- the only copy route without a secure context
    if (!document.execCommand('copy')) throw new Error('copy was refused');
  } finally {
    field.remove();
    if (pressed instanceof HTMLElement) pressed.focus();
  }
};
