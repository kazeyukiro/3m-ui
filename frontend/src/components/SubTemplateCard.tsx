import React, { useCallback, useEffect, useState } from 'react';
import { Alert, Button, Card, Form, Input, InputNumber, Modal, Popconfirm, Select, Space, Table, Tag, Typography, message } from 'antd';
import { useI18n } from '../i18n';
import {
  createSubTemplate,
  deleteSubTemplate,
  fetchSubTemplateURL,
  fetchSubTemplates,
  refreshLinkedSubTemplate,
  setActiveSubTemplate,
  updateSubTemplate,
  type SubTemplateItem,
} from '../api/subTemplates';

const SAMPLE_YAML = `mixed-port: 7890
mode: rule
ipv6: true
dns:
  enable: true
  enhanced-mode: fake-ip
  nameserver: [223.5.5.5, 119.29.29.29]
proxy-groups:
  - name: PROXY
    type: select
    include-all-proxies: true
    proxies: [AUTO, DIRECT]
  - name: AUTO
    type: url-test
    include-all-proxies: true
    url: http://www.gstatic.com/generate_204
    interval: 300
rules:
  - GEOSITE,private,DIRECT
  - GEOIP,private,DIRECT,no-resolve
  - GEOSITE,cn,DIRECT
  - GEOIP,CN,DIRECT,no-resolve
  - MATCH,PROXY
`;

export default function SubTemplateCard() {
  const { t } = useI18n();
  const [items, setItems] = useState<SubTemplateItem[]>([]);
  const [activeId, setActiveId] = useState('');
  const [loading, setLoading] = useState(false);
  const [open, setOpen] = useState(false);
  const [editing, setEditing] = useState<SubTemplateItem | null>(null);
  const [saving, setSaving] = useState(false);
  const [linkModal, setLinkModal] = useState(false);
  const [linkUrl, setLinkUrl] = useState('');
  const [linkBusy, setLinkBusy] = useState(false);
  const [name, setName] = useState('');
  const [sourceUrl, setSourceUrl] = useState('');
  const [autoHours, setAutoHours] = useState(0);
  const [content, setContent] = useState(SAMPLE_YAML);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await fetchSubTemplates();
      setItems(res.templates || []);
      setActiveId(res.active_id || '');
    } catch (e: any) {
      message.error(e?.response?.data?.error || e?.message || String(e));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { void load(); }, [load]);

  const reportWarnings = (warnings?: string[]) => {
    if (warnings && warnings.length > 0) {
      Modal.warning({
        title: t('subTpl.sanitizeNotes', 'Template cleanup notes'),
        content: <ul style={{ paddingLeft: 18 }}>{warnings.map((w, i) => <li key={i}>{w}</li>)}</ul>,
      });
    }
  };

  const openEditor = (item?: SubTemplateItem) => {
    setEditing(item || null);
    setName(item ? item.name : '');
    setSourceUrl(item?.source_url || '');
    setAutoHours(item?.auto_hours || 0);
    setContent(item ? item.content : SAMPLE_YAML);
    setOpen(true);
  };

  const cloneBuiltin = (item: SubTemplateItem) => {
    setEditing(null);
    setName(`${item.name} - copy`);
    setSourceUrl('');
    setAutoHours(0);
    setContent(item.content);
    setOpen(true);
  };

  const submit = async () => {
    if (!name.trim()) {
      message.error(t('subTpl.nameRequired', 'Template name is required'));
      return;
    }
    setSaving(true);
    try {
      const payload = { name: name.trim(), content, source_url: sourceUrl.trim(), auto_hours: autoHours };
      const res = editing
        ? await updateSubTemplate(editing.id, payload)
        : await createSubTemplate(payload);
      message.success(t('subTpl.saved', 'Template saved'));
      setOpen(false);
      reportWarnings(res.warnings);
      await load();
    } catch (e: any) {
      message.error(e?.response?.data?.error || e?.message || String(e));
    } finally {
      setSaving(false);
    }
  };

  const importLinkPreview = async () => {
    if (!linkUrl.trim()) return;
    setLinkBusy(true);
    try {
      const res = await fetchSubTemplateURL(linkUrl.trim());
      setEditing(null);
      setName('');
      setSourceUrl(linkUrl.trim());
      setAutoHours(24);
      setContent(res.content);
      setLinkModal(false);
      setLinkUrl('');
      setOpen(true);
      reportWarnings(res.warnings);
    } catch (e: any) {
      message.error(e?.response?.data?.error || e?.message || String(e));
    } finally {
      setLinkBusy(false);
    }
  };

  return (
    <Card
      title={t('subTpl.title', 'Mihomo subscription profile templates')}
      style={{ marginBottom: 16 }}
      extra={
        <Space wrap>
          <Button size="small" onClick={() => setLinkModal(true)}>{t('subTpl.importFromUrl', 'Import from URL')}</Button>
          <Button size="small" type="primary" onClick={() => openEditor()}>{t('subTpl.create', 'New template')}</Button>
        </Space>
      }
    >
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 12 }}
        title={t('subTpl.scopeHint', 'Applies to Mihomo / Clash YAML subscriptions. Built-in groups marked with include-all-proxies are filled with the subscriber nodes. Other client formats keep native rendering. Add ?template=<id> to a subscription URL to preview a specific template.')}
      />
      <Space wrap style={{ marginBottom: 12 }}>
        <Typography.Text strong>{t('subTpl.activeLabel', 'Active template')}:</Typography.Text>
        <Select
          style={{ minWidth: 280 }}
          value={activeId}
          onChange={async (v) => {
            try {
              await setActiveSubTemplate(v);
              setActiveId(v);
              message.success(t('subTpl.activeSaved', 'Active template updated (takes effect on next subscription pull)'));
            } catch (e: any) {
              message.error(e?.response?.data?.error || e?.message || String(e));
            }
          }}
          options={[
            { value: '', label: t('subTpl.defaultOption', 'Disabled (default panel groups and rules)') },
            ...items.map((it) => ({ value: it.id, label: it.name })),
          ]}
        />
      </Space>
      <Table
        size="small"
        rowKey="id"
        loading={loading}
        dataSource={items}
        pagination={false}
        scroll={{ x: 680 }}
        columns={[
          {
            title: t('common.name', 'Name'),
            render: (_, it) => (
              <Space size={6} wrap>
                <Typography.Text strong>{it.name}</Typography.Text>
                {it.builtin && <Tag>{t('subTpl.builtinTag', 'Built-in')}</Tag>}
              </Space>
            ),
          },
          {
            title: t('subTpl.sourceLabel', 'Source / schedule'),
            render: (_, it) => it.source_url ? (
              <div>
                <Typography.Text type="secondary" style={{ fontSize: 12, wordBreak: 'break-all' }}>{it.source_url}</Typography.Text>
                <div>
                  <Tag>{it.auto_hours ? `${it.auto_hours}h auto` : 'manual'}</Tag>
                  {it.last_error && <Tag color="red">{it.last_error}</Tag>}
                </div>
              </div>
            ) : <Typography.Text type="secondary">—</Typography.Text>,
          },
          {
            title: t('common.actions', 'Actions'),
            render: (_, it) => (
              <Space wrap size={4}>
                {it.builtin ? (
                  <Button size="small" onClick={() => cloneBuiltin(it)}>{t('subTpl.cloneEdit', 'Copy as custom')}</Button>
                ) : (
                  <>
                    <Button size="small" onClick={() => openEditor(it)}>{t('common.edit', 'Edit')}</Button>
                    {it.source_url && (
                      <Button
                        size="small"
                        onClick={async () => {
                          try {
                            const r = await refreshLinkedSubTemplate(it.id);
                            message.success(`${t('subTpl.refreshed', 'Template refreshed from URL')} · ${t('subTpl.nodeGroups', 'node groups')}: ${r.stats.node_groups}`);
                            reportWarnings(r.warnings);
                            await load();
                          } catch (e: any) {
                            message.error(e?.response?.data?.error || e?.message || String(e));
                            await load();
                          }
                        }}
                      >
                        {t('subTpl.fetchNow', 'Update from link')}
                      </Button>
                    )}
                    <Popconfirm
                      title={t('subTpl.deleteConfirm', 'Delete this template?')}
                      onConfirm={async () => {
                        try {
                          await deleteSubTemplate(it.id);
                          await load();
                        } catch (e: any) {
                          message.error(e?.response?.data?.error || e?.message || String(e));
                        }
                      }}
                    >
                      <Button size="small" danger>{t('common.delete', 'Delete')}</Button>
                    </Popconfirm>
                  </>
                )}
              </Space>
            ),
          },
        ]}
      />

      <Modal
        open={linkModal}
        title={t('subTpl.importFromUrl', 'Import from URL')}
        onCancel={() => setLinkModal(false)}
        onOk={importLinkPreview}
        confirmLoading={linkBusy}
      >
        <Typography.Paragraph type="secondary">
          {t('subTpl.linkHint', 'Downloads a Mihomo profile YAML. Embedded proxies and proxy-providers are removed; groups referencing nodes are converted to include-all-proxies.')}
        </Typography.Paragraph>
        <Input placeholder="https://example.com/profile.yaml" value={linkUrl} onChange={(e) => setLinkUrl(e.target.value)} />
      </Modal>

      <Modal
        open={open}
        title={editing ? t('subTpl.editTitle', 'Edit custom template') : t('subTpl.createTitle', 'Create custom template')}
        width={860}
        onCancel={() => setOpen(false)}
        onOk={submit}
        confirmLoading={saving}
      >
        <Form layout="vertical">
          <Form.Item label={t('common.name', 'Name')} required>
            <Input value={name} onChange={(e) => setName(e.target.value)} maxLength={128} />
          </Form.Item>
          <Space size="large" style={{ display: 'flex', flexWrap: 'wrap' }} align="start">
            <Form.Item label={t('subTpl.sourceLabel', 'Source download URL (optional)')} style={{ flex: 1, minWidth: 280 }}>
              <Input value={sourceUrl} onChange={(e) => setSourceUrl(e.target.value)} placeholder="https://example.com/profile.yaml" />
            </Form.Item>
            <Form.Item label={t('subTpl.autoHoursLabel', 'Auto refresh hours (0 = manual only)')}>
              <InputNumber min={0} max={720} value={autoHours} onChange={(v) => setAutoHours(v || 0)} />
            </Form.Item>
          </Space>
          <Form.Item label={t('subTpl.yamlLabel', 'Mihomo YAML profile skeleton')}>
            <Input.TextArea rows={16} value={content} onChange={(e) => setContent(e.target.value)} style={{ fontFamily: 'monospace', fontSize: 12 }} />
          </Form.Item>
        </Form>
      </Modal>
    </Card>
  );
}
