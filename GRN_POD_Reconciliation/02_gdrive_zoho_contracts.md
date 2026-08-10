# GDrive And Zoho Contracts

These contracts mirror the Conductor behavior so callers can get the same final result from Temporal.

## Google Drive Workflow Input

```json
{
  "gdriveConnectionId": "finance-drive",
  "driveFolderIds": ["folderA"],
  "driveFileIds": ["fileA"],
  "maxFiles": 100,
  "mimeTypes": ["application/pdf", "image/jpeg", "image/png", "image/tiff", "image/webp"]
}
```

Accepted ID formats should include raw IDs, folder/file URLs, comma-separated strings, whitespace-separated strings, and JSON-array strings.

## Google Drive Activity Output

```json
{
  "documents": [
    {
      "id": "drive-file-id",
      "driveFileId": "drive-file-id",
      "name": "invoice.pdf",
      "mimeType": "application/pdf",
      "size": 12345,
      "modifiedTime": "2026-07-23T00:00:00Z",
      "webViewLink": "https://drive.google.com/..."
    }
  ]
}
```

The activity can return metadata only if extraction can download bytes later through the same stored connection. If extraction is isolated from the source connector, the activity should return `contentBase64` and `contentType`.

## Zoho Books Workflow Input

```json
{
  "zohoBooksConnectionId": "zoho-finance",
  "zohoBooksDocumentType": "bills",
  "billNumber": "BILL-00025",
  "billNumbers": [],
  "billIds": [],
  "invoiceNumber": "",
  "invoiceNumbers": [],
  "invoiceIds": []
}
```

Accepted document types:

- `bill`
- `bills`
- `invoice`
- `invoices`

At least one bill or invoice ID/number should be supplied.

## Zoho Books Activity Output

```json
{
  "documents": [
    {
      "document_id": "zoho-document-id",
      "name": "BILL-00025-attachment.pdf",
      "contentBase64": "base64-document-bytes",
      "contentType": "application/pdf",
      "billId": "460000000001234",
      "billNumber": "BILL-00025"
    }
  ],
  "grnList": [],
  "podList": []
}
```

Zoho should prefer returning attachment bytes with `contentBase64` and `contentType`, because those records are independent of any later source-system download.

## Final Workflow Output

```json
{
  "classified": {},
  "grn": [],
  "pod": [],
  "reconciliation": {},
  "summary": {},
  "documentMatches": [],
  "reconciliationRows": []
}
```

The final output should preserve Conductor-compatible names so API callers can compare the two implementations directly.

## Failure Modes

| Failure | Expected behavior |
| --- | --- |
| Missing source connection | Activity fails with a clear connection error. |
| Unknown source connection | Activity fails without falling back silently to another account. |
| Invalid Drive or Zoho ID | Activity fails during input validation. |
| Expired token | Retry refresh once if refresh credentials exist; otherwise fail. |
| No documents found | Workflow completes with empty records and a zero-count summary. |
| Extraction returns invalid JSON | Extraction activity fails and the workflow retries according to policy. |
| Missing GRN or POD match | Reconciliation output reports `MISSING_GRN` or `MISSING_POD`. |

