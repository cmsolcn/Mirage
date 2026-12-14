// 虚拟滚动窗口计算（纯函数，便于单测；P1 500 连接渲染预算）。
export interface VirtualRange {
  /** 起始索引（含）。 */
  start: number;
  /** 结束索引（不含）。 */
  end: number;
  /** 渲染窗口相对总高度的偏移像素。 */
  offsetY: number;
  /** 总高度（像素）。 */
  totalHeight: number;
}

export function virtualRange(
  itemCount: number,
  scrollTop: number,
  viewportHeight: number,
  rowHeight: number,
  overscan = 6,
): VirtualRange {
  if (itemCount <= 0 || rowHeight <= 0 || viewportHeight <= 0) {
    return { start: 0, end: 0, offsetY: 0, totalHeight: 0 };
  }
  const totalHeight = itemCount * rowHeight;
  const top = Math.max(0, Math.min(scrollTop, totalHeight));
  const firstVisible = Math.floor(top / rowHeight);
  const visibleCount = Math.ceil(viewportHeight / rowHeight);
  const start = Math.max(0, firstVisible - overscan);
  const end = Math.min(itemCount, firstVisible + visibleCount + overscan);
  return { start, end, offsetY: start * rowHeight, totalHeight };
}
