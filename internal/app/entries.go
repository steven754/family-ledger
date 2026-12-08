package app

import (
	"encoding/base64"
	"encoding/json"
	"family-ledger/internal/model"
	"family-ledger/pkg/money"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

func validDay(v string) bool {
	t, e := time.Parse("2006-01-02", v)
	return e == nil && t.Format("2006-01-02") == v && v >= "1900-01-01" && v <= "2199-12-31"
}

type entryInput struct {
	Type         string          `json:"type"`
	Currency     string          `json:"currency"`
	AmountMinor  int64           `json:"amount_minor"`
	FxRateMicros int64           `json:"fx_rate_micros"`
	Day          string          `json:"day"`
	OccurredAt   time.Time       `json:"occurred_at"`
	PaidByUserID uint64          `json:"paid_by_user_id"`
	CategoryID   *uint64         `json:"category_id"`
	AccountID    *uint64         `json:"account_id"`
	Note         string          `json:"note"`
	Meta         json.RawMessage `json:"meta"`
	Version      uint64          `json:"version"`
}

func (s *Server) validateEntry(c *gin.Context, in entryInput) (model.Entry, error) {
	l := c.MustGet("ledger").(model.Ledger)
	if in.Currency == "" {
		in.Currency = l.BaseCurrency
	}
	if in.FxRateMicros == 0 {
		in.FxRateMicros = 1_000_000
	}
	base, e := money.Base(in.AmountMinor, in.FxRateMicros)
	if e != nil || !currencyPattern.MatchString(in.Currency) || !validDay(in.Day) || len([]rune(in.Note)) > 1000 || (in.Type != "EXPENSE" && in.Type != "INCOME" && in.Type != "TRANSFER") {
		return model.Entry{}, fault(400, "INVALID_INPUT", "请检查金额、日期、货币和备注")
	}
	if in.Currency == l.BaseCurrency && in.FxRateMicros != 1_000_000 {
		return model.Entry{}, fault(400, "INVALID_RATE", "本位币汇率必须为 1")
	}
	if in.OccurredAt.IsZero() {
		in.OccurredAt = time.Now().UTC()
	}
	if in.OccurredAt.Year() < 1900 || in.OccurredAt.Year() > 2199 {
		return model.Entry{}, fault(400, "INVALID_INPUT", "发生时间无效")
	}
	if in.PaidByUserID == 0 {
		in.PaidByUserID = uid(c)
	}
	var count int64
	if e := s.DB.Model(&model.Member{}).Where("ledger_id = ? AND user_id = ?", lid(c), in.PaidByUserID).Count(&count).Error; e != nil {
		return model.Entry{}, e
	}
	if count != 1 {
		return model.Entry{}, fault(400, "INVALID_PAYER", "付款人必须是本账本成员")
	}
	if in.Type != "TRANSFER" {
		if in.CategoryID == nil {
			return model.Entry{}, fault(400, "INVALID_CATEGORY", "请选择分类")
		}
		if e := s.DB.Model(&model.Category{}).Where("id = ? AND ledger_id = ? AND kind = ?", *in.CategoryID, lid(c), in.Type).Count(&count).Error; e != nil {
			return model.Entry{}, e
		}
		if count != 1 {
			return model.Entry{}, fault(400, "INVALID_CATEGORY", "分类不存在或类型不匹配")
		}
	} else {
		in.CategoryID = nil
	}
	if in.AccountID != nil {
		if e := s.DB.Model(&model.Account{}).Where("id = ? AND ledger_id = ?", *in.AccountID, lid(c)).Count(&count).Error; e != nil {
			return model.Entry{}, e
		}
		if count != 1 {
			return model.Entry{}, fault(400, "INVALID_ACCOUNT", "账户不属于本账本或已删除")
		}
	}
	if len(in.Meta) == 0 {
		in.Meta = json.RawMessage(`{}`)
	}
	var meta map[string]json.RawMessage
	if json.Unmarshal(in.Meta, &meta) != nil || meta == nil {
		return model.Entry{}, fault(400, "INVALID_INPUT", "meta 必须是 JSON 对象")
	}
	if in.Type == "TRANSFER" {
		var target uint64
		if json.Unmarshal(meta["to_account_id"], &target) != nil || in.AccountID == nil || target == *in.AccountID {
			return model.Entry{}, fault(400, "INVALID_TRANSFER", "请选择不同的转出和转入账户")
		}
		if e := s.DB.Model(&model.Account{}).Where("id = ? AND ledger_id = ?", target, lid(c)).Count(&count).Error; e != nil {
			return model.Entry{}, e
		}
		if count != 1 {
			return model.Entry{}, fault(400, "INVALID_TRANSFER", "转入账户不存在")
		}
	}
	return model.Entry{LedgerID: lid(c), Type: in.Type, Currency: in.Currency, AmountMinor: in.AmountMinor, FxRateMicros: in.FxRateMicros, AmountBaseMinor: base, Day: in.Day, OccurredAt: in.OccurredAt.UTC(), PaidByUserID: in.PaidByUserID, CategoryID: in.CategoryID, AccountID: in.AccountID, Note: strings.TrimSpace(in.Note), Meta: in.Meta}, nil
}
func (s *Server) saveEntry(c *gin.Context) {
	var in entryInput
	if !bind(c, &in) {
		return
	}
	row, e := s.validateEntry(c, in)
	if e != nil {
		fail(c, e)
		return
	}
	if c.Param("id") == "" {
		row.CreatedByUserID = uid(c)
		row.Version = 1
		if e = s.DB.Create(&row).Error; e != nil {
			fail(c, e)
			return
		}
		ok(c, row)
		return
	}
	if in.Version == 0 {
		fail(c, fault(400, "VERSION_REQUIRED", "更新必须提供版本号"))
		return
	}
	var old model.Entry
	if s.DB.Where("id = ? AND ledger_id = ?", id(c), lid(c)).First(&old).Error != nil {
		fail(c, fault(404, "NOT_FOUND", "记录不存在或已删除"))
		return
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	if !now.After(old.UpdatedAt) {
		now = old.UpdatedAt.Add(time.Microsecond)
	}
	result := s.DB.Model(&model.Entry{}).Where("id = ? AND ledger_id = ? AND version = ?", old.ID, lid(c), in.Version).Updates(map[string]any{"type": row.Type, "currency": row.Currency, "amount_minor": row.AmountMinor, "fx_rate_micros": row.FxRateMicros, "amount_base_minor": row.AmountBaseMinor, "day": row.Day, "occurred_at": row.OccurredAt, "paid_by_user_id": row.PaidByUserID, "category_id": row.CategoryID, "account_id": row.AccountID, "note": row.Note, "meta": row.Meta, "version": gorm.Expr("version + 1"), "updated_at": now})
	if result.Error != nil {
		fail(c, result.Error)
		return
	}
	if result.RowsAffected == 0 {
		fail(c, fault(409, "VERSION_CONFLICT", "这笔记录已被家人修改，请刷新后重试"))
		return
	}
	row.ID = old.ID
	row.CreatedAt = old.CreatedAt
	row.CreatedByUserID = old.CreatedByUserID
	row.UpdatedAt = now
	row.Version = in.Version + 1
	ok(c, row)
}
func (s *Server) deleteEntry(c *gin.Context) {
	version, e := strconv.ParseUint(c.Query("version"), 10, 64)
	if e != nil || version == 0 {
		fail(c, fault(400, "VERSION_REQUIRED", "删除必须提供版本号"))
		return
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	r := s.DB.Model(&model.Entry{}).Where("id = ? AND ledger_id = ? AND version = ?", id(c), lid(c), version).Updates(map[string]any{"deleted_at": now, "updated_at": now, "version": gorm.Expr("version + 1")})
	if r.Error != nil {
		fail(c, r.Error)
		return
	}
	if r.RowsAffected == 0 {
		fail(c, fault(409, "VERSION_CONFLICT", "记录已修改或删除，请刷新后重试"))
		return
	}
	ok(c, nil)
}

type cursor struct {
	Mode   string    `json:"m"`
	Order  string    `json:"o"`
	Ledger uint64    `json:"l"`
	Day    string    `json:"d,omitempty"`
	Time   time.Time `json:"t"`
	ID     uint64    `json:"i"`
	Filter string    `json:"f"`
}

func encodeCursor(v cursor) string {
	b, _ := json.Marshal(v)
	return base64.RawURLEncoding.EncodeToString(b)
}
func (s *Server) entries(c *gin.Context) {
	mode := c.DefaultQuery("mode", "browse")
	order := c.DefaultQuery("order", "desc")
	if (mode != "browse" && mode != "sync") || (order != "asc" && order != "desc") || (mode == "browse" && order != "desc") {
		fail(c, fault(400, "INVALID_INPUT", "浏览模式使用 desc；同步模式支持 asc/desc"))
		return
	}
	limit := 50
	if v := c.Query("limit"); v != "" {
		n, e := strconv.Atoi(v)
		if e != nil || n < 1 || n > 200 {
			fail(c, fault(400, "INVALID_INPUT", "limit 范围为 1–200"))
			return
		}
		limit = n
	}
	q := s.DB.Model(&model.Entry{}).Where("ledger_id = ?", lid(c))
	if mode == "sync" {
		q = q.Unscoped()
	}
	from, to := c.Query("from"), c.Query("to")
	if (from != "" && !validDay(from)) || (to != "" && !validDay(to)) || (from != "" && to != "" && from > to) {
		fail(c, fault(400, "INVALID_INPUT", "日期范围无效"))
		return
	}
	if from != "" {
		q = q.Where("day >= ?", from)
	}
	if to != "" {
		q = q.Where("day <= ?", to)
	}
	search := strings.TrimSpace(c.Query("q"))
	if len([]rune(search)) > 100 {
		fail(c, fault(400, "INVALID_INPUT", "搜索词过长"))
		return
	}
	if search != "" {
		q = q.Where("note LIKE ?", "%"+search+"%")
	}
	payer := c.Query("paid_by_user_id")
	if payer != "" {
		n, e := strconv.ParseUint(payer, 10, 64)
		if e != nil {
			fail(c, fault(400, "INVALID_INPUT", "付款人无效"))
			return
		}
		q = q.Where("paid_by_user_id = ?", n)
	}
	entryType := c.Query("type")
	if entryType != "" {
		if entryType != "EXPENSE" && entryType != "INCOME" && entryType != "TRANSFER" {
			fail(c, fault(400, "INVALID_INPUT", "账单类型无效"))
			return
		}
		q = q.Where("type = ?", entryType)
	}
	filterText := from + "|" + to + "|" + search + "|" + payer
	if entryType != "" {
		filterText += "|" + entryType
	}
	filter := digest(filterText)
	if raw := c.Query("cursor"); raw != "" {
		var cur cursor
		b, e := base64.RawURLEncoding.DecodeString(raw)
		if e != nil || json.Unmarshal(b, &cur) != nil || cur.Mode != mode || cur.Order != order || cur.Ledger != lid(c) || cur.Filter != filter || cur.ID == 0 || cur.Time.IsZero() {
			fail(c, fault(400, "INVALID_CURSOR", "分页游标无效，请刷新"))
			return
		}
		if mode == "browse" {
			if !validDay(cur.Day) {
				fail(c, fault(400, "INVALID_CURSOR", "分页游标无效"))
				return
			}
			q = q.Where("(day < ? OR (day = ? AND occurred_at < ?) OR (day = ? AND occurred_at = ? AND id < ?))", cur.Day, cur.Day, cur.Time, cur.Day, cur.Time, cur.ID)
		} else {
			op := "<"
			if order == "asc" {
				op = ">"
			}
			q = q.Where("(updated_at "+op+" ? OR (updated_at = ? AND id "+op+" ?))", cur.Time, cur.Time, cur.ID)
		}
	}
	if mode == "browse" {
		q = q.Order("day DESC, occurred_at DESC, id DESC")
	} else {
		q = q.Order("updated_at " + order + ", id " + order)
	}
	rows := []model.Entry{}
	if e := q.Limit(limit + 1).Find(&rows).Error; e != nil {
		fail(c, e)
		return
	}
	more := len(rows) > limit
	if more {
		rows = rows[:limit]
	}
	next := ""
	checkpoint := ""
	if len(rows) > 0 {
		v := rows[len(rows)-1]
		t := v.OccurredAt
		if mode == "sync" {
			t = v.UpdatedAt
		}
		checkpoint = encodeCursor(cursor{Mode: mode, Order: order, Ledger: lid(c), Day: v.Day, Time: t, ID: v.ID, Filter: filter})
		if more {
			next = checkpoint
		}
	}
	ok(c, gin.H{"items": rows, "next_cursor": next, "checkpoint": checkpoint, "has_more": more})
}
