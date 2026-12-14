package services

import (
	"context"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/eklavyakiit/tatkal/internal/models"
	"github.com/eklavyakiit/tatkal/internal/storage"
)

var (
	ErrInvalidInput   = errors.New("invalid input")
	ErrAuthentication = errors.New("invalid credentials or bearer token")
)

const passwordIterations = 600000

type AuthService struct {
	store       storage.Store
	secret      []byte
	ttl         time.Duration
	hashWorkers chan struct{}
}

type Login struct {
	AccessToken string         `json:"access_token"`
	TokenType   string         `json:"token_type"`
	ExpiresAt   time.Time      `json:"expires_at"`
	Account     models.Account `json:"account"`
}

func NewAuthService(store storage.Store, secret []byte, ttl time.Duration) *AuthService {
	return &AuthService{store: store, secret: secret, ttl: ttl, hashWorkers: make(chan struct{}, 4)}
}

func normalEmail(value string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(value))
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || len(email) > 254 ||
		strings.IndexFunc(email, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
		return "", fmt.Errorf("%w: enter a valid email address", ErrInvalidInput)
	}
	return email, nil
}

func (s *AuthService) passwordKey(ctx context.Context, password string, salt []byte, iterations int) ([]byte, error) {
	select {
	case s.hashWorkers <- struct{}{}:
		defer func() { <-s.hashWorkers }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return pbkdf2.Key(sha256.New, password, salt, iterations, 32)
}

func (s *AuthService) Register(ctx context.Context, email, password string) (models.Account, error) {
	email, err := normalEmail(email)
	if err != nil {
		return models.Account{}, err
	}
	if len(password) < 12 || len(password) > 128 {
		return models.Account{}, fmt.Errorf("%w: password must be 12 to 128 bytes", ErrInvalidInput)
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	key, err := s.passwordKey(ctx, password, salt, passwordIterations)
	if err != nil {
		return models.Account{}, err
	}
	hash := fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", passwordIterations, base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key))
	account, err := s.store.CreateAccount(ctx, models.Account{Email: email, PasswordHash: hash})
	account.PasswordHash = ""
	return account, err
}

func (s *AuthService) Login(ctx context.Context, email, password string) (Login, error) {
	email, err := normalEmail(email)
	if err != nil || len(password) < 12 || len(password) > 128 {
		return Login{}, ErrAuthentication
	}
	account, err := s.store.FindAccount(ctx, email)
	if err != nil && !errors.Is(err, storage.ErrNotFound) {
		return Login{}, err
	}
	exists := err == nil
	iterations := passwordIterations
	salt, expected := make([]byte, 16), make([]byte, 32)
	if exists {
		parts := strings.Split(account.PasswordHash, "$")
		if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
			return Login{}, errors.New("invalid stored password hash")
		}
		iterations, err = strconv.Atoi(parts[1])
		if err != nil || iterations < 600000 || iterations > 2000000 {
			return Login{}, errors.New("invalid stored password cost")
		}
		var saltErr, keyErr error
		salt, saltErr = base64.RawStdEncoding.DecodeString(parts[2])
		expected, keyErr = base64.RawStdEncoding.DecodeString(parts[3])
		if saltErr != nil || keyErr != nil || len(salt) != 16 || len(expected) != 32 {
			return Login{}, errors.New("invalid stored password hash")
		}
	}
	key, err := s.passwordKey(ctx, password, salt, iterations)
	if err != nil {
		return Login{}, err
	}
	if !hmac.Equal(expected, key) || !exists {
		return Login{}, ErrAuthentication
	}
	expiry := time.Now().Add(s.ttl).UTC().Truncate(time.Second)
	claims := strconv.FormatInt(account.ID, 10) + ":" + strconv.FormatInt(expiry.Unix(), 10)
	payload := base64.RawURLEncoding.EncodeToString([]byte(claims))
	token := payload + "." + base64.RawURLEncoding.EncodeToString(s.sign(payload))
	account.PasswordHash = ""
	return Login{AccessToken: token, TokenType: "Bearer", ExpiresAt: expiry, Account: account}, nil
}

func (s *AuthService) sign(payload string) []byte {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte("tatkal-v1." + payload))
	return mac.Sum(nil)
}

func (s *AuthService) Authenticate(header string) (int64, error) {
	scheme, token, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || len(token) > 200 {
		return 0, ErrAuthentication
	}
	payload, signature, ok := strings.Cut(token, ".")
	provided, err := base64.RawURLEncoding.DecodeString(signature)
	if !ok || err != nil || !hmac.Equal(provided, s.sign(payload)) {
		return 0, ErrAuthentication
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return 0, ErrAuthentication
	}
	subject, expiry, ok := strings.Cut(string(raw), ":")
	owner, ownerErr := strconv.ParseInt(subject, 10, 64)
	until, expiryErr := strconv.ParseInt(expiry, 10, 64)
	if !ok || ownerErr != nil || owner <= 0 || expiryErr != nil || time.Now().Unix() >= until {
		return 0, ErrAuthentication
	}
	return owner, nil
}
