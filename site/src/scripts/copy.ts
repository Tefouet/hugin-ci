// Copy buttons: <button data-copy="text" data-done="Copied" data-failed="…">.

type Clipboardish = { writeText(text: string): Promise<void> } | undefined;

export async function writeClipboard(text: string, clipboard: Clipboardish): Promise<'done' | 'failed'> {
  if (!clipboard) return 'failed';
  try {
    await clipboard.writeText(text);
    return 'done';
  } catch {
    return 'failed';
  }
}

/** Wires every [data-copy] button under root. The label is announced by an aria-live region inside the button. */
export function initCopyButtons(root: ParentNode = document): void {
  for (const button of root.querySelectorAll<HTMLButtonElement>('button[data-copy]')) {
    if (button.dataset.wired) continue;
    button.dataset.wired = '1';
    const label = button.querySelector<HTMLElement>('[data-label]');
    const idle = label?.textContent ?? '';
    let timer: ReturnType<typeof setTimeout> | undefined;
    button.addEventListener('click', async () => {
      const result = await writeClipboard(button.dataset.copy ?? '', navigator.clipboard);
      if (!label) return;
      label.textContent = result === 'done' ? button.dataset.done ?? idle : button.dataset.failed ?? idle;
      button.dataset.state = result;
      clearTimeout(timer);
      timer = setTimeout(() => {
        label.textContent = idle;
        delete button.dataset.state;
      }, 2000);
    });
  }
}
