package gdrive

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"unicode"

	"go.temporal.io/sdk/activity"
)

const (
	defaultDriveBaseURL  = "https://www.googleapis.com/drive/v3"
	defaultOAuthAuthURL  = "https://accounts.google.com/o/oauth2/v2/auth"
	defaultOAuthTokenURL = "https://oauth2.googleapis.com/token"
	maxContentBytes      = 25 << 20
)

type Activities struct {
	client        *http.Client
	getenv        func(string) string
	driveBaseURL  string
	oauthAuthURL  string
	oauthTokenURL string
}

func NewActivities() *Activities {
	return NewActivitiesWithGetenv(os.Getenv)
}

func NewActivitiesWithGetenv(getenv func(string) string) *Activities {
	return &Activities{
		client:        http.DefaultClient,
		getenv:        getenv,
		driveBaseURL:  defaultDriveBaseURL,
		oauthAuthURL:  defaultOAuthAuthURL,
		oauthTokenURL: defaultOAuthTokenURL,
	}
}

func (a *Activities) DriveBaseURLForTest(driveBaseURL string) {
	a.driveBaseURL = driveBaseURL
}

func (a *Activities) WithGetenv(getenv func(string) string) *Activities {
	return &Activities{
		client:        a.client,
		getenv:        getenv,
		driveBaseURL:  a.driveBaseURL,
		oauthAuthURL:  a.oauthAuthURL,
		oauthTokenURL: a.oauthTokenURL,
	}
}

func (a *Activities) GenerateOAuthURL(_ context.Context, input OAuthURLInput) (OAuthURLResult, error) {
	input = input.validate()

	clientID := a.lookupSecret(input.GDriveConnectionID, "CLIENT_ID")
	if clientID == "" {
		return OAuthURLResult{}, errors.New("missing Google Drive OAuth client id")
	}

	redirectURI := input.RedirectURI
	if redirectURI == "" {
		redirectURI = a.lookupSecret(input.GDriveConnectionID, "REDIRECT_URI")
	}
	if redirectURI == "" {
		return OAuthURLResult{}, errors.New("missing Google Drive OAuth redirect URI")
	}

	values := url.Values{}
	values.Set("access_type", "offline")
	values.Set("client_id", clientID)
	values.Set("include_granted_scopes", "true")
	values.Set("prompt", "consent")
	values.Set("redirect_uri", redirectURI)
	values.Set("response_type", "code")
	values.Set("scope", strings.Join(input.Scopes, " "))
	if input.State != "" {
		values.Set("state", input.State)
	}

	return OAuthURLResult{
		AuthURL:     strings.TrimRight(a.oauthAuthURL, "?") + "?" + values.Encode(),
		RedirectURI: redirectURI,
		Scopes:      input.Scopes,
	}, nil
}

func (a *Activities) Fetch(ctx context.Context, input FetchInput) (FetchOutput, error) {
	input, err := input.validate()
	if err != nil {
		return FetchOutput{}, err
	}

	accessToken, err := a.resolveAccessToken(ctx, input.GDriveConnectionID)
	if err != nil {
		return FetchOutput{}, err
	}

	allowedMimeTypes := make(map[string]struct{}, len(input.MimeTypes))
	for _, mimeType := range input.MimeTypes {
		allowedMimeTypes[mimeType] = struct{}{}
	}

	seen := make(map[string]struct{})
	result := FetchOutput{Documents: []Document{}}
	addDocument := func(file driveFile) error {
		if len(result.Documents) >= input.MaxFiles {
			return nil
		}
		if _, ok := seen[file.ID]; ok {
			return nil
		}
		if len(allowedMimeTypes) > 0 {
			if _, ok := allowedMimeTypes[file.MimeType]; !ok {
				return nil
			}
		}
		document, err := file.document()
		if err != nil {
			return err
		}
		if input.IncludeContent {
			if err := a.attachContent(ctx, accessToken, &document); err != nil {
				return err
			}
		}
		seen[file.ID] = struct{}{}
		result.Documents = append(result.Documents, document)
		if activity.IsActivity(ctx) {
			activity.RecordHeartbeat(ctx, len(result.Documents))
		}
		return nil
	}

	for _, fileID := range input.DriveFileIDs {
		file, err := a.getFile(ctx, accessToken, fileID)
		if err != nil {
			return FetchOutput{}, err
		}
		if err := addDocument(file); err != nil {
			return FetchOutput{}, err
		}
	}

	for _, folderID := range input.DriveFolderIDs {
		if len(result.Documents) >= input.MaxFiles {
			break
		}
		files, err := a.listFolder(ctx, accessToken, folderID, input.MaxFiles-len(result.Documents))
		if err != nil {
			return FetchOutput{}, err
		}
		for _, file := range files {
			if err := addDocument(file); err != nil {
				return FetchOutput{}, err
			}
			if len(result.Documents) >= input.MaxFiles {
				break
			}
		}
	}

	return result, nil
}

func (a *Activities) resolveAccessToken(ctx context.Context, connectionID string) (string, error) {
	if accessToken := a.lookupSecret(connectionID, "ACCESS_TOKEN"); accessToken != "" {
		return accessToken, nil
	}

	refreshToken := a.lookupSecret(connectionID, "REFRESH_TOKEN")
	if refreshToken == "" {
		return "", errors.New("missing Google Drive access token or refresh token")
	}

	clientID := a.lookupSecret(connectionID, "CLIENT_ID")
	clientSecret := a.lookupSecret(connectionID, "CLIENT_SECRET")
	if clientID == "" || clientSecret == "" {
		return "", errors.New("missing Google Drive OAuth client id or client secret for refresh token")
	}

	values := url.Values{}
	values.Set("client_id", clientID)
	values.Set("client_secret", clientSecret)
	values.Set("grant_type", "refresh_token")
	values.Set("refresh_token", refreshToken)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.oauthTokenURL, strings.NewReader(values.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := a.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return "", fmt.Errorf("Google OAuth token refresh failed: status=%d body=%s", resp.StatusCode, string(body))
	}

	var token tokenResponse
	if err := json.Unmarshal(body, &token); err != nil {
		return "", err
	}
	if token.AccessToken == "" {
		return "", errors.New("Google OAuth token refresh did not return an access token")
	}
	return token.AccessToken, nil
}

func (a *Activities) getFile(ctx context.Context, accessToken string, fileID string) (driveFile, error) {
	var file driveFile
	err := a.doDriveJSON(ctx, accessToken, "/files/"+url.PathEscape(fileID), fileMetadataFields(), &file)
	return file, err
}

func (a *Activities) listFolder(ctx context.Context, accessToken string, folderID string, remaining int) ([]driveFile, error) {
	var files []driveFile
	pageToken := ""
	for remaining > 0 {
		values := fileListFields(min(remaining, 100))
		values.Set("q", fmt.Sprintf("'%s' in parents and trashed = false", strings.ReplaceAll(folderID, "'", "\\'")))
		if pageToken != "" {
			values.Set("pageToken", pageToken)
		}

		var page driveFileList
		if err := a.doDriveJSON(ctx, accessToken, "/files", values, &page); err != nil {
			return nil, err
		}
		files = append(files, page.Files...)
		remaining -= len(page.Files)
		if page.NextPageToken == "" || len(page.Files) == 0 {
			break
		}
		pageToken = page.NextPageToken
	}
	return files, nil
}

func (a *Activities) attachContent(ctx context.Context, accessToken string, document *Document) error {
	if strings.HasPrefix(document.MimeType, "application/vnd.google-apps.") {
		document.ContentSkippedReason = "Google Workspace files require export and are returned as metadata only"
		return nil
	}

	values := url.Values{}
	values.Set("alt", "media")
	endpoint := strings.TrimRight(a.driveBaseURL, "/") + "/files/" + url.PathEscape(document.DriveFileID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+values.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := a.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if readErr != nil {
			return readErr
		}
		return fmt.Errorf("Google Drive content download failed for %s: status=%d body=%s", document.DriveFileID, resp.StatusCode, string(body))
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxContentBytes+1))
	if err != nil {
		return err
	}
	if len(body) > maxContentBytes {
		return fmt.Errorf("Google Drive content download exceeded %d bytes for %s", maxContentBytes, document.DriveFileID)
	}
	document.ContentBase64 = base64.StdEncoding.EncodeToString(body)
	document.ContentType = resp.Header.Get("Content-Type")
	if document.ContentType == "" {
		document.ContentType = document.MimeType
	}
	return nil
}

func (a *Activities) doDriveJSON(ctx context.Context, accessToken string, path string, query url.Values, out any) error {
	endpoint := strings.TrimRight(a.driveBaseURL, "/") + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := a.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("Google Drive request failed: status=%d body=%s", resp.StatusCode, string(body))
	}
	if err := json.Unmarshal(body, out); err != nil {
		return err
	}
	return nil
}

func (a *Activities) lookupSecret(connectionID string, suffix string) string {
	connectionKey := envConnectionKey(connectionID)
	if connectionKey != "" {
		if value := strings.TrimSpace(a.getenv("TEMPORAL_GDRIVE_" + connectionKey + "_" + suffix)); value != "" {
			return value
		}
	}
	if value := strings.TrimSpace(a.getenv("TEMPORAL_GDRIVE_" + suffix)); value != "" {
		return value
	}
	switch suffix {
	case "CLIENT_ID":
		return strings.TrimSpace(a.getenv("CONDUCTOR_GDRIVE_OAUTH_CLIENT_ID"))
	case "CLIENT_SECRET":
		return strings.TrimSpace(a.getenv("CONDUCTOR_GDRIVE_OAUTH_CLIENT_SECRET"))
	}
	return ""
}

func envConnectionKey(connectionID string) string {
	connectionID = strings.TrimSpace(connectionID)
	var b strings.Builder
	for _, r := range connectionID {
		switch {
		case unicode.IsLetter(r):
			b.WriteRune(unicode.ToUpper(r))
		case unicode.IsDigit(r):
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	return strings.Trim(b.String(), "_")
}

func fileMetadataFields() url.Values {
	values := url.Values{}
	values.Set("fields", "id,name,mimeType,size,modifiedTime,webViewLink")
	return values
}

func fileListFields(pageSize int) url.Values {
	values := fileMetadataFields()
	values.Set("pageSize", strconv.Itoa(pageSize))
	values.Set("fields", "nextPageToken,files(id,name,mimeType,size,modifiedTime,webViewLink)")
	return values
}

type driveFileList struct {
	NextPageToken string      `json:"nextPageToken"`
	Files         []driveFile `json:"files"`
}

type driveFile struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	MimeType     string `json:"mimeType"`
	Size         string `json:"size"`
	ModifiedTime string `json:"modifiedTime"`
	WebViewLink  string `json:"webViewLink"`
}

func (f driveFile) document() (Document, error) {
	var size int64
	if f.Size != "" {
		parsedSize, err := strconv.ParseInt(f.Size, 10, 64)
		if err != nil {
			return Document{}, fmt.Errorf("invalid Google Drive size for %s: %w", f.ID, err)
		}
		size = parsedSize
	}
	return Document{
		ID:           f.ID,
		DriveFileID:  f.ID,
		Name:         f.Name,
		MimeType:     f.MimeType,
		Size:         size,
		ModifiedTime: f.ModifiedTime,
		WebViewLink:  f.WebViewLink,
	}, nil
}

type tokenResponse struct {
	AccessToken string `json:"access_token"`
}
