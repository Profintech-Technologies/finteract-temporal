package gdrive

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIDListUnmarshal(t *testing.T) {
	var values IDList
	err := json.Unmarshal([]byte(`"raw-id, https://drive.google.com/file/d/file-id/view https://drive.google.com/drive/folders/folder-id?usp=sharing https://drive.google.com/open?id=query-id"`), &values)
	require.NoError(t, err)
	require.Equal(t, IDList{"raw-id", "file-id", "folder-id", "query-id"}, values)
}

func TestIDListUnmarshalJSONArrayString(t *testing.T) {
	var values IDList
	err := json.Unmarshal([]byte(`"[\"file-a\", \"https://drive.google.com/file/d/file-b/view\"]"`), &values)
	require.NoError(t, err)
	require.Equal(t, IDList{"file-a", "file-b"}, values)
}

func TestFetchInputValidate(t *testing.T) {
	input, err := (FetchInput{
		GDriveConnectionID: " finance-drive ",
		DriveFolderIDs:     IDList{"folder-a", "folder-a"},
		DriveFileIDs:       IDList{"https://drive.google.com/file/d/file-a/view"},
		MimeTypes:          []string{"application/pdf", "", "application/pdf"},
	}).validate()
	require.NoError(t, err)
	require.Equal(t, "finance-drive", input.GDriveConnectionID)
	require.Equal(t, IDList{"folder-a"}, input.DriveFolderIDs)
	require.Equal(t, IDList{"file-a"}, input.DriveFileIDs)
	require.Equal(t, defaultMaxFiles, input.MaxFiles)
	require.Equal(t, []string{"application/pdf"}, input.MimeTypes)
}

func TestFetchInputValidateMissingIDs(t *testing.T) {
	_, err := (FetchInput{GDriveConnectionID: "finance-drive"}).validate()
	require.ErrorContains(t, err, "at least one Google Drive folder or file ID is required")
}

func TestEnvConnectionKey(t *testing.T) {
	require.Equal(t, "FINANCE_DRIVE", envConnectionKey("finance-drive"))
	require.Equal(t, "DRIVE_1", envConnectionKey(" drive 1 "))
}
