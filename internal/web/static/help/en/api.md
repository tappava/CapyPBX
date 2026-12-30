# API keys and interface

Everything the web interface can do also works through a REST interface (API). The web interface itself uses exactly this API. This lets other programs control or read the PBX: a CRM that shows the customer when a call comes in, a script that creates extensions, or a wall display with the callers waiting in a queue. AI programs such as Claude Code or Codex have their own access with their own keys, see [AI agents](agents).

![Settings, API keys tab](img/en-settings-keys.webp "API keys with permissions and last use.")

<!-- keywords: API, REST, interface, integration, CRM, program, script, token, bearer, OpenAPI, Swagger, WebSocket, events, webhook, automation -->

## Create a key {#anlegen}

1. **Settings → API keys → New key**.
2. Enter a **Name** that tells you later who uses it, for example "CRM integration".
3. Choose the **Permissions**, as few as possible:

| Permission | Allows |
|---|---|
| **Read** (`read`) | read everything: extensions, call log, active calls, status, phonebook … |
| **Control calls** (`calls`) | end calls, log agents in and out, listen to and delete messages |
| **Change everything** (`admin`) | everything, including settings and users |

4. **Save.** The key is now shown **one single time**. Copy it into the other program right away. The PBX only stores a fingerprint of it and cannot show it again later.

The list shows each key's permissions, when it was created and when it was **last used**.

## Revoke a key {#widerrufen}

**Revoke** invalidates a key at once. The program using it has no more access. If you lost a key or a program is no longer needed, revoke it. Invalid keys count as failed attempts; too many of them ban the IP address (see [Security](security)).

## Using the API {#benutzen}
<!-- keywords: curl, authorization, header, example, docs, documentation -->

The key goes into every request as a header:

```
curl.exe -H "Authorization: Bearer tfa_xxxx_yyyy" http://localhost:8080/api/v1/extensions
```

- **Open the API docs** (or `http://<pbx>:8080/api/docs`) shows the interactive documentation of all functions with examples. You can try requests right there.
- The machine-readable description (OpenAPI 3.1) is at `/api/openapi.json`. With it you can generate ready-made client libraries for C#, Java, Python etc. Without a running PBX, `capypbx.exe openapi` prints it.
- All addresses start with `/api/v1`. Within this version the API stays compatible.
- Errors come as JSON with a message in the language from the `Accept-Language` header.

Some useful addresses:

| Request | Returns |
|---|---|
| `GET /api/v1/extensions` | extensions with live status |
| `GET /api/v1/calls` | active calls |
| `GET /api/v1/call-records` | call log |
| `GET /api/v1/queues/{id}/live` | waiting callers and agents of a queue |
| `GET /api/v1/contacts` | phonebook |
| `GET /api/v1/system/info` | name and version of the PBX |

## Live events {#ereignisse}
<!-- keywords: websocket, events, push, real time, detect call, popup -->

Instead of asking again and again, a program can receive events live over a WebSocket:

```
ws://<pbx>:8080/api/v1/events?api_key=tfa_xxxx_yyyy&types=call.*,extension.status
```

Every message has the form `{seq, type, time, data}`. Important types are `call.ringing`, `call.answered` and `call.ended` (for call pop-ups in a CRM), `extension.status` (phone registered/unregistered, busy), `queue.status`, `voicemail.new` and `trunk.status`. `types` filters what arrives; `.*` stands for any ending.
