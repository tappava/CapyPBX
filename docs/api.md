# API

Everything the web UI does goes through the same REST API, so other programs (CRM, desktop
tools, scripts) can do it too.

- Interactive docs with "try it": `http://<pbx>:8080/api/docs` (built in, works without internet)
- OpenAPI 3.1 description: `/api/openapi.json`, or `capypbx openapi` without a running PBX
- Overview of all endpoints: [API reference](api-reference.md)

## Access

Create a key under **Settings → API keys** with the permissions it needs:

| Permission | Allows |
|---|---|
| `read` | read everything |
| `calls` | control calls (hang up, …) |
| `admin` | everything, including settings |

Send it in every request:

```powershell
curl.exe -H "Authorization: Bearer tfa_xxxx_yyyy" http://localhost:8080/api/v1/extensions
```

The key is shown only once; revoke it on the same page. Errors come as RFC 9457 problem JSON
with a text in the user's language (`Accept-Language`).

## Live events

WebSocket `ws://<pbx>:8080/api/v1/events?api_key=tfa_...`, optionally filtered with
`&types=extension.status,call.*`. Each message is `{seq, type, time, data}`; the event types are
listed in the API docs.

## Generate a client

```powershell
.\capypbx.exe openapi > openapi.json
npx @openapitools/openapi-generator-cli generate -i openapi.json -g csharp -o client
```

The API under `/api/v1` stays compatible within a major version (see the changelog).
