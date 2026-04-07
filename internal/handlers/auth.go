package handlers

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/rs/zerolog"
	"github.com/swingscore/swing-score-api/internal/authtoken"
	"github.com/swingscore/swing-score-api/internal/config"
	"github.com/swingscore/swing-score-api/internal/mail"
	"github.com/swingscore/swing-score-api/internal/models"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type AuthHandler struct {
	DB     *gorm.DB
	Config *config.Config
	Log    zerolog.Logger
	Mail   *mail.Client
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginResponse struct {
	Token string      `json:"token"`
	User  models.User `json:"user"`
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	email := normalizeEmail(req.Email)
	if email == "" || req.Password == "" {
		writeJSONError(w, http.StatusBadRequest, "email and password are required")
		return
	}
	var user models.User
	if err := h.DB.Where("email = ?", email).First(&user).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			writeJSONError(w, http.StatusUnauthorized, "invalid email or password")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to sign in")
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		writeJSONError(w, http.StatusUnauthorized, "invalid email or password")
		return
	}
	ttl, err := time.ParseDuration(h.Config.JWTExpiry)
	if err != nil || ttl <= 0 {
		ttl = 168 * time.Hour
	}
	token, err := authtoken.Sign(user.ID, h.Config.JWTSecret, ttl)
	if err != nil {
		h.Log.Error().Err(err).Msg("sign jwt")
		writeJSONError(w, http.StatusInternalServerError, "failed to sign in")
		return
	}
	user.PasswordHash = ""
	writeJSON(w, http.StatusOK, loginResponse{Token: token, User: user})
}

type forgotPasswordRequest struct {
	Email string `json:"email"`
}

func (h *AuthHandler) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req forgotPasswordRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	email := normalizeEmail(req.Email)
	// Always 200 with neutral message (no user enumeration).
	const msg = "If an account exists for that email, you will receive reset instructions shortly."
	if email == "" {
		writeJSON(w, http.StatusOK, map[string]string{"message": msg})
		return
	}
	var user models.User
	if err := h.DB.Where("email = ?", email).First(&user).Error; err != nil {
		writeJSON(w, http.StatusOK, map[string]string{"message": msg})
		return
	}
	if h.Config.ResendAPIKey == "" || h.Config.MailFrom == "" || h.Config.FrontendURL == "" {
		h.Log.Warn().Msg("password reset requested but mail or FRONTEND_URL is not configured")
		writeJSON(w, http.StatusOK, map[string]string{"message": msg})
		return
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		h.Log.Error().Err(err).Msg("rand token")
		writeJSON(w, http.StatusOK, map[string]string{"message": msg})
		return
	}
	rawHex := hex.EncodeToString(raw)
	sum := sha256.Sum256([]byte(rawHex))
	tokenHash := hex.EncodeToString(sum[:])
	expires := time.Now().UTC().Add(1 * time.Hour)
	prt := models.PasswordResetToken{
		UserID:    user.ID,
		TokenHash: tokenHash,
		ExpiresAt: expires,
	}
	if err := h.DB.Create(&prt).Error; err != nil {
		h.Log.Error().Err(err).Msg("save reset token")
		writeJSON(w, http.StatusOK, map[string]string{"message": msg})
		return
	}
	resetURL := h.Config.FrontendURL + "/reset-password?token=" + rawHex
	html := "<p>You requested a password reset for Swing Score.</p>" +
		"<p><a href=\"" + resetURL + "\">Reset your password</a></p>" +
		"<p>This link expires in one hour. If you did not request this, you can ignore this email.</p>"
	mailer := h.Mail
	if mailer == nil {
		mailer = &mail.Client{APIKey: h.Config.ResendAPIKey}
	}
	if err := mailer.SendHTML([]string{user.Email}, "Swing Score — reset your password", html, h.Config.MailFrom); err != nil {
		h.Log.Error().Err(err).Msg("send reset email")
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": msg})
}

type resetPasswordRequest struct {
	Token       string `json:"token"`
	NewPassword string `json:"new_password"`
}

func (h *AuthHandler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	var req resetPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	token := strings.TrimSpace(req.Token)
	if token == "" || len(req.NewPassword) < 8 {
		writeJSONError(w, http.StatusBadRequest, "invalid token or password (min 8 characters)")
		return
	}
	sum := sha256.Sum256([]byte(token))
	tokenHash := hex.EncodeToString(sum[:])
	var prt models.PasswordResetToken
	if err := h.DB.Where("token_hash = ? AND used_at IS NULL AND expires_at > ?", tokenHash, time.Now().UTC()).First(&prt).Error; err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid or expired reset link")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to reset password")
		return
	}
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.User{}).Where("id = ?", prt.UserID).Update("password_hash", string(hash)).Error; err != nil {
			return err
		}
		now := time.Now().UTC()
		if err := tx.Model(&prt).Updates(map[string]interface{}{"used_at": now}).Error; err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to reset password")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "password updated"})
}

func normalizeEmail(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}
