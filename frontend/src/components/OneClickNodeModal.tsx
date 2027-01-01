import React, { useEffect, useState } from 'react';
import { Alert, Button, Card, Collapse, Input, Modal, Radio, Select, Space, Spin, Tag, Typography, message } from 'antd';
import { Link } from 'react-router-dom';
import QRCode from './QRCode';
import ShadowrocketImport from './ShadowrocketImport';
import { IconCopyAlt, IconRocket } from '../icons';
import { useI18n } from '../i18n';
import useIsMobile from '../hooks/useIsMobile';
import { copyText } from '../utils/clipboard';
import { withTarget } from '../utils/subscription';
import { exportNodeURI, Listener, OneClickNodeResult, oneClickCreateNode } from '../api/nodes';

interface Props {
  open: boolean;
  onClose: () => void;
  /** Fired after creation so the page can refresh its list. */
  onCreated: (listener: Listener) => void;
}

/**
 * Beginner-oriented "one-click" flow: pick a protocol, optionally name the
 * node, and the backend creates the inbound, a dedicated account bound to it,
 * and the import links. Everything technical (port, password, keys, TLS) is
 * generated server-side.
 */
export default function OneClickNodeModal({ open, onClose, onCreated }: Props) {
  const { t } = useI18n();
  const mobile = useIsMobile();
  const [protocol, setProtocol] = useState('vless');
  const [name, setName] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');
  const [result, setResult] = useState<OneClickNodeResult | null>(null);
  const [format, setFormat] = useState('mihomo');
  const [uris, setUris] = useState<string[]>([]);
  const [uriLoading, setUriLoading] = useState(false);

  const presets = [
    { protocol: 'vless', label: t('listeners.oneClickVless'), desc: t('listeners.oneClickVlessDesc'), recommended: true },
    { protocol: 'hysteria2', label: t('listeners.oneClickHy2'), desc: t('listeners.oneClickHy2Desc') },
    { protocol: 'anytls', label: t('listeners.oneClickAnyTls'), desc: t('listeners.oneClickAnyTlsDesc') },
    { protocol: 'shadowquic', label: t('listeners.oneClickShadowQuic'), desc: t('listeners.oneClickShadowQuicDesc') },
  ];

  const resetForm = () => {
    setProtocol('vless');
    setName('');
    setResult(null);
    setError('');
    setUris([]);
    setUriLoading(false);
    setFormat('mihomo');
  };

  // Reset when the dialog opens rather than when its open animation ends:
  // afterOpenChange can fire after a fast create response and wipe the result.
  useEffect(() => {
    if (open) resetForm();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  const submit = async () => {
    if (submitting) return;
    setSubmitting(true);
    setError('');
    try {
      const res = await oneClickCreateNode({ protocol, name: name.trim() || undefined });
      setResult(res);
      onCreated(res.listener);
      message.success(t('listeners.oneClickCreated'));
      setUriLoading(true);
      try {
        const data = await exportNodeURI(res.listener.id);
        setUris((data.uris?.length ? data.uris : data.uri ? [data.uri] : []).filter(Boolean));
      } catch {
        setUris([]);
      } finally {
        setUriLoading(false);
      }
    } catch (e: any) {
      setError(e?.response?.data?.error || e?.message || t('common.error'));
    } finally {
      setSubmitting(false);
    }
  };

  const copy = async (value: string) => {
    if (await copyText(value)) message.success(t('common.copied'));
    else message.error(t('common.copyFailed'));
  };

  const allClients = [
    { value: 'mihomo', label: 'Mihomo / Clash Meta' },
    { value: 'clash', label: 'Clash' },
    { value: 'singbox', label: 'sing-box' },
    { value: 'v2ray', label: 'v2rayN / v2rayNG' },
    { value: 'shadowrocket', label: 'Shadowrocket' },
    { value: 'loon', label: 'Loon' },
    { value: 'surge', label: 'Surge' },
    { value: 'quanx', label: 'Quantumult X' },
  ];
  // Only offer clients that can actually render the chosen protocol, so a
  // beginner never copies a subscription that turns out to be empty.
  const supportedClients: Record<string, string[]> = {
    vless: allClients.map((item) => item.value),
    hysteria2: ['mihomo', 'clash', 'singbox', 'v2ray', 'shadowrocket', 'loon', 'surge'],
    anytls: allClients.map((item) => item.value),
    shadowquic: ['mihomo', 'clash', 'shadowrocket'],
  };
  const clientOptions = allClients.filter((item) => (supportedClients[protocol] || []).includes(item.value));
  const activeFormat = clientOptions.some((item) => item.value === format) ? format : (clientOptions[0]?.value || 'mihomo');
  const subscription = result?.subscription || '';
  const url = result?.links[activeFormat] || (
    activeFormat === 'shadowrocket' ? withTarget(subscription, activeFormat) : subscription
  );

  const footer = result
    ? [
        <Button key="again" onClick={resetForm}>{t('listeners.oneClickAnother')}</Button>,
        <Link key="share" to={`/share?user=${result.user.id}`} onClick={onClose}>
          <Button type="text">{t('nav.share')}</Button>
        </Link>,
        <Button key="done" type="primary" onClick={onClose}>{t('listeners.oneClickFinish')}</Button>,
      ]
    : [
        <Button key="cancel" onClick={onClose} disabled={submitting}>{t('common.cancel')}</Button>,
        <Button key="create" type="primary" icon={<IconRocket />} loading={submitting} onClick={() => void submit()}>
          {submitting ? t('listeners.oneClickCreating') : t('listeners.oneClickCreate')}
        </Button>,
      ];

  return (
    <Modal
      open={open}
      title={<Space><IconRocket />{t('listeners.oneClick')}</Space>}
      onCancel={submitting ? undefined : onClose}
      footer={footer}
      width={mobile ? '100%' : 620}
      style={mobile ? { top: 12 } : undefined}
      className={mobile ? 'mobile-full-modal' : undefined}
      styles={{ body: { maxHeight: '68vh', overflowY: 'auto' } }}
      destroyOnHidden
      closable={!submitting}
      mask={{ closable: !submitting }}
      keyboard={!submitting}
    >
      {result ? (
        <div>
          <Alert
            type="success"
            showIcon
            title={t('listeners.oneClickDoneTitle')}
            description={t('listeners.oneClickDoneDesc').replace('{{username}}', result.username)}
            style={{ marginBottom: 16 }}
          />
          {result.warnings?.includes('public_host_private') && (
            <Alert type="warning" showIcon title={t('listeners.oneClickWarningPrivate')} style={{ marginBottom: 16 }} />
          )}
          <Typography.Paragraph strong style={{ marginBottom: 4 }}>{t('listeners.oneClickClient')}</Typography.Paragraph>
          <Select
            value={activeFormat}
            onChange={setFormat}
            options={clientOptions}
            style={{ width: '100%', marginBottom: 12 }}
            size={mobile ? 'large' : 'middle'}
          />
          <Typography.Paragraph strong style={{ marginBottom: 4 }}>{t('listeners.oneClickSubscription')}</Typography.Paragraph>
          <Input
            value={url}
            readOnly
            size={mobile ? 'large' : 'middle'}
            addonAfter={<Button type="text" size="small" icon={<IconCopyAlt />} onClick={() => void copy(url)} />}
          />
          <div style={{ textAlign: 'center', margin: '16px 0' }}>
            <QRCode value={url} size={mobile ? 132 : 156} />
            {activeFormat === 'shadowrocket' && <ShadowrocketImport url={url} />}
          </div>
          <Collapse
            items={[{
              key: 'single',
              label: t('listeners.oneClickSingle'),
              children: uriLoading ? <Spin size="small" /> : uris.length ? (
                <Space orientation="vertical" style={{ width: '100%' }}>
                  {uris.map((uri, index) => (
                    <Input
                      key={`${index}-${uri.slice(0, 24)}`}
                      value={uri}
                      readOnly
                      addonAfter={<Button type="text" size="small" icon={<IconCopyAlt />} onClick={() => void copy(uri)} />}
                    />
                  ))}
                </Space>
              ) : (
                <Typography.Text type="secondary">{t('listeners.oneClickSingleHint')}</Typography.Text>
              ),
            }]}
          />
        </div>
      ) : (
        <div>
          <Typography.Paragraph type="secondary" style={{ marginBottom: 16 }}>
            {t('listeners.oneClickIntro')}
          </Typography.Paragraph>
          {error && <Alert type="error" showIcon title={error} style={{ marginBottom: 16 }} />}
          <Typography.Paragraph strong style={{ marginBottom: 8 }}>{t('listeners.oneClickType')}</Typography.Paragraph>
          <Radio.Group value={protocol} onChange={(e) => setProtocol(e.target.value)} style={{ width: '100%', marginBottom: 16 }}>
            <Space orientation="vertical" style={{ width: '100%' }}>
              {presets.map((preset) => (
                <Card
                  key={preset.protocol}
                  size="small"
                  hoverable
                  onClick={() => setProtocol(preset.protocol)}
                  style={{
                    width: '100%',
                    borderColor: protocol === preset.protocol ? 'var(--ant-color-primary, #1677ff)' : undefined,
                    background: protocol === preset.protocol ? 'var(--ant-color-primary-bg, #e6f4ff)' : undefined,
                  }}
                >
                  <Space align="start">
                    <Radio value={preset.protocol} />
                    <div>
                      <Space size={6}>
                        <Typography.Text strong>{preset.label}</Typography.Text>
                        {preset.recommended && <Tag color="blue">{t('listeners.oneClickRecommended')}</Tag>}
                      </Space>
                      <div><Typography.Text type="secondary" style={{ fontSize: 12 }}>{preset.desc}</Typography.Text></div>
                    </div>
                  </Space>
                </Card>
              ))}
            </Space>
          </Radio.Group>
          <Typography.Paragraph strong style={{ marginBottom: 4 }}>{t('listeners.oneClickName')}</Typography.Paragraph>
          <Input
            value={name}
            maxLength={64}
            onChange={(e) => setName(e.target.value)}
            placeholder={t('listeners.oneClickNamePlaceholder')}
            size={mobile ? 'large' : 'middle'}
            onPressEnter={() => void submit()}
          />
        </div>
      )}
    </Modal>
  );
}
