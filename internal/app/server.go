package app

import (
	"errors"
	"family-ledger/internal/config"
	"family-ledger/internal/model"
	"fmt"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Server struct {
	DB     *gorm.DB
	Config config.Config
}
type Fault struct {
	Status        int
	Code, Message string
}

func (e *Fault) Error() string       { return e.Message }
func fault(s int, c, m string) error { return &Fault{s, c, m} }
func fail(c *gin.Context, e error) {
	var f *Fault
	if errors.As(e, &f) {
		c.AbortWithStatusJSON(f.Status, gin.H{"code": f.Code, "message": f.Message, "data": nil})
		return
	}
	_ = c.Error(e)
	c.AbortWithStatusJSON(500, gin.H{"code": "INTERNAL_ERROR", "message": "服务暂时不可用", "data": nil})
}
func ok(c *gin.Context, d any) { c.JSON(200, gin.H{"code": "OK", "message": "成功", "data": d}) }
func bind(c *gin.Context, v any) bool {
	if err := c.ShouldBindJSON(v); err != nil {
		fail(c, fault(400, "INVALID_INPUT", "请检查输入格式"))
		return false
	}
	return true
}
func uid(c *gin.Context) uint64 { return c.MustGet("user").(model.User).ID }
func lid(c *gin.Context) uint64 { return c.MustGet("ledger").(model.Ledger).ID }
func id(c *gin.Context) uint64  { n, _ := strconv.ParseUint(c.Param("id"), 10, 64); return n }
func Open(cfg config.Config) (*Server, error) {
	db, e := gorm.Open(mysql.Open(cfg.DSN), &gorm.Config{TranslateError: true, Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		return nil, e
	}
	sqlDB, e := db.DB()
	if e != nil {
		return nil, e
	}
	sqlDB.SetMaxOpenConns(15)
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetConnMaxLifetime(5 * time.Minute)
	s := &Server{db, cfg}
	return s, s.Migrate()
}
func (s *Server) Migrate() error {
	if e := s.DB.AutoMigrate(&model.User{}, &model.RefreshToken{}, &model.Ledger{}, &model.Member{}, &model.Category{}, &model.Account{}, &model.Entry{}, &model.Attachment{}, &model.SystemSetting{}, &model.LoginAttempt{}); e != nil {
		return e
	}
	for _, v := range []model.SystemSetting{{Key: "registration_enabled", Value: "true"}, {Key: "bootstrap_lock", Value: "1"}} {
		if e := s.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&v).Error; e != nil {
			return e
		}
	}
	return nil
}
func (s *Server) Router() *gin.Engine {
	r := gin.New()
	r.Use(gin.Logger(), gin.CustomRecovery(func(c *gin.Context, _ any) { fail(c, fmt.Errorf("panic")) }), func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Referrer-Policy", "same-origin")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; connect-src 'self'; frame-ancestors 'none'")
		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			c.Header("Cache-Control", "no-store")
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
		}
		if c.Request.Method != "GET" && c.Request.Method != "HEAD" {
			if o := c.GetHeader("Origin"); o != "" {
				u, e := url.Parse(o)
				if e != nil || u.Host != c.Request.Host {
					fail(c, fault(403, "ORIGIN_REJECTED", "请求来源不受信任"))
					return
				}
			}
		}
		c.Next()
	})
	_ = r.SetTrustedProxies(nil)
	r.GET("/api/health", func(c *gin.Context) {
		db, e := s.DB.DB()
		if e != nil || db.PingContext(c) != nil {
			fail(c, fault(503, "DATABASE_UNAVAILABLE", "数据库不可用"))
			return
		}
		ok(c, gin.H{"status": "healthy"})
	})
	a := r.Group("/api")
	a.GET("/auth/config", s.authConfig)
	a.POST("/auth/register", s.register)
	a.POST("/auth/login", s.login)
	a.POST("/auth/refresh", s.refresh)
	a.POST("/auth/logout", s.logout)
	a.Use(s.auth)
	a.GET("/auth/me", func(c *gin.Context) { ok(c, c.MustGet("user")) })
	a.GET("/ledgers", s.ledgers)
	a.POST("/ledgers", s.createLedger)
	a.POST("/ledgers/join", s.joinLedger)
	l := a.Group("/ledgers/:ledger", s.membership)
	l.PATCH("", s.renameLedger)
	l.GET("/members", s.members)
	l.POST("/invite/rotate", s.rotateInvite)
	l.GET("/categories", s.categories)
	l.POST("/categories", s.saveCategory)
	l.PUT("/categories/:id", s.saveCategory)
	l.DELETE("/categories/:id", s.deleteCategory)
	l.GET("/accounts", s.accounts)
	l.POST("/accounts", s.saveAccount)
	l.PUT("/accounts/:id", s.saveAccount)
	l.DELETE("/accounts/:id", s.deleteAccount)
	l.GET("/entries", s.entries)
	l.POST("/entries", s.saveEntry)
	l.PUT("/entries/:id", s.saveEntry)
	l.DELETE("/entries/:id", s.deleteEntry)
	l.GET("/summary", s.summary)
	l.GET("/statistics", s.statistics)
	admin := a.Group("/admin", func(c *gin.Context) {
		if c.MustGet("user").(model.User).Role != "ADMIN" {
			fail(c, fault(403, "ADMIN_REQUIRED", "需要管理员权限"))
			return
		}
		c.Next()
	})
	admin.GET("/users", s.adminUsers)
	admin.PATCH("/users/:id", s.adminUpdateUser)
	admin.GET("/settings", s.adminSettings)
	admin.PUT("/settings", s.adminSaveSettings)
	r.NoRoute(func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			fail(c, fault(404, "NOT_FOUND", "接口不存在"))
			return
		}
		if c.Request.Method != "GET" {
			c.Status(405)
			return
		}
		clean := filepath.Clean("/" + c.Request.URL.Path)
		p := filepath.Join(s.Config.WebDir, clean)
		if st, e := os.Stat(p); e == nil && !st.IsDir() {
			c.File(p)
			return
		}
		c.File(filepath.Join(s.Config.WebDir, "index.html"))
	})
	return r
}
func (s *Server) membership(c *gin.Context) {
	n, e := strconv.ParseUint(c.Param("ledger"), 10, 64)
	if e != nil {
		fail(c, fault(404, "LEDGER_NOT_FOUND", "账本不存在"))
		return
	}
	var m model.Member
	if s.DB.Where("ledger_id = ? AND user_id = ?", n, uid(c)).First(&m).Error != nil {
		fail(c, fault(403, "NOT_A_MEMBER", "你不是该账本成员"))
		return
	}
	var l model.Ledger
	if e = s.DB.First(&l, n).Error; e != nil {
		fail(c, e)
		return
	}
	c.Set("member", m)
	c.Set("ledger", l)
	c.Next()
}
func owner(c *gin.Context) bool {
	if c.MustGet("member").(model.Member).Role != "OWNER" {
		fail(c, fault(403, "OWNER_REQUIRED", "只有账本所有者可以操作"))
		return false
	}
	return true
}
