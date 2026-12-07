package app

import (
	"family-ledger/internal/model"
	"github.com/gin-gonic/gin"
	"regexp"
	"strings"
)

var colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func (s *Server) categories(c *gin.Context) {
	rows := []model.Category{}
	if e := s.DB.Where("ledger_id = ?", lid(c)).Order("sort, id").Find(&rows).Error; e != nil {
		fail(c, e)
		return
	}
	ok(c, rows)
}
func (s *Server) saveCategory(c *gin.Context) {
	var in struct {
		Name  string `json:"name"`
		Kind  string `json:"kind"`
		Icon  string `json:"icon"`
		Color string `json:"color"`
		Sort  int    `json:"sort"`
	}
	if !bind(c, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Color == "" {
		in.Color = "#5CA58A"
	}
	if in.Icon == "" {
		in.Icon = "🧾"
	}
	if in.Name == "" || len([]rune(in.Name)) > 40 || (in.Kind != "EXPENSE" && in.Kind != "INCOME") || !colorPattern.MatchString(in.Color) || len([]rune(in.Icon)) > 16 || in.Sort < 0 || in.Sort > 9999 {
		fail(c, fault(400, "INVALID_INPUT", "请检查分类名称、类型、图标与颜色"))
		return
	}
	row := model.Category{LedgerID: lid(c), Name: in.Name, Kind: in.Kind, Icon: in.Icon, Color: in.Color, Sort: in.Sort}
	if c.Param("id") != "" {
		var old model.Category
		if s.DB.Where("id = ? AND ledger_id = ?", id(c), lid(c)).First(&old).Error != nil {
			fail(c, fault(404, "NOT_FOUND", "分类不存在"))
			return
		}
		if old.Kind != in.Kind {
			fail(c, fault(400, "INVALID_INPUT", "分类类型不能更改"))
			return
		}
		row.ID = old.ID
		row.CreatedAt = old.CreatedAt
	}
	if e := s.DB.Save(&row).Error; e != nil {
		fail(c, e)
		return
	}
	ok(c, row)
}
func (s *Server) deleteCategory(c *gin.Context) {
	r := s.DB.Where("id = ? AND ledger_id = ?", id(c), lid(c)).Delete(&model.Category{})
	if r.Error != nil {
		fail(c, r.Error)
		return
	}
	if r.RowsAffected == 0 {
		fail(c, fault(404, "NOT_FOUND", "分类不存在"))
		return
	}
	ok(c, nil)
}
func (s *Server) accounts(c *gin.Context) {
	rows := []model.Account{}
	if e := s.DB.Where("ledger_id = ?", lid(c)).Order("sort, id").Find(&rows).Error; e != nil {
		fail(c, e)
		return
	}
	ok(c, rows)
}
func (s *Server) saveAccount(c *gin.Context) {
	var in struct {
		Name               string `json:"name"`
		Type               string `json:"type"`
		Sort               int    `json:"sort"`
		ManualBalanceMinor int64  `json:"manual_balance_minor"`
	}
	if !bind(c, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len([]rune(in.Name)) > 80 || len(in.Type) > 30 || in.ManualBalanceMinor > 1e12 || in.ManualBalanceMinor < -1e12 {
		fail(c, fault(400, "INVALID_INPUT", "账户信息无效"))
		return
	}
	row := model.Account{LedgerID: lid(c), Name: in.Name, Type: in.Type, Sort: in.Sort, ManualBalanceMinor: in.ManualBalanceMinor, BalanceSource: "MANUAL"}
	if c.Param("id") != "" {
		if s.DB.Where("id = ? AND ledger_id = ?", id(c), lid(c)).First(&row).Error != nil {
			fail(c, fault(404, "NOT_FOUND", "账户不存在"))
			return
		}
		row.Name = in.Name
		row.Type = in.Type
		row.Sort = in.Sort
		row.ManualBalanceMinor = in.ManualBalanceMinor
	}
	if e := s.DB.Save(&row).Error; e != nil {
		fail(c, e)
		return
	}
	ok(c, row)
}
func (s *Server) deleteAccount(c *gin.Context) {
	r := s.DB.Where("id = ? AND ledger_id = ?", id(c), lid(c)).Delete(&model.Account{})
	if r.Error != nil {
		fail(c, r.Error)
		return
	}
	if r.RowsAffected == 0 {
		fail(c, fault(404, "NOT_FOUND", "账户不存在"))
		return
	}
	ok(c, nil)
}
