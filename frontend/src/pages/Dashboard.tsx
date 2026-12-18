import React, { useCallback, useEffect, useRef, useState } from 'react';
import { Button, Card, Select, Table, Tag, Tooltip, Typography, message, theme } from 'antd';
import { Link } from 'react-router-dom';
import {
  IconArrowDownRight,
  IconArrowUpRight,
  IconCpuUsage,
  IconEyeOff,
  IconInfo,
  IconListeners,
  IconMemoryUsage,
  IconOnlineUsers,
  IconPlay,
  IconRefreshList,
  IconRestart,
  IconRocket,
  IconStorage,
  IconStop,
  IconTrafficTotal,
} from '../icons';
import {
  fetchDashboard,
  startMihomo,
  stopMihomo,
  restartMihomo,
  isTransientNetworkError,
  type DashboardResponse,
} from '../api/system';
import { fetchUsers, type ProxyUser } from '../api/users';
import client, { isCanceledError } from '../api/client';
import { useI18n } from '../i18n';
import useIsMobile from '../hooks/useIsMobile';
import PageHeader from '../components/PageHeader';
import OneClickNodeModal from '../components/OneClickNodeModal';
import TrafficHistoryChart from '../components/TrafficHistoryChart';
import { formatBytes } from '../utils/format';
import { startVisiblePolling } from '../utils/visiblePolling';
import '../styles/dashboard.css';

const { Text } = Typography;

const DASHBOARD_POLL_MS = 1000;
const USERS_POLL_MS = 5000;
const HISTORY_LEN = 90;

const formatRate = (bps: number) => `${formatBytes(bps)}/s`;
const clampPct = (v: unknown) => {
  const n = Number(v);
  if (!Number.isFinite(n) || n < 0) return 0;
  if (n > 100) return 100;
  return Math.round(n * 10) / 10;
};

function pushHistory(buf: number[], value: number, max = HISTORY_LEN): number[] {
  const next = buf.length >= max ? buf.slice(buf.length - max + 1) : buf.slice();
  next.push(Number.isFinite(value) ? value : 0);
  return next;
}

/** Metric surface: small title with a corner glyph, one large figure, optional rail. */
const MetricCard: React.FC<{
  title: string;
  value: React.ReactNode;
  icon?: React.ReactNode;
  iconColor?: string;
  valueColor?: string;
  hint?: React.ReactNode;
  footer?: React.ReactNode;
  progress?: number;
  progressColor?: string;
  loading?: boolean;
}> = ({ title, value, icon, iconColor, valueColor, hint, footer, progress, progressColor, loading }) => {
  const { token } = theme.useToken();
  return (
    <Card className="dash-card" loading={loading}>
      <div className="dash-card-head">
        <span className="dash-card-title" style={{ color: token.colorTextSecondary }}>
          {title}
        </span>
        {icon ? (
          <span className="dash-card-icon" style={{ color: iconColor || token.colorTextTertiary }}>
            {icon}
          </span>
        ) : null}
      </div>
      <div className="dash-card-value" style={{ color: valueColor }}>
        {value}
      </div>
      <div className="dash-progress" aria-hidden={progress == null}>
        <div className="dash-rail" style={{ background: progress == null ? 'transparent' : token.colorFillSecondary }}>
          <div
            style={{
              width: progress == null ? 0 : `${clampPct(progress)}%`,
              height: '100%',
              borderRadius: 999,
              background: progressColor || token.colorText,
              transition: 'width .4s ease',
            }}
          />
        </div>
      </div>
      <div className="dash-card-spacer" />
      <div className="dash-card-hint" style={{ color: token.colorTextTertiary }}>
        {hint || '\u00A0'}
      </div>
      {footer ? <div style={{ marginTop: 10 }}>{footer}</div> : null}
    </Card>
  );
};

const RateChart: React.FC<{ up: number[]; down: number[]; height?: number }> = ({
  up,
  down,
  height = 180,
}) => {
  const { token } = theme.useToken();
  const w = 480;
  const h = height;
  const max = Math.max(1, ...up, ...down);
  const path = (data: number[]) => {
    if (data.length < 2) return '';
    return data
      .map((v, i) => {
        const x = (i / (data.length - 1)) * w;
        const y = h - (v / max) * (h - 12) - 6;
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
      aria-hidden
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
      <polyline points={path(down)} fill="none" stroke={token.colorSuccess} strokeWidth={2} strokeLinejoin="round" />
      <polyline
        points={path(up)}
        fill="none"
        stroke={token.colorError}
        strokeWidth={2}
        strokeLinejoin="round"
        strokeDasharray="4 3"
      />
    </svg>
  );
};

const DashboardPage: React.FC = () => {
  const { t } = useI18n();
  const { token } = theme.useToken();
  const isMobile = useIsMobile();
  const [data, setData] = useState<DashboardResponse | null>(null);
  const [users, setUsers] = useState<ProxyUser[]>([]);
  const [loading, setLoading] = useState(true);
  const [actionLoading, setActionLoading] = useState(false);
  const [autoRefresh, setAutoRefresh] = useState(true);
  const [oneClickOpen, setOneClickOpen] = useState(false);
  const [oneClickHidden, setOneClickHidden] = useState<boolean | null>(null);
  const [updatedAt, setUpdatedAt] = useState<Date | null>(null);
  const [hist, setHist] = useState({ up: [] as number[], down: [] as number[] });
  const [historyUserID, setHistoryUserID] = useState<number | undefined>();
  const usersFetchedAt = useRef(0);

  useEffect(() => {
    if (historyUserID && users.some((u) => u.id === historyUserID)) return;
    if (users.length) {
      const top = [...users].sort((a, b) => (Number(b.traffic_used) || 0) - (Number(a.traffic_used) || 0))[0];
      setHistoryUserID(top.id ?? users[0].id);
    }
  }, [users, historyUserID]);

  useEffect(() => {
    let alive = true;
    client
      .get('/panel-settings')
      .then((r) => {
        if (alive) setOneClickHidden(r.data?.dashboard_one_click_hidden === 'true');
      })
      .catch(() => {
        if (alive) setOneClickHidden(false);
      });
    return () => {
      alive = false;
    };
  }, []);

  const hideOneClickCard = async () => {
    setOneClickHidden(true);
    try {
      await client.put('/panel-settings', { dashboard_one_click_hidden: 'true' });
      message.success(t('dashboard.oneClickHidden') || 'One-click node card hidden');
    } catch (e: any) {
      setOneClickHidden(false);
      message.error(e?.message || t('common.error'));
    }
  };

  const load = useCallback(async (signal?: AbortSignal) => {
    try {
      const res = await fetchDashboard(signal);
      setData(res);
      setUpdatedAt(new Date());
      setHist((prev) => ({
        up: pushHistory(prev.up, Number(res.traffic?.uploadRate) || 0),
        down: pushHistory(prev.down, Number(res.traffic?.downloadRate) || 0),
      }));
    } catch (e) {
      if (isCanceledError(e)) return;
    } finally {
      setLoading(false);
    }
    if (Date.now() - usersFetchedAt.current > USERS_POLL_MS) {
      usersFetchedAt.current = Date.now();
      fetchUsers()
        .then((list) => setUsers(Array.isArray(list) ? list : []))
        .catch(() => undefined);
    }
  }, []);

  useEffect(() => {
    if (!autoRefresh) {
      load();
      return;
    }
    return startVisiblePolling(() => load(), DASHBOARD_POLL_MS);
  }, [load, autoRefresh]);

  const runAction = async (fn: () => Promise<unknown>, okMsg: string) => {
    setActionLoading(true);
    try {
      await fn();
      message.success(okMsg);
      await load();
    } catch (e: any) {
      if (isTransientNetworkError(e)) {
        message.success(okMsg);
        setTimeout(() => load(), 1500);
      } else {
        message.error(e?.message || t('common.error'));
      }
    } finally {
      setActionLoading(false);
    }
  };

  const mihomo = data?.mihomo;
  const running = !!mihomo?.running;
  const sys = data?.system;
  const traffic = data?.traffic;
  const panel = data?.panel;
  const core = data?.core;

  const cpuPct = clampPct(sys?.cpu?.percent);
  const memPct = clampPct(sys?.memory?.percent);
  const diskPct = clampPct(sys?.disk?.percent);
  const online = data?.users?.online ?? traffic?.onlineUsers ?? 0;
  const upRate = Number(traffic?.uploadRate) || 0;
  const downRate = Number(traffic?.downloadRate) || 0;
  const tcp = Number(traffic?.tcpConnections) || 0;
  const udp = Number(traffic?.udpConnections) || 0;
  const totalUsed = (Number(traffic?.totalUpload) || 0) + (Number(traffic?.totalDownload) || 0);

  const quotaTotal = users.reduce((sum, u) => sum + (Number(u.traffic_limit) || 0), 0);
  const quotaUsed = users.reduce((sum, u) => sum + (Number(u.traffic_used) || 0), 0);
  const quotaPct = quotaTotal > 0 ? clampPct((quotaUsed / quotaTotal) * 100) : 0;

  const ranked = [...users]
    .filter((u) => (Number(u.traffic_used) || 0) > 0)
    .sort((a, b) => (Number(b.traffic_used) || 0) - (Number(a.traffic_used) || 0))
    .slice(0, 5);
  const rankMax = ranked.length ? Number(ranked[0].traffic_used) || 1 : 1;

  const timeStr = updatedAt
    ? updatedAt.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit', second: '2-digit' })
    : '—';
  const showLoading = loading && !data;

  return (
    <div className="dash-page">
      <PageHeader
        title={t('dashboard.title') || t('nav.dashboard') || '仪表盘'}
        subtitle={t('dashboard.subtitle') || '运行时、系统监控与流量概览'}
        style={{ marginBottom: 0 }}
        extra={(
          <>
            <Text type="secondary" style={{ fontSize: 12 }}>
              {t('dashboard.lastUpdated') || '最后更新'}: {timeStr} · {autoRefresh
                ? `${t('dashboard.autoRefresh') || '自动刷新'}: ${DASHBOARD_POLL_MS / 1000}s`
                : t('dashboard.autoRefreshPaused') || '自动刷新已暂停'}
            </Text>
            <Button size="small" onClick={() => setAutoRefresh((v) => !v)}>
              {autoRefresh ? t('dashboard.pause') || '暂停' : t('dashboard.autoRefresh') || '自动刷新'}
            </Button>
            <Tag
              color={running ? 'success' : 'default'}
              style={{ margin: 0, lineHeight: '22px', borderRadius: 6 }}
            >
              {running ? t('dashboard.running') || '运行中' : t('dashboard.stoppedStatus') || t('dashboard.stopped') || '已停止'}
            </Tag>
            <Button
              size="small"
              icon={<IconRefreshList />}
              loading={loading && !!data}
              onClick={() => load()}
              aria-label={t('common.refresh') || '刷新'}
            />
          </>
        )}
      />

      {oneClickHidden === false && (
        <div
          className="dash-cta"
          style={{
            background: `linear-gradient(135deg, ${token.colorPrimaryBg} 0%, ${token.colorBgContainer} 100%)`,
            border: `1px solid ${token.colorPrimaryBorder}`,
          }}
        >
          <div className="dash-cta-main">
            <span className="dash-cta-icon" style={{ background: token.colorPrimary, color: token.colorTextLightSolid }}>
              <IconRocket size={22} />
            </span>
            <div className="dash-cta-copy">
              <div className="dash-cta-title">{t('listeners.oneClick')}</div>
              <div className="dash-cta-desc">{t('listeners.oneClickIntro')}</div>
            </div>
          </div>
          <div className="dash-cta-actions">
            <Button
              type="primary"
              size={isMobile ? 'middle' : 'large'}
              icon={<IconRocket />}
              onClick={() => setOneClickOpen(true)}
            >
              {t('listeners.oneClickCreate')}
            </Button>
            <Tooltip title={t('dashboard.hideOneClick') || 'Hide one-click node card'}>
              <Button
                size={isMobile ? 'middle' : 'large'}
                icon={<IconEyeOff />}
                aria-label={t('dashboard.hideOneClick') || 'Hide one-click node card'}
                onClick={() => { void hideOneClickCard(); }}
              />
            </Tooltip>
          </div>
        </div>
      )}

      {!running ? (
        <div
          className="dash-banner"
          style={{
            background: token.colorWarningBg,
            border: `1px solid ${token.colorWarningBorder}`,
          }}
        >
          <span style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
            <IconInfo size={15} style={{ color: token.colorWarning }} />
            {t('dashboard.coreDown') || '核心未运行，流量与连接数据暂不更新'}
          </span>
          <Button
            type="primary"
            size="small"
            icon={<IconPlay />}
            loading={actionLoading}
            onClick={() => runAction(startMihomo, t('dashboard.started'))}
          >
            {t('dashboard.start') || '启动'}
          </Button>
        </div>
      ) : null}

      <div className="dash-grid">
        <MetricCard
          loading={showLoading}
          title={t('dashboard.systemCpu') || '系统 CPU'}
          value={`${cpuPct.toFixed(1)}%`}
          icon={<IconCpuUsage size={16} />}
          progress={cpuPct}
          progressColor={token.colorText}
        />
        <MetricCard
          loading={showLoading}
          title={t('dashboard.systemMemory') || '系统内存'}
          value={`${memPct.toFixed(1)}%`}
          icon={<IconMemoryUsage size={16} />}
          progress={memPct}
          progressColor="#f59e0b"
          hint={
            sys
              ? `${formatBytes(sys.memory.used)} / ${formatBytes(sys.memory.total)}`
              : undefined
          }
        />
        <MetricCard
          loading={showLoading}
          title={t('dashboard.systemDisk') || '系统硬盘'}
          value={`${diskPct.toFixed(1)}%`}
          icon={<IconStorage size={16} />}
          progress={diskPct}
          progressColor="#10b981"
          hint={
            sys ? `${formatBytes(sys.disk.used)} / ${formatBytes(sys.disk.total)}` : undefined
          }
        />
        <MetricCard
          loading={showLoading}
          title={t('dashboard.onlineUsers') || '在线用户'}
          value={<span style={{ color: token.colorWarning }}>{online}</span>}
          icon={<IconOnlineUsers size={16} />}
          iconColor="#eab308"
          hint={t('dashboard.recentActive') || '最近窗口活跃'}
        />
      </div>

      <div className="dash-grid">
        <MetricCard
          loading={showLoading}
          title={t('dashboard.uploadRate') || '上传速率'}
          value={formatRate(upRate)}
          icon={<IconArrowUpRight size={16} />}
          iconColor="#e11d48"
          hint={`${t('dashboard.totalUpload') || '总上传'} ${formatBytes(traffic?.totalUpload || 0)}`}
        />
        <MetricCard
          loading={showLoading}
          title={t('dashboard.downloadRate') || '下载速率'}
          value={formatRate(downRate)}
          icon={<IconArrowDownRight size={16} />}
          iconColor="#10b981"
          hint={`${t('dashboard.totalDownload') || '总下载'} ${formatBytes(traffic?.totalDownload || 0)}`}
        />
        <MetricCard
          loading={showLoading}
          title={t('dashboard.totalTraffic') || '总流量'}
          value={formatBytes(totalUsed)}
          icon={<IconTrafficTotal size={16} />}
          iconColor="#3b82f6"
          hint={`↑ ${formatBytes(traffic?.totalUpload || 0)} · ↓ ${formatBytes(traffic?.totalDownload || 0)}`}
        />
        <MetricCard
          loading={showLoading}
          title={t('dashboard.listeners') || '节点'}
          value={`${data?.listeners?.enabled ?? 0}/${data?.listeners?.total ?? 0}`}
          icon={<IconListeners size={16} />}
          iconColor="#8b5cf6"
          hint={`${t('dashboard.enabled') || '已启用'} ${data?.listeners?.enabled ?? 0} · ${t('dashboard.activeConnections') || '活跃连接'} ${Number(traffic?.activeConnections) || tcp + udp}`}
        />
      </div>

      <div className="dash-grid-2">
        <Card
          className="dash-card"
          styles={{ body: { padding: '18px 20px' } }}
        >
          <div className="dash-card-head">
            <span className="dash-card-title" style={{ color: token.colorTextSecondary }}>
              {t('dashboard.traffic') || '实时流量'}
            </span>
            <span style={{ fontSize: 12, color: token.colorTextTertiary }}>
              ↓ {formatRate(downRate)} · ↑ {formatRate(upRate)}
            </span>
          </div>
          <div
            style={{
              display: 'flex',
              gap: 16,
              margin: '10px 0 6px',
              fontSize: 12,
              color: token.colorTextTertiary,
            }}
          >
            <span>
              <span style={{ color: token.colorSuccess }}>━</span> {t('dashboard.download') || '下载'}
            </span>
            <span>
              <span style={{ color: token.colorError }}>┄</span> {t('dashboard.upload') || '上传'}
            </span>
          </div>
          <RateChart up={hist.up} down={hist.down} height={isMobile ? 120 : 132} />
        </Card>

        <Card className="dash-card" styles={{ body: { padding: '18px 20px' } }}>
          <div className="dash-card-head">
            <span className="dash-card-title" style={{ color: token.colorTextSecondary }}>
              {t('dashboard.coreName') || 'Mihomo'}
            </span>
            <Tag color={running ? 'success' : 'default'} style={{ margin: 0, lineHeight: '20px' }}>
              {running ? t('dashboard.running') : t('dashboard.stoppedStatus') || '已停止'}
            </Tag>
          </div>
          <div style={{ marginTop: 8 }}>
            <div className="dash-split">
              <span style={{ color: token.colorTextTertiary }}>{t('dashboard.version') || '版本'}</span>
              <Text strong>{mihomo?.version || '—'}</Text>
            </div>
            <div className="dash-split">
              <span style={{ color: token.colorTextTertiary }}>{t('dashboard.uptime') || '运行时间'}</span>
              <Text strong>{mihomo?.uptime || '—'}</Text>
            </div>
            <div className="dash-split">
              <span style={{ color: token.colorTextTertiary }}>{t('dashboard.panel') || '面板'}</span>
              <Text strong>
                {panel?.memory_used != null ? formatBytes(panel.memory_used) : '—'}
                {panel?.cpu_percent != null ? ` · ${clampPct(panel.cpu_percent)}%` : ''}
                {panel?.pid ? ` · PID ${panel.pid}` : ''}
              </Text>
            </div>
            <div className="dash-split">
              <span style={{ color: token.colorTextTertiary }}>{t('dashboard.core') || '内核'}</span>
              <Text strong>
                {running && core?.memory_used != null ? formatBytes(core.memory_used) : '—'}
                {running && core?.cpu_percent != null ? ` · ${clampPct(core.cpu_percent)}%` : ''}
                {running && core?.pid ? ` · PID ${core.pid}` : ''}
              </Text>
            </div>
          </div>
          <div style={{ marginTop: 14, display: 'flex', flexWrap: 'wrap', gap: 8 }}>
            {running ? (
              <>
                <Button
                  size="small"
                  icon={<IconRestart />}
                  loading={actionLoading}
                  onClick={() => runAction(restartMihomo, t('dashboard.restarted'))}
                >
                  {t('dashboard.restart')}
                </Button>
                <Button
                  size="small"
                  danger
                  icon={<IconStop />}
                  loading={actionLoading}
                  onClick={() => runAction(stopMihomo, t('dashboard.stopped'))}
                >
                  {t('dashboard.stop')}
                </Button>
              </>
            ) : null}
            <Link to="/logs">
              <Button size="small">{t('nav.logs')}</Button>
            </Link>
            <Link to="/traffic">
              <Button size="small">{t('nav.traffic')}</Button>
            </Link>
          </div>
        </Card>
      </div>

      <div className="dash-grid-2">
        <Card className="dash-card" styles={{ body: { padding: '18px 20px' } }}>
          <div className="dash-card-head">
            <span className="dash-card-title" style={{ color: token.colorTextSecondary }}>
              {t('dashboard.trafficRank') || '用户流量排行'}
            </span>
          </div>
          <div style={{ marginTop: 2, fontSize: 12, color: token.colorTextTertiary }}>
            {t('dashboard.trafficRankHint') || '按已用流量排序'} ·{' '}
            {quotaTotal > 0
              ? `${formatBytes(quotaUsed)} / ${formatBytes(quotaTotal)} (${quotaPct}%)`
              : `${formatBytes(quotaUsed)} · ${t('dashboard.unlimited') || '不限'}`}
          </div>
          {ranked.length ? (
            <div className="dash-rank">
              {ranked.map((u, i) => {
                const used = Number(u.traffic_used) || 0;
                const pct = Math.max(3, Math.round((used / rankMax) * 100));
                const color = ['#3b82f6', '#10b981', '#f59e0b', '#8b5cf6', '#e11d48', '#64748b'][i % 6];
                return (
                  <div className="dash-rank-item" key={u.id ?? u.username}>
                    <div className="dash-rank-meta">
                      <span className="dash-rank-name">{u.username}</span>
                      <span style={{ color: token.colorTextTertiary, flex: 'none' }}>{formatBytes(used)}</span>
                    </div>
                    <div className="dash-rank-track" style={{ background: token.colorFillSecondary }}>
                      <div className="dash-rank-fill" style={{ width: `${pct}%`, background: color }} />
                    </div>
                  </div>
                );
              })}
            </div>
          ) : (
            <div className="dash-empty" style={{ color: token.colorTextTertiary }}>
              {t('dashboard.noTraffic') || '暂无流量记录'}
            </div>
          )}
        </Card>

        <Card className="dash-card" styles={{ body: { padding: '18px 20px' } }}>
          <div className="dash-card-head">
            <span className="dash-card-title" style={{ color: token.colorTextSecondary }}>
              {t('dashboard.userTraffic') || '用户流量'}
            </span>
            <Link to="/users" style={{ fontSize: 12 }}>
              {t('common.more') || '更多'}
            </Link>
          </div>
          <Table
            size="small"
            rowKey={(r) => String(r.id ?? r.username)}
            pagination={false}
            showHeader
            style={{ marginTop: 8 }}
            locale={{ emptyText: t('dashboard.noUsers') || '暂无用户' }}
            dataSource={[...users]
              .sort((a, b) => (Number(b.traffic_used) || 0) - (Number(a.traffic_used) || 0))
              .slice(0, 5)}
            columns={[
              {
                title: t('dashboard.users') || '用户',
                dataIndex: 'username',
                key: 'username',
                ellipsis: true,
              },
              {
                title: t('dashboard.used') || '已用',
                dataIndex: 'traffic_used',
                key: 'traffic_used',
                align: 'right' as const,
                width: 96,
                render: (v: number) => formatBytes(Number(v) || 0),
              },
              {
                title: t('dashboard.quota') || '额度',
                dataIndex: 'traffic_limit',
                key: 'traffic_limit',
                align: 'right' as const,
                width: 96,
                render: (v: number) =>
                  Number(v) > 0 ? formatBytes(Number(v)) : t('dashboard.unlimited') || '不限',
              },
            ]}
          />
        </Card>
      </div>

      <Card className="dash-card" style={{ marginTop: 16 }} styles={{ body: { padding: '18px 20px' } }}>
        <div className="dash-card-head">
          <span className="dash-card-title" style={{ color: token.colorTextSecondary }}>
            {t('traffic.historyTitle')}
          </span>
          <Select
            size="small"
            style={{ minWidth: 150 }}
            value={historyUserID}
            onChange={setHistoryUserID}
            placeholder={t('users.username')}
            showSearch
            optionFilterProp="label"
            options={users.map((u) => ({ value: u.id, label: u.username }))}
          />
        </div>
        <div style={{ marginTop: 10 }}>
          <TrafficHistoryChart userId={historyUserID ?? null} height={isMobile ? 120 : 160} />
        </div>
      </Card>
      <OneClickNodeModal
        open={oneClickOpen}
        onClose={() => setOneClickOpen(false)}
        onCreated={() => { void load(); }}
      />
    </div>
  );
};

export default DashboardPage;
