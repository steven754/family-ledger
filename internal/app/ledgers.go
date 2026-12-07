package app

import (
	"crypto/rand"
	"family-ledger/internal/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"math/big"
	"strings"
	"time"
)

func invite() string {
	const chars = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
	b := make([]byte, 6)
	for i := range b {
		n, e := rand.Int(rand.Reader, big.NewInt(int64(len(chars))))
		if e != nil {
			panic(e)
		}
		b[i] = chars[n.Int64()]
	}
	return string(b)
}
func newLedger(tx *gorm.DB, uid uint64, name, currency string) (model.Ledger, error) {
	l := model.Ledger{Name: name, BaseCurrency: currency, InviteCode: invite(), Settings: []byte(`{}`)}
	var err error
	for i := 0; i < 5; i++ {
		err = tx.Create(&l).Error
		if err == nil {
			break
		}
		if err != gorm.ErrDuplicatedKey {
			return l, err
		}
		l.ID = 0
		l.InviteCode = invite()
	}
	if err != nil {
		return l, err
	}
	if e := tx.Create(&model.Member{LedgerID: l.ID, UserID: uid, Role: "OWNER"}).Error; e != nil {
		return l, e
	}
	expenses := []string{"餐饮|🍜", "买菜|🥬", "购物|🛍️", "交通|🚇", "居住|🏠", "水电燃气|💡", "桶装水|💧", "母婴|🍼", "美妆|🪞", "娱乐|🎮", "医疗|💊", "其它支出|🧾"}
	income := []string{"工资|💼", "红包|🧧", "其它收入|🌱"}
	colors := []string{"#EA8D57", "#5CA58A", "#9B86C8", "#639DCF", "#B18D6F", "#D4AD4E"}
	for j, list := range [][]string{expenses, income} {
		kind := "EXPENSE"
		if j == 1 {
			kind = "INCOME"
		}
		for i, v := range list {
			a := strings.Split(v, "|")
			if e := tx.Create(&model.Category{LedgerID: l.ID, Name: a[0], Icon: a[1], Kind: kind, Color: colors[i%len(colors)], Sort: i}).Error; e != nil {
				return l, e
			}
		}
	}
	for i, n := range []string{"现金", "微信", "支付宝", "银行卡"} {
		if e := tx.Create(&model.Account{LedgerID: l.ID, Name: n, Type: "MANUAL", BalanceSource: "MANUAL", Sort: i}).Error; e != nil {
			return l, e
		}
	}
	return l, nil
}
func (s *Server) ledgers(c *gin.Context) {
	var rows []struct {
		model.Ledger
		Role        string `json:"role"`
		MemberCount int64  `json:"member_count"`
	}
	e := s.DB.Table("ledgers l").Select("l.*, m.role, (SELECT COUNT(*) FROM members x WHERE x.ledger_id=l.id) AS member_count").Joins("JOIN members m ON m.ledger_id=l.id").Where("m.user_id = ?", uid(c)).Order("l.id ASC").Scan(&rows).Error
	if e != nil {
		fail(c, e)
		return
	}
	ok(c, rows)
}
func (s *Server) createLedger(c *gin.Context) {
	var in struct {
		Name         string `json:"name"`
		BaseCurrency string `json:"base_currency"`
	}
	if !bind(c, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if len([]rune(in.Name)) < 1 || len([]rune(in.Name)) > 80 {
		fail(c, fault(400, "INVALID_INPUT", "账本名须为 1–80 字"))
		return
	}
	if in.BaseCurrency == "" {
		in.BaseCurrency = "CNY"
	}
	if !currencyPattern.MatchString(in.BaseCurrency) {
		fail(c, fault(400, "INVALID_INPUT", "货币须为三位大写字母"))
		return
	}
	var l model.Ledger
	e := s.DB.Transaction(func(tx *gorm.DB) error { var e error; l, e = newLedger(tx, uid(c), in.Name, in.BaseCurrency); return e })
	if e != nil {
		fail(c, e)
		return
	}
	ok(c, l)
}
func (s *Server) joinLedger(c *gin.Context) {
	var in struct {
		InviteCode string `json:"invite_code"`
	}
	if !bind(c, &in) {
		return
	}
	in.InviteCode = strings.ToUpper(strings.TrimSpace(in.InviteCode))
	if len(in.InviteCode) != 6 {
		fail(c, fault(400, "INVALID_INVITE", "请输入六位邀请码"))
		return
	}
	var l model.Ledger
	e := s.DB.Transaction(func(tx *gorm.DB) error {
		if tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("invite_code = ?", in.InviteCode).First(&l).Error != nil {
			return fault(404, "INVALID_INVITE", "邀请码不存在")
		}
		var m model.Member
		if tx.Where("ledger_id = ? AND user_id = ?", l.ID, uid(c)).First(&m).Error == nil {
			return nil
		}
		var n int64
		if e := tx.Model(&model.Member{}).Where("ledger_id = ?", l.ID).Count(&n).Error; e != nil {
			return e
		}
		if n >= 6 {
			return fault(409, "LEDGER_FULL", "账本最多容纳 6 位成员")
		}
		return tx.Create(&model.Member{LedgerID: l.ID, UserID: uid(c), Role: "MEMBER"}).Error
	})
	if e != nil {
		fail(c, e)
		return
	}
	ok(c, l)
}
func (s *Server) renameLedger(c *gin.Context) {
	if !owner(c) {
		return
	}
	var in struct {
		Name string `json:"name"`
	}
	if !bind(c, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len([]rune(in.Name)) > 80 {
		fail(c, fault(400, "INVALID_INPUT", "请输入 1–80 字账本名"))
		return
	}
	if e := s.DB.Model(&model.Ledger{}).Where("id = ?", lid(c)).Update("name", in.Name).Error; e != nil {
		fail(c, e)
		return
	}
	ok(c, nil)
}
func (s *Server) rotateInvite(c *gin.Context) {
	if !owner(c) {
		return
	}
	v := invite()
	if e := s.DB.Model(&model.Ledger{}).Where("id = ?", lid(c)).Update("invite_code", v).Error; e != nil {
		fail(c, e)
		return
	}
	ok(c, gin.H{"invite_code": v})
}
func (s *Server) members(c *gin.Context) {
	var rows []struct {
		model.Member
		DisplayName string `json:"display_name"`
		Avatar      string `json:"avatar"`
	}
	e := s.DB.Table("members m").Select("m.*, u.display_name, u.avatar").Joins("JOIN users u ON u.id=m.user_id").Where("m.ledger_id = ?", lid(c)).Order("m.id").Scan(&rows).Error
	if e != nil {
		fail(c, e)
		return
	}
	ok(c, rows)
}
func (s *Server) adminUsers(c *gin.Context) {
	var users []model.User
	if e := s.DB.Order("id").Limit(500).Find(&users).Error; e != nil {
		fail(c, e)
		return
	}
	ok(c, users)
}
func (s *Server) adminUpdateUser(c *gin.Context) {
	var in struct {
		Disabled *bool `json:"disabled"`
	}
	if !bind(c, &in) {
		return
	}
	if in.Disabled == nil || id(c) == uid(c) {
		fail(c, fault(400, "INVALID_INPUT", "不能停用当前管理员"))
		return
	}
	e := s.DB.Transaction(func(tx *gorm.DB) error {
		var u model.User
		if e := tx.First(&u, id(c)).Error; e != nil {
			return fault(404, "NOT_FOUND", "用户不存在")
		}
		var at *time.Time
		if *in.Disabled {
			now := time.Now()
			at = &now
		}
		if e := tx.Model(&u).Update("disabled_at", at).Error; e != nil {
			return e
		}
		if *in.Disabled {
			return tx.Model(&model.RefreshToken{}).Where("user_id = ? AND revoked_at IS NULL", u.ID).Update("revoked_at", time.Now()).Error
		}
		return nil
	})
	if e != nil {
		fail(c, e)
		return
	}
	ok(c, nil)
}
func (s *Server) adminSettings(c *gin.Context) { s.authConfig(c) }
func (s *Server) adminSaveSettings(c *gin.Context) {
	var in struct {
		Enabled *bool `json:"registration_enabled"`
	}
	if !bind(c, &in) {
		return
	}
	if in.Enabled == nil {
		fail(c, fault(400, "INVALID_INPUT", "请提供注册开关"))
		return
	}
	v := "false"
	if *in.Enabled {
		v = "true"
	}
	e := s.DB.Model(&model.SystemSetting{}).Where("`key` = ?", "registration_enabled").Update("value", v).Error
	if e != nil {
		fail(c, e)
		return
	}
	ok(c, nil)
}
