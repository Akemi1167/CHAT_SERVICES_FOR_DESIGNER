package postgres

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/abc-workspace/chat-service/internal/domain"
	"github.com/abc-workspace/chat-service/internal/repository"
)

// PushSubscriptionRepo: bang push_subscriptions (Web Push).
type PushSubscriptionRepo struct{ base }

var _ repository.PushSubscriptionRepository = (*PushSubscriptionRepo)(nil)

func (r *PushSubscriptionRepo) Upsert(ctx context.Context, s *domain.PushSubscription) error {
	if s.ID == uuid.Nil {
		s.ID = uuid.New()
	}
	now := time.Now().UTC()
	// Dang ky lai (cung endpoint) = trinh duyet van song: reset bo dem loi.
	// RETURNING de lay dung id/created_at khi dong da ton tai. Scan vao struct rieng:
	// Scan thang vao s se xoa cac field khong co trong RETURNING (endpoint, khoa...).
	var row struct {
		ID            uuid.UUID
		CreatedAt     time.Time
		UpdatedAt     time.Time
		FailureCount  int
		LastError     string
		LastSuccessAt *time.Time
	}
	err := r.db(ctx).Raw(`
		INSERT INTO push_subscriptions
		       (id, user_id, endpoint, p256dh, auth, user_agent, expires_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (endpoint) DO UPDATE
		   SET user_id       = EXCLUDED.user_id,
		       p256dh        = EXCLUDED.p256dh,
		       auth          = EXCLUDED.auth,
		       user_agent    = EXCLUDED.user_agent,
		       expires_at    = EXCLUDED.expires_at,
		       failure_count = 0,
		       last_error    = '',
		       updated_at    = EXCLUDED.updated_at
		RETURNING id, created_at, updated_at, failure_count, last_error, last_success_at`,
		s.ID, s.UserID, s.Endpoint, s.P256dh, s.Auth, s.UserAgent, s.ExpiresAt, now, now).
		Scan(&row).Error
	if err != nil {
		return wrap(err, "push.upsert")
	}
	s.ID, s.CreatedAt, s.UpdatedAt = row.ID, row.CreatedAt, row.UpdatedAt
	s.FailureCount, s.LastError, s.LastSuccessAt = row.FailureCount, row.LastError, row.LastSuccessAt
	return nil
}

func (r *PushSubscriptionRepo) ListByUser(ctx context.Context, userID uuid.UUID) ([]domain.PushSubscription, error) {
	var out []domain.PushSubscription
	err := r.db(ctx).Where("user_id = ?", userID).
		Order("updated_at DESC, id DESC").Find(&out).Error
	return out, wrap(err, "push.listByUser")
}

func (r *PushSubscriptionRepo) DeleteByEndpoint(ctx context.Context, userID uuid.UUID, endpoint string) (int64, error) {
	res := r.db(ctx).Where("user_id = ? AND endpoint = ?", userID, endpoint).
		Delete(&domain.PushSubscription{})
	return res.RowsAffected, wrap(res.Error, "push.deleteByEndpoint")
}

func (r *PushSubscriptionRepo) Delete(ctx context.Context, id uuid.UUID) error {
	return wrap(r.db(ctx).Where("id = ?", id).Delete(&domain.PushSubscription{}).Error, "push.delete")
}

func (r *PushSubscriptionRepo) PruneUser(ctx context.Context, userID uuid.UUID, keep int) (int64, error) {
	res := r.db(ctx).Exec(`
		DELETE FROM push_subscriptions
		 WHERE user_id = ?
		   AND id NOT IN (SELECT id FROM push_subscriptions
		                   WHERE user_id = ?
		                   ORDER BY updated_at DESC, id DESC
		                   LIMIT ?)`, userID, userID, keep)
	return res.RowsAffected, wrap(res.Error, "push.pruneUser")
}

func (r *PushSubscriptionRepo) MarkSuccess(ctx context.Context, id uuid.UUID, at time.Time) error {
	err := r.db(ctx).Model(&domain.PushSubscription{}).Where("id = ?", id).
		Updates(map[string]any{"failure_count": 0, "last_error": "", "last_success_at": at}).Error
	return wrap(err, "push.markSuccess")
}

func (r *PushSubscriptionRepo) MarkFailure(ctx context.Context, id uuid.UUID, errMsg string) (int, error) {
	if len(errMsg) > 500 {
		errMsg = strings.ToValidUTF8(errMsg[:500], "")
	}
	var count int
	err := r.db(ctx).Raw(`
		UPDATE push_subscriptions
		   SET failure_count = failure_count + 1, last_error = ?
		 WHERE id = ?
		RETURNING failure_count`, errMsg, id).Scan(&count).Error
	return count, wrap(err, "push.markFailure")
}
