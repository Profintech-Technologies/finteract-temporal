# GRN/POD Reconciliation For Temporal

This folder is documentation only. It should not contain runnable workflow code, Python workers, dependency files, credentials, sample data, or generated output.

Goal: document how the Conductor GRN/POD integration should be represented as built-in Temporal-side integrations for Google Drive and Zoho Books.

Files:

- [01_temporal_builtin_integration_target.md](01_temporal_builtin_integration_target.md): Target architecture and mapping from Conductor to Temporal.
- [02_gdrive_zoho_contracts.md](02_gdrive_zoho_contracts.md): Input/output contracts for built-in Google Drive and Zoho Books integrations.
- [03_implementation_notes.md](03_implementation_notes.md): Where implementation should live and what not to put in this folder.
- [04_local_runtime_troubleshooting.md](04_local_runtime_troubleshooting.md): Local run commands and CORS troubleshooting for the Temporal UI integrations page.
