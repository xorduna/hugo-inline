// Entry point injected into every page: mounts the editor inside one shadow
// root so the site's CSS and ours never mix.
import { createRoot } from "react-dom/client";
import { App, ConfigProvider } from "antd";
import { StyleProvider } from "@ant-design/cssinjs";
import { api } from "./api";
import { Editor } from "./Editor";
import { loadFiles } from "./dom";
import { setLang } from "./i18n";
import { css } from "./styles";

async function mount() {
  if (document.querySelector("hugo-inline")) return;
  const config = await api.config().catch(() => ({ lang: "en", gitPush: false, panel: "overlay" as const }));
  setLang(config.lang);
  await loadFiles().catch((e) => console.warn("hugo-inline: cannot map pages to files", e));

  const host = document.createElement("hugo-inline");
  host.style.cssText = "position:fixed;top:0;left:0;width:0;height:0;z-index:2147483000;";
  document.documentElement.appendChild(host);
  const shadow = host.attachShadow({ mode: "open" });
  const style = document.createElement("style");
  style.textContent = css;
  const root = document.createElement("div");
  root.className = "hi-root";
  shadow.append(style, root);

  const container = () => root;
  createRoot(root).render(
    <StyleProvider container={shadow}>
      <ConfigProvider
        getPopupContainer={container}
        theme={{ token: { colorPrimary: "#2563EB", borderRadius: 8, fontFamily: "Inter, system-ui, -apple-system, sans-serif" } }}
      >
        <App message={{ getContainer: container, top: 16 }} notification={{ getContainer: container }}>
          <Editor push={config.panel === "push"} />
        </App>
      </ConfigProvider>
    </StyleProvider>,
  );
}

mount();
