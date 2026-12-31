package auth

import (
	"context"
	"log/slog"
)

// NotificationSender hides provider details from authentication flows.
// Implementations can route email, SMS, or push to separate vendors.
type NotificationSender interface {
	SendOTP(ctx context.Context, channel, destination, code string) error
}

// DevelopmentSender is intentionally local-only. Replace it with real providers
// before deploying; never log OTPs in production.
type DevelopmentSender struct{ Logger *slog.Logger }

func (s DevelopmentSender) SendOTP(_ context.Context, channel, destination, code string) error {
	slog.Warn("development OTP delivery; never enable outside development", "channel", channel, "destination", destination, "code", code)
	return nil
}
