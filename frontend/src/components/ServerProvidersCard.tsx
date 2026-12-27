import React, { useCallback, useEffect, useState } from 'react';
import { Alert, Button, Card, Form, Input, InputNumber, Modal, Popconfirm, Select, Space, Table, Tag, Typography, message } from 'antd';
import { useI18n } from '../i18n';
import {
  fetchServerGroupRuntime,
  fetchServerRouting,
  saveServerRouting,
  selectServerGroupProxy,
  updateProxyProvider,
  type GroupEntry,
  type ProxyProvider,
  type ServerGroupRuntime,
} from '../api/routing';

interface Props {
  onApply: () => Promise<void>;
  applying?: boolean;
}

export default function ServerProvidersCard({ onApply, applying }: Props) {
  const { t } = useI18n();
  const [sr, setSr] = useState<{ proxyProviders?: ProxyProvider[]; proxyGroups?: GroupEntry[] }>({});
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [open, setOpen] = useState(false);
  const [grpOpen, setGrpOpen] = useState(false);
  const [form] = Form.useForm();
  const [grpForm] = Form.useForm();
  const [runtime, setRuntime] = useState<Record<string, ServerGroupRuntime>>({});
  const [switching, setSwitching] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const data = await fetchServerRouting();
      setSr(data || {});
    } catch (e: any) {
      message.error(e?.response?.data?.error || e?.message || String(e));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { void load(); }, [load]);

  const providers = sr.proxyProviders || [];
  const groups = sr.proxyGroups || [];

  const saveProviders = async (next: ProxyProvider[]) => {
    setSaving(true);
    try {
      await saveServerRouting({ proxyProviders: next });
      message.success(t('serverProv.saved', 'Saved to server-routing (click Apply to push to Mihomo)'));
      await load();
    } catch (e: any) {
      message.error(e?.response?.data?.error || e?.message || String(e));
      throw e;
    } finally {
      setSaving(false);
    }
  };

  return (
    <Card
      title={t('serverProv.title', 'Outbound subscription sources (Mihomo proxy-providers)')}
      style={{ marginTop: 16 }}
      extra={
        <Space wrap>
          <Button loading={applying} onClick={async () => { try { await onApply(); message.success(t('outbounds.applied', 'Configuration applied')); } catch (e: any) { message.error(e?.message || String(e)); } }}>{t('routing.applyNow', 'Apply')}</Button>
          <Button type="primary" onClick={() => { form.resetFields(); form.setFieldsValue({ intervalHours: 24, proxy: 'DIRECT' }); setOpen(true); }}>{t('serverProv.add', 'Add source')}</Button>
        </Space>
      }
    >
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 12 }}
        title={t('serverProv.hint', 'Mihomo downloads and refreshes subscription nodes itself. Save providers and groups, then click Apply before updating or switching nodes. Groups referencing a provider use empty-fallback: REJECT so an empty provider never leaks traffic to DIRECT.')}
      />
      <Table
        size="small"
        rowKey="name"
        loading={loading || saving}
        dataSource={providers}
        pagination={false}
        locale={{ emptyText: t('serverProv.empty', 'No outbound subscription sources yet') }}
        columns={[
          { title: t('common.name', 'Name'), dataIndex: 'name' },
          { title: 'URL', dataIndex: 'url', render: (v: string) => <Typography.Text style={{ fontSize: 12, wordBreak: 'break-all' }}>{v}</Typography.Text> },
          {
            title: t('serverProv.intervalLabel', 'Interval'),
            render: (_, p) => `${Math.round((p.interval || 86400) / 3600)}h`,
          },
          { title: 'Proxy', dataIndex: 'proxy', render: (v?: string) => v || 'DIRECT' },
          {
            title: t('common.actions', 'Actions'),
            render: (_, p) => (
              <Space size={4} wrap>
                <Button
                  size="small"
                  onClick={async () => {
                    try {
                      await updateProxyProvider(p.name);
                      message.success(`${t('serverProv.updated', 'Provider updated via core API')}: ${p.name}`);
                    } catch (e: any) {
                      message.error(e?.response?.data?.error || e?.message || String(e));
                    }
                  }}
                >
                  {t('serverProv.fetchNow', 'Fetch now')}
                </Button>
                <Popconfirm
                  title={t('serverProv.deleteConfirm', 'Remove this provider from saved config?')}
                  onConfirm={async () => {
                    try {
                      await saveProviders(providers.filter((x) => x.name !== p.name));
                    } catch { /* reported in saveProviders */ }
                  }}
                >
                  <Button size="small" danger>{t('common.delete', 'Delete')}</Button>
                </Popconfirm>
              </Space>
            ),
          },
        ]}
      />

      <div style={{ marginTop: 20, marginBottom: 8, display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: 8 }}>
        <Typography.Text strong>{t('serverProv.groupsTitle', 'Server policy groups & runtime node switching')}</Typography.Text>
        <Button size="small" onClick={() => { grpForm.resetFields(); grpForm.setFieldsValue({ use: providers.map((p) => p.name), proxies: ['DIRECT'] }); setGrpOpen(true); }}>{t('serverProv.addGroup', 'New group using sources')}</Button>
      </div>
      <Table
        size="small"
        rowKey="name"
        dataSource={groups}
        pagination={false}
        locale={{ emptyText: '—' }}
        columns={[
          { title: t('common.name', 'Name'), dataIndex: 'name' },
          { title: 'Type', dataIndex: 'type', render: (v: string) => <Tag>{v}</Tag> },
          { title: 'use', render: (_, g) => (g.use && g.use.length ? g.use.map((u) => <Tag key={u}>{u}</Tag>) : '—') },
          {
            title: t('serverProv.switchLabel', 'Current node / switch'),
            render: (_, g) => {
              const rt = runtime[g.name];
              if (!rt || !Array.isArray(rt.all)) {
                return (
                  <Button
                    size="small"
                    onClick={async () => {
                      try {
                        const info = await fetchServerGroupRuntime(g.name);
                        setRuntime((prev) => ({ ...prev, [g.name]: info }));
                      } catch (e: any) {
                        message.error(e?.response?.data?.error || e?.message || String(e));
                      }
                    }}
                  >
                    {t('serverProv.loadRuntime', 'Load core state')}
                  </Button>
                );
              }
              if (g.type !== 'select') {
                return <Typography.Text type="secondary">{t('serverProv.autoGroupNote', 'Auto group (non-select): current')}: {rt.now || '—'}</Typography.Text>;
              }
              return (
                <Select
                  size="small"
                  style={{ minWidth: 220 }}
                  value={rt.now}
                  loading={switching === g.name}
                  options={(rt.all || []).map((n) => ({ value: n, label: n }))}
                  onChange={async (proxy) => {
                    setSwitching(g.name);
                    try {
                      await selectServerGroupProxy(g.name, proxy);
                      message.success(`${g.name} → ${proxy}`);
                      const info = await fetchServerGroupRuntime(g.name);
                      setRuntime((prev) => ({ ...prev, [g.name]: info }));
                    } catch (e: any) {
                      message.error(e?.response?.data?.error || e?.message || String(e));
                    } finally {
                      setSwitching(null);
                    }
                  }}
                />
              );
            },
          },
        ]}
      />

      <Modal
        open={open}
        title={t('serverProv.add', 'Add source')}
        onCancel={() => setOpen(false)}
        confirmLoading={saving}
        onOk={async () => {
          const v = await form.validateFields();
          const next: ProxyProvider = {
            name: v.name.trim(),
            url: v.url.trim(),
            interval: (v.intervalHours || 24) * 3600,
            proxy: (v.proxy || 'DIRECT').trim(),
            ...(v.filter ? { filter: v.filter } : {}),
            ...(v.excludeFilter ? { excludeFilter: v.excludeFilter } : {}),
          };
          try {
            await saveProviders([...providers.filter((p) => p.name !== next.name), next]);
            setOpen(false);
          } catch { /* reported */ }
        }}
      >
        <Form form={form} layout="vertical">
          <Form.Item name="name" label={t('common.name', 'Name')} rules={[{ required: true, pattern: /^[A-Za-z0-9_.-]{1,64}$/, message: 'A-Z a-z 0-9 _ . - (max 64)' }]}>
            <Input placeholder="upstream-sub" />
          </Form.Item>
          <Form.Item name="url" label="URL" rules={[{ required: true, pattern: /^https?:\/\/.+/, message: 'http(s):// required' }]}>
            <Input placeholder="https://provider.example/subscribe?token=..." />
          </Form.Item>
          <Form.Item name="intervalHours" label={t('serverProv.intervalHours', 'Refresh interval (hours)')}>
            <InputNumber min={1} max={720} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="proxy" label={t('serverProv.downloadProxy', 'Download via outbound (default DIRECT)')}>
            <Input />
          </Form.Item>
          <Form.Item name="filter" label="filter (regex)">
            <Input placeholder="HK|JP|SG" />
          </Form.Item>
          <Form.Item name="excludeFilter" label="exclude-filter (regex, default excludes DIRECT names)">
            <Input />
          </Form.Item>
        </Form>
      </Modal>

      <Modal
        open={grpOpen}
        title={t('serverProv.addGroup', 'New group using sources')}
        onCancel={() => setGrpOpen(false)}
        confirmLoading={saving}
        onOk={async () => {
          const v = await grpForm.validateFields();
          const entry: GroupEntry = {
            name: v.name.trim(),
            type: 'select',
            use: v.use || [],
            proxies: v.proxies || [],
            emptyFallback: 'REJECT',
          };
          setSaving(true);
          try {
            await saveServerRouting({ proxyGroups: [...groups.filter((g) => g.name !== entry.name), entry] });
            message.success(t('serverProv.saved', 'Saved to server-routing (click Apply to push to Mihomo)'));
            setGrpOpen(false);
            await load();
          } catch (e: any) {
            message.error(e?.response?.data?.error || e?.message || String(e));
          } finally {
            setSaving(false);
          }
        }}
      >
        <Form form={grpForm} layout="vertical">
          <Form.Item name="name" label={t('common.name', 'Name')} rules={[{ required: true }]}>
            <Input placeholder="egress-sub-select" />
          </Form.Item>
          <Form.Item name="use" label="use (proxy-providers)">
            <Select mode="multiple" options={providers.map((p) => ({ value: p.name, label: p.name }))} />
          </Form.Item>
          <Form.Item name="proxies" label={t('routing.proxies', 'Static members')}>
            <Select mode="tags" options={['DIRECT', 'REJECT'].map((v) => ({ value: v, label: v }))} />
          </Form.Item>
        </Form>
      </Modal>
    </Card>
  );
}
