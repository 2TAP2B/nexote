// Which interface the app shows on this device. One address serves both: the
// touch interface (phones, tablets, narrow windows) and the desktop one.

export type Shell = "touch" | "desktop";

/** A touch screen without a mouse or trackpad (phone, tablet) or a window
 *  narrower than 768 px gets touch; everything else the desktop interface. */
export function pickShell(): Shell {
  const touchOnly = window.matchMedia("(pointer: coarse) and (hover: none)").matches;
  const narrow = window.matchMedia("(max-width: 767px)").matches;
  return touchOnly || narrow ? "touch" : "desktop";
}
