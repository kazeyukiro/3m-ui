import React, { useEffect, useState } from 'react';
import { Alert, Button, Card, Input, Select, Space, Table, Tag, Typography, message } from 'antd';
import { useI18n } from '../i18n';
import {
  fetchVPNGateServers,
  importVPNGateServers,
  type VPNGateCountry,
  type VPNGateServer,
} from '../api/vpngate';

interface Props {
  onImported?: () => Promise<void> | void;
}

export default function VPNGateCard({ onImported }: Props) {
  const { t } = useI18n();
  const [servers, setServers] = useState<VPNGateServer[]>([]);
  const [countries, setCountries] = useState<VPNGateCountry[]>([]);
  const [country, setCountry] = useState<string>('');
  const [isp, setIsp] = useState<string>('');
  const [keyword, setKeyword] = useState<string>('');
  const [loading, setLoading] = useState(false);
  const [ispError, setIspError] = useState<string>('');
  const [fetchedAt, setFetchedAt] = useState<string>('');
  const [selected, setSelected] = useState<string[]>([]);
  const [importing, setImporting] = useState(false);
  const [lastImport, setLastImport] = useState<{ created: string[]; failed?: { ip: string; error: string }[] } | null>(null);

  const load = async (refresh = false, overrideCountry?: string, overrideISP?: string) => {
    setLoading(true);
    try {
      const res = await fetchVPNGateServers({
        country: (overrideCountry ?? country) || undefined,
        isp: (overrideISP ?? isp) || undefined,
        keyword: keyword.trim() || undefined,
        refresh,
      });
      setServers(res.servers || []);
      if (res.countries && res.countries.length) setCountries(res.countries);
      setIspError(res.isp_lookup_error || '');
      setFetchedAt(res.fetched_at || '');
      setSelected([]);
    } catch (e: any) {
      message.error(e?.response?.data?.error || e?.message || String(e));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    // Load country list + top JP by default on mount.
    void load(false, 'JP', '');
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const runImport = async (ips: string[]) => {
    if (!ips.length) return;
    setImporting(true);
    try {
      const res = await importVPNGateServers({ ips });
      setLastImport({ created: res.created || [], failed: res.failed });
      message.success(`${t('vpnGate.imported', 'Imported VPNGate outbounds')}: ${res.created.length}`);
      await onImported?.();
    } catch (e: any) {
      const data = e?.response?.data;
      if (data?.result?.failed) setLastImport(data.result);
      message.error(data?.error || e?.message || String(e));
    } finally {
      setImporting(false);
    }
  };

  return (
    <Card
      title="VPNGate"
      style={{ marginTop: 16 }}
      extra={
        <Space wrap>
          <Button loading={loading} onClick={() => void load(true)}>{t('vpnGate.refreshList', 'Refresh CSV list')}</Button>
          <Button type="primary" loading={importing} disabled={selected.length === 0} onClick={() => void runImport(selected)}>
            {t('vpnGate.importSelected', 'Import selected')} ({selected.length})
          </Button>
        </Space>
      }
    >
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 12 }}
        title={t('vpnGate.lightweightHint', 'Lightweight mode: VPNGate OpenVPN configs are converted directly into native Mihomo openvpn outbounds. No SoftEther/OpenVPN daemon, TUN interface or system routing is installed. Volunteer nodes vary in uptime; import a few and run connection checks after Apply.')}
      />
      {ispError && (
        <Alert type="warning" showIcon style={{ marginBottom: 12 }} title={`ISP lookup: ${ispError}`} />
      )}
      <Space wrap style={{ marginBottom: 12 }}>
        <Select
          allowClear
          style={{ width: 240 }}
          placeholder={t('vpnGate.countryPlaceholder', 'Country (e.g. JP / KR / US)')}
          value={country || undefined}
          options={countries.map((c) => ({ value: c.code, label: `${c.code} · ${c.name} (${c.count})` }))}
          onChange={(v) => setCountry(v || '')}
          showSearch
        />
        <Input
          style={{ width: 220 }}
          placeholder={t('vpnGate.ispPlaceholder', 'ISP (SoftBank / NTT / KDDI...)')}
          value={isp}
          onChange={(e) => setIsp(e.target.value)}
        />
        <Input
          style={{ width: 200 }}
          placeholder={t('vpnGate.keywordPlaceholder', 'Keyword (IP / host / operator)')}
          value={keyword}
          onChange={(e) => setKeyword(e.target.value)}
        />
        <Button type="primary" loading={loading} onClick={() => void load(false)}>{t('common.search', 'Search')}</Button>
        {fetchedAt && <Typography.Text type="secondary" style={{ fontSize: 12 }}>{new Date(fetchedAt).toLocaleString()}</Typography.Text>}
      </Space>

      <Table
        size="small"
        rowKey="ip"
        loading={loading}
        dataSource={servers}
        scroll={{ x: 820 }}
        pagination={{ pageSize: 20, showSizeChanger: true }}
        rowSelection={{ selectedRowKeys: selected, onChange: (keys) => setSelected(keys.map(String)) }}
        columns={[
          { title: 'IP', dataIndex: 'ip', render: (v: string) => <Typography.Text code>{v}</Typography.Text> },
          { title: t('vpnGate.colCountry', 'Country'), dataIndex: 'country_short', render: (v: string, r) => <Space size={4}><Tag>{v}</Tag><Typography.Text type="secondary" style={{ fontSize: 12 }}>{r.country_long}</Typography.Text></Space> },
          { title: 'ISP / AS', render: (_, r) => r.isp ? <div><div>{r.isp}</div><Typography.Text type="secondary" style={{ fontSize: 11 }}>{r.as}</Typography.Text></div> : '—' },
          { title: 'Ping', dataIndex: 'ping', render: (v: number) => `${v} ms` },
          { title: t('vpnGate.colSpeed', 'Speed'), dataIndex: 'speed', render: (v: number) => `${Math.round((v * 8) / 1e6)} Mbps` },
          { title: 'Operator', dataIndex: 'operator', ellipsis: true },
          {
            title: t('common.actions', 'Actions'),
            render: (_, r) => <Button size="small" loading={importing} onClick={() => void runImport([r.ip])}>{t('vpnGate.importOne', 'Import')}</Button>,
          },
        ]}
      />

      {lastImport && (
        <Alert
          style={{ marginTop: 12 }}
          type={lastImport.failed?.length ? 'warning' : 'success'}
          showIcon
          title={`${t('vpnGate.imported', 'Imported VPNGate outbounds')}: ${lastImport.created.join(', ') || '—'}`}
          description={
            <div>
              {lastImport.failed?.length ? (
                <ul style={{ paddingLeft: 18, marginTop: 4 }}>
                  {lastImport.failed.map((f) => <li key={f.ip}>{f.ip}: {f.error}</li>)}
                </ul>
              ) : null}
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>{t('outbounds.applyHint', 'Saved. Click Apply to push to the core.')}</Typography.Text>
            </div>
          }
        />
      )}
    </Card>
  );
}
