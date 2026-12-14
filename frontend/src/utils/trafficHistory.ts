export const HISTORY_RANGES = ['1h', '6h', '24h', '7d', '30d'] as const;
export type HistoryRange = (typeof HISTORY_RANGES)[number];

const INTERVALS: Record<HistoryRange, string[]> = {
  '1h': ['auto', '1m', '5m'],
  '6h': ['auto', '5m', '15m', '1h'],
  '24h': ['auto', '15m', '1h', '6h'],
  '7d': ['auto', '1h', '6h', '1d'],
  '30d': ['auto', '6h', '1d'],
};

/** Aggregation interval options valid for the selected range (server enforces the same limits). */
export function historyIntervalOptions(range: HistoryRange): string[] {
  return INTERVALS[range] ? [...INTERVALS[range]] : ['auto'];
}

/** Keep a previously chosen interval only when it is still valid for the new range. */
export function normalizeHistoryInterval(range: HistoryRange, interval: string): string {
  const options = historyIntervalOptions(range);
  return options.includes(interval) ? interval : 'auto';
}
