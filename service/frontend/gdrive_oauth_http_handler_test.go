package frontend

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/require"
)

func TestGDriveOAuthHTTPHandlerPage(t *testing.T) {
	router := mux.NewRouter()
	RegisterGDriveOAuthHTTPHandler(newGDriveOAuthHTTPHandler(), router)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, gDriveOAuthPagePath, nil)
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), "Google Drive OAuth")
	require.Contains(t, rec.Body.String(), "/integrations/gdrive/oauth/generate")
}

func TestGDriveOAuthHTTPHandlerGenerate(t *testing.T) {
	t.Setenv("TEMPORAL_GDRIVE_FINANCE_DRIVE_CLIENT_ID", "client-id")
	t.Setenv("TEMPORAL_GDRIVE_FINANCE_DRIVE_REDIRECT_URI", "http://localhost:8233/integrations/gdrive/callback")

	router := mux.NewRouter()
	RegisterGDriveOAuthHTTPHandler(newGDriveOAuthHTTPHandler(), router)

	body := bytes.NewBufferString(`{"gdriveConnectionId":"finance-drive","state":"state-token"}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, gDriveOAuthPagePath+"/generate", body)
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)

	var response gDriveOAuthResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.Equal(t, "http://localhost:8233/integrations/gdrive/callback", response.RedirectURI)
	require.Equal(t, []string{"https://www.googleapis.com/auth/drive.readonly"}, response.Scopes)

	authURL, err := url.Parse(response.AuthURL)
	require.NoError(t, err)
	require.Equal(t, "accounts.google.com", authURL.Host)
	require.Equal(t, "client-id", authURL.Query().Get("client_id"))
	require.Equal(t, "state-token", authURL.Query().Get("state"))
}

func TestGDriveOAuthHTTPHandlerGenerateMissingClientID(t *testing.T) {
	t.Setenv("TEMPORAL_GDRIVE_CLIENT_ID", "")
	t.Setenv("CONDUCTOR_GDRIVE_OAUTH_CLIENT_ID", "")

	router := mux.NewRouter()
	RegisterGDriveOAuthHTTPHandler(newGDriveOAuthHTTPHandler(), router)

	body := bytes.NewBufferString(`{"gdriveConnectionId":"missing"}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, gDriveOAuthPagePath+"/generate", body)
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Contains(t, rec.Body.String(), "missing Google Drive OAuth client id")
}

func TestIntegrationsConnectionRoutes(t *testing.T) {
	router := mux.NewRouter()
	RegisterGDriveOAuthHTTPHandler(newTestGDriveOAuthHTTPHandler(map[string]string{
		"CONDUCTOR_GDRIVE_OAUTH_CLIENT_ID":     "client-id",
		"CONDUCTOR_GDRIVE_OAUTH_CLIENT_SECRET": "client-secret",
	}), router)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/integrations/gdrive/oauth/client", nil)
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.JSONEq(t, `{"configured":true,"clientId":"client-id"}`, rec.Body.String())

	body := bytes.NewBufferString(`{"connectionId":"finance-drive","accountName":"Finance","oauthTokenJson":"{\"refresh_token\":\"refresh\"}"}`)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/integrations/gdrive/connections", body)
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.NotContains(t, rec.Body.String(), "refresh_token")
	require.Contains(t, rec.Body.String(), "finance-drive")

	body = bytes.NewBufferString(`{"connectionId":"gemini-default","apiKey":"key","model":"gemini-2.5-flash"}`)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/integrations/gemini/connections", body)
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.NotContains(t, rec.Body.String(), "key")
	require.Contains(t, rec.Body.String(), "gemini-2.5-flash")

	body = bytes.NewBufferString(`{"connectionId":"zoho-books-prod","clientId":"client","clientSecret":"secret","organizationId":"org"}`)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/integrations/zoho-books/connections", body)
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.NotContains(t, rec.Body.String(), "secret")
	require.Contains(t, rec.Body.String(), "org")
}

func TestIntegrationsRoutesSetCORSHeaders(t *testing.T) {
	router := mux.NewRouter()
	RegisterGDriveOAuthHTTPHandler(newGDriveOAuthHTTPHandler(), router)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodOptions, "/integrations/gdrive/load", nil)
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusNoContent, rec.Code)
	require.Equal(t, "*", rec.Header().Get("Access-Control-Allow-Origin"))
	require.Contains(t, rec.Header().Get("Access-Control-Allow-Headers"), "Authorization")

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/integrations/gdrive/connections", bytes.NewBufferString(`{}`))
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Equal(t, "*", rec.Header().Get("Access-Control-Allow-Origin"))
}

func TestGDriveLoadUsesSavedOAuthTokenJSON(t *testing.T) {
	driveServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "Bearer saved-access-token", r.Header.Get("Authorization"))
		require.Equal(t, "/files", r.URL.Path)
		_, err := fmt.Fprint(w, `{"files":[{"id":"file-a","name":"invoice.pdf","mimeType":"application/pdf","size":"12","modifiedTime":"2026-07-30T00:00:00Z","webViewLink":"https://drive.example/file-a"}]}`)
		require.NoError(t, err)
	}))
	defer driveServer.Close()

	handler := newTestGDriveOAuthHTTPHandler(nil)
	handler.activities.DriveBaseURLForTest(driveServer.URL)

	router := mux.NewRouter()
	RegisterGDriveOAuthHTTPHandler(handler, router)

	body := bytes.NewBufferString(`{"connectionId":"finance-drive","accountName":"Finance","oauthTokenJson":"{\"access_token\":\"saved-access-token\"}"}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/integrations/gdrive/connections", body)
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	body = bytes.NewBufferString(`{"gdriveConnectionId":"finance-drive","driveFolderIds":["folder-a"],"maxFiles":5}`)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/integrations/gdrive/load", body)
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), "invoice.pdf")
	require.Contains(t, rec.Body.String(), `"count":1`)
}

func newTestGDriveOAuthHTTPHandler(env map[string]string) *gDriveOAuthHTTPHandler {
	getenv := func(key string) string { return env[key] }
	return &gDriveOAuthHTTPHandler{
		activities: newGDriveOAuthHTTPHandler().activities,
		store:      newIntegrationConnectionStore(getenv),
	}
}
