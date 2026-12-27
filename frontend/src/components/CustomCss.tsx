import { createContext, useContext, useEffect, useRef, useState, type ReactNode } from 'react';
import { Alert, App, Button, Card, Flex, Input, Popconfirm, Switch, Tag, Typography } from 'antd';
import { IconCloudUp, IconDownload, IconFile, IconSave, IconUndo } from '../icons';
import { useI18n } from '../i18n';
import { useAuthStore } from '../stores/authStore';
import { webPath } from '../utils/webPath';
import {
  activeCss, cssStorageKey, EMPTY_CSS, fitsCssLimit, loadCss, MAX_CSS_BYTES, saveCss, type SavedCss,
} from '../utils/customCss';

const CssContext = createContext<{
  saved: SavedCss;
  save: (value: SavedCss) => boolean;
  safeMode: boolean;
  previewing: boolean;
  setPreview: (css: string | null) => void;
} | null>(null);

// Mounted inside ProtectedRoute only, so a logout or account change discards
// the stylesheet as well as any preview or unfinished edit.
export function CustomCssProvider({ children }: { children: ReactNode }) {
  const username = useAuthStore((s) => s.username);
  const storageKey = cssStorageKey(webPath(), username ?? '');
  return <CssSession key={storageKey} storageKey={storageKey}>{children}</CssSession>;
}

function CssSession({ children, storageKey }: { children: ReactNode; storageKey: string }) {
  const [saved, setSaved] = useState(() => loadCss(storageKey));
  const [preview, setPreview] = useState<string | null>(null);
  // Keep recovery active across client-side navigation, even if a new route
  // drops the query string. Never change saved preferences just by visiting a URL.
  const [safeMode] = useState(() => new URLSearchParams(window.location.search).get('no-css') === '1');
  const css = activeCss(saved, preview, safeMode);

  const save = (next: SavedCss) => {
    if (!saveCss(storageKey, next)) return false;
    setSaved(next);
    setPreview(null);
    return true;
  };

  return (
    <CssContext.Provider value={{ saved, save, safeMode, previewing: preview !== null, setPreview }}>
      {children}
      {css && <style data-custom-css="panel">{css}</style>}
    </CssContext.Provider>
  );
}

const example = `.app-page-content .ant-card {
  border-radius: 20px;
  border-top: 3px solid #8b77d6;
}

[data-theme="dark"] .app-page-content .ant-card {
  border-top-color: #c9bfff;
}`;

function downloadCss(css: string) {
  const link = document.createElement('a');
  link.href = URL.createObjectURL(new Blob([css], { type: 'text/css;charset=utf-8' }));
  link.download = '3m-ui-custom.css';
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 1000);
}

export function CustomCssEditor() {
  const { t } = useI18n();
  const { message } = App.useApp();
  const { saved, save, safeMode, previewing, setPreview } = useContext(CssContext)!;
  const [draft, setDraft] = useState(saved.css);
  const fileInput = useRef<HTMLInputElement>(null);
  const dirty = draft !== saved.css;
  const tooLarge = !fitsCssLimit(draft);

  useEffect(() => {
    if (!previewing) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setPreview(null);
    };
    window.addEventListener('keydown', onKey, true);
    return () => {
      window.removeEventListener('keydown', onKey, true);
      setPreview(null);
    };
  }, [previewing, setPreview]);

  const edit = (value: string) => {
    setDraft(value);
    if (previewing) setPreview(fitsCssLimit(value) ? value : null);
  };

  const persist = (next: SavedCss): boolean => {
    if (!save(next)) {
      message.error(t('settings.cssStorageError'));
      return false;
    }
    message.success(t('common.saved'));
    return true;
  };

  const importCss = async (file: File) => {
    if (!/\.css$/i.test(file.name) || file.size > MAX_CSS_BYTES) {
      message.error(t('settings.cssInvalid'));
      return;
    }
    try {
      const text = await file.text();
      // Always give the user a chance to review imported styles first.
      setPreview(null);
      setDraft(text);
    } catch {
      message.error(t('settings.cssInvalid'));
    }
  };

  return (
    <Card
      className="custom-css-editor"
      title={<Flex align="center" gap={8} wrap>
        <IconFile /> {t('settings.customCss')}
        {previewing ? (
          <Tag color="processing">{t('settings.cssPreview')}</Tag>
        ) : !safeMode && (
          <Tag color={saved.enabled ? 'success' : 'default'}>
            {saved.enabled ? t('settings.cssActive') : t('settings.cssInactive')}
          </Tag>
        )}
        {dirty && <Tag color="gold">{t('settings.cssUnsaved')}</Tag>}
      </Flex>}
    >
      <Flex vertical gap={12}>
        {safeMode && <Alert showIcon type="warning" title={t('settings.cssSafe')} />}
        <Typography.Text type="secondary">{t('settings.cssHint')}</Typography.Text>
        <Flex wrap gap={8} align="center">
          <Button icon={<IconCloudUp />} onClick={() => fileInput.current?.click()}>{t('settings.cssImport')}</Button>
          <input
            hidden ref={fileInput} type="file" accept=".css,text/css"
            onChange={(event) => {
              const file = event.target.files?.[0];
              event.target.value = '';
              if (file) void importCss(file);
            }}
          />
          <Button icon={<IconDownload />} disabled={!draft} onClick={() => downloadCss(draft)}>
            {t('settings.cssExport')}
          </Button>
          <Button type="link" onClick={() => edit(draft ? draft + '\n\n' + example : example)}>
            {t('settings.cssExample')}
          </Button>
        </Flex>
        <Input.TextArea
          value={draft}
          aria-label={t('settings.customCss')}
          onChange={(event) => edit(event.target.value)}
          placeholder={example}
          rows={8}
          spellCheck={false}
          dir="ltr"
          status={tooLarge ? 'error' : undefined}
          style={{ fontFamily: 'ui-monospace, monospace', fontSize: 13, lineHeight: 1.6, tabSize: 2 }}
        />
        {tooLarge && <Typography.Text type="danger" role="alert">{t('settings.cssTooLarge')}</Typography.Text>}
        <Flex wrap align="center" gap={8}>
          <Switch
            aria-label={t('settings.cssPreview')}
            checked={previewing}
            disabled={safeMode || tooLarge}
            onChange={(checked) => setPreview(checked ? draft : null)}
          />
          <Typography.Text>{t('settings.cssPreview')}</Typography.Text>
        </Flex>
        <Typography.Text type="secondary" style={{ fontSize: 12 }}>{t('settings.cssPreviewHint')}</Typography.Text>
        <Flex wrap gap={8}>
          <Button
            type="primary" icon={<IconSave />}
            disabled={tooLarge || !draft.trim() || !dirty}
            onClick={() => persist({ css: draft, enabled: true })}
          >{t('settings.cssSave')}</Button>
          {saved.css && (
            <Button onClick={() => persist({ ...saved, enabled: !saved.enabled })}>
              {saved.enabled ? t('settings.cssDisable') : t('settings.cssEnable')}
            </Button>
          )}
          <Button disabled={!dirty && !previewing} onClick={() => { setPreview(null); setDraft(saved.css); }}>
            {t('common.cancel')}
          </Button>
          <Popconfirm
            title={t('settings.cssReset')}
            okText={t('common.confirm')}
            cancelText={t('common.cancel')}
            onConfirm={() => { if (persist(EMPTY_CSS)) setDraft(''); }}
          >
            <Button danger icon={<IconUndo />} disabled={!saved.css && !draft}>{t('common.reset')}</Button>
          </Popconfirm>
        </Flex>
      </Flex>
    </Card>
  );
}
