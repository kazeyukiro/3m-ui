import React, { useCallback, useEffect, useState } from 'react';
import { Card, Table, Tag, Space, Statistic, Row, Col, message, Button, Popconfirm, Select } from 'antd';
import { IconRefreshList } from '../icons';
import { fetchTrafficStatus, fetchTrafficUsers, fetchConnections, clearTrafficHistory, UserTraffic, ConnectionView, TrafficStatus } from '../api/traffic';
import { useI18n } from '../i18n';
import PageHeader from '../components/PageHeader';
import TrafficHistoryChart from '../components/TrafficHistoryChart';
import useIsMobile from '../hooks/useIsMobile';
import { formatBytes } from '../utils/format';
import { startVisiblePolling } from '../utils/visiblePolling';

const TrafficPage: React.FC = () => {
  const { t } = useI18n();
  const isMobile = useIsMobile();
  const [status, setStatus] = useState<TrafficStatus | null>(null);
  const [users, setUsers] = useState<UserTraffic[]>([]);
  const [connections, setConnections] = useState<ConnectionView[]>([]);
  const [loading, setLoading] = useState(false);
  const [historyUserID, setHistoryUserID] = useState<number | undefined>();
  const [historyRefreshKey, setHistoryRefreshKey] = useState(0);

  const load = useCallback(async (silent = false) => {
    if (!silent) setLoading(true);
    try {
      const [s, u, c] = await Promise.all([fetchTrafficStatus(), fetchTrafficUsers(), fetchConnections()]);
      setStatus(s);
      setUsers(u || []);
      setConnections(c || []);
    } catch (e: any) {
      // A failing 8s poll used to raise the same toast forever. Keep the last
      // snapshot on screen and only report failures for explicit refreshes.
      if (!silent) message.error(e.message || t('common.error'));
    } finally {
      if (!silent) setLoading(false);
    }
  }, [t]);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(
    () => startVisiblePolling(() => load(true), 8000),
    [load],
  );

  useEffect(() => {
    if (historyUserID && users.some((u) => u.user_id === historyUserID)) return;
    if (users.length) {
      const top = [...users].sort((a, b) => (Number(b.traffic_used) || 0) - (Number(a.traffic_used) || 0))[0];
      setHistoryUserID(top.user_id ?? users[0].user_id);
    }
  }, [users, historyUserID]);

  const userColumns = [
    { title: t('users.username'), dataIndex: 'username', key: 'username' },
    {
      title: t('traffic.upload'),
      dataIndex: 'upload_bytes',
      key: 'up',
      render: (v: number) => formatBytes(v),
    },
    {
      title: t('traffic.download'),
      dataIndex: 'download_bytes',
      key: 'down',
      render: (v: number) => formatBytes(v),
    },
    {
      title: t('traffic.uploadRate'),
      key: 'upRate',
      width: 110,
      render: (_: any, r: UserTraffic) => `${formatBytes(r.upload_rate || 0)}/s`,
    },
    {
      title: t('traffic.downloadRate'),
      key: 'downRate',
      width: 110,
      render: (_: any, r: UserTraffic) => `${formatBytes(r.download_rate || 0)}/s`,
    },
    {
      title: t('users.traffic'),
      key: 'quota',
      render: (_: any, r: UserTraffic) =>
        r.traffic_limit > 0
          ? `${formatBytes(r.traffic_used)} / ${formatBytes(r.traffic_limit)}`
          : `${formatBytes(r.traffic_used)} / ∞`,
    },
    {
      title: t('common.status'),
      key: 'st',
      render: (_: any, r: UserTraffic) => (
        <Space>
          {r.online ? <Tag color="success">{t('users.online')}</Tag> : <Tag>{t('users.offline')}</Tag>}
          {r.blocked && <Tag color="error">{t('users.blocked')}</Tag>}
        </Space>
      ),
    },
    {
      title: t('common.actions'),
      key: 'actions',
      width: 120,
      render: (_: any, r: UserTraffic) => (
        <Popconfirm
          title={t('traffic.historyClearConfirm')}
          okText={t('common.confirm')}
          cancelText={t('common.cancel')}
          onConfirm={async () => {
            try {
              await clearTrafficHistory(r.user_id);
              message.success(t('traffic.historyCleared'));
              setHistoryRefreshKey((k) => k + 1);
              await load(true);
            } catch (e: any) {
              message.error(e.message || t('common.error'));
            }
          }}
        >
          <Button size="small" type="text" danger>
            {t('traffic.historyClear')}
          </Button>
        </Popconfirm>
      ),
    },
  ];

  const connColumns = [
    {
      title: t('users.username'),
      key: 'user',
      render: (_: any, r: ConnectionView) => r.username || '-',
    },
    {
      title: t('traffic.listener'),
      key: 'listener',
      render: (_: any, r: ConnectionView) => r.listener_name || r.listener_id || '-',
    },
    { title: t('traffic.network'), dataIndex: 'network', key: 'network' },
    {
      title: t('traffic.upload'),
      dataIndex: 'upload',
      key: 'up',
      render: (v: number) => formatBytes(v),
    },
    {
      title: t('traffic.download'),
      dataIndex: 'download',
      key: 'down',
      render: (v: number) => formatBytes(v),
    },
    { title: t('traffic.rule'), dataIndex: 'rule', key: 'rule', ellipsis: true },
  ];

  return (
    <div>
      <Space style={{ width: '100%', justifyContent: 'space-between', marginBottom: 16 }}>
        <PageHeader title={t('traffic.title')} subtitle={t('traffic.subtitle')} />
        <Button icon={<IconRefreshList />} onClick={() => void load()} loading={loading}>
          {t('common.refresh')}
        </Button>
      </Space>
      <Row gutter={[16, 16]} style={{ marginBottom: 16 }}>
        <Col xs={12} md={6}>
          <Card size={isMobile ? "small" : "medium"}>
            <Statistic title={t('traffic.uploadRate')} value={formatBytes(status?.upload_rate || 0) + '/s'} />
          </Card>
        </Col>
        <Col xs={12} md={6}>
          <Card size={isMobile ? "small" : "medium"}>
            <Statistic title={t('traffic.downloadRate')} value={formatBytes(status?.download_rate || 0) + '/s'} />
          </Card>
        </Col>
        <Col xs={12} md={6}>
          <Card size={isMobile ? "small" : "medium"}>
            <Statistic title={t('traffic.connections')} value={status?.connections || connections.length} />
          </Card>
        </Col>
        <Col xs={12} md={6}>
          <Card size={isMobile ? "small" : "medium"}>
            <Statistic title={t('traffic.onlineUsers')} value={users.filter((u) => u.online).length} />
          </Card>
        </Col>
      </Row>
      <Card
        size={isMobile ? "small" : "medium"}
        title={t('traffic.historyTitle')}
        style={{ marginBottom: 16 }}
        extra={
          <Select
            size="small"
            style={{ minWidth: 150, maxWidth: 220 }}
            value={historyUserID}
            onChange={setHistoryUserID}
            placeholder={t('users.username')}
            showSearch
            optionFilterProp="label"
            options={users.map((u) => ({ value: u.user_id, label: u.username }))}
          />
        }
      >
        <TrafficHistoryChart
          userId={historyUserID ?? null}
          height={isMobile ? 140 : 200}
          refreshKey={historyRefreshKey}
        />
      </Card>
      <Card size={isMobile ? "small" : "medium"} title={t('traffic.byUser')} style={{ marginBottom: 16 }}>
        <Table rowKey="user_id" loading={loading} dataSource={users} columns={userColumns} scroll={{ x: 980 }} size={isMobile ? "small" : "middle"} />
      </Card>
      <Card size={isMobile ? "small" : "medium"} title={t('traffic.connections')}>
        <Table
          rowKey={(r) => r.id || `${r.username || ""}-${r.start || ""}-${r.listener_id ?? ""}-${r.rule || ""}`}
          loading={loading}
          dataSource={connections}
          columns={connColumns}
          scroll={{ x: 800 }}
          size={isMobile ? "small" : "middle"}
          pagination={{ pageSize: 20 }}
        />
      </Card>
    </div>
  );
};

export default TrafficPage;
