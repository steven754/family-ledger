package app

import (
	"family-ledger/internal/model"
	"github.com/gin-gonic/gin"
	"strconv"
	"time"
)

var china, _ = time.LoadLocation("Asia/Shanghai")

func (s *Server) summary(c *gin.Context) {
	today := time.Now().In(china)
	month := today.Format("2006-01") + "-01"
	next := time.Date(today.Year(), today.Month()+1, 1, 0, 0, 0, 0, china).Format("2006-01-02")
	last7 := today.AddDate(0, 0, -6).Format("2006-01-02")
	var result struct {
		Last7Expense int64 `json:"last_7_expense"`
		MonthExpense int64 `json:"month_expense"`
		MonthIncome  int64 `json:"month_income"`
		TotalExpense int64 `json:"total_expense"`
		TotalIncome  int64 `json:"total_income"`
		Balance      int64 `json:"balance"`
	}
	e := s.DB.Model(&model.Entry{}).Where("ledger_id = ?", lid(c)).Select(`COALESCE(SUM(CASE WHEN type='EXPENSE' AND day>=? AND day<=? THEN amount_base_minor ELSE 0 END),0) last7_expense, COALESCE(SUM(CASE WHEN type='EXPENSE' AND day>=? AND day<? THEN amount_base_minor ELSE 0 END),0) month_expense, COALESCE(SUM(CASE WHEN type='INCOME' AND day>=? AND day<? THEN amount_base_minor ELSE 0 END),0) month_income, COALESCE(SUM(CASE WHEN type='EXPENSE' THEN amount_base_minor ELSE 0 END),0) total_expense, COALESCE(SUM(CASE WHEN type='INCOME' THEN amount_base_minor ELSE 0 END),0) total_income`, last7, today.Format("2006-01-02"), month, next, month, next).Scan(&result).Error
	if e != nil {
		fail(c, e)
		return
	}
	result.Balance = result.TotalIncome - result.TotalExpense
	ok(c, result)
}
func (s *Server) statistics(c *gin.Context) {
	from, to := c.Query("from"), c.Query("to")
	if !validDay(from) || !validDay(to) || from > to {
		fail(c, fault(400, "INVALID_RANGE", "请选择有效的记账日期范围"))
		return
	}
	a, _ := time.Parse("2006-01-02", from)
	b, _ := time.Parse("2006-01-02", to)
	if b.Sub(a) > 366*24*time.Hour {
		fail(c, fault(400, "INVALID_RANGE", "一次最多查询 367 天"))
		return
	}
	var categoryPayer uint64
	if raw := c.Query("category_paid_by_user_id"); raw != "" {
		var err error
		categoryPayer, err = strconv.ParseUint(raw, 10, 64)
		if err != nil || categoryPayer == 0 {
			fail(c, fault(400, "INVALID_PAYER", "请选择有效的付款人"))
			return
		}
		var count int64
		if err = s.DB.Model(&model.Member{}).Where("ledger_id = ? AND user_id = ?", lid(c), categoryPayer).Count(&count).Error; err != nil {
			fail(c, err)
			return
		}
		if count == 0 {
			fail(c, fault(400, "INVALID_PAYER", "付款人不是当前账本成员"))
			return
		}
	}
	var totals struct {
		Expense int64 `json:"expense"`
		Income  int64 `json:"income"`
		Balance int64 `json:"balance"`
	}
	e := s.DB.Model(&model.Entry{}).Where("ledger_id = ? AND day BETWEEN ? AND ?", lid(c), from, to).Select("COALESCE(SUM(CASE WHEN type='EXPENSE' THEN amount_base_minor ELSE 0 END),0) expense, COALESCE(SUM(CASE WHEN type='INCOME' THEN amount_base_minor ELSE 0 END),0) income").Scan(&totals).Error
	if e != nil {
		fail(c, e)
		return
	}
	totals.Balance = totals.Income - totals.Expense
	members := []struct {
		UserID uint64 `json:"user_id"`
		Name   string `json:"name"`
		Amount int64  `json:"amount"`
	}{}
	e = s.DB.Table("members m").Select("m.user_id, u.display_name name, COALESCE(SUM(e.amount_base_minor),0) amount").Joins("JOIN users u ON u.id=m.user_id").Joins("LEFT JOIN entries e ON e.ledger_id=m.ledger_id AND e.paid_by_user_id=m.user_id AND e.type='EXPENSE' AND e.deleted_at IS NULL AND e.day BETWEEN ? AND ?", from, to).Where("m.ledger_id = ?", lid(c)).Group("m.user_id,u.display_name").Order("amount DESC,m.user_id").Scan(&members).Error
	if e != nil {
		fail(c, e)
		return
	}
	cats := []struct {
		ID     *uint64 `json:"id"`
		Name   string  `json:"name"`
		Icon   string  `json:"icon"`
		Color  string  `json:"color"`
		Amount int64   `json:"amount"`
	}{}
	categoryQuery := s.DB.Table("entries e").Select("e.category_id id, COALESCE(c.name,'未分类') name, COALESCE(c.icon,'🧾') icon, COALESCE(c.color,'#94A3B8') color, SUM(e.amount_base_minor) amount").Joins("LEFT JOIN categories c ON c.id=e.category_id AND c.ledger_id=e.ledger_id").Where("e.ledger_id = ? AND e.type='EXPENSE' AND e.deleted_at IS NULL AND e.day BETWEEN ? AND ?", lid(c), from, to)
	if categoryPayer != 0 {
		categoryQuery = categoryQuery.Where("e.paid_by_user_id = ?", categoryPayer)
	}
	e = categoryQuery.Group("e.category_id,c.name,c.icon,c.color").Order("amount DESC,e.category_id").Scan(&cats).Error
	if e != nil {
		fail(c, e)
		return
	}
	var categoryExpense int64
	for _, category := range cats {
		categoryExpense += category.Amount
	}
	type daily struct {
		Day     string `json:"day"`
		Expense int64  `json:"expense"`
		Income  int64  `json:"income"`
	}
	points := []daily{}
	e = s.DB.Model(&model.Entry{}).Where("ledger_id = ? AND day BETWEEN ? AND ?", lid(c), from, to).Select("day, SUM(CASE WHEN type='EXPENSE' THEN amount_base_minor ELSE 0 END) expense, SUM(CASE WHEN type='INCOME' THEN amount_base_minor ELSE 0 END) income").Group("day").Order("day").Scan(&points).Error
	if e != nil {
		fail(c, e)
		return
	}
	byDay := map[string]daily{}
	for _, d := range points {
		byDay[d.Day] = d
	}
	trend := []daily{}
	for d := a; !d.After(b); d = d.AddDate(0, 0, 1) {
		key := d.Format("2006-01-02")
		v, exists := byDay[key]
		if !exists {
			v = daily{Day: key}
		}
		trend = append(trend, v)
	}
	ok(c, gin.H{"from": from, "to": to, "basis": "day", "totals": totals, "members": members, "categories": cats, "category_expense": categoryExpense, "category_paid_by_user_id": categoryPayer, "daily": trend})
}
