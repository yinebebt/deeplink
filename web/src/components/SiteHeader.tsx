import { setApiKey } from "../api";
import type { View } from "../hashRoute";
import { useApiKey } from "../useApiKey";

export function SiteHeader({ view }: { view: View }) {
  const signedIn = !!useApiKey();
  const inApp = view === "app" || view === "resources";
  return (
    <header className="site-header">
      <div className="site-header-inner">
        <a className="brand" href="#/">
          deeplink
        </a>
        <nav className="site-nav">
          {inApp && signedIn && (
            <>
              <a href="#/app" aria-current={view === "app" ? "page" : undefined}>
                Links
              </a>
              <a href="#/app/resources" aria-current={view === "resources" ? "page" : undefined}>
                Resources
              </a>
            </>
          )}
          {!inApp && view !== "signin" && <a href="#/app">{signedIn ? "Dashboard" : "Shared links"}</a>}
          {inApp && !signedIn && <a href="#/signin">Sign in</a>}
          {inApp && signedIn && (
            <a href="#/app" onClick={() => setApiKey("")}>
              Sign out
            </a>
          )}
        </nav>
      </div>
    </header>
  );
}
