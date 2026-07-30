# Implementation Notes

This folder is not the implementation location.

## Where Code Should Live

Temporal core services should not call Google Drive or Zoho Books directly from history, matching, or frontend request paths. External API calls should be activities executed by a worker that is shipped with this Temporal-based deployment.

Recommended structure for implementation work:

| Area | Suggested location |
| --- | --- |
| Workflow definitions | A dedicated GRN/POD worker package or service package. |
| Google Drive activity | Same worker package, source connector subpackage. |
| Zoho Books activity | Same worker package, source connector subpackage. |
| Connection storage | Existing persistence/configuration layer chosen by deployment. |
| Reconciliation logic | Shared library under the worker package, with unit tests. |
| API start helpers | Frontend/API layer only if callers need first-class endpoints. |

## What Not To Do

- Do not keep Python sample workers in `GRN_POD_Reconciliation`.
- Do not put credentials, token files, or `.env` files in this folder.
- Do not add generated output JSON/CSV files here.
- Do not implement third-party API calls inside Temporal shard processing paths.
- Do not make callers paste secrets into workflow input.

## Built-In Behavior Definition

The built-in integration should be available after deployment without each caller creating their own worker code. That means the deployment owns:

- Activity registration.
- Workflow registration.
- Connection lookup.
- Retry policy.
- Credential refresh behavior.
- Reconciliation output contract.

Callers should only start the Temporal workflow with source IDs and business inputs.

## Tests Needed For Actual Implementation

| Test | Purpose |
| --- | --- |
| Google Drive ID parsing | Raw IDs, folder URLs, file URLs, `id` query parameter, comma strings, JSON-array strings. |
| Google Drive fetch empty folder | Returns empty document list without panic. |
| Google Drive token refresh failure | Activity returns a clear retryable or non-retryable error. |
| Zoho document type validation | Rejects unsupported types. |
| Zoho missing identifier | Fails when no bill/invoice ID or number is supplied. |
| Reconciliation exact match | Matches GRN/POD by invoice/document/reference IDs. |
| Reconciliation numeric match | Matches records when prefixes differ but digits match. |
| Reconciliation mismatch | Emits missing item and quantity mismatch rows. |

