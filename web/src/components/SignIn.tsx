import { useState, type FormEvent } from "react";
import { listTags, setApiKey } from "../api";

// The owner's way in: the instance's API key, checked before it is kept.
export function SignIn() {
  const [key, setKey] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    setApiKey(key.trim());
    try {
      await listTags();
      window.location.hash = "#/app";
    } catch (err) {
      setApiKey("");
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <main className="signin">
      <form className="signin-card" onSubmit={(e) => void submit(e)}>
        <h1>Sign in</h1>
        <p>For the owner of this deeplink instance. Enter its API key.</p>
        {error && <div className="form-error">{error}</div>}
        <input
          type="password"
          value={key}
          onChange={(e) => setKey(e.target.value)}
          placeholder="API key"
          aria-label="API key"
          autoFocus
        />
        <button className="btn btn-primary" type="submit" disabled={busy || !key.trim()}>
          {busy ? "Checking…" : "Sign in"}
        </button>
      </form>
    </main>
  );
}
