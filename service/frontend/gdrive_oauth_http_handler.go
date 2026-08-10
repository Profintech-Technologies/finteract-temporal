package frontend

import (
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/mux"
	"go.temporal.io/server/service/worker/gdrive"
)

const gDriveOAuthPagePath = "/integrations/gdrive/oauth"

var safeIntegrationConnectionID = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

type gDriveOAuthHTTPHandler struct {
	activities *gdrive.Activities
	store      *integrationConnectionStore
}

type gDriveOAuthRequest struct {
	GDriveConnectionID string   `json:"gdriveConnectionId,omitempty"`
	RedirectURI        string   `json:"redirectUri,omitempty"`
	Scopes             []string `json:"scopes,omitempty"`
	State              string   `json:"state,omitempty"`
}

type gDriveOAuthResponse struct {
	AuthURL     string   `json:"authUrl"`
	RedirectURI string   `json:"redirectUri"`
	Scopes      []string `json:"scopes"`
}

func newGDriveOAuthHTTPHandler() *gDriveOAuthHTTPHandler {
	return &gDriveOAuthHTTPHandler{
		activities: gdrive.NewActivities(),
		store:      newIntegrationConnectionStore(os.Getenv),
	}
}

func RegisterGDriveOAuthHTTPHandler(
	h *gDriveOAuthHTTPHandler,
	router *mux.Router,
) {
	router.Use(gDriveOAuthCORSMiddleware)
	h.RegisterRoutes(router)
}

func (h *gDriveOAuthHTTPHandler) RegisterRoutes(router *mux.Router) {
	router.HandleFunc(gDriveOAuthPagePath, h.page).Methods(http.MethodGet)
	router.HandleFunc(gDriveOAuthPagePath+"/generate", h.generate).Methods(http.MethodPost)
	router.HandleFunc(gDriveOAuthPagePath+"/generate", h.options).Methods(http.MethodOptions)
	router.HandleFunc("/integrations/gdrive/oauth/client", h.gdriveOAuthClientConfig).Methods(http.MethodGet)
	router.HandleFunc("/integrations/gdrive/load", h.loadGDrive).Methods(http.MethodPost)
	router.HandleFunc("/integrations/gdrive/connections", h.listGDriveConnections).Methods(http.MethodGet)
	router.HandleFunc("/integrations/gdrive/connections", h.saveGDriveConnection).Methods(http.MethodPost)
	router.HandleFunc("/integrations/gdrive/connections/{connectionId}", h.deleteGDriveConnection).Methods(http.MethodDelete)
	router.HandleFunc("/integrations/gemini/connections", h.listGeminiConnections).Methods(http.MethodGet)
	router.HandleFunc("/integrations/gemini/connections", h.saveGeminiConnection).Methods(http.MethodPost)
	router.HandleFunc("/integrations/gemini/connections/{connectionId}", h.deleteGeminiConnection).Methods(http.MethodDelete)
	router.HandleFunc("/integrations/zoho-books/connections", h.listZohoBooksConnections).Methods(http.MethodGet)
	router.HandleFunc("/integrations/zoho-books/connections", h.saveZohoBooksConnection).Methods(http.MethodPost)
	router.HandleFunc("/integrations/zoho-books/connections/{connectionId}", h.deleteZohoBooksConnection).Methods(http.MethodDelete)
	router.PathPrefix("/integrations/").HandlerFunc(h.options).Methods(http.MethodOptions)
}

func (h *gDriveOAuthHTTPHandler) page(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := gDriveOAuthPageTemplate.Execute(w, nil); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (h *gDriveOAuthHTTPHandler) generate(w http.ResponseWriter, r *http.Request) {
	setGDriveOAuthCORSHeaders(w)
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	defer r.Body.Close()

	var req gDriveOAuthRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	result, err := h.activities.GenerateOAuthURL(r.Context(), gdrive.OAuthURLInput{
		GDriveConnectionID: req.GDriveConnectionID,
		RedirectURI:        req.RedirectURI,
		Scopes:             req.Scopes,
		State:              req.State,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(gDriveOAuthResponse{
		AuthURL:     result.AuthURL,
		RedirectURI: result.RedirectURI,
		Scopes:      result.Scopes,
	}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (h *gDriveOAuthHTTPHandler) gdriveOAuthClientConfig(w http.ResponseWriter, _ *http.Request) {
	h.writeJSON(w, http.StatusOK, map[string]any{
		"configured": h.store.gdriveOAuthClientConfigured(),
		"clientId":   h.store.gdriveOAuthClientID(),
	})
}

func (h *gDriveOAuthHTTPHandler) loadGDrive(w http.ResponseWriter, r *http.Request) {
	var req gdrive.FetchInput
	if !h.readJSON(w, r, &req) {
		return
	}
	activities := h.activities.WithGetenv(h.store.gdriveGetenv(req.GDriveConnectionID))
	result, err := activities.Fetch(r.Context(), req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	h.writeJSON(w, http.StatusOK, map[string]any{
		"connectionId": req.GDriveConnectionID,
		"count":        len(result.Documents),
		"documents":    result.Documents,
		"files":        result.Documents,
	})
}

func (h *gDriveOAuthHTTPHandler) listGDriveConnections(w http.ResponseWriter, _ *http.Request) {
	h.writeJSON(w, http.StatusOK, h.store.listGDrive())
}

func (h *gDriveOAuthHTTPHandler) saveGDriveConnection(w http.ResponseWriter, r *http.Request) {
	var req gDriveConnectionRequest
	if !h.readJSON(w, r, &req) {
		return
	}
	connection, err := h.store.saveGDrive(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	h.writeJSON(w, http.StatusOK, connection)
}

func (h *gDriveOAuthHTTPHandler) deleteGDriveConnection(w http.ResponseWriter, r *http.Request) {
	connectionID := mux.Vars(r)["connectionId"]
	if err := h.store.deleteGDrive(connectionID); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	h.writeJSON(w, http.StatusOK, map[string]string{"connectionId": strings.TrimSpace(connectionID)})
}

func (h *gDriveOAuthHTTPHandler) listGeminiConnections(w http.ResponseWriter, _ *http.Request) {
	h.writeJSON(w, http.StatusOK, h.store.listGemini())
}

func (h *gDriveOAuthHTTPHandler) saveGeminiConnection(w http.ResponseWriter, r *http.Request) {
	var req geminiConnectionRequest
	if !h.readJSON(w, r, &req) {
		return
	}
	connection, err := h.store.saveGemini(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	h.writeJSON(w, http.StatusOK, connection)
}

func (h *gDriveOAuthHTTPHandler) deleteGeminiConnection(w http.ResponseWriter, r *http.Request) {
	connectionID := mux.Vars(r)["connectionId"]
	if err := h.store.deleteGemini(connectionID); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	h.writeJSON(w, http.StatusOK, map[string]string{"connectionId": strings.TrimSpace(connectionID)})
}

func (h *gDriveOAuthHTTPHandler) listZohoBooksConnections(w http.ResponseWriter, _ *http.Request) {
	h.writeJSON(w, http.StatusOK, h.store.listZohoBooks())
}

func (h *gDriveOAuthHTTPHandler) saveZohoBooksConnection(w http.ResponseWriter, r *http.Request) {
	var req zohoBooksConnectionRequest
	if !h.readJSON(w, r, &req) {
		return
	}
	connection, err := h.store.saveZohoBooks(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	h.writeJSON(w, http.StatusOK, connection)
}

func (h *gDriveOAuthHTTPHandler) deleteZohoBooksConnection(w http.ResponseWriter, r *http.Request) {
	connectionID := mux.Vars(r)["connectionId"]
	if err := h.store.deleteZohoBooks(connectionID); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	h.writeJSON(w, http.StatusOK, map[string]string{"connectionId": strings.TrimSpace(connectionID)})
}

func (h *gDriveOAuthHTTPHandler) readJSON(w http.ResponseWriter, r *http.Request, out any) bool {
	setGDriveOAuthCORSHeaders(w)
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(out); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return false
	}
	return true
}

func (h *gDriveOAuthHTTPHandler) writeJSON(w http.ResponseWriter, statusCode int, value any) {
	setGDriveOAuthCORSHeaders(w)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (h *gDriveOAuthHTTPHandler) options(w http.ResponseWriter, _ *http.Request) {
	setGDriveOAuthCORSHeaders(w)
	w.WriteHeader(http.StatusNoContent)
}

func gDriveOAuthCORSMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/integrations/") {
			setGDriveOAuthCORSHeaders(w)
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func setGDriveOAuthCORSHeaders(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
}

type integrationConnectionStore struct {
	getenv   func(string) string
	mu       sync.RWMutex
	gdrive   map[string]gDriveConnection
	gemini   map[string]geminiConnection
	zohoBook map[string]zohoBooksConnection
}

type gDriveConnectionRequest struct {
	ConnectionID    string `json:"connectionId"`
	AccountName     string `json:"accountName"`
	OAuthTokenJSON  string `json:"oauthTokenJson"`
	OAuthClientJSON string `json:"oauthClientJson"`
}

type gDriveConnection struct {
	ConnectionID   string `json:"connectionId"`
	AccountName    string `json:"accountName"`
	OAuthTokenJSON string `json:"-"`
	CreatedAt      int64  `json:"createdAt,omitempty"`
	UpdatedAt      int64  `json:"updatedAt,omitempty"`
}

type geminiConnectionRequest struct {
	ConnectionID string `json:"connectionId"`
	APIKey       string `json:"apiKey"`
	Model        string `json:"model"`
	PromptName   string `json:"promptName"`
}

type geminiConnection struct {
	ConnectionID string `json:"connectionId"`
	APIKey       string `json:"-"`
	Model        string `json:"model"`
	PromptName   string `json:"promptName,omitempty"`
	Configured   bool   `json:"configured"`
	CreatedAt    int64  `json:"createdAt,omitempty"`
	UpdatedAt    int64  `json:"updatedAt,omitempty"`
}

type zohoBooksConnectionRequest struct {
	ConnectionID   string `json:"connectionId"`
	ClientID       string `json:"clientId"`
	ClientSecret   string `json:"clientSecret"`
	OrganizationID string `json:"organizationId"`
}

type zohoBooksConnection struct {
	ConnectionID   string `json:"connectionId"`
	ClientID       string `json:"-"`
	ClientSecret   string `json:"-"`
	OrganizationID string `json:"organizationId"`
	CreatedAt      int64  `json:"createdAt,omitempty"`
	UpdatedAt      int64  `json:"updatedAt,omitempty"`
}

func newIntegrationConnectionStore(getenv func(string) string) *integrationConnectionStore {
	store := &integrationConnectionStore{
		getenv:   getenv,
		gdrive:   make(map[string]gDriveConnection),
		gemini:   make(map[string]geminiConnection),
		zohoBook: make(map[string]zohoBooksConnection),
	}
	store.seedFromEnvironment()
	return store
}

func (s *integrationConnectionStore) seedFromEnvironment() {
	now := time.Now().UnixMilli()
	if s.gdriveOAuthClientConfigured() {
		s.gdrive["finance-drive"] = gDriveConnection{
			ConnectionID: "finance-drive",
			AccountName:  "finance-drive",
			CreatedAt:    now,
			UpdatedAt:    now,
		}
	}
	if apiKey := strings.TrimSpace(s.getenv("CONDUCTOR_GEMINI_API_KEY")); apiKey != "" {
		connectionID := strings.TrimSpace(s.getenv("CONDUCTOR_GEMINI_CONNECTION_ID"))
		if connectionID == "" {
			connectionID = "gemini-default"
		}
		model := strings.TrimSpace(s.getenv("CONDUCTOR_GEMINI_MODEL"))
		if model == "" {
			model = "gemini-2.5-flash"
		}
		s.gemini[connectionID] = geminiConnection{
			ConnectionID: connectionID,
			APIKey:       apiKey,
			Model:        model,
			Configured:   true,
			CreatedAt:    now,
			UpdatedAt:    now,
		}
	}
}

func (s *integrationConnectionStore) gdriveOAuthClientConfigured() bool {
	return s.gdriveOAuthClientID() != "" && (strings.TrimSpace(s.getenv("TEMPORAL_GDRIVE_CLIENT_SECRET")) != "" ||
		strings.TrimSpace(s.getenv("CONDUCTOR_GDRIVE_OAUTH_CLIENT_SECRET")) != "")
}

func (s *integrationConnectionStore) gdriveOAuthClientID() string {
	if value := strings.TrimSpace(s.getenv("TEMPORAL_GDRIVE_CLIENT_ID")); value != "" {
		return value
	}
	return strings.TrimSpace(s.getenv("CONDUCTOR_GDRIVE_OAUTH_CLIENT_ID"))
}

func (s *integrationConnectionStore) saveGDrive(req gDriveConnectionRequest) (gDriveConnection, error) {
	connectionID, err := normalizeIntegrationConnectionID(req.ConnectionID, "Google Drive")
	if err != nil {
		return gDriveConnection{}, err
	}
	if strings.TrimSpace(req.OAuthTokenJSON) == "" && strings.TrimSpace(req.OAuthClientJSON) == "" {
		return gDriveConnection{}, errors.New("OAuth token JSON is required")
	}
	if strings.TrimSpace(req.OAuthTokenJSON) != "" && !json.Valid([]byte(req.OAuthTokenJSON)) {
		return gDriveConnection{}, errors.New("OAuth token JSON is invalid")
	}
	now := time.Now().UnixMilli()
	s.mu.Lock()
	defer s.mu.Unlock()
	createdAt := now
	if existing, ok := s.gdrive[connectionID]; ok && existing.CreatedAt != 0 {
		createdAt = existing.CreatedAt
	}
	connection := gDriveConnection{
		ConnectionID:   connectionID,
		AccountName:    normalizeIntegrationLabel(req.AccountName, connectionID),
		OAuthTokenJSON: strings.TrimSpace(req.OAuthTokenJSON),
		CreatedAt:      createdAt,
		UpdatedAt:      now,
	}
	s.gdrive[connectionID] = connection
	return connection, nil
}

func (s *integrationConnectionStore) listGDrive() []gDriveConnection {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]gDriveConnection, 0, len(s.gdrive))
	for _, connection := range s.gdrive {
		result = append(result, connection)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ConnectionID < result[j].ConnectionID })
	return result
}

func (s *integrationConnectionStore) deleteGDrive(connectionID string) error {
	connectionID, err := normalizeIntegrationConnectionID(connectionID, "Google Drive")
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.gdrive, connectionID)
	return nil
}

func (s *integrationConnectionStore) gdriveGetenv(connectionID string) func(string) string {
	return func(key string) string {
		if value := s.gdriveTokenValue(connectionID, key); value != "" {
			return value
		}
		return s.getenv(key)
	}
}

func (s *integrationConnectionStore) gdriveTokenValue(connectionID string, key string) string {
	normalizedConnectionID, err := normalizeIntegrationConnectionID(connectionID, "Google Drive")
	if err != nil {
		return ""
	}
	s.mu.RLock()
	connection := s.gdrive[normalizedConnectionID]
	s.mu.RUnlock()
	if connection.OAuthTokenJSON == "" {
		return ""
	}

	var token map[string]any
	if err := json.Unmarshal([]byte(connection.OAuthTokenJSON), &token); err != nil {
		return ""
	}
	readString := func(name string) string {
		value, _ := token[name].(string)
		return strings.TrimSpace(value)
	}
	switch {
	case strings.HasSuffix(key, "_ACCESS_TOKEN"):
		return readString("access_token")
	case strings.HasSuffix(key, "_REFRESH_TOKEN"):
		return readString("refresh_token")
	case strings.HasSuffix(key, "_CLIENT_ID"):
		if value := readString("client_id"); value != "" {
			return value
		}
		return s.gdriveOAuthClientID()
	case strings.HasSuffix(key, "_CLIENT_SECRET"):
		if value := readString("client_secret"); value != "" {
			return value
		}
		if value := strings.TrimSpace(s.getenv("TEMPORAL_GDRIVE_CLIENT_SECRET")); value != "" {
			return value
		}
		return strings.TrimSpace(s.getenv("CONDUCTOR_GDRIVE_OAUTH_CLIENT_SECRET"))
	}
	return ""
}

func (s *integrationConnectionStore) saveGemini(req geminiConnectionRequest) (geminiConnection, error) {
	connectionID, err := normalizeIntegrationConnectionID(req.ConnectionID, "Gemini")
	if err != nil {
		return geminiConnection{}, err
	}
	apiKey := strings.TrimSpace(req.APIKey)
	if apiKey == "" {
		apiKey = strings.TrimSpace(s.getenv("CONDUCTOR_GEMINI_API_KEY"))
	}
	if apiKey == "" {
		return geminiConnection{}, errors.New("Gemini API key is required")
	}
	model := strings.TrimSpace(req.Model)
	if model == "" {
		model = strings.TrimSpace(s.getenv("CONDUCTOR_GEMINI_MODEL"))
	}
	if model == "" {
		model = "gemini-2.5-flash"
	}
	now := time.Now().UnixMilli()
	s.mu.Lock()
	defer s.mu.Unlock()
	createdAt := now
	if existing, ok := s.gemini[connectionID]; ok && existing.CreatedAt != 0 {
		createdAt = existing.CreatedAt
	}
	connection := geminiConnection{
		ConnectionID: connectionID,
		APIKey:       apiKey,
		Model:        model,
		PromptName:   strings.TrimSpace(req.PromptName),
		Configured:   true,
		CreatedAt:    createdAt,
		UpdatedAt:    now,
	}
	s.gemini[connectionID] = connection
	return connection, nil
}

func (s *integrationConnectionStore) listGemini() []geminiConnection {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]geminiConnection, 0, len(s.gemini))
	for _, connection := range s.gemini {
		result = append(result, connection)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ConnectionID < result[j].ConnectionID })
	return result
}

func (s *integrationConnectionStore) deleteGemini(connectionID string) error {
	connectionID, err := normalizeIntegrationConnectionID(connectionID, "Gemini")
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.gemini, connectionID)
	return nil
}

func (s *integrationConnectionStore) saveZohoBooks(req zohoBooksConnectionRequest) (zohoBooksConnection, error) {
	connectionID, err := normalizeIntegrationConnectionID(req.ConnectionID, "Zoho Books")
	if err != nil {
		return zohoBooksConnection{}, err
	}
	if strings.TrimSpace(req.ClientID) == "" {
		return zohoBooksConnection{}, errors.New("Zoho Books clientId is required")
	}
	if strings.TrimSpace(req.ClientSecret) == "" {
		return zohoBooksConnection{}, errors.New("Zoho Books clientSecret is required")
	}
	if strings.TrimSpace(req.OrganizationID) == "" {
		return zohoBooksConnection{}, errors.New("Zoho Books organizationId is required")
	}
	now := time.Now().UnixMilli()
	s.mu.Lock()
	defer s.mu.Unlock()
	createdAt := now
	if existing, ok := s.zohoBook[connectionID]; ok && existing.CreatedAt != 0 {
		createdAt = existing.CreatedAt
	}
	connection := zohoBooksConnection{
		ConnectionID:   connectionID,
		ClientID:       strings.TrimSpace(req.ClientID),
		ClientSecret:   strings.TrimSpace(req.ClientSecret),
		OrganizationID: strings.TrimSpace(req.OrganizationID),
		CreatedAt:      createdAt,
		UpdatedAt:      now,
	}
	s.zohoBook[connectionID] = connection
	return connection, nil
}

func (s *integrationConnectionStore) listZohoBooks() []zohoBooksConnection {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]zohoBooksConnection, 0, len(s.zohoBook))
	for _, connection := range s.zohoBook {
		result = append(result, connection)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ConnectionID < result[j].ConnectionID })
	return result
}

func (s *integrationConnectionStore) deleteZohoBooks(connectionID string) error {
	connectionID, err := normalizeIntegrationConnectionID(connectionID, "Zoho Books")
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.zohoBook, connectionID)
	return nil
}

func normalizeIntegrationConnectionID(connectionID string, provider string) (string, error) {
	connectionID = strings.TrimSpace(connectionID)
	if connectionID == "" {
		return "", errors.New(provider + " connectionId is required")
	}
	if !safeIntegrationConnectionID.MatchString(connectionID) {
		return "", errors.New(provider + " connectionId must contain only letters, numbers, dot, underscore, or dash")
	}
	return connectionID, nil
}

func normalizeIntegrationLabel(label string, fallback string) string {
	label = strings.TrimSpace(label)
	if label != "" {
		return label
	}
	return fallback
}

var gDriveOAuthPageTemplate = template.Must(template.New("gdrive-oauth").Parse(`<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Google Drive OAuth</title>
  <style>
    :root { color-scheme: light dark; font-family: Inter, ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; }
    body { margin: 0; background: #f7f8fa; color: #111827; }
    main { max-width: 780px; margin: 48px auto; padding: 0 24px; }
    h1 { font-size: 28px; font-weight: 650; margin: 0 0 24px; }
    form { display: grid; gap: 16px; }
    label { display: grid; gap: 6px; font-size: 13px; font-weight: 600; color: #374151; }
    input { font: inherit; padding: 10px 12px; border: 1px solid #cfd6df; border-radius: 6px; background: #fff; color: #111827; }
    button, a.button { width: fit-content; border: 0; border-radius: 6px; background: #2563eb; color: white; padding: 10px 14px; font: inherit; font-weight: 600; text-decoration: none; cursor: pointer; }
    button:disabled { opacity: .55; cursor: not-allowed; }
    .result { display: none; margin-top: 24px; padding: 16px; border: 1px solid #d8dee8; border-radius: 8px; background: #fff; overflow-wrap: anywhere; }
    .error { color: #b91c1c; margin-top: 16px; min-height: 20px; }
    code { display: block; margin: 12px 0; font-size: 13px; line-height: 1.5; }
    @media (prefers-color-scheme: dark) {
      body { background: #0f172a; color: #e5e7eb; }
      label { color: #cbd5e1; }
      input, .result { background: #111827; color: #e5e7eb; border-color: #334155; }
    }
  </style>
</head>
<body>
  <main>
    <h1>Google Drive OAuth</h1>
    <form id="oauth-form">
      <label>Connection ID
        <input name="gdriveConnectionId" value="finance-drive" autocomplete="off" required>
      </label>
      <label>Redirect URI
        <input name="redirectUri" value="http://localhost:8233/integrations/gdrive/callback" autocomplete="off">
      </label>
      <label>Scopes
        <input name="scopes" value="https://www.googleapis.com/auth/drive.readonly" autocomplete="off">
      </label>
      <label>State
        <input name="state" autocomplete="off">
      </label>
      <button type="submit">Generate OAuth URL</button>
    </form>
    <div class="error" id="error"></div>
    <section class="result" id="result">
      <a class="button" id="auth-link" target="_blank" rel="noopener noreferrer">Open Google OAuth</a>
      <code id="auth-url"></code>
    </section>
  </main>
  <script>
    const form = document.getElementById('oauth-form');
    const error = document.getElementById('error');
    const result = document.getElementById('result');
    const authLink = document.getElementById('auth-link');
    const authURL = document.getElementById('auth-url');
    form.addEventListener('submit', async (event) => {
      event.preventDefault();
      error.textContent = '';
      result.style.display = 'none';
      const button = form.querySelector('button');
      button.disabled = true;
      const data = new FormData(form);
      try {
        const response = await fetch('/integrations/gdrive/oauth/generate', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({
            gdriveConnectionId: data.get('gdriveConnectionId'),
            redirectUri: data.get('redirectUri'),
            scopes: String(data.get('scopes') || '').split(/[,\s]+/).filter(Boolean),
            state: data.get('state')
          })
        });
        if (!response.ok) {
          throw new Error(await response.text());
        }
        const payload = await response.json();
        authLink.href = payload.authUrl;
        authURL.textContent = payload.authUrl;
        result.style.display = 'block';
      } catch (err) {
        error.textContent = err.message || String(err);
      } finally {
        button.disabled = false;
      }
    });
  </script>
</body>
</html>`))
