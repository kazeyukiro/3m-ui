import React, { useCallback, useEffect, useState } from 'react';
import { Alert, Button, Input, Modal, Space, Tag, Typography, message } from 'antd';
import { CopyOutlined } from '@ant-design/icons';
import { useI18n } from '../i18n';
import { copyText } from '../utils/clipboard';
import {
  fetchRecoveryStatus,
  generateRecoveryCodes,
  revokeRecoveryCodes,
} from '../api/auth';

interface Props {
  enabled: boolean;
}

export default function TOTPRecovery({ enabled }: Props) {
  const { t } = useI18n();
  const [remaining, setRemaining] = useState<number | null>(null);
  const [loading, setLoading] = useState(false);
  const [generateOpen, setGenerateOpen] = useState(false);
  const [revokeOpen, setRevokeOpen] = useState(false);
  const [password, setPassword] = useState('');
  const [totpCode, setTotpCode] = useState('');
  const [codes, setCodes] = useState<string[]>([]);

  const refresh = useCallback(() => {
    if (!enabled) {
      setRemaining(null);
      return;
    }
    fetchRecoveryStatus()
      .then((r) => setRemaining(r.remaining))
      .catch(() => setRemaining(null));
  }, [enabled]);

  useEffect(() => {
    refresh();
  }, [refresh]);

  const copyAll = async () => {
    try {
      await copyText(codes.join('\n'));
      message.success(t('common.success'));
    } catch {
      message.error(t('common.error'));
    }
  };

  const onGenerate = async () => {
    if (!password || !totpCode) {
      message.warning(t('settings.totpNeedBoth', 'Password and code are required'));
      return;
    }
    setLoading(true);
    try {
      const r = await generateRecoveryCodes(password, totpCode);
      setCodes(r.codes || []);
      setRemaining(r.remaining);
      setGenerateOpen(false);
      setPassword('');
      setTotpCode('');
    } catch (e: any) {
      message.error(e.message || t('common.error'));
    } finally {
      setLoading(false);
    }
  };

  const onRevoke = async () => {
    if (!password) {
      message.warning(t('settings.recoveryNeedPassword', 'Password is required'));
      return;
    }
    setLoading(true);
    try {
      const r = await revokeRecoveryCodes(password);
      setRemaining(r.remaining ?? 0);
      setRevokeOpen(false);
      setPassword('');
      message.success(t('common.success'));
    } catch (e: any) {
      message.error(e.message || t('common.error'));
    } finally {
      setLoading(false);
    }
  };

  if (!enabled) return null;

  return (
    <div style={{ marginTop: 12, paddingTop: 12, borderTop: '1px solid var(--ant-color-split)' }}>
      <Space wrap align="center" style={{ marginBottom: 6 }}>
        <Typography.Text strong>{t('settings.recoveryCodes', 'Recovery codes')}</Typography.Text>
        {remaining !== null && (
          <Tag color={remaining > 0 ? 'processing' : 'default'}>
            {t('settings.recoveryRemaining', 'Remaining')}: {remaining}
          </Tag>
        )}
      </Space>
      <Typography.Text type="secondary" style={{ display: 'block', marginBottom: 10 }}>
        {t(
          'settings.recoveryDesc',
          'Single-use backup codes for signing in when the authenticator is unavailable. Shown only once when generated.',
        )}
      </Typography.Text>
      <Space wrap>
        <Button icon={<CopyOutlined />} onClick={() => { setPassword(''); setTotpCode(''); setGenerateOpen(true); }}>
          {t('settings.recoveryGenerate', 'Generate recovery codes')}
        </Button>
        {!!remaining && (
          <Button danger onClick={() => { setPassword(''); setRevokeOpen(true); }}>
            {t('settings.recoveryRevoke', 'Revoke recovery codes')}
          </Button>
        )}
      </Space>

      <Modal
        title={t('settings.recoveryGenerate', 'Generate recovery codes')}
        open={generateOpen}
        onCancel={() => setGenerateOpen(false)}
        onOk={onGenerate}
        confirmLoading={loading}
        destroyOnHidden
      >
        <Space orientation="vertical" style={{ width: '100%' }} size="middle">
          <Alert type="info" showIcon title={t('settings.recoveryHint', 'Enter your password and a current authenticator code. Previously issued codes will be invalidated.')} />
          <Input.Password
            placeholder={t('login.password')}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            autoComplete="current-password"
          />
          <Input
            placeholder={t('login.totpLabel', 'Verification code')}
            value={totpCode}
            onChange={(e) => setTotpCode(e.target.value.replace(/\D/g, '').slice(0, 8))}
            inputMode="numeric"
            maxLength={8}
            autoComplete="one-time-code"
          />
        </Space>
      </Modal>

      <Modal
        title={t('settings.recoveryCodes', 'Recovery codes')}
        open={codes.length > 0}
        onCancel={() => setCodes([])}
        footer={[
          <Button key="copy" icon={<CopyOutlined />} onClick={copyAll}>
            {t('settings.recoveryCopyAll', 'Copy all')}
          </Button>,
          <Button key="done" type="primary" onClick={() => setCodes([])}>
            {t('settings.recoveryDone', 'I have saved them')}
          </Button>,
        ]}
        destroyOnHidden
        width={480}
      >
        <Space orientation="vertical" style={{ width: '100%' }} size="middle">
          <Alert type="warning" showIcon title={t('settings.recoveryOnce', 'Save these codes now. They will not be shown again.')} />
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(2, 1fr)', gap: 8 }}>
            {codes.map((code) => (
              <Typography.Text key={code} code copyable style={{ textAlign: 'center' }}>
                {code}
              </Typography.Text>
            ))}
          </div>
        </Space>
      </Modal>

      <Modal
        title={t('settings.recoveryRevoke', 'Revoke recovery codes')}
        open={revokeOpen}
        onCancel={() => setRevokeOpen(false)}
        onOk={onRevoke}
        confirmLoading={loading}
        destroyOnHidden
      >
        <Input.Password
          placeholder={t('login.password')}
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          autoComplete="current-password"
        />
      </Modal>
    </div>
  );
}
