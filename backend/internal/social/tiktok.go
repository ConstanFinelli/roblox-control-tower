package social

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	defaultTikTokAuthURL  = "https://www.tiktok.com/v2/auth/authorize/"
	defaultTikTokTokenURL = "https://open.tiktokapis.com/v2/oauth/token/"
	defaultTikTokAPIBase  = "https://open.tiktokapis.com/v2"
	DefaultTikTokScopes   = "user.info.basic,video.upload,video.publish"
	tiktokSingleChunkMax  = 64 * 1024 * 1024 // 64 MB max single chunk per TikTok spec
	tiktokMultiChunkSize  = 10 * 1024 * 1024 // 10 MB chunk size for files > 64 MB
)

// TikTokClient implements TikTok OAuth v2 (PKCE) and Content Posting API v2 (Inbox + Direct Post).
type TikTokClient struct {
	ClientKey    string
	ClientSecret string
	RedirectURI  string
	Scopes       string
	AuthBaseURL  string
	TokenURL     string
	APIBaseURL   string
	HTTPClient   *http.Client
	PollInterval time.Duration
	PollAttempts int
}

// NewTikTokClient constructs a TikTokClient from environment credentials.
func NewTikTokClient(clientKey, clientSecret, redirectURI, scopes string) *TikTokClient {
	sc := strings.TrimSpace(scopes)
	if sc == "" {
		sc = DefaultTikTokScopes
	}
	return &TikTokClient{
		ClientKey:    strings.TrimSpace(clientKey),
		ClientSecret: strings.TrimSpace(clientSecret),
		RedirectURI:  strings.TrimSpace(redirectURI),
		Scopes:       sc,
		AuthBaseURL:  defaultTikTokAuthURL,
		TokenURL:     defaultTikTokTokenURL,
		APIBaseURL:   defaultTikTokAPIBase,
		HTTPClient:   &http.Client{Timeout: 30 * time.Minute},
		PollInterval: 3 * time.Second,
		PollAttempts: 30,
	}
}

// IsConfigured reports whether TikTok OAuth credentials are present.
func (c *TikTokClient) IsConfigured() bool {
	return c != nil && c.ClientKey != "" && c.ClientSecret != ""
}

// BuildAuthURL constructs TikTok OAuth v2 consent URL using S256 PKCE.
func (c *TikTokClient) BuildAuthURL(state, codeVerifier string) (string, error) {
	if !c.IsConfigured() {
		return "", errors.New("faltan TIKTOK_CLIENT_KEY y TIKTOK_CLIENT_SECRET en .env")
	}
	u, err := url.Parse(c.AuthBaseURL)
	if err != nil {
		return "", err
	}
	// TikTok Desktop Login Kit requires lowercase HEX-encoded SHA-256 for code_challenge (not base64url).
	sum := sha256.Sum256([]byte(codeVerifier))
	challenge := hex.EncodeToString(sum[:])

	q := u.Query()
	q.Set("client_key", c.ClientKey)
	q.Set("response_type", "code")
	q.Set("scope", c.Scopes)
	q.Set("redirect_uri", c.RedirectURI)
	q.Set("state", state)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// TikTokTokens represents the token response from TikTok OAuth v2.
type TikTokTokens struct {
	OpenID           string `json:"open_id"`
	Scope            string `json:"scope"`
	AccessToken      string `json:"access_token"`
	ExpiresIn        int    `json:"expires_in"`
	RefreshToken     string `json:"refresh_token"`
	RefreshExpiresIn int    `json:"refresh_expires_in"`
	TokenType        string `json:"token_type"`
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

// ExchangeCode exchanges an authorization code + PKCE verifier for TikTok tokens.
func (c *TikTokClient) ExchangeCode(ctx context.Context, code, codeVerifier string) (TikTokTokens, error) {
	form := url.Values{
		"client_key":    {c.ClientKey},
		"client_secret": {c.ClientSecret},
		"code":          {code},
		"grant_type":    {"authorization_code"},
		"redirect_uri":  {c.RedirectURI},
		"code_verifier": {codeVerifier},
	}
	return c.postTokenForm(ctx, form)
}

// RefreshAccessToken exchanges a refresh token for a fresh access token.
func (c *TikTokClient) RefreshAccessToken(ctx context.Context, refreshToken string) (TikTokTokens, error) {
	if refreshToken == "" {
		return TikTokTokens{}, errors.New("la cuenta no tiene refresh_token; volvé a conectar TikTok")
	}
	form := url.Values{
		"client_key":    {c.ClientKey},
		"client_secret": {c.ClientSecret},
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
	}
	return c.postTokenForm(ctx, form)
}

func (c *TikTokClient) postTokenForm(ctx context.Context, form url.Values) (TikTokTokens, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return TikTokTokens{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return TikTokTokens{}, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return TikTokTokens{}, fmt.Errorf("tiktok oauth HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var tokens TikTokTokens
	if err := json.Unmarshal(body, &tokens); err != nil {
		return TikTokTokens{}, fmt.Errorf("parse tiktok tokens: %w", err)
	}
	if tokens.Error != "" {
		return TikTokTokens{}, fmt.Errorf("tiktok oauth %s: %s", tokens.Error, tokens.ErrorDescription)
	}
	if tokens.AccessToken == "" {
		return TikTokTokens{}, errors.New("tiktok oauth no devolvió access_token")
	}
	return tokens, nil
}

// TikTokUserInfo describes the authenticated TikTok account.
type TikTokUserInfo struct {
	OpenID      string
	DisplayName string
	Username    string
	AvatarURL   string
}

// FetchUserInfo fetches basic profile info for the connected TikTok account.
func (c *TikTokClient) FetchUserInfo(ctx context.Context, accessToken string) (TikTokUserInfo, error) {
	endpoint := strings.TrimRight(c.APIBaseURL, "/") + "/user/info/?fields=open_id,avatar_url,display_name,username"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return TikTokUserInfo{}, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return TikTokUserInfo{}, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return TikTokUserInfo{}, fmt.Errorf("tiktok user.info HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed struct {
		Data struct {
			User struct {
				OpenID      string `json:"open_id"`
				DisplayName string `json:"display_name"`
				Username    string `json:"username"`
				AvatarURL   string `json:"avatar_url"`
			} `json:"user"`
		} `json:"data"`
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return TikTokUserInfo{}, fmt.Errorf("parse tiktok user.info: %w", err)
	}
	if parsed.Error.Code != "" && parsed.Error.Code != "ok" {
		return TikTokUserInfo{}, fmt.Errorf("tiktok user.info %s: %s", parsed.Error.Code, parsed.Error.Message)
	}
	u := parsed.Data.User
	name := u.DisplayName
	if name == "" {
		name = u.Username
	}
	if name == "" {
		name = "TikTok Creator"
	}
	handle := u.Username
	if handle != "" && !strings.HasPrefix(handle, "@") {
		handle = "@" + handle
	}
	return TikTokUserInfo{
		OpenID:      u.OpenID,
		DisplayName: name,
		Username:    handle,
		AvatarURL:   u.AvatarURL,
	}, nil
}

// TikTokCreatorInfo holds posting constraints returned by creator_info/query.
type TikTokCreatorInfo struct {
	PrivacyLevelOptions []string
	MaxVideoDurationSec int
}

// QueryCreatorInfo calls /post/publish/creator_info/query/ before Direct Post.
func (c *TikTokClient) QueryCreatorInfo(ctx context.Context, accessToken string) (TikTokCreatorInfo, error) {
	endpoint := strings.TrimRight(c.APIBaseURL, "/") + "/post/publish/creator_info/query/"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader([]byte("{}")))
	if err != nil {
		return TikTokCreatorInfo{}, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return TikTokCreatorInfo{}, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return TikTokCreatorInfo{}, fmt.Errorf("tiktok creator_info HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed struct {
		Data struct {
			PrivacyLevelOptions []string `json:"privacy_level_options"`
			MaxVideoDurationSec int      `json:"max_video_post_duration_sec"`
		} `json:"data"`
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return TikTokCreatorInfo{}, err
	}
	if parsed.Error.Code != "" && parsed.Error.Code != "ok" {
		return TikTokCreatorInfo{}, fmt.Errorf("tiktok creator_info %s: %s", parsed.Error.Code, parsed.Error.Message)
	}
	return TikTokCreatorInfo{
		PrivacyLevelOptions: parsed.Data.PrivacyLevelOptions,
		MaxVideoDurationSec: parsed.Data.MaxVideoDurationSec,
	}, nil
}

// TikTokUploadParams defines metadata and mode for uploading a video to TikTok.
type TikTokUploadParams struct {
	Caption       string
	PrivacyStatus string // "public" | "unlisted" | "private"
	InboxOnly     bool   // true => /inbox/video/init/ (drafts); false => /video/init/ (Direct Post)
	MediaPath     string
}

// TikTokUploadResult captures publish_id, final status, and any informational note (e.g. clamped privacy).
type TikTokUploadResult struct {
	PublishID string
	Status    string
	Notice    string
}

// UploadVideo executes TikTok Content Posting API FILE_UPLOAD flow (Inbox or Direct Post) and polls status.
func (c *TikTokClient) UploadVideo(ctx context.Context, accessToken string, params TikTokUploadParams) (TikTokUploadResult, error) {
	info, err := os.Stat(params.MediaPath)
	if err != nil {
		return TikTokUploadResult{}, fmt.Errorf("archivo de video no encontrado: %w", err)
	}
	size := info.Size()
	if info.IsDir() || size == 0 {
		return TikTokUploadResult{}, errors.New("archivo de video vacío o inválido")
	}

	chunkSize, totalChunks := computeTikTokChunks(size)
	sourceInfo := map[string]any{
		"source":            "FILE_UPLOAD",
		"video_size":        size,
		"chunk_size":        chunkSize,
		"total_chunk_count": totalChunks,
	}

	var (
		initEndpoint string
		payload      map[string]any
		notice       string
	)

	if params.InboxOnly {
		initEndpoint = strings.TrimRight(c.APIBaseURL, "/") + "/post/publish/inbox/video/init/"
		payload = map[string]any{
			"source_info": sourceInfo,
		}
		notice = "Enviado al Inbox de borradores de TikTok (abrí la app de TikTok para terminar de publicar)."
	} else {
		privacyLevel := mapPrivacyToTikTok(params.PrivacyStatus)
		if creatorInfo, err := c.QueryCreatorInfo(ctx, accessToken); err == nil && len(creatorInfo.PrivacyLevelOptions) > 0 {
			if !containsString(creatorInfo.PrivacyLevelOptions, privacyLevel) {
				fallback := "SELF_ONLY"
				if !containsString(creatorInfo.PrivacyLevelOptions, fallback) {
					fallback = creatorInfo.PrivacyLevelOptions[0]
				}
				notice = fmt.Sprintf("Privacidad ajustada a %s según permisos del creador/app (solicitada: %s).", fallback, privacyLevel)
				privacyLevel = fallback
			}
		}

		initEndpoint = strings.TrimRight(c.APIBaseURL, "/") + "/post/publish/video/init/"
		payload = map[string]any{
			"post_info": map[string]any{
				"title":           strings.TrimSpace(params.Caption),
				"privacy_level":   privacyLevel,
				"disable_duet":    false,
				"disable_comment": false,
				"disable_stitch":  false,
			},
			"source_info": sourceInfo,
		}
	}

	metaBytes, err := json.Marshal(payload)
	if err != nil {
		return TikTokUploadResult{}, err
	}

	initReq, err := http.NewRequestWithContext(ctx, http.MethodPost, initEndpoint, bytes.NewReader(metaBytes))
	if err != nil {
		return TikTokUploadResult{}, err
	}
	initReq.Header.Set("Authorization", "Bearer "+accessToken)
	initReq.Header.Set("Content-Type", "application/json; charset=UTF-8")

	initResp, err := c.httpClient().Do(initReq)
	if err != nil {
		return TikTokUploadResult{}, fmt.Errorf("tiktok init upload: %w", err)
	}
	initBody, _ := io.ReadAll(io.LimitReader(initResp.Body, 1<<20))
	_ = initResp.Body.Close()

	if initResp.StatusCode >= 300 {
		return TikTokUploadResult{}, fmt.Errorf("tiktok init HTTP %d: %s", initResp.StatusCode, strings.TrimSpace(string(initBody)))
	}

	var initParsed struct {
		Data struct {
			PublishID string `json:"publish_id"`
			UploadURL string `json:"upload_url"`
		} `json:"data"`
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(initBody, &initParsed); err != nil {
		return TikTokUploadResult{}, fmt.Errorf("parse tiktok init response: %w", err)
	}
	if initParsed.Error.Code != "" && initParsed.Error.Code != "ok" {
		return TikTokUploadResult{}, fmt.Errorf("tiktok init %s: %s", initParsed.Error.Code, initParsed.Error.Message)
	}
	if initParsed.Data.PublishID == "" || initParsed.Data.UploadURL == "" {
		return TikTokUploadResult{}, errors.New("tiktok no devolvió publish_id o upload_url")
	}

	// Stream chunks to upload_url with Content-Range
	if err := c.uploadFileChunks(ctx, initParsed.Data.UploadURL, params.MediaPath, size, chunkSize, totalChunks); err != nil {
		return TikTokUploadResult{}, err
	}

	// Poll publish status
	finalStatus, failReason, err := c.pollPublishStatus(ctx, accessToken, initParsed.Data.PublishID)
	if err != nil {
		return TikTokUploadResult{}, err
	}
	if finalStatus == "FAILED" {
		if failReason == "" {
			failReason = "TikTok rechazó el procesamiento del video"
		}
		return TikTokUploadResult{}, fmt.Errorf("tiktok publish FAILED: %s", failReason)
	}

	return TikTokUploadResult{
		PublishID: initParsed.Data.PublishID,
		Status:    finalStatus,
		Notice:    notice,
	}, nil
}

func (c *TikTokClient) uploadFileChunks(ctx context.Context, uploadURL, mediaPath string, totalSize, chunkSize int64, totalChunks int) error {
	f, err := os.Open(mediaPath)
	if err != nil {
		return err
	}
	defer f.Close()

	contentType := detectMediaMime(mediaPath, "video/mp4")
	var offset int64 = 0
	for i := 0; i < totalChunks; i++ {
		length := chunkSize
		if i == totalChunks-1 || offset+length > totalSize {
			length = totalSize - offset
		}
		section := io.NewSectionReader(f, offset, length)
		req, err := http.NewRequestWithContext(ctx, http.MethodPut, uploadURL, section)
		if err != nil {
			return err
		}
		req.ContentLength = length
		req.Header.Set("Content-Type", contentType)
		req.Header.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", offset, offset+length-1, totalSize))

		resp, err := c.httpClient().Do(req)
		if err != nil {
			return fmt.Errorf("tiktok chunk %d/%d: %w", i+1, totalChunks, err)
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
		_ = resp.Body.Close()
		if resp.StatusCode >= 300 {
			return fmt.Errorf("tiktok chunk %d/%d HTTP %d: %s", i+1, totalChunks, resp.StatusCode, strings.TrimSpace(string(body)))
		}
		offset += length
	}
	return nil
}

func (c *TikTokClient) pollPublishStatus(ctx context.Context, accessToken, publishID string) (string, string, error) {
	endpoint := strings.TrimRight(c.APIBaseURL, "/") + "/post/publish/status/fetch/"
	attempts := c.PollAttempts
	if attempts <= 0 {
		attempts = 15
	}
	interval := c.PollInterval
	if interval <= 0 {
		interval = 2 * time.Second
	}

	reqBody, _ := json.Marshal(map[string]string{"publish_id": publishID})
	lastStatus := "PROCESSING_UPLOAD"
	for i := 0; i < attempts; i++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(reqBody))
		if err != nil {
			return "", "", err
		}
		req.Header.Set("Authorization", "Bearer "+accessToken)
		req.Header.Set("Content-Type", "application/json; charset=UTF-8")

		resp, err := c.httpClient().Do(req)
		if err != nil {
			return "", "", err
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
		if resp.StatusCode >= 300 {
			return "", "", fmt.Errorf("tiktok status/fetch HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
		}

		var parsed struct {
			Data struct {
				Status     string `json:"status"`
				FailReason string `json:"fail_reason"`
			} `json:"data"`
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(body, &parsed); err != nil {
			return "", "", err
		}
		if parsed.Error.Code != "" && parsed.Error.Code != "ok" {
			return "", "", fmt.Errorf("tiktok status %s: %s", parsed.Error.Code, parsed.Error.Message)
		}

		lastStatus = parsed.Data.Status
		switch lastStatus {
		case "PUBLISH_COMPLETE", "SEND_TO_USER_INBOX":
			return lastStatus, "", nil
		case "FAILED":
			return "FAILED", parsed.Data.FailReason, nil
		}

		select {
		case <-ctx.Done():
			return lastStatus, "", ctx.Err()
		case <-time.After(interval):
		}
	}
	return lastStatus, "", nil
}

func computeTikTokChunks(totalSize int64) (int64, int) {
	if totalSize <= tiktokSingleChunkMax {
		return totalSize, 1
	}
	// Per TikTok spec: total_chunk_count = floor(video_size / chunk_size), with final chunk holding remainder (< 128 MB).
	count := int(totalSize / tiktokMultiChunkSize)
	if count < 1 {
		return totalSize, 1
	}
	return tiktokMultiChunkSize, count
}

func mapPrivacyToTikTok(privacy string) string {
	switch strings.ToLower(strings.TrimSpace(privacy)) {
	case "public", "public_to_everyone":
		return "PUBLIC_TO_EVERYONE"
	case "unlisted", "friends", "mutual_follow_friends":
		return "MUTUAL_FOLLOW_FRIENDS"
	case "followers", "follower_of_creator":
		return "FOLLOWER_OF_CREATOR"
	default:
		return "SELF_ONLY"
	}
}

func containsString(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

func (c *TikTokClient) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: 30 * time.Minute}
}
