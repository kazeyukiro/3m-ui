import React, { useEffect, useState, useCallback, useMemo, useRef } from 'react';
import { Card, List, Tag, Button, Space, Empty, Spin, message, theme, Tabs, Input, Select, Modal } from 'antd';
import { IconRefreshList, IconClear, IconDownload, IconSearch } from '../icons';
import dayjs from 'dayjs';
import client, { isCanceledError } from '../api/client';
import { useI18n } from '../i18n';
import useIsMobile from '../hooks/useIsMobile';
import PageHeader from '../components/PageHeader';
import { filterLogs, type LogEntry, type LogLevelFilter } from '../utils/logFilter';
import { startVisiblePolling } from '../utils/visiblePolling';

const levelColor: Record<string, string> = { debug: 'default', info: 'blue', warn: 'orange', warning: 'orange', error: 'red', fatal: 'red' };

type LogSource = 'mihomo' | 'panel';

type ClearResult = {
  panel_lines: number;
  core_lines: number;
  files?: { path: string; action: string; error?: string }[];
};

const Logs: React.FC = () => {
  const { t } = useI18n();
  const isMobile = useIsMobile();
  const { token } = theme.useToken();
  const [source, setSource] = useState<LogSource>('mihomo');
  const [logs, setLogs] = useState<LogEntry[]>([]);
  const [loading, setLoading] = useState(false);
  const [autoRefresh, setAutoRefresh] = useState(true);
  const [search, setSearch] = useState('');
  const [level, setLevel] = useState<LogLevelFilter>('all');
  // "Clear" asks the server to empty the panel and Mihomo log buffers (and
  // truncate the OpenRC service log file). The cutoff hides lines that were
  // already shown if a poll raced the clear; lines logged afterwards appear.
  const clearedAtRef = useRef(0);
  const [clearing, setClearing] = useState(false);

  const load = useCallback(async (signal?: AbortSignal, silent = false) => {
    if (!silent) setLoading(true);
    try {
      const path = source === 'panel' ? '/system/panel-logs' : '/mihomo/logs';
      const { data } = await client.get<LogEntry[]>(path, signal ? { signal } : undefined);
      const cutoff = clearedAtRef.current;
      const entries = (Array.isArray(data) ? data : []).filter((entry) => {
        if (!cutoff) return true;
        const ts = Date.parse(entry.timestamp);
        return !Number.isFinite(ts) || ts > cutoff;
      });
      setLogs(entries);
    } catch (e: any) {
      if (isCanceledError(e)) return;
      // Polling failures are transient (core reload / proxy restart). Repeating
      // the same toast every 3 seconds buried the UI; only manual refresh and
      // the first load report errors.
      if (!silent) message.error(e.message || t('common.error'));
    } finally {
      if (!silent) setLoading(false);
    }
  }, [source, t]);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    if (!autoRefresh) return;
    return startVisiblePolling((signal) => load(signal, true), 3000);
  }, [autoRefresh, load]);

  const filtered = useMemo(() => filterLogs(logs, search, level), [logs, search, level]);

  const exportCsv = useCallback(() => {
    if (filtered.length === 0) {
      message.warning(t('logs.exportEmpty', 'Nothing to export'));
      return;
    }
    const header = ['timestamp', 'level', 'payload'].join(',');
    const rows = filtered.map((l) =>
      [l.timestamp, l.level, `"${(l.payload || '').replace(/"/g, '""')}"`].join(','),
    );
    const csv = [header, ...rows].join('\n');
    const blob = new Blob([csv], { type: 'text/csv;charset=utf-8;' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `3m-ui-${source}-logs-${dayjs().format('YYYYMMDD-HHmmss')}.csv`;
    document.body.appendChild(a);
    a.click();
    document.body.removeChild(a);
    window.setTimeout(() => URL.revokeObjectURL(url), 1000);
    message.success(
      t('logs.exportSuccess', 'Exported {n} log lines').replace('{n}', String(filtered.length)),
    );
  }, [filtered, source, t]);

  const toolbar = (
    <Space style={{ marginBottom: 16 }} wrap>
      <Input
        allowClear
        prefix={<IconSearch />}
        placeholder={t('logs.search', 'Search')}
        value={search}
        onChange={(e) => setSearch(e.target.value)}
        style={{ width: isMobile ? '100%' : 260 }}
      />
      <Select<LogLevelFilter>
        value={level}
        onChange={(v) => setLevel(v)}
        style={{ width: isMobile ? '100%' : 140 }}
        options={[
          { value: 'all', label: t('logs.all', 'All') },
          { value: 'info', label: t('logs.levelInfo', 'INFO') },
          { value: 'warning', label: t('logs.levelWarning', 'WARN') },
          { value: 'error', label: t('logs.levelError', 'ERROR') },
        ]}
      />
      <Button icon={<IconRefreshList />} onClick={() => void load()}>{t('common.refresh')}</Button>
      <Button
        icon={<IconClear />}
        loading={clearing}
        onClick={() => {
          Modal.confirm({
            title: t('logs.clearConfirmTitle'),
            content: t('logs.clearConfirm'),
            okText: t('common.confirm'),
            cancelText: t('common.cancel'),
            okButtonProps: { danger: true },
            onOk: async () => {
              setClearing(true);
              try {
                const { data } = await client.post<ClearResult>('/system/logs/clear');
                clearedAtRef.current = Date.now();
                setLogs([]);
                setSearch('');
                setLevel('all');
                const files = (data.files || []).filter((f) => f.action === 'cleared').length;
                message.success(
                  t('logs.clearDone')
                    .replace('{panel}', String(data.panel_lines ?? 0))
                    .replace('{core}', String(data.core_lines ?? 0))
                    .replace('{files}', String(files)),
                );
                const failed = (data.files || []).filter((f) => f.error);
                if (failed.length > 0) {
                  message.warning(t('logs.clearFileFailed').replace('{path}', failed.map((f) => f.path).join(', ')));
                }
                void load(undefined, true);
              } catch (e: any) {
                message.error(e.message || t('common.error'));
              } finally {
                setClearing(false);
              }
            },
          });
        }}
      >
        {t('logs.clear')}
      </Button>
      <Button icon={<IconDownload />} onClick={exportCsv}>{t('logs.export', 'Export')}</Button>
      <Button
        type={autoRefresh ? 'primary' : 'default'}
        onClick={() => setAutoRefresh(!autoRefresh)}
      >
        {t('logs.autoRefresh')}: {autoRefresh ? t('common.enabled') : t('common.disabled')}
      </Button>
    </Space>
  );

  const list = (
    <Card size={isMobile ? 'small' : 'medium'}>
      {loading && logs.length === 0 ? (
        <Spin />
      ) : filtered.length === 0 ? (
        <Empty
          description={
            logs.length === 0
              ? t('logs.empty')
              : t('logs.noMatch', 'No matching logs')
          }
        />
      ) : (
        <List
          size="small"
          dataSource={filtered}
          renderItem={(log, i) => (
            <List.Item key={i} style={{ fontFamily: 'monospace', fontSize: 13 }}>
              <span style={{ color: token.colorTextTertiary, marginRight: 8 }}>
                [{dayjs(log.timestamp).format('YYYY-MM-DD HH:mm:ss')}]
              </span>
              <Tag color={levelColor[log.level?.toLowerCase()] || 'default'} style={{ marginRight: 8 }}>
                {log.level?.toUpperCase()}
              </Tag>
              <span>{log.payload}</span>
            </List.Item>
          )}
        />
      )}
    </Card>
  );

  return (
    <div>
      <PageHeader title={t('logs.title')} subtitle={t('logs.subtitle')} />
      {toolbar}
      <Tabs
        activeKey={source}
        onChange={(k) => {
          clearedAtRef.current = 0;
          setSource(k as LogSource);
          setLogs([]);
          setSearch('');
          setLevel('all');
        }}
        items={[
          { key: 'mihomo', label: t('logs.tabCore') || 'Mihomo', children: list },
          { key: 'panel', label: t('logs.tabPanel') || 'Panel', children: list },
        ]}
      />
    </div>
  );
};

export default Logs;
