package api

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"roblox-control-tower/backend/internal/models"
	"roblox-control-tower/backend/internal/social"
)

// SetSocialService attaches the Social/Promo service to the HTTP server.
func (s *Server) SetSocialService(svc *social.Service) {
	s.socialSvc = svc
}

func (s *Server) requireSocialService(w http.ResponseWriter) bool {
	if s.socialSvc == nil {
		writeError(w, http.StatusServiceUnavailable, "servicio Social/Promo no inicializado")
		return false
	}
	return true
}

func (s *Server) handleSocialStatus(w http.ResponseWriter, r *http.Request) {
	if !s.requireSocialService(w) {
		return
	}
	st, err := s.socialSvc.Status()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleSocialOAuthYouTubeStart(w http.ResponseWriter, r *http.Request) {
	if !s.requireSocialService(w) {
		return
	}
	projectID := strings.TrimSpace(r.URL.Query().Get("project_id"))
	authURL, err := s.socialSvc.StartYouTubeOAuth(projectID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if r.URL.Query().Get("format") == "json" {
		writeJSON(w, http.StatusOK, map[string]string{"auth_url": authURL})
		return
	}
	http.Redirect(w, r, authURL, http.StatusFound)
}

func (s *Server) handleSocialOAuthYouTubeCallback(w http.ResponseWriter, r *http.Request) {
	if !s.requireSocialService(w) {
		return
	}
	if errParam := strings.TrimSpace(r.URL.Query().Get("error")); errParam != "" {
		renderOAuthResultPage(w, "YouTube", false, "Autorización cancelada o denegada por Google: "+errParam, "")
		return
	}

	state := strings.TrimSpace(r.URL.Query().Get("state"))
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	acc, err := s.socialSvc.HandleYouTubeCallback(r.Context(), state, code)
	if err != nil {
		log.Printf("[social] youtube oauth callback error: %v", err)
		renderOAuthResultPage(w, "YouTube", false, err.Error(), "")
		return
	}
	s.Broadcast("social_updated", acc.ProjectID)
	renderOAuthResultPage(w, "YouTube", true, fmt.Sprintf("Canal conectado: %s", acc.DisplayName), acc.DisplayName)
}

func (s *Server) handleSocialOAuthTikTokStart(w http.ResponseWriter, r *http.Request) {
	if !s.requireSocialService(w) {
		return
	}
	projectID := strings.TrimSpace(r.URL.Query().Get("project_id"))
	authURL, err := s.socialSvc.StartTikTokOAuth(projectID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if r.URL.Query().Get("format") == "json" {
		writeJSON(w, http.StatusOK, map[string]string{"auth_url": authURL})
		return
	}
	http.Redirect(w, r, authURL, http.StatusFound)
}

func (s *Server) handleSocialOAuthTikTokCallback(w http.ResponseWriter, r *http.Request) {
	if !s.requireSocialService(w) {
		return
	}
	if errParam := strings.TrimSpace(r.URL.Query().Get("error")); errParam != "" {
		desc := strings.TrimSpace(r.URL.Query().Get("error_description"))
		msg := "Autorización cancelada o denegada por TikTok: " + errParam
		if desc != "" {
			msg += " (" + desc + ")"
		}
		renderOAuthResultPage(w, "TikTok", false, msg, "")
		return
	}

	state := strings.TrimSpace(r.URL.Query().Get("state"))
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	acc, err := s.socialSvc.HandleTikTokCallback(r.Context(), state, code)
	if err != nil {
		log.Printf("[social] tiktok oauth callback error: %v", err)
		renderOAuthResultPage(w, "TikTok", false, err.Error(), "")
		return
	}
	s.Broadcast("social_updated", acc.ProjectID)
	renderOAuthResultPage(w, "TikTok", true, fmt.Sprintf("Cuenta TikTok conectada: %s", acc.DisplayName), acc.DisplayName)
}

func (s *Server) handleSocialUpdateAccount(w http.ResponseWriter, r *http.Request) {
	if !s.requireSocialService(w) {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "id de cuenta inválido")
		return
	}
	var req struct {
		ProjectID string `json:"project_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	if err := s.store.UpdateSocialAccountProject(id, strings.TrimSpace(req.ProjectID)); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	acc, err := s.store.GetSocialAccount(id)
	if err != nil || acc == nil {
		writeError(w, http.StatusNotFound, "cuenta no encontrada")
		return
	}
	s.Broadcast("social_updated", acc.ProjectID)
	writeJSON(w, http.StatusOK, acc)
}

func (s *Server) handleSocialDeleteAccount(w http.ResponseWriter, r *http.Request) {
	if !s.requireSocialService(w) {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "id de cuenta inválido")
		return
	}
	if err := s.store.DeleteSocialAccount(id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Broadcast("social_updated", "")
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}

func (s *Server) handleSocialUploadMedia(w http.ResponseWriter, r *http.Request) {
	if !s.requireSocialService(w) {
		return
	}
	kind := strings.TrimSpace(r.URL.Query().Get("kind"))
	if kind == "" {
		kind = "video"
	}

	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "se esperaba multipart/form-data con campo 'file'")
		return
	}

	var uploaded *models.SocialMediaUploadResult
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			writeError(w, http.StatusBadRequest, "error leyendo multipart: "+err.Error())
			return
		}
		if part.FormName() == "kind" {
			b, _ := io.ReadAll(io.LimitReader(part, 64))
			_ = part.Close()
			if k := strings.TrimSpace(string(b)); k != "" {
				kind = k
			}
			continue
		}
		if part.FormName() == "file" {
			res, saveErr := s.socialSvc.SaveUploadedMedia(kind, part.FileName(), part)
			_ = part.Close()
			if saveErr != nil {
				writeError(w, http.StatusBadRequest, saveErr.Error())
				return
			}
			uploaded = &res
			break
		}
		_ = part.Close()
	}

	if uploaded == nil {
		writeError(w, http.StatusBadRequest, "no se recibió ningún archivo en el campo 'file'")
		return
	}
	writeJSON(w, http.StatusCreated, uploaded)
}

func (s *Server) handleSocialListProjectMedia(w http.ResponseWriter, r *http.Request) {
	if !s.requireSocialService(w) {
		return
	}
	summary, ok := s.lookupProjectOrError(w, r.PathValue("id"))
	if !ok {
		return
	}
	files := s.socialSvc.ListProjectMarketingMedia(summary.LocalPath)
	writeJSON(w, http.StatusOK, map[string]any{
		"project_id": summary.ID,
		"files":      files,
	})
}

func (s *Server) handleSocialListPosts(w http.ResponseWriter, r *http.Request) {
	if !s.requireSocialService(w) {
		return
	}
	q := r.URL.Query()
	projectID := strings.TrimSpace(q.Get("project_id"))
	platform := strings.TrimSpace(q.Get("platform"))
	status := strings.TrimSpace(q.Get("status"))
	limit, _ := strconv.Atoi(q.Get("limit"))

	posts, err := s.store.ListSocialPosts(projectID, platform, status, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"posts": posts})
}

func (s *Server) handleSocialCreatePost(w http.ResponseWriter, r *http.Request) {
	if !s.requireSocialService(w) {
		return
	}
	var req models.CreateSocialPostRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	post, err := s.socialSvc.CreatePost(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.Broadcast("social_updated", post.ProjectID)

	if post.Status == "uploading" {
		go func(postID int64) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
			defer cancel()
			if err := s.socialSvc.ExecutePost(ctx, postID, func(pid string) {
				s.Broadcast("social_updated", pid)
			}); err != nil {
				log.Printf("[social] upload post #%d failed: %v", postID, err)
			}
		}(post.ID)
	}

	writeJSON(w, http.StatusCreated, post)
}

func (s *Server) handleSocialPublishPost(w http.ResponseWriter, r *http.Request) {
	if !s.requireSocialService(w) {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "id de publicación inválido")
		return
	}
	post, err := s.store.GetSocialPost(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if post == nil {
		writeError(w, http.StatusNotFound, "publicación no encontrada")
		return
	}
	if post.Status == "uploading" {
		writeError(w, http.StatusConflict, "esta publicación ya se está subiendo")
		return
	}

	// If it was saved as draft, choose appropriate upload mode for platform
	if post.PublishMode == "draft" {
		if post.Platform == "youtube" {
			if post.ScheduledAt != nil && post.ScheduledAt.After(time.Now().UTC().Add(1*time.Minute)) {
				post.PublishMode = "youtube_native_schedule"
				post.PrivacyStatus = "private"
			} else {
				post.PublishMode = "publish_now"
			}
		} else {
			post.PublishMode = "tiktok_inbox"
		}
		_ = s.store.UpdateSocialPost(*post)
	}

	go func(postID int64) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		if err := s.socialSvc.ExecutePost(ctx, postID, func(pid string) {
			s.Broadcast("social_updated", pid)
		}); err != nil {
			log.Printf("[social] publish/retry post #%d failed: %v", postID, err)
		}
	}(post.ID)

	writeJSON(w, http.StatusAccepted, map[string]any{
		"status":  "uploading",
		"post_id": post.ID,
	})
}

func (s *Server) handleSocialDeletePost(w http.ResponseWriter, r *http.Request) {
	if !s.requireSocialService(w) {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "id de publicación inválido")
		return
	}
	if err := s.store.DeleteSocialPost(id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Broadcast("social_updated", "")
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}

func renderOAuthResultPage(w http.ResponseWriter, platform string, ok bool, message, channelName string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
	}
	statusTitle := "Conexión completada"
	accent := "#10b981"
	if !ok {
		statusTitle = "Error al conectar " + platform
		accent = "#f43f5e"
	}
	payloadJSON, _ := json.Marshal(map[string]any{
		"type":         "social_oauth_complete",
		"ok":           ok,
		"message":      message,
		"channel_name": channelName,
	})
	fmt.Fprintf(w, `<!doctype html>
<html lang="es">
<head>
<meta charset="utf-8" />
<title>%s — Roblox Control Tower</title>
<style>
  body { margin: 0; font-family: -apple-system, BlinkMacSystemFont, sans-serif; background: #09090b; color: #f4f4f5; display: grid; place-items: center; min-height: 100vh; }
  .card { max-width: 460px; padding: 28px; border-radius: 16px; background: #18181b; border: 1px solid #27272a; text-align: center; }
  h1 { font-size: 18px; margin: 0 0 10px; color: %s; }
  p { font-size: 14px; color: #a1a1aa; line-height: 1.5; }
  a { display: inline-block; margin-top: 16px; padding: 9px 16px; border-radius: 10px; background: #4f46e5; color: #fff; text-decoration: none; font-size: 13px; font-weight: 600; }
</style>
</head>
<body>
  <div class="card">
    <h1>%s</h1>
    <p>%s</p>
    <a href="/?tab=social">Volver a Control Tower</a>
  </div>
  <script>
    try {
      if (window.opener) {
        window.opener.postMessage(%s, "*");
        if (%t) setTimeout(() => window.close(), 1200);
      }
    } catch (e) {}
  </script>
</body>
</html>`, html.EscapeString(statusTitle), accent, html.EscapeString(statusTitle), html.EscapeString(message), string(payloadJSON), ok)
}
