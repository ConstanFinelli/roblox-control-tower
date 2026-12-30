package social

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"roblox-control-tower/backend/internal/db"
	"roblox-control-tower/backend/internal/models"
)

type oauthStateEntry struct {
	Platform     string
	ProjectID    string
	CodeVerifier string
	ExpiresAt    time.Time
}

// Service coordinates OAuth accounts, encrypted token storage, local promo media, and YouTube/TikTok uploads.
type Service struct {
	store    *db.Store
	cipher   *TokenCipher
	youtube  *YouTubeClient
	tiktok   *TikTokClient
	mediaDir string
	rootDir  string

	stateMu sync.Mutex
	states  map[string]oauthStateEntry
}

// NewService constructs a Social Service supporting YouTube (Phase 1) and TikTok (Phase 2).
func NewService(store *db.Store, cipher *TokenCipher, yt *YouTubeClient, tt *TikTokClient, mediaDir, rootDir string) (*Service, error) {
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		return nil, fmt.Errorf("create social media dir: %w", err)
	}
	absMedia, err := filepath.Abs(mediaDir)
	if err != nil {
		return nil, err
	}
	absRoot := rootDir
	if absRoot != "" {
		if r, err := filepath.Abs(absRoot); err == nil {
			absRoot = r
		}
	}
	return &Service{
		store:    store,
		cipher:   cipher,
		youtube:  yt,
		tiktok:   tt,
		mediaDir: absMedia,
		rootDir:  absRoot,
		states:   make(map[string]oauthStateEntry),
	}, nil
}

// Status returns current OAuth configuration and connected accounts.
func (s *Service) Status() (models.SocialStatusResponse, error) {
	accounts, err := s.store.ListSocialAccounts("")
	if err != nil {
		return models.SocialStatusResponse{}, err
	}
	ytRedirect := ""
	if s.youtube != nil {
		ytRedirect = s.youtube.RedirectURI
	}
	ttRedirect := ""
	if s.tiktok != nil {
		ttRedirect = s.tiktok.RedirectURI
	}
	return models.SocialStatusResponse{
		YouTubeConfigured:  s.youtube != nil && s.youtube.IsConfigured(),
		YouTubeRedirectURI: ytRedirect,
		TikTokConfigured:   s.tiktok != nil && s.tiktok.IsConfigured(),
		TikTokRedirectURI:  ttRedirect,
		MediaDir:           s.mediaDir,
		Accounts:           accounts,
	}, nil
}

// StartYouTubeOAuth generates a CSRF state token and returns the Google OAuth URL.
func (s *Service) StartYouTubeOAuth(projectID string) (string, error) {
	if s.youtube == nil || !s.youtube.IsConfigured() {
		return "", errors.New("configurá YOUTUBE_CLIENT_ID y YOUTUBE_CLIENT_SECRET en .env y reiniciá Control Tower")
	}
	buf := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", err
	}
	state := hex.EncodeToString(buf)

	s.stateMu.Lock()
	now := time.Now()
	for k, v := range s.states {
		if now.After(v.ExpiresAt) {
			delete(s.states, k)
		}
	}
	s.states[state] = oauthStateEntry{
		Platform:  "youtube",
		ProjectID: strings.TrimSpace(projectID),
		ExpiresAt: now.Add(10 * time.Minute),
	}
	s.stateMu.Unlock()

	return s.youtube.BuildAuthURL(state)
}

// HandleYouTubeCallback validates state, exchanges the auth code, fetches channel metadata, and stores encrypted tokens.
func (s *Service) HandleYouTubeCallback(ctx context.Context, state, code string) (models.SocialAccount, error) {
	s.stateMu.Lock()
	entry, ok := s.states[state]
	delete(s.states, state)
	s.stateMu.Unlock()

	if !ok || time.Now().After(entry.ExpiresAt) || entry.Platform != "youtube" {
		return models.SocialAccount{}, errors.New("estado OAuth inválido o expirado; intentá conectar de nuevo")
	}
	if strings.TrimSpace(code) == "" {
		return models.SocialAccount{}, errors.New("falta el código de autorización de Google")
	}

	tokens, err := s.youtube.ExchangeCode(ctx, code)
	if err != nil {
		return models.SocialAccount{}, err
	}
	channel, err := s.youtube.FetchMyChannel(ctx, tokens.AccessToken)
	if err != nil {
		return models.SocialAccount{}, err
	}

	accessEnc, err := s.cipher.Encrypt(tokens.AccessToken)
	if err != nil {
		return models.SocialAccount{}, err
	}
	refreshEnc, err := s.cipher.Encrypt(tokens.RefreshToken)
	if err != nil {
		return models.SocialAccount{}, err
	}

	var expiresAt *time.Time
	if tokens.ExpiresIn > 0 {
		t := time.Now().UTC().Add(time.Duration(tokens.ExpiresIn) * time.Second)
		expiresAt = &t
	}

	return s.store.UpsertSocialAccount(models.SocialAccount{
		Platform:        "youtube",
		ProjectID:       entry.ProjectID,
		ExternalID:      channel.ID,
		DisplayName:     channel.Title,
		Handle:          channel.Handle,
		AvatarURL:       channel.AvatarURL,
		Scopes:          tokens.Scope,
		AccessTokenEnc:  accessEnc,
		RefreshTokenEnc: refreshEnc,
		TokenExpiresAt:  expiresAt,
		Status:          "connected",
	})
}

// StartTikTokOAuth generates CSRF state + PKCE verifier and returns the TikTok OAuth v2 URL.
func (s *Service) StartTikTokOAuth(projectID string) (string, error) {
	if s.tiktok == nil || !s.tiktok.IsConfigured() {
		return "", errors.New("configurá TIKTOK_CLIENT_KEY y TIKTOK_CLIENT_SECRET en .env y reiniciá Control Tower")
	}
	stateBuf := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, stateBuf); err != nil {
		return "", err
	}
	verifierBuf := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, verifierBuf); err != nil {
		return "", err
	}
	state := hex.EncodeToString(stateBuf)
	verifier := hex.EncodeToString(verifierBuf)

	s.stateMu.Lock()
	now := time.Now()
	for k, v := range s.states {
		if now.After(v.ExpiresAt) {
			delete(s.states, k)
		}
	}
	s.states[state] = oauthStateEntry{
		Platform:     "tiktok",
		ProjectID:    strings.TrimSpace(projectID),
		CodeVerifier: verifier,
		ExpiresAt:    now.Add(10 * time.Minute),
	}
	s.stateMu.Unlock()

	return s.tiktok.BuildAuthURL(state, verifier)
}

// HandleTikTokCallback validates state, exchanges code+PKCE verifier, fetches profile info, and persists encrypted tokens.
func (s *Service) HandleTikTokCallback(ctx context.Context, state, code string) (models.SocialAccount, error) {
	s.stateMu.Lock()
	entry, ok := s.states[state]
	delete(s.states, state)
	s.stateMu.Unlock()

	if !ok || time.Now().After(entry.ExpiresAt) || entry.Platform != "tiktok" {
		return models.SocialAccount{}, errors.New("estado OAuth de TikTok inválido o expirado; intentá conectar de nuevo")
	}
	if strings.TrimSpace(code) == "" {
		return models.SocialAccount{}, errors.New("falta el código de autorización de TikTok")
	}

	tokens, err := s.tiktok.ExchangeCode(ctx, code, entry.CodeVerifier)
	if err != nil {
		return models.SocialAccount{}, err
	}
	userInfo, err := s.tiktok.FetchUserInfo(ctx, tokens.AccessToken)
	if err != nil {
		// Fall back gracefully if user.info.basic wasn't returned completely
		if tokens.OpenID == "" {
			return models.SocialAccount{}, err
		}
		userInfo = TikTokUserInfo{
			OpenID:      tokens.OpenID,
			DisplayName: "TikTok " + tokens.OpenID[:minInt(8, len(tokens.OpenID))],
		}
	}
	externalID := userInfo.OpenID
	if externalID == "" {
		externalID = tokens.OpenID
	}

	accessEnc, err := s.cipher.Encrypt(tokens.AccessToken)
	if err != nil {
		return models.SocialAccount{}, err
	}
	refreshEnc, err := s.cipher.Encrypt(tokens.RefreshToken)
	if err != nil {
		return models.SocialAccount{}, err
	}

	var expiresAt *time.Time
	if tokens.ExpiresIn > 0 {
		t := time.Now().UTC().Add(time.Duration(tokens.ExpiresIn) * time.Second)
		expiresAt = &t
	}

	return s.store.UpsertSocialAccount(models.SocialAccount{
		Platform:        "tiktok",
		ProjectID:       entry.ProjectID,
		ExternalID:      externalID,
		DisplayName:     userInfo.DisplayName,
		Handle:          userInfo.Username,
		AvatarURL:       userInfo.AvatarURL,
		Scopes:          tokens.Scope,
		AccessTokenEnc:  accessEnc,
		RefreshTokenEnc: refreshEnc,
		TokenExpiresAt:  expiresAt,
		Status:          "connected",
	})
}

// SaveUploadedMedia streams an uploaded video or thumbnail safely into data/social_media/.
func (s *Service) SaveUploadedMedia(kind, origFilename string, r io.Reader) (models.SocialMediaUploadResult, error) {
	if kind != "video" && kind != "thumbnail" {
		return models.SocialMediaUploadResult{}, errors.New("kind debe ser 'video' o 'thumbnail'")
	}
	ext := strings.ToLower(filepath.Ext(origFilename))
	if kind == "video" {
		switch ext {
		case ".mp4", ".mov", ".webm", ".mkv", ".m4v":
		default:
			return models.SocialMediaUploadResult{}, fmt.Errorf("formato de video no soportado (%s); usá .mp4, .mov, .webm o .mkv", ext)
		}
	} else {
		switch ext {
		case ".png", ".jpg", ".jpeg", ".webp":
		default:
			return models.SocialMediaUploadResult{}, fmt.Errorf("formato de miniatura no soportado (%s); usá .png, .jpg o .webp", ext)
		}
	}

	safeBase := sanitizeFilename(strings.TrimSuffix(filepath.Base(origFilename), ext))
	randBuf := make([]byte, 4)
	_, _ = io.ReadFull(rand.Reader, randBuf)
	storedName := fmt.Sprintf("%s_%s_%s%s", time.Now().UTC().Format("20060102-150405"), hex.EncodeToString(randBuf), safeBase, ext)
	dstPath := filepath.Join(s.mediaDir, storedName)

	f, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return models.SocialMediaUploadResult{}, err
	}

	maxBytes := int64(2 * 1024 * 1024 * 1024) // 2 GB video limit
	if kind == "thumbnail" {
		maxBytes = 4 * 1024 * 1024 // 4 MB thumbnail limit (YouTube max is 2 MB; warn/enforce cleanly)
	}
	n, copyErr := io.Copy(f, io.LimitReader(r, maxBytes+1))
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(dstPath)
		return models.SocialMediaUploadResult{}, copyErr
	}
	if closeErr != nil {
		_ = os.Remove(dstPath)
		return models.SocialMediaUploadResult{}, closeErr
	}
	if n == 0 {
		_ = os.Remove(dstPath)
		return models.SocialMediaUploadResult{}, errors.New("archivo vacío")
	}
	if n > maxBytes {
		_ = os.Remove(dstPath)
		return models.SocialMediaUploadResult{}, fmt.Errorf("archivo excede el límite permitido (%d MB)", maxBytes/(1024*1024))
	}

	return models.SocialMediaUploadResult{
		Kind:      kind,
		Path:      dstPath,
		Filename:  filepath.Base(origFilename),
		SizeBytes: n,
	}, nil
}

// ValidateMediaPath ensures media/thumbnail paths only come from data/social_media/ or a project's assets/exports/marketing/.
func (s *Service) ValidateMediaPath(p string) (string, int64, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", 0, errors.New("ruta de archivo vacía")
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", 0, err
	}
	info, err := os.Stat(abs)
	if err != nil || info.IsDir() {
		return "", 0, fmt.Errorf("archivo no encontrado: %s", p)
	}

	if isSubPath(s.mediaDir, abs) {
		return abs, info.Size(), nil
	}

	// Allow files inside any known project's assets/exports/marketing/
	projects, err := s.store.ListProjectSummaries()
	if err == nil {
		for _, proj := range projects {
			mktDir := filepath.Join(proj.LocalPath, "assets", "exports", "marketing")
			if isSubPath(mktDir, abs) {
				return abs, info.Size(), nil
			}
		}
	}

	return "", 0, errors.New("ruta de media fuera de carpetas permitidas (data/social_media o assets/exports/marketing)")
}

// ListProjectMarketingMedia lists videos and thumbnails inside a project's assets/exports/marketing/ directory.
func (s *Service) ListProjectMarketingMedia(projectLocalPath string) []models.ProjectMarketingFile {
	mktDir := filepath.Join(projectLocalPath, "assets", "exports", "marketing")
	entries, err := os.ReadDir(mktDir)
	if err != nil {
		return []models.ProjectMarketingFile{}
	}
	out := make([]models.ProjectMarketingFile, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		kind := ""
		switch ext {
		case ".mp4", ".mov", ".webm", ".mkv", ".m4v":
			kind = "video"
		case ".png", ".jpg", ".jpeg", ".webp":
			kind = "thumbnail"
		default:
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, models.ProjectMarketingFile{
			Kind:      kind,
			Path:      filepath.Join(mktDir, e.Name()),
			Filename:  e.Name(),
			SizeBytes: info.Size(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind > out[j].Kind // video before thumbnail
		}
		return out[i].Filename < out[j].Filename
	})
	return out
}

// CreatePost validates and persists a social post.
func (s *Service) CreatePost(req models.CreateSocialPostRequest) (models.SocialPost, error) {
	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" {
		return models.SocialPost{}, errors.New("el título es obligatorio")
	}
	if req.AccountID <= 0 {
		return models.SocialPost{}, errors.New("seleccioná una cuenta conectada")
	}
	acc, err := s.store.GetSocialAccount(req.AccountID)
	if err != nil {
		return models.SocialPost{}, err
	}
	if acc == nil {
		return models.SocialPost{}, errors.New("cuenta social no encontrada")
	}
	if acc.Platform != "youtube" && acc.Platform != "tiktok" {
		return models.SocialPost{}, fmt.Errorf("plataforma no soportada: %q", acc.Platform)
	}
	if acc.Platform == "youtube" && len([]rune(req.Title)) > 100 {
		return models.SocialPost{}, errors.New("el título de YouTube no puede superar los 100 caracteres")
	}
	if acc.Platform == "tiktok" && len([]rune(req.Title)) > 2200 {
		return models.SocialPost{}, errors.New("el caption de TikTok no puede superar los 2200 caracteres")
	}

	mediaPath, sizeBytes, err := s.ValidateMediaPath(req.MediaPath)
	if err != nil {
		return models.SocialPost{}, err
	}
	thumbPath := ""
	if strings.TrimSpace(req.ThumbnailPath) != "" {
		tp, _, err := s.ValidateMediaPath(req.ThumbnailPath)
		if err != nil {
			return models.SocialPost{}, fmt.Errorf("miniatura inválida: %w", err)
		}
		thumbPath = tp
	}

	mode := strings.TrimSpace(req.PublishMode)
	if mode == "" {
		mode = "draft"
	}

	var scheduledAt *time.Time
	if strings.TrimSpace(req.ScheduledAt) != "" {
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(req.ScheduledAt))
		if err != nil {
			return models.SocialPost{}, fmt.Errorf("scheduled_at debe ser ISO 8601 (RFC3339): %w", err)
		}
		utc := parsed.UTC()
		scheduledAt = &utc
	}

	status := "draft"
	if acc.Platform == "youtube" {
		switch mode {
		case "draft":
			status = "draft"
		case "publish_now":
			status = "uploading"
		case "youtube_native_schedule":
			if scheduledAt == nil {
				return models.SocialPost{}, errors.New("indicá fecha y hora de publicación para programar en YouTube")
			}
			if !scheduledAt.After(time.Now().UTC().Add(1 * time.Minute)) {
				return models.SocialPost{}, errors.New("la fecha programada debe estar al menos 2 minutos en el futuro")
			}
			status = "uploading"
		case "worker_schedule":
			if scheduledAt == nil {
				return models.SocialPost{}, errors.New("indicá fecha y hora de publicación para worker_schedule")
			}
			if scheduledAt.After(time.Now().UTC()) {
				status = "scheduled"
			} else {
				status = "uploading"
			}
		default:
			return models.SocialPost{}, fmt.Errorf("publish_mode inválido para YouTube: %s", mode)
		}
	} else {
		// TikTok: no native schedule field -> future posts run via local Scheduler Worker.
		switch mode {
		case "draft":
			status = "draft"
		case "publish_now":
			status = "uploading"
		case "worker_schedule":
			if scheduledAt == nil {
				return models.SocialPost{}, errors.New("indicá fecha y hora para programar en TikTok (worker local)")
			}
			if !scheduledAt.After(time.Now().UTC()) {
				return models.SocialPost{}, errors.New("la fecha programada debe estar en el futuro")
			}
			status = "scheduled"
		case "tiktok_inbox":
			if scheduledAt != nil && scheduledAt.After(time.Now().UTC()) {
				status = "scheduled"
			} else {
				status = "uploading"
			}
		default:
			return models.SocialPost{}, fmt.Errorf("publish_mode inválido para TikTok: %s (usá draft, tiktok_inbox, publish_now o worker_schedule)", mode)
		}
	}

	privacy := req.PrivacyStatus
	if privacy != "public" && privacy != "unlisted" && privacy != "private" && privacy != "friends" && privacy != "followers" {
		privacy = "private"
	}
	if acc.Platform == "youtube" && mode == "youtube_native_schedule" {
		// YouTube enforces private until publishAt.
		privacy = "private"
	}

	filename := strings.TrimSpace(req.MediaFilename)
	if filename == "" {
		filename = filepath.Base(mediaPath)
	}
	if req.MediaSizeBytes > 0 && sizeBytes == 0 {
		sizeBytes = req.MediaSizeBytes
	}

	cleanTags := make([]string, 0, len(req.Tags))
	for _, t := range req.Tags {
		t = strings.TrimSpace(t)
		if t != "" {
			cleanTags = append(cleanTags, t)
		}
	}

	return s.store.CreateSocialPost(models.SocialPost{
		ProjectID:      strings.TrimSpace(req.ProjectID),
		AccountID:      acc.ID,
		Platform:       acc.Platform,
		Title:          req.Title,
		Description:    req.Description,
		Tags:           cleanTags,
		CategoryID:     req.CategoryID,
		PrivacyStatus:  privacy,
		MadeForKids:    req.MadeForKids,
		PublishMode:    mode,
		MediaPath:      mediaPath,
		MediaFilename:  filename,
		MediaSizeBytes: sizeBytes,
		ThumbnailPath:  thumbPath,
		ScheduledAt:    scheduledAt,
		Status:         status,
	})
}

// ExecutePost uploads a post to YouTube or TikTok and updates SQLite status.
func (s *Service) ExecutePost(ctx context.Context, postID int64, onChange func(projectID string)) error {
	post, err := s.store.GetSocialPost(postID)
	if err != nil {
		return err
	}
	if post == nil {
		return errors.New("publicación no encontrada")
	}
	if post.Platform != "youtube" && post.Platform != "tiktok" {
		return fmt.Errorf("plataforma no soportada: %q", post.Platform)
	}

	post.Status = "uploading"
	post.ErrorMessage = ""
	if err := s.store.UpdateSocialPost(*post); err != nil {
		return err
	}
	if onChange != nil {
		onChange(post.ProjectID)
	}

	fail := func(cause error) error {
		post.Status = "failed"
		post.ErrorMessage = cause.Error()
		_ = s.store.UpdateSocialPost(*post)
		if onChange != nil {
			onChange(post.ProjectID)
		}
		return cause
	}

	acc, err := s.store.GetSocialAccount(post.AccountID)
	if err != nil || acc == nil {
		return fail(errors.New("cuenta social no encontrada"))
	}

	if post.Platform == "tiktok" {
		if s.tiktok == nil || !s.tiktok.IsConfigured() {
			return fail(errors.New("TikTok OAuth no configurado en .env"))
		}
		accessToken, err := s.ensureValidTikTokToken(ctx, acc)
		if err != nil {
			return fail(err)
		}
		caption := buildTikTokCaption(post.Title, post.Description, post.Tags)
		uploadRes, err := s.tiktok.UploadVideo(ctx, accessToken, TikTokUploadParams{
			Caption:       caption,
			PrivacyStatus: post.PrivacyStatus,
			InboxOnly:     post.PublishMode == "tiktok_inbox",
			MediaPath:     post.MediaPath,
		})
		if err != nil {
			return fail(err)
		}
		now := time.Now().UTC()
		post.RemoteVideoID = uploadRes.PublishID
		post.Status = "published"
		post.PublishedAt = &now
		if acc.Handle != "" {
			post.RemoteURL = "https://www.tiktok.com/" + strings.TrimPrefix(acc.Handle, "/")
		}
		post.ErrorMessage = uploadRes.Notice
		if err := s.store.UpdateSocialPost(*post); err != nil {
			return err
		}
		if onChange != nil {
			onChange(post.ProjectID)
		}
		return nil
	}

	accessToken, err := s.ensureValidYouTubeToken(ctx, acc)
	if err != nil {
		return fail(err)
	}

	var publishAt *time.Time
	if post.PublishMode == "youtube_native_schedule" && post.ScheduledAt != nil {
		t := post.ScheduledAt.UTC()
		publishAt = &t
	}

	uploadRes, err := s.youtube.UploadVideo(ctx, accessToken, UploadVideoParams{
		Title:         post.Title,
		Description:   post.Description,
		Tags:          post.Tags,
		CategoryID:    post.CategoryID,
		PrivacyStatus: post.PrivacyStatus,
		MadeForKids:   post.MadeForKids,
		PublishAt:     publishAt,
		MediaPath:     post.MediaPath,
		ThumbnailPath: post.ThumbnailPath,
	})
	if err != nil {
		return fail(err)
	}

	now := time.Now().UTC()
	post.RemoteVideoID = uploadRes.VideoID
	post.RemoteURL = uploadRes.URL
	if publishAt != nil && publishAt.After(now) {
		post.Status = "scheduled"
	} else {
		post.Status = "published"
		post.PublishedAt = &now
	}
	if uploadRes.ThumbnailWarning != "" {
		post.ErrorMessage = "Video subido OK, pero la miniatura falló: " + uploadRes.ThumbnailWarning
	} else {
		post.ErrorMessage = ""
	}
	if err := s.store.UpdateSocialPost(*post); err != nil {
		return err
	}
	if onChange != nil {
		onChange(post.ProjectID)
	}
	return nil
}

func (s *Service) ensureValidTikTokToken(ctx context.Context, acc *models.SocialAccount) (string, error) {
	accessToken, err := s.cipher.Decrypt(acc.AccessTokenEnc)
	if err != nil {
		return "", fmt.Errorf("no se pudo descifrar access_token de TikTok: %w", err)
	}
	needsRefresh := accessToken == "" || acc.TokenExpiresAt == nil || time.Now().UTC().Add(2*time.Minute).After(*acc.TokenExpiresAt)
	if !needsRefresh {
		return accessToken, nil
	}
	refreshToken, err := s.cipher.Decrypt(acc.RefreshTokenEnc)
	if err != nil {
		return "", fmt.Errorf("no se pudo descifrar refresh_token de TikTok: %w", err)
	}
	refreshed, err := s.tiktok.RefreshAccessToken(ctx, refreshToken)
	if err != nil {
		_ = s.store.UpdateSocialAccountTokens(acc.ID, acc.AccessTokenEnc, "", acc.TokenExpiresAt, "expired")
		return "", fmt.Errorf("falló la renovación del token de TikTok (reconectá la cuenta): %w", err)
	}
	accessEnc, err := s.cipher.Encrypt(refreshed.AccessToken)
	if err != nil {
		return "", err
	}
	refreshEnc := ""
	if refreshed.RefreshToken != "" {
		refreshEnc, err = s.cipher.Encrypt(refreshed.RefreshToken)
		if err != nil {
			return "", err
		}
	}
	var expiresAt *time.Time
	if refreshed.ExpiresIn > 0 {
		t := time.Now().UTC().Add(time.Duration(refreshed.ExpiresIn) * time.Second)
		expiresAt = &t
	}
	if err := s.store.UpdateSocialAccountTokens(acc.ID, accessEnc, refreshEnc, expiresAt, "connected"); err != nil {
		return "", err
	}
	return refreshed.AccessToken, nil
}

func buildTikTokCaption(title, description string, tags []string) string {
	parts := make([]string, 0, 3)
	if t := strings.TrimSpace(title); t != "" {
		parts = append(parts, t)
	}
	if d := strings.TrimSpace(description); d != "" {
		parts = append(parts, d)
	}
	if len(tags) > 0 {
		hashes := make([]string, 0, len(tags))
		for _, tag := range tags {
			clean := strings.TrimLeft(strings.ReplaceAll(strings.TrimSpace(tag), " ", ""), "#")
			if clean != "" {
				hashes = append(hashes, "#"+clean)
			}
		}
		if len(hashes) > 0 {
			parts = append(parts, strings.Join(hashes, " "))
		}
	}
	caption := strings.Join(parts, "\n")
	runes := []rune(caption)
	if len(runes) > 2200 {
		return string(runes[:2200])
	}
	return caption
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (s *Service) ensureValidYouTubeToken(ctx context.Context, acc *models.SocialAccount) (string, error) {
	accessToken, err := s.cipher.Decrypt(acc.AccessTokenEnc)
	if err != nil {
		return "", fmt.Errorf("no se pudo descifrar access_token: %w", err)
	}
	needsRefresh := accessToken == "" || acc.TokenExpiresAt == nil || time.Now().UTC().Add(2*time.Minute).After(*acc.TokenExpiresAt)
	if !needsRefresh {
		return accessToken, nil
	}

	refreshToken, err := s.cipher.Decrypt(acc.RefreshTokenEnc)
	if err != nil {
		return "", fmt.Errorf("no se pudo descifrar refresh_token: %w", err)
	}
	refreshed, err := s.youtube.RefreshAccessToken(ctx, refreshToken)
	if err != nil {
		_ = s.store.UpdateSocialAccountTokens(acc.ID, acc.AccessTokenEnc, "", acc.TokenExpiresAt, "expired")
		return "", fmt.Errorf("falló la renovación del token de YouTube (reconectá el canal): %w", err)
	}
	accessEnc, err := s.cipher.Encrypt(refreshed.AccessToken)
	if err != nil {
		return "", err
	}
	refreshEnc := ""
	if refreshed.RefreshToken != "" {
		refreshEnc, err = s.cipher.Encrypt(refreshed.RefreshToken)
		if err != nil {
			return "", err
		}
	}
	var expiresAt *time.Time
	if refreshed.ExpiresIn > 0 {
		t := time.Now().UTC().Add(time.Duration(refreshed.ExpiresIn) * time.Second)
		expiresAt = &t
	}
	if err := s.store.UpdateSocialAccountTokens(acc.ID, accessEnc, refreshEnc, expiresAt, "connected"); err != nil {
		return "", err
	}
	return refreshed.AccessToken, nil
}

func sanitizeFilename(name string) string {
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	res := strings.Trim(b.String(), "_")
	if res == "" {
		return "media"
	}
	if len(res) > 48 {
		res = res[:48]
	}
	return res
}

func isSubPath(baseDir, candidate string) bool {
	absBase, err1 := filepath.Abs(baseDir)
	absCand, err2 := filepath.Abs(candidate)
	if err1 != nil || err2 != nil {
		return false
	}
	rel, err := filepath.Rel(absBase, absCand)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
