// A destructive button that asks for a second click: the first click arms it,
// a second click within the delay runs the action, and the arming lapses on
// its own after the delay.

type Schedule = (fn: () => void, ms: number) => unknown;
type Cancel = (handle: unknown) => void;

export function purgeConfirm(
  action: () => void,
  delayMs = 4000,
  schedule: Schedule = (fn, ms) => setTimeout(fn, ms),
  cancel: Cancel = handle => clearTimeout(handle as ReturnType<typeof setTimeout>),
  onLapse: () => void = () => {},
) {
  let timer: unknown;
  let armed = false;
  const disarm = () => {
    if (armed) cancel(timer);
    armed = false;
  };
  return {
    armed: () => armed,
    reset: disarm,
    click(): "armed" | "confirmed" {
      if (armed) {
        disarm();
        action();
        return "confirmed";
      }
      armed = true;
      timer = schedule(() => {
        armed = false;
        onLapse();
      }, delayMs);
      return "armed";
    },
  };
}
