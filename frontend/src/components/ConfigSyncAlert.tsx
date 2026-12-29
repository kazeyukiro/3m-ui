import { useEffect, useState } from 'react';
import { Alert, Button } from 'antd';
import { fetchConfigSync, retryConfigSync, type ConfigSyncStatus } from '../api/config';
import { useI18n } from '../i18n';
import { startVisiblePolling } from '../utils/visiblePolling';

export default function ConfigSyncAlert() {
  const { t } = useI18n();
  const [status, setStatus] = useState<ConfigSyncStatus | null>(null);
  const [retrying, setRetrying] = useState(false);
  const [readError, setReadError] = useState('');

  useEffect(() => {
    if (retrying) return;
    return startVisiblePolling(async signal => {
      try {
        const result = await fetchConfigSync(signal);
        if (!signal.aborted) {
          setStatus(result);
          setReadError('');
        }
      } catch (e) {
        if (!signal.aborted) setReadError(String(e));
      }
    });
  }, [retrying]);

  const retry = async () => {
    setRetrying(true);
    try {
      setStatus(await retryConfigSync());
    } catch (e) {
      setReadError(String(e));
    } finally {
      setRetrying(false);
    }
  };

  if (!status?.pending && !readError) return null;
  return (
    <Alert
      type="warning"
      showIcon
      title={t(status?.pending ? 'config.syncPending' : 'config.syncUnavailable')}
      description={readError || status?.error}
      action={status?.pending && <Button loading={retrying} onClick={retry}>{t('config.retrySync')}</Button>}
      style={{ marginBottom: 12 }}
    />
  );
}
