package gdrive

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"
)

const (
	TaskQueueName = "gdrive-integrations"

	FetchWorkflowTypeName        = "gdrive_fetch"
	GRNPODWorkflowTypeName       = "gdrive_grn_pod_reconciliation"
	OAuthURLWorkflowTypeName     = "gdrive_oauth_url"
	FetchActivityName            = "gdrive.Fetch"
	GenerateOAuthURLActivityName = "gdrive.GenerateOAuthURL"
)

const (
	defaultMaxFiles = 100
	maxFilesLimit   = 1000
)

type IDList []string

func (l *IDList) UnmarshalJSON(data []byte) error {
	data = []byte(strings.TrimSpace(string(data)))
	if string(data) == "null" || len(data) == 0 {
		*l = nil
		return nil
	}

	if data[0] == '[' {
		var values []string
		if err := json.Unmarshal(data, &values); err != nil {
			return err
		}
		*l = splitAndNormalizeIDs(values)
		return nil
	}

	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	*l = splitAndNormalizeIDs([]string{value})
	return nil
}

type FetchInput struct {
	GDriveConnectionID string   `json:"gdriveConnectionId,omitempty"`
	DriveFolderIDs     IDList   `json:"driveFolderIds,omitempty"`
	DriveFileIDs       IDList   `json:"driveFileIds,omitempty"`
	MaxFiles           int      `json:"maxFiles,omitempty"`
	MimeTypes          []string `json:"mimeTypes,omitempty"`
	IncludeContent     bool     `json:"includeContent,omitempty"`
}

type OAuthURLInput struct {
	GDriveConnectionID string   `json:"gdriveConnectionId,omitempty"`
	RedirectURI        string   `json:"redirectUri,omitempty"`
	Scopes             []string `json:"scopes,omitempty"`
	State              string   `json:"state,omitempty"`
}

type OAuthURLResult struct {
	AuthURL     string   `json:"authUrl"`
	RedirectURI string   `json:"redirectUri"`
	Scopes      []string `json:"scopes"`
}

type FetchOutput struct {
	Documents []Document `json:"documents"`
}

type Document struct {
	ID                   string `json:"id"`
	DriveFileID          string `json:"driveFileId"`
	Name                 string `json:"name"`
	MimeType             string `json:"mimeType"`
	Size                 int64  `json:"size,omitempty"`
	ModifiedTime         string `json:"modifiedTime,omitempty"`
	WebViewLink          string `json:"webViewLink,omitempty"`
	ContentBase64        string `json:"contentBase64,omitempty"`
	ContentType          string `json:"contentType,omitempty"`
	ContentSkippedReason string `json:"contentSkippedReason,omitempty"`
}

func (in FetchInput) validate() (FetchInput, error) {
	in.GDriveConnectionID = strings.TrimSpace(in.GDriveConnectionID)
	in.DriveFolderIDs = splitAndNormalizeIDs([]string(in.DriveFolderIDs))
	in.DriveFileIDs = splitAndNormalizeIDs([]string(in.DriveFileIDs))

	if in.GDriveConnectionID == "" {
		return FetchInput{}, errors.New("gdriveConnectionId is required")
	}
	if len(in.DriveFolderIDs) == 0 && len(in.DriveFileIDs) == 0 {
		return FetchInput{}, errors.New("at least one Google Drive folder or file ID is required")
	}
	if in.MaxFiles == 0 {
		in.MaxFiles = defaultMaxFiles
	}
	if in.MaxFiles < 0 || in.MaxFiles > maxFilesLimit {
		return FetchInput{}, errors.New("maxFiles must be between 1 and 1000")
	}
	in.MimeTypes = normalizeStrings(in.MimeTypes)
	return in, nil
}

func (in OAuthURLInput) validate() OAuthURLInput {
	in.GDriveConnectionID = strings.TrimSpace(in.GDriveConnectionID)
	in.RedirectURI = strings.TrimSpace(in.RedirectURI)
	in.State = strings.TrimSpace(in.State)
	in.Scopes = normalizeStrings(in.Scopes)
	if len(in.Scopes) == 0 {
		in.Scopes = []string{"https://www.googleapis.com/auth/drive.readonly"}
	}
	return in
}

func splitAndNormalizeIDs(values []string) []string {
	seen := make(map[string]struct{})
	var ids []string
	for _, value := range values {
		for _, part := range splitIDValue(value) {
			id := normalizeDriveID(part)
			if id == "" {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	return ids
}

func splitIDValue(value string) []string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	if strings.HasPrefix(value, "[") {
		var values []string
		if err := json.Unmarshal([]byte(value), &values); err == nil {
			return values
		}
	}
	return strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r' || r == '\t' || r == ' '
	})
}

func normalizeDriveID(value string) string {
	value = strings.Trim(strings.TrimSpace(value), "\"'")
	if value == "" {
		return ""
	}

	u, err := url.Parse(value)
	if err != nil || u.Host == "" {
		return value
	}

	if id := u.Query().Get("id"); id != "" {
		return id
	}

	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i, part := range parts {
		if (part == "d" || part == "folders") && i+1 < len(parts) {
			return parts[i+1]
		}
	}
	return value
}

func normalizeStrings(values []string) []string {
	seen := make(map[string]struct{})
	var normalized []string
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		normalized = append(normalized, value)
	}
	return normalized
}
