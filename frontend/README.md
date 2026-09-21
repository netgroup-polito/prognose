# Frontend

The web interface. React 19, Vite, [Mantine](https://mantine.dev/), and `keycloak-js` for
authentication.

```bash
npm install
npm start          # http://localhost:3000
npm test           # vitest
npm run build      # into build/
```

It needs a backend and a Keycloak to talk to. The quickest way to get both is the local stack:

```bash
docker compose -f ../deploy/compose/compose.yaml up -d
```

## Configuration

Settings are read in three tiers, so one built image can serve several environments:

1. `window.ENV`, written at container start by the Dockerfile entrypoint into
   `/config/env-config.js`;
2. `import.meta.env.REACT_APP_*`, from a `.env` file at build time — the `REACT_APP_` prefix is
   kept from the Create React App days and is configured in `vite.config.mjs`;
3. a hardcoded localhost default.

Copy `.env.example` to `.env` to change them locally. `.env` is not committed.

| | |
|---|---|
| `REACT_APP_API_URL` | the backend, including `/api` |
| `REACT_APP_KEYCLOAK_URL` | the Keycloak server |
| `REACT_APP_KEYCLOAK_REALM` | realm name |
| `REACT_APP_KEYCLOAK_CLIENT_ID` | the public browser client |
| `REACT_APP_SERVER_LOGIN` | the user name shown in the SSH command on a booking |

## Worth knowing before changing data handling

There is no TypeScript and no schema validation, and around twenty places fall back to an empty
array when a response is not the shape they expect. A backend response that changes shape
therefore renders an empty list rather than raising anything. This is why the tests in
`../tests/e2e` assert on specific text — a machine named `srv-gpu-01` — rather than counting
rows.
