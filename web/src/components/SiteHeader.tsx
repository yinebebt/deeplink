import type { View } from "../hashRoute";

const GITHUB = "https://github.com/yinebebt/deeplink";

export function SiteHeader({ view }: { view: View }) {
  const inApp = view === "app" || view === "resources";
  return (
    <header className="site-header">
      <div className="site-header-inner">
        <a className="brand" href="#/">
          deeplink
        </a>
        <nav className="site-nav">
          <a href={GITHUB} target="_blank" rel="noreferrer noopener">
            GitHub
          </a>
          {inApp ? (
            <>
              <a href="#/app" aria-current={view === "app" ? "page" : undefined}>
                Links
              </a>
              <a href="#/app/resources" aria-current={view === "resources" ? "page" : undefined}>
                Resources
              </a>
            </>
          ) : (
            <a href="#/app">Dashboard</a>
          )}
        </nav>
      </div>
    </header>
  );
}
