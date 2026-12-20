# web/

React + TypeScript landing page and dashboard for the deeplink API.

- Dev: `npm run dev` (port 5173), proxied to the Go server at `VITE_API_URL`
  (see `.env.example`).
- Production: `VITE_API_URL=https://<public-host> npm run build`, then serve
  `dist/` from that host; the API and the dashboard share the origin.
- Demo (optional): `VITE_DEMO_LINKS` and `VITE_DEMO_RESOURCES` name public
  collections (short IDs) shown read-only to visitors without a key.
