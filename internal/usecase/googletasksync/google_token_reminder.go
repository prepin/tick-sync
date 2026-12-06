package googletasksync

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/prepin/tick-sync/internal/infra/sqlite/oauthtokens"
)

// GoogleTokenRefreshError identifies a stored Google token that could not be refreshed.
type GoogleTokenRefreshError struct {
	TokenUpdatedAt time.Time
	Err            error
}

func (e *GoogleTokenRefreshError) Error() string {
	return "refresh google oauth token: " + e.Err.Error()
}

func (e *GoogleTokenRefreshError) Unwrap() error {
	return e.Err
}

// GoogleTokenRepository tracks reconnect reminders for the current Google token.
type GoogleTokenRepository interface {
	Get(ctx context.Context, provider string) (oauthtokens.Token, error)
	MarkExpiryReminderCreated(ctx context.Context, provider, accessToken, taskID string, createdAt time.Time) error
}

func (u *SyncGoogleTasksToTickTickUseCase) createGoogleReconnectReminder(ctx context.Context, syncErr error) error {
	var refreshErr *GoogleTokenRefreshError
	if u.googleTokens == nil || !errors.As(syncErr, &refreshErr) {
		return nil
	}

	token, err := u.googleTokens.Get(ctx, oauthtokens.ProviderGoogle)
	if err != nil {
		return fmt.Errorf("get google token for reconnect reminder: %w", err)
	}
	if !token.UpdatedAt.Equal(refreshErr.TokenUpdatedAt) || token.ExpiryReminderTaskID != "" {
		return nil
	}

	task, err := u.ticktick.CreateInboxTask(ctx, CreateTickTickTaskInput{
		Title: "Reconnect Google Tasks — token refresh failed",
		Details: "Tick Sync could not refresh the Google token.\n" +
			"If sync still fails, open http://localhost:8080/.\n" +
			"Select Connect Google Tasks to reconnect.",
		Priority: 3,
	})
	if err != nil {
		return fmt.Errorf("create google reconnect reminder in ticktick: %w", err)
	}
	// shortcut: creation and recording are not atomic; reconcile the two if duplicate tasks become a problem.
	if err := u.googleTokens.MarkExpiryReminderCreated(
		ctx, oauthtokens.ProviderGoogle, token.AccessToken, task.ID, u.now(),
	); err != nil {
		return fmt.Errorf("record google reconnect reminder: %w", err)
	}
	return nil
}
