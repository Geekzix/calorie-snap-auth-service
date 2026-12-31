package auth

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	db "github.com/Geekzix/auth-service/db/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

var ErrRegistrationInput = errors.New("invalid registration input")
var ErrInvalidPassword = errors.New("password does not meet policy")
var ErrInvalidEmail = errors.New("invalid email")
var ErrInvalidPhone = errors.New("invalid Myanmar phone number")

var phoneSeparators = regexp.MustCompile(`[\s().-]`)

type RegisterInput struct {
	Email                   string `json:"email"`
	Phone                   string `json:"phone"`
	DisplayName             string `json:"display_name"`
	Password                string `json:"password"`
	RegistrationToken       string `json:"registration_token"`
	VerificationDestination string `json:"verification_destination,omitempty"`
}

type RegisterService struct {
	pool *pgxpool.Pool
	otp  *OTPService
}

func NewRegisterService(pool *pgxpool.Pool, otp *OTPService) *RegisterService {
	return &RegisterService{pool: pool, otp: otp}
}

// EmailExists reports whether an email is already assigned to an account.
func (s *RegisterService) EmailExists(ctx context.Context, email string) (bool, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if !strings.Contains(email, "@") || len(email) > 254 {
		return false, ErrInvalidEmail
	}
	q := db.New(s.pool)
	_, err := q.GetUserByEmailOrPhone(ctx, db.GetUserByEmailOrPhoneParams{
		Email: pgtype.Text{String: email, Valid: true},
		Phone: pgtype.Text{Valid: false},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check email: %w", err)
	}
	return true, nil
}

func (s *RegisterService) Register(ctx context.Context, in RegisterInput) (db.User, error) {
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	phone, phoneErr := normalizeMyanmarPhone(in.Phone)
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	if !strings.Contains(in.Email, "@") || len(in.Email) > 254 || in.DisplayName == "" || utf8.RuneCountInString(in.DisplayName) > 100 {
		return db.User{}, ErrRegistrationInput
	}
	if phoneErr != nil {
		return db.User{}, ErrInvalidPhone
	}
	in.Phone = phone
	if !validPassword(in.Password) {
		return db.User{}, ErrInvalidPassword
	}
	// bcrypt's 72 byte ceiling is enforced above. Hashing occurs before opening a transaction.
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return db.User{}, fmt.Errorf("hash password: %w", err)
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return db.User{}, fmt.Errorf("begin registration: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if s.otp == nil {
		return db.User{}, errors.New("OTP registration verification is required")
	}
	verifiedChannel, err := s.otp.ConsumeGrant(ctx, tx, in.Email, in.Phone, in.VerificationDestination, in.RegistrationToken)
	if err != nil {
		return db.User{}, err
	}
	q := db.New(tx)
	role, err := q.GetRoleByName(ctx, "normal-user")
	if err != nil {
		return db.User{}, fmt.Errorf("load default user role: %w", err)
	}
	userID, identityID := uuid.New(), uuid.New()
	var uid, rid, iid pgtype.UUID
	_ = uid.Scan(userID.String())
	_ = rid.Scan(role.ID.String())
	_ = iid.Scan(identityID.String())
	user, err := q.CreateUser(ctx, db.CreateUserParams{ID: uid, Email: in.Email, Phone: in.Phone, RoleID: rid, DisplayName: pgtype.Text{String: in.DisplayName, Valid: true}})
	if err != nil {
		return db.User{}, fmt.Errorf("create user: %w", err)
	}
	if verifiedChannel == "email" {
		if _, err := tx.Exec(ctx, `UPDATE users SET email_verified_at=now() WHERE id=$1`, uid); err != nil {
			return db.User{}, fmt.Errorf("mark email verified: %w", err)
		}
	}
	provider, err := q.GetAuthProviderByCode(ctx, "local")
	if err != nil {
		return db.User{}, fmt.Errorf("load local auth provider: %w", err)
	}
	_, err = q.CreateAuthIdentity(ctx, db.CreateAuthIdentityParams{ID: iid, UserID: uid, ProviderID: provider.ID, ProviderSubject: in.Email, ProviderEmail: pgtype.Text{String: in.Email, Valid: true}, PasswordHash: pgtype.Text{String: string(hash), Valid: true}})
	if err != nil {
		return db.User{}, fmt.Errorf("create local identity: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return db.User{}, fmt.Errorf("commit registration: %w", err)
	}
	return user, nil
}

// normalizeMyanmarPhone accepts national (09...), country-code (959...) and
// international (+959...) mobile forms, with common visual separators.
// The canonical value stored in the database is +959xxxxxxxxx.
// - 09...
// - 959...
// - +959...
// - 00959...
func normalizeMyanmarPhone(raw string) (string, error) {
	value := phoneSeparators.ReplaceAllString(strings.TrimSpace(raw), "")
	if strings.HasPrefix(value, "+") {
		value = value[1:]
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return "", ErrInvalidPhone
		}
	}
	switch {
	case strings.HasPrefix(value, "0095"):
		value = strings.TrimPrefix(value, "0095")
	case strings.HasPrefix(value, "95"):
		value = strings.TrimPrefix(value, "95")
	case strings.HasPrefix(value, "0"):
		value = strings.TrimPrefix(value, "0")
	default:
		return "", ErrInvalidPhone
	}
	// Myanmar mobile numbers use 9 followed by a supported mobile prefix;
	// accept 7–9 subscriber digits to cover assigned length variations.
	if len(value) < 8 || len(value) > 10 || value[0] != '9' || value[1] < '2' || value[1] > '9' {
		return "", ErrInvalidPhone
	}
	return "+95" + value, nil
}

func validPassword(password string) bool {
	if utf8.RuneCountInString(password) < 8 || len(password) > 72 {
		return false
	}
	var upper, lower, digit, special bool
	for _, r := range password {
		switch {
		case unicode.IsUpper(r):
			upper = true
		case unicode.IsLower(r):
			lower = true
		case unicode.IsDigit(r):
			digit = true
		case unicode.IsPunct(r) || unicode.IsSymbol(r):
			special = true
		}
	}
	return upper && lower && digit && special
}
