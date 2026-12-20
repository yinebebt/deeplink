import { useEffect, useState } from "react";
import Landing from "./components/Landing";
import Dashboard from "./components/Dashboard";
import Resources from "./components/Resources";
import { SignIn } from "./components/SignIn";
import { SiteHeader } from "./components/SiteHeader";
import { SiteFooter } from "./components/SiteFooter";
import { currentView, type View } from "./hashRoute";

export default function App() {
  const [view, setView] = useState<View>(currentView);

  useEffect(() => {
    const onHash = () => {
      const next = currentView();
      setView((prev) => {
        if (prev !== next) window.scrollTo({ top: 0, behavior: "auto" });
        return next;
      });
    };
    window.addEventListener("hashchange", onHash);
    return () => window.removeEventListener("hashchange", onHash);
  }, []);

  return (
    <div className="app-shell">
      <SiteHeader view={view} />
      <div className="page-enter app-content" key={view}>
        {view === "app" && <Dashboard />}
        {view === "resources" && <Resources />}
        {view === "signin" && <SignIn />}
        {view === "home" && <Landing />}
      </div>
      <SiteFooter />
    </div>
  );
}
