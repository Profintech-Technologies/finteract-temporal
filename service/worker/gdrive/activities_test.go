package gdrive

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGenerateOAuthURL(t *testing.T) {
	activities := NewActivities()
	activities.oauthAuthURL = "https://accounts.example/oauth"
	activities.getenv = func(key string) string {
		values := map[string]string{
			"TEMPORAL_GDRIVE_FINANCE_DRIVE_CLIENT_ID":    "client-id",
			"TEMPORAL_GDRIVE_FINANCE_DRIVE_REDIRECT_URI": "http://localhost:8233/integrations/gdrive/callback",
		}
		return values[key]
	}

	result, err := activities.GenerateOAuthURL(context.Background(), OAuthURLInput{
		GDriveConnectionID: "finance-drive",
		State:              "state-token",
	})
	require.NoError(t, err)
	require.Equal(t, "http://localhost:8233/integrations/gdrive/callback", result.RedirectURI)
	require.Equal(t, []string{"https://www.googleapis.com/auth/drive.readonly"}, result.Scopes)

	authURL, err := url.Parse(result.AuthURL)
	require.NoError(t, err)
	require.Equal(t, "accounts.example", authURL.Host)
	require.Equal(t, "client-id", authURL.Query().Get("client_id"))
	require.Equal(t, "http://localhost:8233/integrations/gdrive/callback", authURL.Query().Get("redirect_uri"))
	require.Equal(t, "code", authURL.Query().Get("response_type"))
	require.Equal(t, "offline", authURL.Query().Get("access_type"))
	require.Equal(t, "state-token", authURL.Query().Get("state"))
}

func TestGenerateOAuthURLUsesConductorClientIDFallback(t *testing.T) {
	activities := NewActivities()
	activities.oauthAuthURL = "https://accounts.example/oauth"
	activities.getenv = func(key string) string {
		values := map[string]string{
			"CONDUCTOR_GDRIVE_OAUTH_CLIENT_ID":           "conductor-client-id",
			"TEMPORAL_GDRIVE_FINANCE_DRIVE_REDIRECT_URI": "http://localhost:8233/integrations/gdrive/callback",
		}
		return values[key]
	}

	result, err := activities.GenerateOAuthURL(context.Background(), OAuthURLInput{
		GDriveConnectionID: "finance-drive",
	})
	require.NoError(t, err)

	authURL, err := url.Parse(result.AuthURL)
	require.NoError(t, err)
	require.Equal(t, "conductor-client-id", authURL.Query().Get("client_id"))
}

func TestFetch(t *testing.T) {
	var requestedPaths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "Bearer test-token", r.Header.Get("Authorization"))
		requestedPaths = append(requestedPaths, r.URL.Path+"?"+r.URL.RawQuery)

		switch {
		case r.URL.Path == "/files/file-direct" && r.URL.Query().Get("alt") == "media":
			w.Header().Set("Content-Type", "application/pdf")
			_, err := w.Write([]byte("direct-content"))
			require.NoError(t, err)
		case r.URL.Path == "/files/file-direct":
			_, err := fmt.Fprint(w, `{"id":"file-direct","name":"direct.pdf","mimeType":"application/pdf","size":"14","modifiedTime":"2026-07-24T00:00:00Z","webViewLink":"https://drive.example/file-direct"}`)
			require.NoError(t, err)
		case r.URL.Path == "/files/folder-file" && r.URL.Query().Get("alt") == "media":
			w.Header().Set("Content-Type", "image/png")
			_, err := w.Write([]byte("folder-content"))
			require.NoError(t, err)
		case r.URL.Path == "/files":
			require.Contains(t, r.URL.Query().Get("q"), "'folder-a' in parents")
			_, err := fmt.Fprint(w, `{"files":[{"id":"folder-file","name":"pod.png","mimeType":"image/png","size":"13","modifiedTime":"2026-07-24T01:00:00Z","webViewLink":"https://drive.example/folder-file"},{"id":"text-file","name":"notes.txt","mimeType":"text/plain","size":"5"}]}`)
			require.NoError(t, err)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	activities := NewActivities()
	activities.driveBaseURL = server.URL
	activities.getenv = func(key string) string {
		if key == "TEMPORAL_GDRIVE_FINANCE_DRIVE_ACCESS_TOKEN" {
			return "test-token"
		}
		return ""
	}

	result, err := activities.Fetch(context.Background(), FetchInput{
		GDriveConnectionID: "finance-drive",
		DriveFolderIDs:     IDList{"folder-a"},
		DriveFileIDs:       IDList{"file-direct"},
		MaxFiles:           10,
		MimeTypes:          []string{"application/pdf", "image/png"},
		IncludeContent:     true,
	})
	require.NoError(t, err)
	require.Len(t, result.Documents, 2)
	require.Equal(t, "file-direct", result.Documents[0].ID)
	require.Equal(t, base64.StdEncoding.EncodeToString([]byte("direct-content")), result.Documents[0].ContentBase64)
	require.Equal(t, "folder-file", result.Documents[1].ID)
	require.Equal(t, base64.StdEncoding.EncodeToString([]byte("folder-content")), result.Documents[1].ContentBase64)
	require.NotContains(t, requestedPaths, "/files/text-file?alt=media")
}

func TestFetchMissingToken(t *testing.T) {
	activities := NewActivities()
	activities.getenv = func(string) string { return "" }

	_, err := activities.Fetch(context.Background(), FetchInput{
		GDriveConnectionID: "finance-drive",
		DriveFileIDs:       IDList{"file-a"},
	})
	require.ErrorContains(t, err, "missing Google Drive access token or refresh token")
}
