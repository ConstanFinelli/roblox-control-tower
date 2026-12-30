package db

import (
	"database/sql"
	"encoding/json"
	"time"

	"roblox-control-tower/backend/internal/models"
)

// UpsertSocialAccount inserts or updates a social account keyed by (platform, external_id).
func (s *Store) UpsertSocialAccount(a models.SocialAccount) (models.SocialAccount, error) {
	now := time.Now().UTC()
	if a.CreatedAt.IsZero() {
		a.CreatedAt = now
	}
	a.UpdatedAt = now
	if a.Status == "" {
		a.Status = "connected"
	}

	_, err := s.conn.Exec(`
INSERT INTO social_accounts (
	platform, project_id, external_id, display_name, handle, avatar_url, scopes,
	access_token_enc, refresh_token_enc, token_expires_at, status, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(platform, external_id) DO UPDATE SET
	display_name = excluded.display_name,
	handle = excluded.handle,
	avatar_url = excluded.avatar_url,
	scopes = excluded.scopes,
	access_token_enc = excluded.access_token_enc,
	refresh_token_enc = CASE WHEN excluded.refresh_token_enc != '' THEN excluded.refresh_token_enc ELSE social_accounts.refresh_token_enc END,
	token_expires_at = excluded.token_expires_at,
	status = excluded.status,
	updated_at = excluded.updated_at
`, a.Platform, a.ProjectID, a.ExternalID, a.DisplayName, a.Handle, a.AvatarURL, a.Scopes,
		a.AccessTokenEnc, a.RefreshTokenEnc, a.TokenExpiresAt, a.Status, a.CreatedAt, a.UpdatedAt)
	if err != nil {
		return a, err
	}

	var id int64
	if err := s.conn.QueryRow(`SELECT id FROM social_accounts WHERE platform = ? AND external_id = ?`, a.Platform, a.ExternalID).Scan(&id); err != nil {
		return a, err
	}
	got, err := s.GetSocialAccount(id)
	if err != nil || got == nil {
		return a, err
	}
	return *got, nil
}

// ListSocialAccounts returns connected accounts, optionally filtered by platform.
func (s *Store) ListSocialAccounts(platform string) ([]models.SocialAccount, error) {
	query := `
SELECT id, platform, project_id, external_id, display_name, handle, avatar_url, scopes,
       access_token_enc, refresh_token_enc, token_expires_at, status, created_at, updated_at
FROM social_accounts`
	var args []any
	if platform != "" {
		query += ` WHERE platform = ?`
		args = append(args, platform)
	}
	query += ` ORDER BY platform ASC, display_name ASC`

	rows, err := s.conn.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.SocialAccount, 0)
	for rows.Next() {
		a, err := scanSocialAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// GetSocialAccount fetches a single social account by ID.
func (s *Store) GetSocialAccount(id int64) (*models.SocialAccount, error) {
	row := s.conn.QueryRow(`
SELECT id, platform, project_id, external_id, display_name, handle, avatar_url, scopes,
       access_token_enc, refresh_token_enc, token_expires_at, status, created_at, updated_at
FROM social_accounts
WHERE id = ?
`, id)
	a, err := scanSocialAccount(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// UpdateSocialAccountProject associates or unassociates a social account with a game project.
func (s *Store) UpdateSocialAccountProject(id int64, projectID string) error {
	_, err := s.conn.Exec(`
UPDATE social_accounts SET project_id = ?, updated_at = ? WHERE id = ?
`, projectID, time.Now().UTC(), id)
	return err
}

// UpdateSocialAccountTokens updates encrypted OAuth tokens and expiry for an account.
func (s *Store) UpdateSocialAccountTokens(id int64, accessEnc, refreshEnc string, expiresAt *time.Time, status string) error {
	if status == "" {
		status = "connected"
	}
	_, err := s.conn.Exec(`
UPDATE social_accounts
SET access_token_enc = ?,
    refresh_token_enc = CASE WHEN ? != '' THEN ? ELSE refresh_token_enc END,
    token_expires_at = ?,
    status = ?,
    updated_at = ?
WHERE id = ?
`, accessEnc, refreshEnc, refreshEnc, expiresAt, status, time.Now().UTC(), id)
	return err
}

// DeleteSocialAccount deletes a connected account (and cascades its posts).
func (s *Store) DeleteSocialAccount(id int64) error {
	_, err := s.conn.Exec(`DELETE FROM social_accounts WHERE id = ?`, id)
	return err
}

// CreateSocialPost inserts a new social post record.
func (s *Store) CreateSocialPost(p models.SocialPost) (models.SocialPost, error) {
	now := time.Now().UTC()
	if p.CreatedAt.IsZero() {
		p.CreatedAt = now
	}
	p.UpdatedAt = now
	if p.Tags == nil {
		p.Tags = []string{}
	}
	tagsBytes, _ := json.Marshal(p.Tags)
	if p.CategoryID == "" {
		p.CategoryID = "20"
	}
	if p.PrivacyStatus == "" {
		p.PrivacyStatus = "private"
	}
	if p.PublishMode == "" {
		p.PublishMode = "draft"
	}
	if p.Status == "" {
		p.Status = "draft"
	}

	res, err := s.conn.Exec(`
INSERT INTO social_posts (
	project_id, account_id, platform, title, description, tags_json, category_id,
	privacy_status, made_for_kids, publish_mode, media_path, media_filename, media_size_bytes,
	thumbnail_path, scheduled_at, published_at, status, remote_video_id, remote_url,
	error_message, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`, p.ProjectID, p.AccountID, p.Platform, p.Title, p.Description, string(tagsBytes), p.CategoryID,
		p.PrivacyStatus, p.MadeForKids, p.PublishMode, p.MediaPath, p.MediaFilename, p.MediaSizeBytes,
		p.ThumbnailPath, p.ScheduledAt, p.PublishedAt, p.Status, p.RemoteVideoID, p.RemoteURL,
		p.ErrorMessage, p.CreatedAt, p.UpdatedAt)
	if err != nil {
		return p, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return p, err
	}
	got, err := s.GetSocialPost(id)
	if err != nil || got == nil {
		p.ID = id
		return p, err
	}
	return *got, nil
}

// GetSocialPost returns a single social post joined with its account display name.
func (s *Store) GetSocialPost(id int64) (*models.SocialPost, error) {
	row := s.conn.QueryRow(`
SELECT sp.id, sp.project_id, sp.account_id, COALESCE(sa.display_name, ''), sp.platform,
       sp.title, sp.description, sp.tags_json, sp.category_id, sp.privacy_status,
       sp.made_for_kids, sp.publish_mode, sp.media_path, sp.media_filename, sp.media_size_bytes,
       sp.thumbnail_path, sp.scheduled_at, sp.published_at, sp.status,
       sp.remote_video_id, sp.remote_url, sp.error_message, sp.created_at, sp.updated_at
FROM social_posts sp
LEFT JOIN social_accounts sa ON sa.id = sp.account_id
WHERE sp.id = ?
`, id)
	p, err := scanSocialPost(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// ListSocialPosts returns posts filtered optionally by projectID, platform, and status.
func (s *Store) ListSocialPosts(projectID, platform, status string, limit int) ([]models.SocialPost, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	query := `
SELECT sp.id, sp.project_id, sp.account_id, COALESCE(sa.display_name, ''), sp.platform,
       sp.title, sp.description, sp.tags_json, sp.category_id, sp.privacy_status,
       sp.made_for_kids, sp.publish_mode, sp.media_path, sp.media_filename, sp.media_size_bytes,
       sp.thumbnail_path, sp.scheduled_at, sp.published_at, sp.status,
       sp.remote_video_id, sp.remote_url, sp.error_message, sp.created_at, sp.updated_at
FROM social_posts sp
LEFT JOIN social_accounts sa ON sa.id = sp.account_id
WHERE 1=1`
	var args []any
	if projectID != "" {
		query += ` AND sp.project_id = ?`
		args = append(args, projectID)
	}
	if platform != "" {
		query += ` AND sp.platform = ?`
		args = append(args, platform)
	}
	if status != "" {
		query += ` AND sp.status = ?`
		args = append(args, status)
	}
	query += ` ORDER BY COALESCE(sp.scheduled_at, sp.created_at) DESC, sp.id DESC LIMIT ?`
	args = append(args, limit)

	rows, err := s.conn.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.SocialPost, 0)
	for rows.Next() {
		p, err := scanSocialPost(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// UpdateSocialPost updates mutable status/result/metadata fields of a social post.
func (s *Store) UpdateSocialPost(p models.SocialPost) error {
	p.UpdatedAt = time.Now().UTC()
	if p.Tags == nil {
		p.Tags = []string{}
	}
	tagsBytes, _ := json.Marshal(p.Tags)
	_, err := s.conn.Exec(`
UPDATE social_posts
SET project_id = ?, account_id = ?, title = ?, description = ?, tags_json = ?,
    category_id = ?, privacy_status = ?, made_for_kids = ?, publish_mode = ?,
    media_path = ?, media_filename = ?, media_size_bytes = ?, thumbnail_path = ?,
    scheduled_at = ?, published_at = ?, status = ?, remote_video_id = ?,
    remote_url = ?, error_message = ?, updated_at = ?
WHERE id = ?
`, p.ProjectID, p.AccountID, p.Title, p.Description, string(tagsBytes),
		p.CategoryID, p.PrivacyStatus, p.MadeForKids, p.PublishMode,
		p.MediaPath, p.MediaFilename, p.MediaSizeBytes, p.ThumbnailPath,
		p.ScheduledAt, p.PublishedAt, p.Status, p.RemoteVideoID,
		p.RemoteURL, p.ErrorMessage, p.UpdatedAt, p.ID)
	return err
}

// DeleteSocialPost removes a social post row.
func (s *Store) DeleteSocialPost(id int64) error {
	_, err := s.conn.Exec(`DELETE FROM social_posts WHERE id = ?`, id)
	return err
}

// ListDueScheduledPosts returns worker-scheduled posts whose scheduled_at has arrived.
// YouTube native-scheduled posts (publish_mode='youtube_native_schedule') are intentionally excluded
// because they are already uploaded to YouTube with publishAt.
func (s *Store) ListDueScheduledPosts(now time.Time) ([]models.SocialPost, error) {
	rows, err := s.conn.Query(`
SELECT sp.id, sp.project_id, sp.account_id, COALESCE(sa.display_name, ''), sp.platform,
       sp.title, sp.description, sp.tags_json, sp.category_id, sp.privacy_status,
       sp.made_for_kids, sp.publish_mode, sp.media_path, sp.media_filename, sp.media_size_bytes,
       sp.thumbnail_path, sp.scheduled_at, sp.published_at, sp.status,
       sp.remote_video_id, sp.remote_url, sp.error_message, sp.created_at, sp.updated_at
FROM social_posts sp
LEFT JOIN social_accounts sa ON sa.id = sp.account_id
WHERE sp.status = 'scheduled'
  AND sp.publish_mode IN ('worker_schedule', 'tiktok_inbox')
  AND sp.scheduled_at IS NOT NULL
  AND sp.scheduled_at <= ?
ORDER BY sp.scheduled_at ASC, sp.id ASC
`, now.UTC())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.SocialPost, 0)
	for rows.Next() {
		p, err := scanSocialPost(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

type socialScanner interface {
	Scan(dest ...any) error
}

func scanSocialAccount(row socialScanner) (models.SocialAccount, error) {
	var a models.SocialAccount
	var expires sql.NullTime
	err := row.Scan(
		&a.ID, &a.Platform, &a.ProjectID, &a.ExternalID, &a.DisplayName,
		&a.Handle, &a.AvatarURL, &a.Scopes, &a.AccessTokenEnc, &a.RefreshTokenEnc,
		&expires, &a.Status, &a.CreatedAt, &a.UpdatedAt,
	)
	if err != nil {
		return a, err
	}
	if expires.Valid {
		t := expires.Time
		a.TokenExpiresAt = &t
	}
	return a, nil
}

func scanSocialPost(row socialScanner) (models.SocialPost, error) {
	var p models.SocialPost
	var tagsJSON string
	var sched, pub sql.NullTime
	err := row.Scan(
		&p.ID, &p.ProjectID, &p.AccountID, &p.AccountName, &p.Platform,
		&p.Title, &p.Description, &tagsJSON, &p.CategoryID, &p.PrivacyStatus,
		&p.MadeForKids, &p.PublishMode, &p.MediaPath, &p.MediaFilename, &p.MediaSizeBytes,
		&p.ThumbnailPath, &sched, &pub, &p.Status,
		&p.RemoteVideoID, &p.RemoteURL, &p.ErrorMessage, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal([]byte(tagsJSON), &p.Tags); err != nil || p.Tags == nil {
		p.Tags = []string{}
	}
	if sched.Valid {
		t := sched.Time
		p.ScheduledAt = &t
	}
	if pub.Valid {
		t := pub.Time
		p.PublishedAt = &t
	}
	return p, nil
}
