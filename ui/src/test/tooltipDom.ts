/**
 * Tooltip queries for specs that drive a whole page. A page holds many
 * tooltips, so each is found through the control that carries its description
 * rather than by role alone.
 */

/** The bubble that describes `trigger`, in the DOM whether or not it is shown. */
export function tooltipOf(trigger: Element): HTMLElement {
  const id = trigger.getAttribute('aria-describedby');
  if (!id) throw new Error('control carries no aria-describedby');
  const bubble = document.getElementById(id);
  if (bubble?.getAttribute('role') !== 'tooltip') {
    throw new Error(`aria-describedby "${id}" does not name a tooltip`);
  }
  return bubble;
}

/** The bubble hides with `invisible` rather than leaving the DOM. */
export function isTooltipShown(bubble: Element): boolean {
  return !bubble.className.includes('invisible');
}
