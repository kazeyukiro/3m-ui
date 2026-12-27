# 3m-ui 前端

3m-ui 管理面板的 Web 前端，使用 React、TypeScript 与 Vite 构建。构建产物（`dist/`）会复制到 `backend/cmd/server/web/dist`，随后由 Go 后端通过 `go:embed` 嵌入单一二进制。Vite 使用相对 `base`（`./`），因此无论部署在域名根路径还是 `server.web_path` 前缀下都能正常加载资源。

## 技术栈

- React 19 · TypeScript 6 · Vite 8
- Ant Design 6（`antd`）
- `lucide-react`（经 `src/icons.tsx` 统一适配）
- Zustand（状态管理）、React Router 7、axios、dayjs、qrcode

## 环境要求

Node.js ≥ 22.23.4（见 `package.json` 的 `engines`）。

## 常用命令

| 命令 | 说明 |
|------|------|
| `npm install` | 安装依赖 |
| `npm run dev` | 启动 Vite 开发服务器；`/api` 请求代理到 `http://127.0.0.1:8080`（见 `vite.config.ts`） |
| `npm run build` | 执行 `tsc -b` 类型检查并输出生产构建到 `dist/` |
| `npm run lint` | 使用 oxlint 检查代码 |
| `npm run test:unit` | 使用 Node 内置测试运行 `src/utils/*.test.mjs` |
| `npm run preview` | 本地预览构建产物 |

## 目录结构

```text
src/
  api/        后端接口封装与 axios 客户端
  components/ 通用组件（表单字段、图表、导航等）
  hooks/      自定义 Hook
  i18n/       多语言上下文与 18 种语言的词条（locales/*.ts，缺失键回退到英文）
  layouts/    页面布局
  pages/      页面组件（仪表盘、入站、出站、用户、分享/订阅、流量监控、多机、路由、核心、日志、配置、设置、登录、改密）
  stores/     Zustand 状态（认证、主题等）
  utils/      工具函数及对应的 *.test.mjs 单元测试
  App.tsx     路由定义与启动时的会话恢复
  icons.tsx   Lucide 图标映射
```

## 认证与请求

- Web 会话由后端通过 `HttpOnly` Cookie 维护；前端不保存 JWT，也不在请求头中附带 `Authorization`。
- axios 客户端默认发送 `X-3m-UI-Client: web`。后端对 Cookie 鉴权的写请求校验该请求头，用于防御 CSRF。
- 应用启动时调用 `/auth/me` 恢复会话（`src/api/auth.ts` 的 `restoreSession`）；登出调用 `/auth/logout` 清除服务端 Cookie。
- 只有非浏览器 API 客户端（脚本、集群）仍通过 `Authorization: Bearer <jwt>` 鉴权。

## 自定义 CSS

登录后前往「系统设置 → 面板 / 外观 → 自定义 CSS」。可直接编辑、插入示例或导入不超过 256 KiB 的 UTF-8 `.css` 文件。导入仅替换草稿，导出会包含当前草稿。实时预览时按 Esc 可恢复到预览前的样式，离开编辑页会丢弃未保存的修改。

「保存并启用」立即生效。停用可保留内容，重置会清空已保存的样式。内容仅保存在当前浏览器的 localStorage，按面板路径和用户名区分。登录、改密和订阅页不加载这些样式。可用 `[data-theme="light"]` 和 `[data-theme="dark"]` 分别指定浅色和深色样式。

只使用可信的 CSS。如果样式遮住操作按钮，保留面板路径前缀，直接打开 `/settings?no-css=1`。此时可停用、修改或重置样式，移除参数并刷新后恢复正常加载。原有内容安全策略仍适用。

## 构建与嵌入

在仓库根目录执行：

```bash
make build          # 构建前端并按宿主机构建后端二进制
make build-linux    # 构建前端并纯静态编译全部官方 Linux 架构
```

也可以手动执行：

```bash
cd frontend && npm install && npm run build
rm -rf ../backend/cmd/server/web/dist
cp -r dist ../backend/cmd/server/web/dist
cd ../backend && CGO_ENABLED=0 go build -tags sqlite_modernc -trimpath -ldflags='-s -w' -o ../3m-ui ./cmd/server
```
