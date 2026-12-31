import { Button } from 'antd';
import { useI18n } from '../i18n';
import { IconExternal } from '../icons';
import { shadowrocketDeepLink } from '../utils/subscription';

export default function ShadowrocketImport({ url }: { url: string }) {
  const { t } = useI18n();
  if (!url) return null;
  return (
    <div style={{ marginTop: 8 }}>
      <Button href={shadowrocketDeepLink(url)} icon={<IconExternal />}>
        {t('share.importShadowrocket')}
      </Button>
    </div>
  );
}
