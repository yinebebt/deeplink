import { useEffect, useState } from "react";
import { API_KEY_EVENT, getApiKey } from "./api";

// The stored API key, updated when it is saved or cleared.
export function useApiKey(): string {
  const [key, setKey] = useState(getApiKey);
  useEffect(() => {
    const sync = () => setKey(getApiKey());
    window.addEventListener(API_KEY_EVENT, sync);
    window.addEventListener("storage", sync);
    return () => {
      window.removeEventListener(API_KEY_EVENT, sync);
      window.removeEventListener("storage", sync);
    };
  }, []);
  return key;
}
