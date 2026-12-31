package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type NotiChann string

const (
	EmailChann    NotiChann = "email"
	SmsChann      NotiChann = "sms"
	PushNotiChann NotiChann = "push"
)

var (
	ErrOTPInput       = errors.New("invalid OTP request")
	ErrOTPInvalid     = errors.New("OTP is invalid, expired, or exhausted")
	ErrOTPRateLimited = errors.New("OTP request is locked or rate limited")
	ErrOTPEmailUsed   = errors.New("email is already registered")
)

type OTPSettings struct {
	TTL, ResendWindow, LockDuration, RegistrationTokenTTL time.Duration
	MaxAttempts, ResendLimit                              int16
}
type OTPService struct {
	pool   *pgxpool.Pool
	key    []byte
	sender NotificationSender
	cfg    OTPSettings
}

func NewOTPService(pool *pgxpool.Pool, key []byte, sender NotificationSender, cfg OTPSettings) (*OTPService, error) {
	if len(key) < 32 || sender == nil || cfg.TTL <= 0 || cfg.ResendWindow <= 0 || cfg.LockDuration <= 0 || cfg.RegistrationTokenTTL <= 0 || cfg.MaxAttempts <= 0 || cfg.ResendLimit <= 0 {
		return nil, errors.New("invalid OTP service configuration")
	}
	return &OTPService{pool: pool, key: append([]byte(nil), key...), sender: sender, cfg: cfg}, nil
}

func canonicalDestination(channel, destination string) (string, error) {
	destination = strings.TrimSpace(destination)
	switch channel {
	case "email":
		destination = strings.ToLower(destination)
		if len(destination) > 254 || !strings.Contains(destination, "@") {
			return "", ErrOTPInput
		}
	case "sms":
		v, err := normalizeMyanmarPhone(destination)
		if err != nil {
			return "", ErrOTPInput
		}
		destination = v
	case "push":
		if destination == "" || len(destination) > 320 {
			return "", ErrOTPInput
		}
	default:
		return "", ErrOTPInput
	}
	return destination, nil
}

func (s *OTPService) Request(ctx context.Context, purpose, channel, destination string) error {
	if purpose != "register" {
		return ErrOTPInput
	}
	destination, err := canonicalDestination(channel, destination)
	if err != nil {
		return err
	}
	if channel == "email" {
		var exists bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE lower(email)=$1 AND is_deleted=false)`, destination).Scan(&exists); err != nil {
			return fmt.Errorf("check registration email: %w", err)
		}
		if exists {
			return ErrOTPEmailUsed
		}
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin OTP request: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// Serialize sends per destination so parallel resend requests cannot bypass limits.
	// can use pg default hashtextextended() method without NUL bytes value instead of destinationLockKey method
	_, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, destinationLockKey(purpose, channel, destination))
	if err != nil {
		return fmt.Errorf("lock OTP destination: %w", err)
	}
	var count int16
	var locked *time.Time
	var window time.Time
	err = tx.QueryRow(ctx, `SELECT send_count,window_started_at,locked_until FROM otp_send_limits WHERE purpose=$1 AND channel=$2 AND destination=$3 FOR UPDATE`, purpose, channel, destination).Scan(&count, &window, &locked)
	if errors.Is(err, pgx.ErrNoRows) {
		count = 0
		window = time.Now()
	} else if err != nil {
		return fmt.Errorf("read OTP send limit: %w", err)
	}
	now := time.Now()
	if locked != nil && now.Before(*locked) {
		return ErrOTPRateLimited
	}
	if now.Sub(window) >= s.cfg.ResendWindow {
		count = 0
		window = now
	}
	if count >= s.cfg.ResendLimit {
		_, err = tx.Exec(ctx, `INSERT INTO otp_send_limits(purpose,channel,destination,window_started_at,send_count,locked_until) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(purpose,channel,destination) DO UPDATE SET locked_until=EXCLUDED.locked_until`, purpose, channel, destination, window, count, now.Add(s.cfg.LockDuration))
		if err != nil {
			return fmt.Errorf("apply OTP lockout: %w", err)
		}
		_ = tx.Commit(ctx)
		return ErrOTPRateLimited
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return fmt.Errorf("generate OTP: %w", err)
	}
	code := fmt.Sprintf("%06d", n.Int64())
	_, err = tx.Exec(ctx, `INSERT INTO otp_send_limits(purpose,channel,destination,window_started_at,send_count,locked_until) VALUES($1,$2,$3,$4,$5,NULL) ON CONFLICT(purpose,channel,destination) DO UPDATE SET window_started_at=EXCLUDED.window_started_at,send_count=EXCLUDED.send_count,locked_until=NULL`, purpose, channel, destination, window, count+1)
	if err != nil {
		return fmt.Errorf("update OTP send limit: %w", err)
	}
	_, err = tx.Exec(ctx, `UPDATE otp_challenges SET used_at=now() WHERE purpose=$1 AND channel=$2 AND destination=$3 AND used_at IS NULL`, purpose, channel, destination)
	if err != nil {
		return fmt.Errorf("invalidate previous OTP: %w", err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO otp_challenges(purpose,channel,destination,code_hmac,expires_at,max_attempts) VALUES($1,$2,$3,$4,now()+$5::interval,$6)`, purpose, channel, destination, s.codeMAC(purpose, channel, destination, code), s.cfg.TTL.String(), s.cfg.MaxAttempts)
	if err != nil {
		return fmt.Errorf("save OTP challenge: %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit OTP request: %w", err)
	}
	if err = s.sender.SendOTP(ctx, channel, destination, code); err != nil {
		_, _ = s.pool.Exec(ctx, `UPDATE otp_challenges SET used_at=now() WHERE purpose=$1 AND channel=$2 AND destination=$3 AND used_at IS NULL AND code_hmac=$4`, purpose, channel, destination, s.codeMAC(purpose, channel, destination, code))
		return fmt.Errorf("deliver OTP: %w", err)
	}
	return nil
}

// destinationLockKey hashes length-prefixed fields so tuples cannot collide by
// ambiguous concatenation. PostgreSQL receives only an int64, never a NUL text value.
func destinationLockKey(purpose, channel, destination string) int64 {
	h := sha256.New()
	for _, value := range []string{purpose, channel, destination} {
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(len(value)))
		_, _ = h.Write(size[:])
		_, _ = h.Write([]byte(value))
	}
	return int64(binary.BigEndian.Uint64(h.Sum(nil)[:8]))
}

func (s *OTPService) Verify(ctx context.Context, purpose, channel, destination, code string) (string, error) {
	if purpose != "register" || len(code) != 6 {
		return "", ErrOTPInput
	}
	destination, err := canonicalDestination(channel, destination)
	if err != nil {
		return "", err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("begin OTP verification: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var id string
	var stored []byte
	var attempts, max int16
	err = tx.QueryRow(ctx, `SELECT id,code_hmac,attempt_count,max_attempts FROM otp_challenges WHERE purpose=$1 AND channel=$2 AND destination=$3 AND used_at IS NULL AND expires_at>now() ORDER BY created_at DESC LIMIT 1 FOR UPDATE`, purpose, channel, destination).Scan(&id, &stored, &attempts, &max)
	if err != nil {
		return "", ErrOTPInvalid
	}
	valid := true
	for _, r := range code {
		if r < '0' || r > '9' {
			valid = false
		}
	}
	if attempts >= max || !valid || !hmac.Equal(stored, s.codeMAC(purpose, channel, destination, code)) {
		if attempts < max {
			_, _ = tx.Exec(ctx, `UPDATE otp_challenges SET attempt_count=attempt_count+1 WHERE id=$1`, id)
			if attempts+1 >= max {
				_, _ = tx.Exec(ctx, `INSERT INTO otp_send_limits(purpose,channel,destination,window_started_at,send_count,locked_until) VALUES($1,$2,$3,now(),0,now()+$4::interval) ON CONFLICT(purpose,channel,destination) DO UPDATE SET locked_until=GREATEST(otp_send_limits.locked_until,EXCLUDED.locked_until)`, purpose, channel, destination, s.cfg.LockDuration.String())
			}
		}
		_ = tx.Commit(ctx)
		return "", ErrOTPInvalid
	}
	tokenBytes := make([]byte, 32)
	if _, err = rand.Read(tokenBytes); err != nil {
		return "", fmt.Errorf("generate registration grant: %w", err)
	}
	grant := hex.EncodeToString(tokenBytes)
	_, err = tx.Exec(ctx, `UPDATE otp_challenges SET used_at=now(),registration_token_hmac=$2,registration_token_expires_at=now()+$3::interval WHERE id=$1`, id, s.grantMAC(grant), s.cfg.RegistrationTokenTTL.String())
	if err != nil {
		return "", fmt.Errorf("consume OTP: %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("commit OTP verification: %w", err)
	}
	return grant, nil
}

func (s *OTPService) ConsumeGrant(ctx context.Context, tx pgx.Tx, email, phone, pushDestination, grant string) (string, error) {
	if len(grant) != 64 {
		return "", ErrOTPInvalid
	}
	var channel string
	err := tx.QueryRow(ctx, `UPDATE otp_challenges SET registration_token_hmac=NULL WHERE purpose='register' AND registration_token_hmac=$1 AND registration_token_expires_at>now() AND ((channel='email' AND destination=$2) OR (channel='sms' AND destination=$3) OR (channel='push' AND destination=$4)) RETURNING channel`, s.grantMAC(grant), strings.ToLower(strings.TrimSpace(email)), phone, strings.TrimSpace(pushDestination)).Scan(&channel)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrOTPInvalid
		}
		return "", fmt.Errorf("consume registration grant: %w", err)
	}
	return channel, nil
}

func (s *OTPService) codeMAC(p, c, d, code string) []byte {
	m := hmac.New(sha256.New, s.key)
	_, _ = m.Write([]byte(p + "\x00" + c + "\x00" + d + "\x00" + code))
	return m.Sum(nil)
}
func (s *OTPService) grantMAC(grant string) []byte {
	m := hmac.New(sha256.New, s.key)
	_, _ = m.Write([]byte("registration-grant\x00" + grant))
	return m.Sum(nil)
}
func OTPKeyFromHex(v string) ([]byte, error) {
	b, e := hex.DecodeString(strings.TrimSpace(v))
	if e != nil || len(b) < 32 {
		return nil, errors.New("OTP_HMAC_KEY must be hex-encoded and at least 32 bytes")
	}
	return b, nil
}
