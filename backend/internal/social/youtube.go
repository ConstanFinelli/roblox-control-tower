package social

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	defaultYouTubeAuthURL   = "https://accounts.google.com/o/oauth2/v2/auth"
	defaultYouTubeTokenURL  = "https://oauth2.googleapis.com/token"
	defaultYouTubeAPIBase   = "https://www.googleapis.com/youtube/v3"
	defaultYouTubeUploadURL = "https://www.googleapis.com/upload/youtube/v3"
	YouTubeScopes           = "https://www.googleapis.com/auth/youtube.upload https://www.googleapis.com/auth/youtube.readonly"
)

// YouTubeClient encapsulates YouTube Data API v3 OAuth and resumable uploads.
type YouTubeClient struct {
	ClientID      string
	ClientSecret  string
	RedirectURI   string
	AuthBaseURL   string
	TokenURL      string
	APIBaseURL    string
	UploadBaseURL string
	HTTPClient    *http.Client
}

// NewYouTubeClient constructs a YouTubeClient from environment credentials.
func NewYouTubeClient(clientID, clientSecret, redirectURI string) *YouTubeClient {
	return &YouTubeClient{
		ClientID:      strings.TrimSpace(clientID),
		ClientSecret:  strings.TrimSpace(clientSecret),
		RedirectURI:   strings.TrimSpace(redirectURI),
		AuthBaseURL:   defaultYouTubeAuthURL,
		TokenURL:      defaultYouTubeTokenURL,
		APIBaseURL:    defaultYouTubeAPIBase,
		UploadBaseURL: defaultYouTubeUploadURL,
		HTTPClient:    &http.Client{Timeout: 30 * time.Minute},
	}
}

// IsConfigured reports whether YouTube OAuth client credentials are present.
func (c *YouTubeClient) IsConfigured() bool {
	return c != nil && c.ClientID != "" && c.ClientSecret != ""
}

// BuildAuthURL constructs the Google OAuth 2.0 consent URL for YouTube uploads.
func (c *YouTubeClient) BuildAuthURL(state string) (string, error) {
	if !c.IsConfigured() {
		return "", errors.New("faltan YOUTUBE_CLIENT_ID y YOUTUBE_CLIENT_SECRET en .env")
	}
	u, err := url.Parse(c.AuthBaseURL)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("client_id", c.ClientID)
	q.Set("redirect_uri", c.RedirectURI)
	q.Set("response_type", "code")
	q.Set("scope", YouTubeScopes)
	q.Set("access_type", "offline")
	q.Set("prompt", "consent")
	q.Set("include_granted_scopes", "true")
	q.Set("state", state)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// OAuthTokens holds tokens returned by Google's OAuth token endpoint.
type OAuthTokens struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	Scope        string `json:"scope"`
	TokenType    string `json:"token_type"`
}

// ExchangeCode exchanges an authorization code for access and refresh tokens.
func (c *YouTubeClient) ExchangeCode(ctx context.Context, code string) (OAuthTokens, error) {
	form := url.Values{
		"code":          {code},
		"client_id":     {c.ClientID},
		"client_secret": {c.ClientSecret},
		"redirect_uri":  {c.RedirectURI},
		"grant_type":    {"authorization_code"},
	}
	return c.postTokenForm(ctx, form)
}

// RefreshAccessToken exchanges a refresh token for a fresh access token.
func (c *YouTubeClient) RefreshAccessToken(ctx context.Context, refreshToken string) (OAuthTokens, error) {
	if refreshToken == "" {
		return OAuthTokens{}, errors.New("la cuenta no tiene refresh_token; volvé a conectar el canal de YouTube")
	}
	form := url.Values{
		"refresh_token": {refreshToken},
		"client_id":     {c.ClientID},
		"client_secret": {c.ClientSecret},
		"grant_type":    {"refresh_token"},
	}
	return c.postTokenForm(ctx, form)
}

func (c *YouTubeClient) postTokenForm(ctx context.Context, form url.Values) (OAuthTokens, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return OAuthTokens{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return OAuthTokens{}, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return OAuthTokens{}, fmt.Errorf("google oauth HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var tokens OAuthTokens
	if err := json.Unmarshal(body, &tokens); err != nil {
		return OAuthTokens{}, fmt.Errorf("parse oauth tokens: %w", err)
	}
	if tokens.AccessToken == "" {
		return OAuthTokens{}, errors.New("google oauth no devolvió access_token")
	}
	return tokens, nil
}

// ChannelInfo describes the authenticated YouTube channel.
type ChannelInfo struct {
	ID        string
	Title     string
	Handle    string
	AvatarURL string
}

// FetchMyChannel calls channels.list?part=snippet&mine=true to identify the connected channel.
func (c *YouTubeClient) FetchMyChannel(ctx context.Context, accessToken string) (ChannelInfo, error) {
	endpoint := strings.TrimRight(c.APIBaseURL, "/") + "/channels?part=snippet&mine=true"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return ChannelInfo{}, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return ChannelInfo{}, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return ChannelInfo{}, fmt.Errorf("youtube channels.list HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed struct {
		Items []struct {
			ID      string `json:"id"`
			Snippet struct {
				Title      string `json:"title"`
				CustomURL  string `json:"customUrl"`
				Thumbnails struct {
					Default struct {
						URL string `json:"url"`
					} `json:"default"`
					Medium struct {
						URL string `json:"url"`
					} `json:"medium"`
				} `json:"thumbnails"`
			} `json:"snippet"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return ChannelInfo{}, fmt.Errorf("parse channels.list: %w", err)
	}
	if len(parsed.Items) == 0 {
		return ChannelInfo{}, errors.New("la cuenta de Google seleccionada no tiene ningún canal de YouTube creado")
	}
	item := parsed.Items[0]
	avatar := item.Snippet.Thumbnails.Medium.URL
	if avatar == "" {
		avatar = item.Snippet.Thumbnails.Default.URL
	}
	return ChannelInfo{
		ID:        item.ID,
		Title:     item.Snippet.Title,
		Handle:    item.Snippet.CustomURL,
		AvatarURL: avatar,
	}, nil
}

// UploadVideoParams holds metadata and file paths for uploading a video to YouTube.
type UploadVideoParams struct {
	Title         string
	Description   string
	Tags          []string
	CategoryID    string
	PrivacyStatus string
	MadeForKids   bool
	PublishAt     *time.Time // When set, YouTube requires privacyStatus="private" and publishes automatically at PublishAt.
	MediaPath     string
	ThumbnailPath string
}

// UploadVideoResult captures the uploaded YouTube video ID, URL, and any non-fatal thumbnail warning.
type UploadVideoResult struct {
	VideoID          string
	URL              string
	ThumbnailWarning string
}

// UploadVideo performs a resumable video upload via YouTube Data API v3 and optionally sets a custom thumbnail.
func (c *YouTubeClient) UploadVideo(ctx context.Context, accessToken string, params UploadVideoParams) (UploadVideoResult, error) {
	info, err := os.Stat(params.MediaPath)
	if err != nil {
		return UploadVideoResult{}, fmt.Errorf("no se encontró el archivo de video: %w", err)
	}
	if info.IsDir() || info.Size() == 0 {
		return UploadVideoResult{}, errors.New("el archivo de video está vacío o es un directorio")
	}

	contentType := detectMediaMime(params.MediaPath, "video/mp4")
	categoryID := params.CategoryID
	if categoryID == "" {
		categoryID = "20" // Gaming
	}
	privacy := params.PrivacyStatus
	if privacy == "" {
		privacy = "private"
	}

	statusPayload := map[string]any{
		"privacyStatus":           privacy,
		"selfDeclaredMadeForKids": params.MadeForKids,
	}
	if params.PublishAt != nil {
		// YouTube Data API v3 requires privacyStatus=private when publishAt is specified.
		statusPayload["privacyStatus"] = "private"
		statusPayload["publishAt"] = params.PublishAt.UTC().Format(time.RFC3339)
	}

	snippetPayload := map[string]any{
		"title":       params.Title,
		"description": params.Description,
		"categoryId":  categoryID,
	}
	if len(params.Tags) > 0 {
		snippetPayload["tags"] = params.Tags
	}

	metaBody, err := json.Marshal(map[string]any{
		"snippet": snippetPayload,
		"status":  statusPayload,
	})
	if err != nil {
		return UploadVideoResult{}, err
	}

	// Step 1: Initiate resumable upload session
	initURL := strings.TrimRight(c.UploadBaseURL, "/") + "/videos?uploadType=resumable&part=snippet,status"
	initReq, err := http.NewRequestWithContext(ctx, http.MethodPost, initURL, bytes.NewReader(metaBody))
	if err != nil {
		return UploadVideoResult{}, err
	}
	initReq.Header.Set("Authorization", "Bearer "+accessToken)
	initReq.Header.Set("Content-Type", "application/json; charset=UTF-8")
	initReq.Header.Set("X-Upload-Content-Length", strconv.FormatInt(info.Size(), 10))
	initReq.Header.Set("X-Upload-Content-Type", contentType)

	initResp, err := c.httpClient().Do(initReq)
	if err != nil {
		return UploadVideoResult{}, fmt.Errorf("iniciar subida resumable: %w", err)
	}
	initBody, _ := io.ReadAll(io.LimitReader(initResp.Body, 1<<20))
	_ = initResp.Body.Close()

	if initResp.StatusCode >= 300 {
		return UploadVideoResult{}, fmt.Errorf("youtube init upload HTTP %d: %s", initResp.StatusCode, strings.TrimSpace(string(initBody)))
	}
	uploadURL := initResp.Header.Get("Location")
	if uploadURL == "" {
		return UploadVideoResult{}, errors.New("youtube no devolvió header Location para la sesión resumable")
	}

	// Step 2: Stream video bytes from disk to upload session URL
	f, err := os.Open(params.MediaPath)
	if err != nil {
		return UploadVideoResult{}, fmt.Errorf("abrir video: %w", err)
	}
	defer f.Close()

	putReq, err := http.NewRequestWithContext(ctx, http.MethodPut, uploadURL, f)
	if err != nil {
		return UploadVideoResult{}, err
	}
	putReq.ContentLength = info.Size()
	putReq.Header.Set("Authorization", "Bearer "+accessToken)
	putReq.Header.Set("Content-Type", contentType)

	putResp, err := c.httpClient().Do(putReq)
	if err != nil {
		return UploadVideoResult{}, fmt.Errorf("subir archivo a youtube: %w", err)
	}
	putBody, _ := io.ReadAll(io.LimitReader(putResp.Body, 2<<20))
	_ = putResp.Body.Close()

	if putResp.StatusCode >= 300 {
		return UploadVideoResult{}, fmt.Errorf("youtube upload HTTP %d: %s", putResp.StatusCode, strings.TrimSpace(string(putBody)))
	}

	var uploaded struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(putBody, &uploaded); err != nil || uploaded.ID == "" {
		return UploadVideoResult{}, fmt.Errorf("respuesta inválida de youtube al finalizar subida: %s", strings.TrimSpace(string(putBody)))
	}

	res := UploadVideoResult{
		VideoID: uploaded.ID,
		URL:     "https://youtu.be/" + uploaded.ID,
	}

	// Step 3: Optional custom thumbnail
	if strings.TrimSpace(params.ThumbnailPath) != "" {
		if thumbErr := c.uploadThumbnail(ctx, accessToken, uploaded.ID, params.ThumbnailPath); thumbErr != nil {
			res.ThumbnailWarning = thumbErr.Error()
		}
	}

	return res, nil
}

func (c *YouTubeClient) uploadThumbnail(ctx context.Context, accessToken, videoID, thumbPath string) error {
	info, err := os.Stat(thumbPath)
	if err != nil {
		return fmt.Errorf("miniatura no encontrada: %w", err)
	}
	f, err := os.Open(thumbPath)
	if err != nil {
		return err
	}
	defer f.Close()

	endpoint := fmt.Sprintf("%s/thumbnails/set?videoId=%s", strings.TrimRight(c.UploadBaseURL, "/"), url.QueryEscape(videoID))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, f)
	if err != nil {
		return err
	}
	req.ContentLength = info.Size()
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", detectMediaMime(thumbPath, "image/png"))

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return err
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	_ = resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("miniatura rechazada (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func (c *YouTubeClient) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: 30 * time.Minute}
}

func detectMediaMime(path, fallback string) string {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".mp4", ".m4v":
		return "video/mp4"
	case ".mov":
		return "video/quicktime"
	case ".webm":
		return "video/webm"
	case ".mkv":
		return "video/x-matroska"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	}
	if m := mime.TypeByExtension(ext); m != "" {
		return m
	}
	return fallback
}
