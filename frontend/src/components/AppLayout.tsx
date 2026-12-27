import React, { useState, useEffect } from 'react';
import { Layout, theme } from 'antd';
import { CustomCssProvider } from './CustomCss';
import Sidebar from './Sidebar';
import HeaderBar from './Header';
import MobileBottomNav from './MobileBottomNav';
import { FeatureSearchProvider } from './FeatureSearch';
import useIsMobile from '../hooks/useIsMobile';

const { Content } = Layout;

const AppLayout: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const [collapsed, setCollapsed] = useState(false);
  const isMobile = useIsMobile();
  const {
    token: { colorBgLayout },
  } = theme.useToken();

  useEffect(() => {
    if (isMobile) setCollapsed(false);
  }, [isMobile]);

  return (
    <CustomCssProvider>
    <FeatureSearchProvider>
    <Layout
      className={isMobile ? 'app-shell app-shell-mobile' : 'app-shell'}
      style={{ minHeight: '100dvh', background: colorBgLayout }}
    >
      {!isMobile && <Sidebar collapsed={collapsed} />}

      <Layout
        className="app-main"
        style={{
          minWidth: 0,
          background: colorBgLayout,
          paddingBottom: isMobile ? 'calc(56px + env(safe-area-inset-bottom, 0px))' : 0,
        }}
      >
        <HeaderBar collapsed={collapsed} setCollapsed={setCollapsed} />
        <Content
          className={isMobile ? 'app-page-content app-page-content-mobile' : 'app-page-content'}
          style={
            isMobile
              ? {
                  // No full-height white panel — page bg shows through; cards sit tight under the title
                  margin: 0,
                  padding: '6px 8px 10px',
                  background: 'transparent',
                  borderRadius: 0,
                  boxShadow: 'none',
                  overflow: 'visible',
                  minWidth: 0,
                  flex: '0 0 auto',
                  height: 'auto',
                  minHeight: 0,
                  alignSelf: 'stretch',
                }
              : {
                  // 3X-UI style: layout gray shows through; cards sit as floating surfaces
                  margin: 0,
                  padding: '12px 20px 24px',
                  background: 'transparent',
                  borderRadius: 0,
                  boxShadow: 'none',
                  overflow: 'auto',
                  minWidth: 0,
                  maxWidth: 1400,
                  width: '100%',
                  alignSelf: 'center',
                }
          }
        >
          {children}
        </Content>
      </Layout>

      {isMobile && <MobileBottomNav />}
    </Layout>
    </FeatureSearchProvider>
    </CustomCssProvider>
  );
};

export default AppLayout;
