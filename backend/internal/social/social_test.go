package social

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"roblox-control-tower/backend/internal/db"
	"roblox-control-tower/backend/internal/models"
)

func TestTokenCipher_RoundTripAndPersistence(t *testing.T) {
	keyFile := filepath.Join(t.TempDir(), ".social_key")
	c1, err := NewTokenCipher("", keyFile)
	if err != nil {
		t.Fatalf("NewTokenCipher(file): %v", err)
	}
	enc, err := c1.Encrypt("ya29.super-secret-token")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if strings.Contains(enc, "super-secret") {
		t.Fatalf("encrypted output leaked plaintext: %s", enc)
	}

	// Reload from the persisted key file and decrypt
	c2, err := NewTokenCipher("", keyFile)
	if err != nil {
		t.Fatalf("reload NewTokenCipher: %v", err)
	}
	plain, err := c2.Decrypt(enc)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if plain != "ya29.super-secret-token" {
		t.Fatalf("got %q, want %q", plain, "ya29.super-secret-token")
	}

	info, err := os.Stat(keyFile)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 permissions on key file, got %o", info.Mode().Perm())
	}
}

func TestYouTubeOAuthAndScheduledResumableUpload(t *testing.T) {
	var (
		gotInitPayload  map[string]any
		gotVideoBytes   []byte
		gotThumbVideoID string
		refreshCalled   bool
	)

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/token":
			_ = r.ParseForm()
			if r.Form.Get("grant_type") == "refresh_token" {
				refreshCalled = true
				_ = json.NewEncoder(w).Encode(map[string]any{
					"access_token": "fresh-access-token",
					"expires_in":   3600,
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token":  "initial-access-token",
				"refresh_token": "my-refresh-token",
				"expires_in":    1, // force expired so ExecutePost triggers refresh
				"scope":         YouTubeScopes,
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/channels":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []map[string]any{
					{
						"id": "UC_TEST_123",
						"snippet": map[string]any{
							"title":     "EcoForge Official",
							"customUrl": "@ecoforge",
							"thumbnails": map[string]any{
								"medium": map[string]any{"url": "https://img.example/avatar.png"},
							},
						},
					},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/upload/videos":
			if r.Header.Get("Authorization") != "Bearer fresh-access-token" {
				http.Error(w, "expected refreshed token", http.StatusUnauthorized)
				return
			}
			_ = json.NewDecoder(r.Body).Decode(&gotInitPayload)
			w.Header().Set("Location", srv.URL+"/upload/session/abc")
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPut && r.URL.Path == "/upload/session/abc":
			gotVideoBytes, _ = io.ReadAll(r.Body)
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "YT_VID_999"})
		case r.Method == http.MethodPost && r.URL.Path == "/upload/thumbnails/set":
			gotThumbVideoID = r.URL.Query().Get("videoId")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"items":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	store, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	cipher, err := NewTokenCipher("test-master-secret", "")
	if err != nil {
		t.Fatal(err)
	}
	yt := NewYouTubeClient("cid", "csecret", "http://localhost:8090/api/social/oauth/youtube/callback")
	yt.TokenURL = srv.URL + "/token"
	yt.APIBaseURL = srv.URL + "/api"
	yt.UploadBaseURL = srv.URL + "/upload"
	yt.HTTPClient = srv.Client()

	mediaDir := filepath.Join(t.TempDir(), "social_media")
	svc, err := NewService(store, cipher, yt, nil, mediaDir, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	// 1. OAuth start + callback
	authURL, err := svc.StartYouTubeOAuth("ecoforge")
	if err != nil {
		t.Fatalf("StartYouTubeOAuth: %v", err)
	}
	parsedAuth, err := url.Parse(authURL)
	if err != nil {
		t.Fatal(err)
	}
	state := parsedAuth.Query().Get("state")
	if state == "" {
		t.Fatalf("missing OAuth state in %s", authURL)
	}

	acc, err := svc.HandleYouTubeCallback(context.Background(), state, "mock-code")
	if err != nil {
		t.Fatalf("HandleYouTubeCallback: %v", err)
	}
	if acc.DisplayName != "EcoForge Official" || acc.ExternalID != "UC_TEST_123" {
		t.Fatalf("unexpected account: %+v", acc)
	}

	// Verify encrypted tokens are omitted from JSON serialization
	accJSON, _ := json.Marshal(acc)
	if strings.Contains(string(accJSON), "initial-access-token") || strings.Contains(string(accJSON), "my-refresh-token") {
		t.Fatalf("JSON leaked OAuth tokens: %s", string(accJSON))
	}

	// 2. Upload local media + thumbnail
	vidRes, err := svc.SaveUploadedMedia("video", "trailer.mp4", bytes.NewReader([]byte("FAKE_MP4_PAYLOAD")))
	if err != nil {
		t.Fatalf("SaveUploadedMedia video: %v", err)
	}
	thumbRes, err := svc.SaveUploadedMedia("thumbnail", "thumb.png", bytes.NewReader([]byte("FAKE_PNG")))
	if err != nil {
		t.Fatalf("SaveUploadedMedia thumb: %v", err)
	}

	// Disallowed path outside mediaDir / project marketing must fail
	if _, _, err := svc.ValidateMediaPath("/etc/hosts"); err == nil {
		t.Fatalf("expected error for disallowed media path")
	}

	// 3. Create natively scheduled YouTube post
	future := time.Now().UTC().Add(3 * time.Hour).Truncate(time.Second)
	post, err := svc.CreatePost(models.CreateSocialPostRequest{
		ProjectID:     "ecoforge",
		AccountID:     acc.ID,
		Title:         "Nuevo Trailer EcoForge",
		Description:   "Probá el juego hoy",
		Tags:          []string{"roblox", "ecoforge"},
		CategoryID:    "20",
		PrivacyStatus: "public", // must be forced to private by YouTube publishAt rule
		MadeForKids:   false,
		PublishMode:   "youtube_native_schedule",
		MediaPath:     vidRes.Path,
		MediaFilename: vidRes.Filename,
		ThumbnailPath: thumbRes.Path,
		ScheduledAt:   future.Format(time.RFC3339),
	})
	if err != nil {
		t.Fatalf("CreatePost: %v", err)
	}

	// Force token expiry and execute upload
	if err := svc.ExecutePost(context.Background(), post.ID, nil); err != nil {
		t.Fatalf("ExecutePost: %v", err)
	}

	if !refreshCalled {
		t.Fatalf("expected expired access token to trigger refresh_token exchange")
	}
	if string(gotVideoBytes) != "FAKE_MP4_PAYLOAD" {
		t.Fatalf("uploaded video bytes mismatch: %q", string(gotVideoBytes))
	}
	if gotThumbVideoID != "YT_VID_999" {
		t.Fatalf("expected thumbnail upload for YT_VID_999, got %q", gotThumbVideoID)
	}

	statusMap, _ := gotInitPayload["status"].(map[string]any)
	if statusMap["privacyStatus"] != "private" {
		t.Fatalf("expected privacyStatus=private for scheduled video, got %v", statusMap["privacyStatus"])
	}
	if statusMap["publishAt"] != future.Format(time.RFC3339) {
		t.Fatalf("expected publishAt=%s, got %v", future.Format(time.RFC3339), statusMap["publishAt"])
	}

	updated, err := store.GetSocialPost(post.ID)
	if err != nil || updated == nil {
		t.Fatalf("GetSocialPost: %v", err)
	}
	if updated.Status != "scheduled" || updated.RemoteVideoID != "YT_VID_999" || updated.RemoteURL != "https://youtu.be/YT_VID_999" {
		t.Fatalf("unexpected final post state: %+v", updated)
	}
}

func TestTikTokOAuth_DirectPostClamp_InboxAndSchedulerWorker(t *testing.T) {
	var (
		gotDirectPrivacy string
		gotInboxCalled   bool
		gotContentRange  string
		gotVideoBytes    []byte
	)

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v2/oauth/token/":
			_ = r.ParseForm()
			if r.Form.Get("grant_type") == "authorization_code" && r.Form.Get("code_verifier") == "" {
				http.Error(w, "missing PKCE code_verifier", http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"open_id":       "tt_open_42",
				"access_token":  "tt-access-token",
				"refresh_token": "tt-refresh-token",
				"expires_in":    3600,
				"scope":         DefaultTikTokScopes,
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v2/user/info/":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{
					"user": map[string]any{
						"open_id":      "tt_open_42",
						"display_name": "GolTycoon Clips",
						"username":     "goltycoon",
						"avatar_url":   "https://img.example/tt.png",
					},
				},
				"error": map[string]any{"code": "ok"},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/v2/post/publish/creator_info/query/":
			// Simulate unaudited TikTok app: only SELF_ONLY allowed
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{
					"privacy_level_options":      []string{"SELF_ONLY"},
					"max_video_post_duration_sec": 600,
				},
				"error": map[string]any{"code": "ok"},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/v2/post/publish/video/init/":
			var body struct {
				PostInfo struct {
					PrivacyLevel string `json:"privacy_level"`
				} `json:"post_info"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			gotDirectPrivacy = body.PostInfo.PrivacyLevel
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{
					"publish_id": "pub_direct_1",
					"upload_url": srv.URL + "/upload/chunk",
				},
				"error": map[string]any{"code": "ok"},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/v2/post/publish/inbox/video/init/":
			gotInboxCalled = true
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{
					"publish_id": "pub_inbox_1",
					"upload_url": srv.URL + "/upload/chunk",
				},
				"error": map[string]any{"code": "ok"},
			})
		case r.Method == http.MethodPut && r.URL.Path == "/upload/chunk":
			gotContentRange = r.Header.Get("Content-Range")
			gotVideoBytes, _ = io.ReadAll(r.Body)
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodPost && r.URL.Path == "/v2/post/publish/status/fetch/":
			var req struct {
				PublishID string `json:"publish_id"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			st := "PUBLISH_COMPLETE"
			if req.PublishID == "pub_inbox_1" {
				st = "SEND_TO_USER_INBOX"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data":  map[string]any{"status": st},
				"error": map[string]any{"code": "ok"},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	store, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	cipher, err := NewTokenCipher("tt-secret", "")
	if err != nil {
		t.Fatal(err)
	}
	tt := NewTikTokClient("tt_key", "tt_secret", "http://localhost:8090/api/social/oauth/tiktok/callback", "")
	tt.TokenURL = srv.URL + "/v2/oauth/token/"
	tt.APIBaseURL = srv.URL + "/v2"
	tt.HTTPClient = srv.Client()
	tt.PollInterval = 1 * time.Millisecond

	svc, err := NewService(store, cipher, nil, tt, filepath.Join(t.TempDir(), "social_media"), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	// 1. OAuth PKCE flow
	authURL, err := svc.StartTikTokOAuth("goltycoon")
	if err != nil {
		t.Fatalf("StartTikTokOAuth: %v", err)
	}
	u, err := url.Parse(authURL)
	if err != nil {
		t.Fatal(err)
	}
	challenge := u.Query().Get("code_challenge")
	if len(challenge) != 64 || u.Query().Get("code_challenge_method") != "S256" {
		t.Fatalf("expected 64-char hex PKCE code_challenge for TikTok Desktop, got %q in %s", challenge, authURL)
	}
	acc, err := svc.HandleTikTokCallback(context.Background(), u.Query().Get("state"), "tt-auth-code")
	if err != nil {
		t.Fatalf("HandleTikTokCallback: %v", err)
	}
	if acc.Platform != "tiktok" || acc.Handle != "@goltycoon" {
		t.Fatalf("unexpected TikTok account: %+v", acc)
	}

	vid, err := svc.SaveUploadedMedia("video", "clip.mp4", bytes.NewReader([]byte("TIKTOK_VIDEO_DATA")))
	if err != nil {
		t.Fatal(err)
	}

	// 2. Worker-scheduled Direct Post (simulate due timestamp in SQLite)
	past := time.Now().UTC().Add(-1 * time.Minute)
	schedPost, err := store.CreateSocialPost(models.SocialPost{
		ProjectID:      "goltycoon",
		AccountID:      acc.ID,
		Platform:       "tiktok",
		Title:          "Golazo en GolTycoon",
		Tags:           []string{"roblox", "goltycoon"},
		PrivacyStatus:  "public", // should clamp to SELF_ONLY
		PublishMode:    "worker_schedule",
		MediaPath:      vid.Path,
		MediaFilename:  vid.Filename,
		MediaSizeBytes: vid.SizeBytes,
		ScheduledAt:    &past,
		Status:         "scheduled",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Also insert a YouTube native-scheduled post in the past to verify worker ignores it
	_, err = store.CreateSocialPost(models.SocialPost{
		ProjectID:      "goltycoon",
		AccountID:      acc.ID,
		Platform:       "youtube",
		Title:          "YT Native Already Uploaded",
		PublishMode:    "youtube_native_schedule",
		MediaPath:      vid.Path,
		MediaFilename:  vid.Filename,
		MediaSizeBytes: vid.SizeBytes,
		ScheduledAt:    &past,
		Status:         "scheduled",
	})
	if err != nil {
		t.Fatal(err)
	}

	processed := svc.RunDueScheduledPosts(context.Background(), nil)
	if processed != 1 {
		t.Fatalf("expected scheduler worker to process exactly 1 post, got %d", processed)
	}
	if gotDirectPrivacy != "SELF_ONLY" {
		t.Fatalf("expected privacy to clamp to SELF_ONLY, got %q", gotDirectPrivacy)
	}
	if gotContentRange != "bytes 0-16/17" || string(gotVideoBytes) != "TIKTOK_VIDEO_DATA" {
		t.Fatalf("unexpected chunk upload: range=%q bytes=%q", gotContentRange, string(gotVideoBytes))
	}

	afterSched, err := store.GetSocialPost(schedPost.ID)
	if err != nil || afterSched == nil {
		t.Fatal(err)
	}
	if afterSched.Status != "published" || afterSched.RemoteVideoID != "pub_direct_1" {
		t.Fatalf("unexpected scheduled TikTok post result: %+v", afterSched)
	}

	// 3. Immediate TikTok Inbox upload
	inboxPost, err := svc.CreatePost(models.CreateSocialPostRequest{
		ProjectID:     "goltycoon",
		AccountID:     acc.ID,
		Title:         "Borrador para poner música trending",
		PublishMode:   "tiktok_inbox",
		MediaPath:     vid.Path,
		MediaFilename: vid.Filename,
	})
	if err != nil {
		t.Fatalf("CreatePost inbox: %v", err)
	}
	if err := svc.ExecutePost(context.Background(), inboxPost.ID, nil); err != nil {
		t.Fatalf("ExecutePost inbox: %v", err)
	}
	if !gotInboxCalled {
		t.Fatalf("expected TikTok inbox init endpoint to be called")
	}
}
