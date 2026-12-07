package app

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"family-ledger/internal/model"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"
)

func randomToken() string {
	b := make([]byte, 32)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)
}
func digest(v string) string { h := sha256.Sum256([]byte(v)); return hex.EncodeToString(h[:]) }
func validEmail(v string) bool {
	a, e := mail.ParseAddress(v)
	return e == nil && a.Address == v && len(v) <= 254
}
func (s *Server) auth(c *gin.Context) {
	raw := strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer ")
	cl := &jwt.RegisteredClaims{}
	t, e := jwt.ParseWithClaims(raw, cl, func(t *jwt.Token) (any, error) { return []byte(s.Config.Secret), nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired(), jwt.WithIssuer("family-ledger"))
	if e != nil || !t.Valid {
		fail(c, fault(401, "UNAUTHORIZED", "登录已过期"))
		return
	}
	n, e := strconv.ParseUint(cl.Subject, 10, 64)
	var u model.User
	if e != nil || s.DB.First(&u, n).Error != nil || u.DisabledAt != nil {
		fail(c, fault(401, "UNAUTHORIZED", "账号不可用"))
		return
	}
	c.Set("user", u)
	c.Next()
}
func (s *Server) tokens(tx *gorm.DB, u model.User) (string, string, error) {
	now := time.Now()
	access, e := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{Subject: strconv.FormatUint(u.ID, 10), Issuer: "family-ledger", IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(s.Config.AccessTTL))}).SignedString([]byte(s.Config.Secret))
	if e != nil {
		return "", "", e
	}
	refresh := randomToken()
	e = tx.Create(&model.RefreshToken{UserID: u.ID, TokenHash: digest(refresh), ExpiresAt: now.Add(s.Config.RefreshTTL)}).Error
	return access, refresh, e
}
func (s *Server) session(c *gin.Context, u model.User, a, r string) {
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie("family_refresh", r, int(s.Config.RefreshTTL.Seconds()), "/api/auth", "", s.Config.SecureCookie, true)
	ok(c, gin.H{"user": u, "access_token": a, "expires_in": int(s.Config.AccessTTL.Seconds())})
}
func (s *Server) authConfig(c *gin.Context) {
	var v model.SystemSetting
	if e := s.DB.First(&v, "`key` = ?", "registration_enabled").Error; e != nil {
		fail(c, e)
		return
	}
	ok(c, gin.H{"registration_enabled": v.Value == "true"})
}
func (s *Server) register(c *gin.Context) {
	var in struct {
		Email       string `json:"email"`
		DisplayName string `json:"display_name"`
		Password    string `json:"password"`
	}
	if !bind(c, &in) {
		return
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	if !validEmail(in.Email) || len(in.Password) < 8 || len(in.Password) > 72 || len([]rune(in.DisplayName)) < 1 || len([]rune(in.DisplayName)) > 40 {
		fail(c, fault(400, "INVALID_INPUT", "请输入有效邮箱、1–40 字昵称和 8–72 字节密码"))
		return
	}
	hash, e := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if e != nil {
		fail(c, e)
		return
	}
	var u model.User
	var a, r string
	e = s.DB.Transaction(func(tx *gorm.DB) error {
		var lock model.SystemSetting
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&lock, "`key` = ?", "bootstrap_lock").Error; e != nil {
			return e
		}
		var reg model.SystemSetting
		if e := tx.First(&reg, "`key` = ?", "registration_enabled").Error; e != nil {
			return e
		}
		if reg.Value != "true" {
			return fault(403, "REGISTRATION_CLOSED", "管理员已关闭注册")
		}
		var count int64
		if e := tx.Model(&model.User{}).Count(&count).Error; e != nil {
			return e
		}
		role := "USER"
		if count == 0 {
			role = "ADMIN"
		}
		u = model.User{Email: in.Email, DisplayName: in.DisplayName, PasswordHash: string(hash), Role: role}
		if e := tx.Create(&u).Error; e != nil {
			if errors.Is(e, gorm.ErrDuplicatedKey) {
				return fault(409, "EMAIL_EXISTS", "该邮箱已注册")
			}
			return e
		}
		if _, e := newLedger(tx, u.ID, in.DisplayName+"的账本", "CNY"); e != nil {
			return e
		}
		var e error
		a, r, e = s.tokens(tx, u)
		return e
	})
	if e != nil {
		fail(c, e)
		return
	}
	s.session(c, u, a, r)
}

var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy-password-for-timing"), bcrypt.DefaultCost)

func (s *Server) login(c *gin.Context) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !bind(c, &in) {
		return
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if !validEmail(in.Email) || len(in.Password) > 72 {
		fail(c, fault(400, "INVALID_INPUT", "邮箱或密码格式错误"))
		return
	}
	var u model.User
	var a, r string
	var denied error
	e := s.DB.Transaction(func(tx *gorm.DB) error {
		if e := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&model.LoginAttempt{Email: in.Email}).Error; e != nil {
			return e
		}
		var attempt model.LoginAttempt
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&attempt, "email = ?", in.Email).Error; e != nil {
			return e
		}
		now := time.Now()
		if attempt.LockedUntil != nil && attempt.LockedUntil.After(now) {
			denied = fault(429, "LOGIN_LOCKED", "连续失败过多，请 60 分钟后重试")
			return nil
		}
		if attempt.LockedUntil != nil {
			attempt.Failures = 0
			attempt.LockedUntil = nil
		}
		err := tx.Where("email = ?", in.Email).First(&u).Error
		hash := dummyHash
		if err == nil {
			hash = []byte(u.PasswordHash)
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		match := bcrypt.CompareHashAndPassword(hash, []byte(in.Password)) == nil
		if err != nil || !match || u.DisabledAt != nil {
			attempt.Failures++
			denied = fault(401, "INVALID_CREDENTIALS", "邮箱或密码错误，或账号已停用")
			if attempt.Failures >= 10 {
				until := now.Add(time.Hour)
				attempt.LockedUntil = &until
				denied = fault(429, "LOGIN_LOCKED", "连续失败 10 次，账号锁定 60 分钟")
			}
			return tx.Save(&attempt).Error
		}
		attempt.Failures = 0
		attempt.LockedUntil = nil
		if e := tx.Save(&attempt).Error; e != nil {
			return e
		}
		a, r, err = s.tokens(tx, u)
		return err
	})
	if e != nil {
		fail(c, e)
		return
	}
	if denied != nil {
		fail(c, denied)
		return
	}
	s.session(c, u, a, r)
}
func (s *Server) refresh(c *gin.Context) {
	raw, e := c.Cookie("family_refresh")
	if e != nil {
		fail(c, fault(401, "REFRESH_EXPIRED", "请重新登录"))
		return
	}
	var u model.User
	var a, r string
	e = s.DB.Transaction(func(tx *gorm.DB) error {
		var t model.RefreshToken
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("token_hash = ?", digest(raw)).First(&t).Error; e != nil {
			return fault(401, "REFRESH_EXPIRED", "请重新登录")
		}
		now := time.Now()
		if t.RevokedAt != nil || !t.ExpiresAt.After(now) {
			return fault(401, "REFRESH_EXPIRED", "请重新登录")
		}
		if tx.First(&u, t.UserID).Error != nil || u.DisabledAt != nil {
			return fault(401, "REFRESH_EXPIRED", "账号不可用")
		}
		if e := tx.Model(&t).Update("revoked_at", now).Error; e != nil {
			return e
		}
		var e error
		a, r, e = s.tokens(tx, u)
		return e
	})
	if e != nil {
		fail(c, e)
		return
	}
	s.session(c, u, a, r)
}
func (s *Server) logout(c *gin.Context) {
	if raw, e := c.Cookie("family_refresh"); e == nil {
		if e = s.DB.Model(&model.RefreshToken{}).Where("token_hash = ?", digest(raw)).Update("revoked_at", time.Now()).Error; e != nil {
			fail(c, e)
			return
		}
	}
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie("family_refresh", "", -1, "/api/auth", "", s.Config.SecureCookie, true)
	ok(c, nil)
}
