# Temporal Built-In Integration Target

The Conductor reference has custom task types like `GDRIVE_READ`, `ZOHO_BOOKS_FETCH`, `GEMINI_LLM`, and `GRN_POD_RECONCILE`. Temporal does not use registered task types in the same way. The Temporal equivalent is a workflow with activities registered on a worker.

For this project, "built in" should mean the GDrive and Zoho activities are packaged and deployed with the Temporal-based service, not implemented as an ad-hoc external sample under `GRN_POD_Reconciliation`.

## Target Flow

| Step | Temporal built-in activity/workflow role | Purpose |
| --- | --- | --- |
| 1 | `GDriveReadActivity` or `ZohoBooksFetchActivity` | Load source documents from Google Drive or Zoho Books. |
| 2 | Classification activity | Classify documents as GRN, POD, or UNKNOWN. |
| 3 | GRN extraction activity | Extract structured GRN fields and line items. |
| 4 | POD extraction activity | Extract structured POD fields and line items. |
| 5 | Reconciliation activity | Match GRN/POD documents and compare line items. |

The GRN and POD extraction activities should run in parallel from the workflow.

## Expected Workflow Names

| Workflow | Source |
| --- | --- |
| `gdrive_grn_pod_reconciliation` | Google Drive documents. |
| `zoho_books_grn_pod_reconciliation` | Zoho Books bills or invoices and attachments. |

## Conductor Mapping

| Conductor task | Temporal equivalent |
| --- | --- |
| `GDRIVE_READ` | Built-in Google Drive read activity. |
| `ZOHO_BOOKS_FETCH` | Built-in Zoho Books fetch activity. |
| `GEMINI_LLM` classification | Built-in document classification activity. |
| `GEMINI_LLM` extraction | Built-in document extraction activities. |
| `GRN_POD_RECONCILE` | Built-in reconciliation activity. |
| `FORK_JOIN` and `JOIN` | Temporal workflow parallel activity scheduling. |

## Important Constraint

Do not put implementation code in `GRN_POD_Reconciliation`. This folder is only a reference and documentation area. Actual implementation should live in the service or worker package that is deployed with Temporal.

