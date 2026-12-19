import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Empty, Segmented, Select, Space, Spin, theme, Typography } from 'antd';
import { fetchTrafficHistory, type TrafficHistory } from '../api/traffic';
import { useI18n } from '../i18n';
import { formatBytes } from '../utils/format';
import {
  HISTORY_RANGES,
  historyIntervalOptions,
  normalizeHistoryInterval,
  type HistoryRange,
} from '../utils/trafficHistory';

const { Text } = Typography;

function formatBucketLabel(iso: string, range: HistoryRange): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  const p2 = (n: number) => (n < 10 ? `0${n}` : `${n}`);
  if (range === '7d' || range === '30d') return `${p2(d.getMonth() + 1)}-${p2(d.getDate())}`;
  return `${p2(d.getHours())}:${p2(d.getMinutes())}`;
}

const HistoryChart: React.FC<{ data: TrafficHistory; height?: number }> = ({ data, height = 168 }) => {
  const { token } = theme.useToken();
  const w = 600;
  const h = height;
  const points = data.points || [];
  const max = Math.max(1, ...points.map((p) => Math.max(p.upload_bytes || 0, p.download_bytes || 0)));
  const path = (key: 'upload_bytes' | 'download_bytes') => {
    if (points.length < 2) return '';
    return points
      .map((p, i) => {
        const x = (i / (points.length - 1)) * w;
        const y = h - ((p[key] || 0) / max) * (h - 14) - 7;
        return `${x.toFixed(1)},${y.toFixed(1)}`;
      })
      .join(' ');
  };
  return (
    <svg
      width="100%"
      height={h}
      viewBox={`0 0 ${w} ${h}`}
      preserveAspectRatio="none"
      style={{ display: 'block' }}
      role="img"
      aria-label="traffic history chart"
    >
      {[0.25, 0.5, 0.75].map((f) => (
        <line
          key={f}
          x1={0}
          x2={w}
          y1={h * f}
          y2={h * f}
          stroke={token.colorBorderSecondary}
          strokeDasharray="3 3"
        />
      ))}
      <polyline
        points={path('download_bytes')}
        fill="none"
        stroke={token.colorSuccess}
        strokeWidth={2}
        strokeLinejoin="round"
        vectorEffect="non-scaling-stroke"
      />
      <polyline
        points={path('upload_bytes')}
        fill="none"
        stroke={token.colorError}
        strokeWidth={2}
        strokeLinejoin="round"
        strokeDasharray="4 3"
        vectorEffect="non-scaling-stroke"
      />
    </svg>
  );
};

export interface TrafficHistoryChartProps {
  userId: number | null;
  height?: number;
  /** Hide the range/interval toolbar when the caller renders its own controls. */
  showControls?: boolean;
  /** Bump to refetch the current range (e.g. after clearing stored history). */
  refreshKey?: number;
}

/**
 * Per-user traffic history chart backed by GET /api/v1/traffic/history.
 * Lets the operator pick the time range and aggregation interval; the server
 * aggregates the stored traffic_records into zero-filled buckets.
 */
const TrafficHistoryChart: React.FC<TrafficHistoryChartProps> = ({ userId, height = 168, showControls = true, refreshKey = 0 }) => {
  const { t } = useI18n();
  const { token } = theme.useToken();
  const [range, setRange] = useState<HistoryRange>('24h');
  const [interval, setIntervalValue] = useState('auto');
  const [data, setData] = useState<TrafficHistory | null>(null);
  const [loading, setLoading] = useState(false);
  const [failed, setFailed] = useState(false);
  const reqRef = useRef(0);

  const intervalOptions = useMemo(() => historyIntervalOptions(range), [range]);

  const load = useCallback(async () => {
    if (!userId) {
      setData(null);
      setFailed(false);
      return;
    }
    const req = ++reqRef.current;
    const controller = new AbortController();
    setLoading(true);
    setFailed(false);
    try {
      const res = await fetchTrafficHistory(userId, { range, interval: normalizeHistoryInterval(range, interval) }, controller.signal);
      if (req === reqRef.current) setData(res);
    } catch (e: any) {
      if (req === reqRef.current) {
        setData(null);
        setFailed(true);
      }
    } finally {
      if (req === reqRef.current) setLoading(false);
    }
    return () => controller.abort();
  }, [userId, range, interval, refreshKey]);

  useEffect(() => {
    void load();
    return () => {
      reqRef.current += 1;
    };
  }, [load]);

  const hasTraffic = !!data && data.points.some((p) => (p.upload_bytes || 0) > 0 || (p.download_bytes || 0) > 0);
  const points = data?.points || [];

  return (
    <div>
      {showControls && (
        <Space size={8} wrap style={{ marginBottom: 10, width: '100%', justifyContent: 'space-between' }}>
          <Segmented
            size="small"
            value={range}
            onChange={(v) => {
              const next = v as HistoryRange;
              setRange(next);
              setIntervalValue((prev) => normalizeHistoryInterval(next, prev));
            }}
            options={HISTORY_RANGES.map((r) => ({ value: r, label: r }))}
          />
          <Space size={6}>
            <Text type="secondary" style={{ fontSize: 12 }}>{t('traffic.historyInterval')}</Text>
            <Select
              size="small"
              style={{ width: 96 }}
              value={normalizeHistoryInterval(range, interval)}
              onChange={(v) => setIntervalValue(v)}
              options={intervalOptions.map((iv) => ({
                value: iv,
                label: iv === 'auto' ? t('traffic.historyAuto') : iv,
              }))}
            />
          </Space>
        </Space>
      )}
      {!userId ? (
        <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={t('traffic.historyEmpty')} />
      ) : loading && !data ? (
        <div style={{ textAlign: 'center', padding: '36px 0' }}>
          <Spin size="small" />
        </div>
      ) : failed ? (
        <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={t('traffic.historyLoadFailed')} />
      ) : !hasTraffic ? (
        <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={t('traffic.historyEmpty')} />
      ) : (
        <>
          <div style={{ display: 'flex', flexWrap: 'wrap', gap: 16, marginBottom: 6, fontSize: 12, color: token.colorTextTertiary }}>
            <span>
              <span style={{ color: token.colorSuccess }}>━</span>{' '}
              {t('traffic.historyDownload')} <b style={{ color: token.colorText }}>{formatBytes(data?.total_download_bytes || 0)}</b>
            </span>
            <span>
              <span style={{ color: token.colorError }}>┄</span>{' '}
              {t('traffic.historyUpload')} <b style={{ color: token.colorText }}>{formatBytes(data?.total_upload_bytes || 0)}</b>
            </span>
          </div>
          <HistoryChart data={data!} height={height} />
          <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: 11, color: token.colorTextTertiary, marginTop: 4 }}>
            <span>{points.length ? formatBucketLabel(points[0].time, range) : ''}</span>
            <span>{points.length ? formatBucketLabel(points[Math.floor(points.length / 2)].time, range) : ''}</span>
            <span>{points.length ? formatBucketLabel(points[points.length - 1].time, range) : ''}</span>
          </div>
        </>
      )}
    </div>
  );
};

export default TrafficHistoryChart;
