export function computeDropSlot(
  items: readonly { left: number; width: number }[],
  trackLeft: number,
  localX: number,
): { index: number; indicatorX: number } {
  if (items.length === 0) {
    return { index: 0, indicatorX: 0 }
  }
  for (let i = 0; i < items.length; i++) {
    const item = items[i]!
    const mid = item.left + item.width / 2
    if (localX < mid) {
      return { index: i, indicatorX: Math.max(0, item.left - trackLeft) }
    }
  }
  const last = items[items.length - 1]!
  return { index: items.length, indicatorX: Math.max(0, last.left + last.width - trackLeft) }
}
