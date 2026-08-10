# Local Runtime Troubleshooting

This project has two local HTTP processes that matter for the integrations UI:

| Process | Default address | Responsibility |
| --- | --- | --- |
| `temporal-server.exe` | `127.0.0.1:7233` gRPC, `127.0.0.1:7243` HTTP | Temporal services plus custom `/integrations/*` HTTP APIs. |
| `ui-server.exe` | `127.0.0.1:8081` HTTP | Serves the Temporal UI and proxies normal Temporal UI API calls. |

The integrations page is served by `ui-server.exe`, but its Google Drive, Gemini, and Zoho Books controls call the custom Temporal frontend HTTP API on port `7243`.

## Start Order

Start Temporal Server from the repository root:

```powershell
cd D:\Profintech\Work\finteract-temporal
.\temporal-server.exe --config-file config/development-sqlite-file.yaml --allow-no-auth start
```

Create the default namespace in another terminal:

```powershell
temporal --address 127.0.0.1:7233 operator namespace create -n default
```

Start Temporal UI server:

```powershell
cd D:\Profintech\Work\finteract-temporal\temporal-ui\server
.\ui-server.exe --root . --config config --env development start
```

Open:

```text
http://localhost:8081/namespaces/default/integrations
```

## Rebuild After Changes

Backend changes under `service/frontend` or `service/worker` require rebuilding and restarting `temporal-server.exe`:

```powershell
cd D:\Profintech\Work\finteract-temporal
go build -o temporal-server.exe .\cmd\server
```

UI changes under `temporal-ui\src` require rebuilding the UI assets used by `ui-server.exe`:

```powershell
cd D:\Profintech\Work\finteract-temporal\temporal-ui
$env:VITE_API='http://localhost:8081'
$env:BUILD_PATH='server/ui/assets/local'
.\node_modules\.bin\vite.ps1 build --mode ui-server

cd .\server
go build -o ui-server.exe .\cmd\server
```

## CORS Failure

Browser error:

```text
Access to fetch at 'http://localhost:7243/integrations/gdrive/load'
from origin 'http://localhost:8081' has been blocked by CORS policy
```

This means the browser received a response from the Temporal frontend HTTP API without `Access-Control-Allow-Origin`.

The CORS headers for custom integration APIs are owned by:

```text
service\frontend\gdrive_oauth_http_handler.go
```

All `/integrations/*` requests, including `OPTIONS` preflight requests and error responses, must include:

```text
Access-Control-Allow-Origin: *
Access-Control-Allow-Methods: GET, POST, DELETE, OPTIONS
Access-Control-Allow-Headers: Content-Type, Authorization
```

If this error appears after a code fix, rebuild and restart `temporal-server.exe`. Rebuilding only `ui-server.exe` will not update the CORS behavior on port `7243`.

## Google Drive Connection Checks

The integrations UI expects a saved Google Drive connection before loading files. Use the page to upload OAuth token JSON or create a connection. A `400 Bad Request` from:

```text
http://localhost:7243/integrations/gdrive/connections
```

usually means the request is missing `connectionId`, has an invalid connection ID, or does not include valid OAuth token JSON.

Valid connection IDs contain only letters, numbers, dot, underscore, or dash.

## SQLite Config

Prefer:

```text
config/development-sqlite-file.yaml
```

The memory SQLite config:

```text
config/development-sqlite.yaml
```

can produce missing table errors such as `no such table: namespaces` during local restart/debug cycles.
