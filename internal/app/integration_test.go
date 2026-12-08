package app

import (
	"bytes"
	"encoding/json"
	"family-ledger/internal/config"
	"family-ledger/internal/model"
	"fmt"
	"github.com/gin-gonic/gin"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

type envelope struct {
	Code    string          `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func TestMySQLApplication(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN required for MySQL integration tests")
	}
	if !strings.Contains(dsn, "/family_ledger_test?") {
		t.Fatal("integration tests require isolated family_ledger_test database")
	}
	gin.SetMode(gin.TestMode)
	s, e := Open(config.Config{DSN: dsn, Secret: "integration-secret-at-least-32-bytes", AccessTTL: 24 * time.Hour, RefreshTTL: 30 * 24 * time.Hour})
	if e != nil {
		t.Fatal(e)
	}
	for _, table := range []string{"attachments", "entries", "accounts", "categories", "members", "ledgers", "refresh_tokens", "login_attempts", "users", "system_settings"} {
		if e := s.DB.Exec("DELETE FROM " + table).Error; e != nil {
			t.Fatal(e)
		}
	}
	if e := s.Migrate(); e != nil {
		t.Fatal(e)
	}
	router := s.Router()
	call := func(method, path, token string, body any, cookie *http.Cookie) (envelope, *httptest.ResponseRecorder) {
		var b bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&b).Encode(body)
		}
		req := httptest.NewRequest(method, "/api"+path, &b)
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		var out envelope
		if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
			t.Fatal(w.Body.String(), e)
		}
		return out, w
	}
	must := func(method, path, token string, body any) json.RawMessage {
		out, w := call(method, path, token, body, nil)
		if w.Code != 200 {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		return out.Data
	}
	var session struct {
		User    model.User `json:"user"`
		Access  string     `json:"access_token"`
		Expires int        `json:"expires_in"`
	}
	var cookie *http.Cookie
	t.Run("registration_admin_seed_unique_default_name", func(t *testing.T) {
		out, w := call("POST", "/auth/register", "", gin.H{"email": "owner@example.test", "display_name": "小林", "password": "testpassword123"}, nil)
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
		_ = json.Unmarshal(out.Data, &session)
		if session.User.Role != "ADMIN" || session.Expires != 86400 {
			t.Fatal(session)
		}
		cookie = w.Result().Cookies()[0]
		if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
			t.Fatal("refresh cookie must be HttpOnly + Strict")
		}
	})
	token := session.Access
	var ledgerRows []struct {
		model.Ledger
		Role string `json:"role"`
	}
	_ = json.Unmarshal(must("GET", "/ledgers", token, nil), &ledgerRows)
	l := ledgerRows[0]
	if l.Name != "小林的账本" {
		t.Fatal(l)
	}
	prefix := fmt.Sprintf("/ledgers/%d", l.ID)
	var cats []model.Category
	var accounts []model.Account
	_ = json.Unmarshal(must("GET", prefix+"/categories", token, nil), &cats)
	_ = json.Unmarshal(must("GET", prefix+"/accounts", token, nil), &accounts)
	if len(cats) != 15 || len(accounts) != 4 {
		t.Fatal("missing presets")
	}
	var expenseID, incomeID uint64
	for _, c := range cats {
		if c.Kind == "EXPENSE" {
			expenseID = c.ID
		} else {
			incomeID = c.ID
		}
	}
	var other struct {
		User   model.User `json:"user"`
		Access string     `json:"access_token"`
	}
	_ = json.Unmarshal(must("POST", "/auth/register", "", gin.H{"email": "member@example.test", "display_name": "小周", "password": "testpassword123"}), &other)
	t.Run("ledger_access_and_join", func(t *testing.T) {
		out, w := call("GET", prefix+"/entries", other.Access, nil, nil)
		if w.Code != 403 || out.Code != "NOT_A_MEMBER" {
			t.Fatal(w.Body.String())
		}
		must("POST", "/ledgers/join", other.Access, gin.H{"invite_code": l.InviteCode})
		out, w = call("PATCH", prefix, other.Access, gin.H{"name": "hack"}, nil)
		if w.Code != 403 || out.Code != "OWNER_REQUIRED" {
			t.Fatal(w.Body.String())
		}
		must("POST", "/ledgers/join", other.Access, gin.H{"invite_code": l.InviteCode})
	})
	today := time.Now().In(china).Format("2006-01-02")
	oldDay := time.Now().In(china).AddDate(0, -2, 0).Format("2006-01-02")
	payload := func(amount int64, day, kind string) gin.H {
		cat := expenseID
		if kind == "INCOME" {
			cat = incomeID
		}
		return gin.H{"type": kind, "currency": "CNY", "amount_minor": amount, "fx_rate_micros": 1000000, "day": day, "occurred_at": "2020-01-01T08:00:00Z", "paid_by_user_id": session.User.ID, "category_id": cat, "account_id": accounts[0].ID, "note": "test", "meta": gin.H{}}
	}
	var first, backfill model.Entry
	t.Run("integer_amounts_and_day_based_totals", func(t *testing.T) {
		_ = json.Unmarshal(must("POST", prefix+"/entries", token, payload(10000, today, "EXPENSE")), &first)
		_ = json.Unmarshal(must("POST", prefix+"/entries", token, payload(800, oldDay, "EXPENSE")), &backfill)
		must("POST", prefix+"/entries", token, payload(50000, today, "INCOME"))
		foreign := payload(250, today, "EXPENSE")
		foreign["currency"] = "USD"
		foreign["fx_rate_micros"] = 7000000
		foreign["paid_by_user_id"] = other.User.ID
		must("POST", prefix+"/entries", token, foreign)
		var sum map[string]int64
		_ = json.Unmarshal(must("GET", prefix+"/summary", token, nil), &sum)
		if sum["total_expense"] != 12550 || sum["month_expense"] != 11750 || sum["last_7_expense"] != 11750 || sum["total_income"] != 50000 || sum["balance"] != 37450 {
			t.Fatal(sum)
		}
	})
	t.Run("transfer_excluded_and_cross_ledger_validation", func(t *testing.T) {
		p := payload(1000, today, "TRANSFER")
		p["meta"] = gin.H{"to_account_id": accounts[1].ID}
		must("POST", prefix+"/entries", token, p)
		p["meta"] = gin.H{"to_account_id": accounts[0].ID}
		out, w := call("POST", prefix+"/entries", token, p, nil)
		if w.Code != 400 || out.Code != "INVALID_TRANSFER" {
			t.Fatal(w.Body.String())
		}
		p = payload(100, today, "EXPENSE")
		p["paid_by_user_id"] = 99999
		out, w = call("POST", prefix+"/entries", token, p, nil)
		if w.Code != 400 || out.Code != "INVALID_PAYER" {
			t.Fatal(w.Body.String())
		}
		p = payload(100, today, "EXPENSE")
		p["category_id"] = incomeID
		out, w = call("POST", prefix+"/entries", token, p, nil)
		if w.Code != 400 || out.Code != "INVALID_CATEGORY" {
			t.Fatal(w.Body.String())
		}
	})
	t.Run("browse_cursor_uses_day_not_update", func(t *testing.T) {
		next := ""
		seen := map[uint64]bool{}
		last := "9999-99-99"
		for i := 0; i < 10; i++ {
			var page struct {
				Items []model.Entry `json:"items"`
				Next  string        `json:"next_cursor"`
				More  bool          `json:"has_more"`
			}
			_ = json.Unmarshal(must("GET", prefix+"/entries?limit=2&cursor="+next, token, nil), &page)
			for _, entry := range page.Items {
				if entry.Day > last || seen[entry.ID] {
					t.Fatal("order/duplicate", entry)
				}
				last = entry.Day
				seen[entry.ID] = true
			}
			if !page.More {
				break
			}
			next = page.Next
		}
		if len(seen) != 5 || last != oldDay {
			t.Fatal(len(seen), last)
		}
		out, w := call("GET", prefix+"/entries?cursor=bad", token, nil, nil)
		if w.Code != 400 || out.Code != "INVALID_CURSOR" {
			t.Fatal(w.Body.String())
		}
	})
	t.Run("optimistic_lock_atomic", func(t *testing.T) {
		p := payload(12000, today, "EXPENSE")
		p["version"] = first.Version
		path := fmt.Sprintf("%s/entries/%d", prefix, first.ID)
		must("PUT", path, other.Access, p)
		out, w := call("PUT", path, token, p, nil)
		if w.Code != 409 || out.Code != "VERSION_CONFLICT" {
			t.Fatal(w.Body.String())
		}
		out, w = call("DELETE", path+"?version=1", token, nil, nil)
		if w.Code != 409 || out.Code != "VERSION_CONFLICT" {
			t.Fatal(w.Body.String())
		}
	})
	t.Run("soft_delete_excluded_and_sync_tombstones", func(t *testing.T) {
		must("DELETE", fmt.Sprintf("%s/entries/%d?version=1", prefix, backfill.ID), token, nil)
		var rows struct {
			Items []model.Entry `json:"items"`
		}
		_ = json.Unmarshal(must("GET", prefix+"/entries?mode=sync&order=asc", token, nil), &rows)
		found := false
		for _, e := range rows.Items {
			if e.ID == backfill.ID {
				found = e.DeletedAt.Valid && e.Version == 2
			}
		}
		if !found {
			t.Fatal("sync missing tombstone")
		}
		_ = json.Unmarshal(must("GET", prefix+"/entries", token, nil), &rows)
		for _, e := range rows.Items {
			if e.ID == backfill.ID {
				t.Fatal("deleted entry visible")
			}
		}
		var sum map[string]int64
		_ = json.Unmarshal(must("GET", prefix+"/summary", token, nil), &sum)
		if sum["total_expense"] != 13750 || sum["total_income"] != 50000 {
			t.Fatal(sum)
		}
	})
	t.Run("statistics_group_by_payer_category_day", func(t *testing.T) {
		var out struct {
			Totals     struct{ Expense, Income, Balance int64 }
			Members    []struct{ Amount int64 }
			Categories []struct{ Amount int64 }
			Daily      []struct {
				Day     string
				Expense int64
			}
		}
		_ = json.Unmarshal(must("GET", prefix+"/statistics?from="+today+"&to="+today, token, nil), &out)
		if out.Totals.Expense != 13750 || out.Totals.Income != 50000 || len(out.Members) != 2 || len(out.Daily) != 1 || out.Daily[0].Day != today {
			t.Fatalf("%+v", out)
		}
		var sum int64
		for _, m := range out.Members {
			sum += m.Amount
		}
		if sum != 13750 {
			t.Fatal(sum)
		}
	})
	t.Run("member_category_filter_and_expense_drilldown", func(t *testing.T) {
		var scoped model.Ledger
		_ = json.Unmarshal(must("POST", "/ledgers", token, gin.H{"name": "成员统计测试", "base_currency": "CNY"}), &scoped)
		path := fmt.Sprintf("/ledgers/%d", scoped.ID)
		must("POST", "/ledgers/join", other.Access, gin.H{"invite_code": scoped.InviteCode})
		var noSpend struct {
			User   model.User
			Access string `json:"access_token"`
		}
		_ = json.Unmarshal(must("POST", "/auth/register", "", gin.H{"email": "no-spend@example.test", "display_name": "暂无支出", "password": "testpassword123"}), &noSpend)
		must("POST", "/ledgers/join", noSpend.Access, gin.H{"invite_code": scoped.InviteCode})
		var scopedCats []model.Category
		var scopedAccounts []model.Account
		_ = json.Unmarshal(must("GET", path+"/categories", token, nil), &scopedCats)
		_ = json.Unmarshal(must("GET", path+"/accounts", token, nil), &scopedAccounts)
		expenseCats := []uint64{}
		var incomeCat uint64
		for _, cat := range scopedCats {
			if cat.Kind == "EXPENSE" {
				expenseCats = append(expenseCats, cat.ID)
			} else {
				incomeCat = cat.ID
			}
		}
		create := func(amount int64, day, kind string, payer, category uint64, rate int64) model.Entry {
			p := gin.H{"type": kind, "currency": "CNY", "amount_minor": amount, "fx_rate_micros": rate, "day": day, "occurred_at": "2020-01-01T08:00:00Z", "paid_by_user_id": payer, "category_id": category, "account_id": scopedAccounts[0].ID, "meta": gin.H{"to_account_id": scopedAccounts[1].ID}}
			if rate != 1000000 {
				p["currency"] = "USD"
			}
			var row model.Entry
			_ = json.Unmarshal(must("POST", path+"/entries", token, p), &row)
			return row
		}
		create(100, "2026-11-01", "EXPENSE", session.User.ID, expenseCats[0], 1000000)
		create(100, "2026-11-30", "EXPENSE", session.User.ID, expenseCats[1], 3000000)
		create(200, "2026-11-15", "EXPENSE", other.User.ID, expenseCats[0], 1000000)
		create(600, "2026-10-31", "EXPENSE", session.User.ID, expenseCats[0], 1000000)
		create(600, "2026-12-01", "EXPENSE", session.User.ID, expenseCats[0], 1000000)
		deleted := create(700, "2026-11-15", "EXPENSE", session.User.ID, expenseCats[0], 1000000)
		must("DELETE", fmt.Sprintf("%s/entries/%d?version=1", path, deleted.ID), token, nil)
		create(800, "2026-11-15", "INCOME", session.User.ID, incomeCat, 1000000)
		create(900, "2026-11-15", "TRANSFER", session.User.ID, 0, 1000000)
		// Historical spending must remain visible after its category is removed.
		must("DELETE", fmt.Sprintf("%s/categories/%d", path, expenseCats[1]), token, nil)
		rangeQuery := "from=2026-11-01&to=2026-11-30"
		var all, selected map[string]json.RawMessage
		_ = json.Unmarshal(must("GET", path+"/statistics?"+rangeQuery, token, nil), &all)
		selectedJSON := must("GET", path+"/statistics?"+rangeQuery+fmt.Sprintf("&category_paid_by_user_id=%d", session.User.ID), token, nil)
		_ = json.Unmarshal(selectedJSON, &selected)
		for _, key := range []string{"totals", "members", "daily"} {
			if !reflect.DeepEqual(all[key], selected[key]) {
				t.Fatalf("category filter changed %s", key)
			}
		}
		var stats struct {
			Totals     struct{ Expense, Income int64 }
			Categories []struct {
				ID     uint64
				Amount int64
			}
			CategoryExpense int64  `json:"category_expense"`
			CategoryPayer   uint64 `json:"category_paid_by_user_id"`
		}
		_ = json.Unmarshal(selectedJSON, &stats)
		if stats.Totals.Expense != 600 || stats.Totals.Income != 800 || stats.CategoryExpense != 400 || stats.CategoryPayer != session.User.ID || len(stats.Categories) != 2 || stats.Categories[0].Amount != 300 || stats.Categories[1].Amount != 100 {
			t.Fatalf("wrong selected spending: %+v", stats)
		}
		var empty struct {
			Categories      []any
			CategoryExpense int64 `json:"category_expense"`
		}
		_ = json.Unmarshal(must("GET", path+"/statistics?"+rangeQuery+fmt.Sprintf("&category_paid_by_user_id=%d", noSpend.User.ID), token, nil), &empty)
		if empty.Categories == nil || len(empty.Categories) != 0 || empty.CategoryExpense != 0 {
			t.Fatalf("wrong empty statistics: %+v", empty)
		}
		for _, invalid := range []string{"0", "-1", "abc", "999999999"} {
			out, w := call("GET", path+"/statistics?"+rangeQuery+"&category_paid_by_user_id="+invalid, token, nil, nil)
			if w.Code != 400 || out.Code != "INVALID_PAYER" {
				t.Fatal(w.Body.String())
			}
		}
		listPath := path + "/entries?" + rangeQuery + fmt.Sprintf("&paid_by_user_id=%d&limit=1&type=EXPENSE", session.User.ID)
		next := ""
		seen := map[uint64]bool{}
		var total int64
		for i := 0; i < 3; i++ {
			var page struct {
				Items []model.Entry
				Next  string `json:"next_cursor"`
				More  bool   `json:"has_more"`
			}
			_ = json.Unmarshal(must("GET", listPath+"&cursor="+next, token, nil), &page)
			for _, entry := range page.Items {
				if seen[entry.ID] || entry.Type != "EXPENSE" || entry.PaidByUserID != session.User.ID || entry.Day < "2026-11-01" || entry.Day > "2026-11-30" || entry.DeletedAt.Valid {
					t.Fatalf("invalid drilldown row: %+v", entry)
				}
				seen[entry.ID] = true
				total += entry.AmountBaseMinor
			}
			if !page.More {
				break
			}
			next = page.Next
		}
		if len(seen) != 2 || total != stats.CategoryExpense || next == "" {
			t.Fatalf("incomplete drilldown: %d rows, %d total", len(seen), total)
		}
		for _, replacement := range []string{"type=INCOME", "type="} {
			out, w := call("GET", strings.Replace(listPath, "type=EXPENSE", replacement, 1)+"&cursor="+next, token, nil, nil)
			if w.Code != 400 || out.Code != "INVALID_CURSOR" {
				t.Fatal(w.Body.String())
			}
		}
		out, w := call("GET", path+"/entries?type=INVALID", token, nil, nil)
		if w.Code != 400 || out.Code != "INVALID_INPUT" {
			t.Fatal(w.Body.String())
		}
	})
	t.Run("refresh_rotation_race_single_success_hash_only", func(t *testing.T) {
		var wg sync.WaitGroup
		codes := make(chan int, 2)
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func() { defer wg.Done(); _, w := call("POST", "/auth/refresh", "", nil, cookie); codes <- w.Code }()
		}
		wg.Wait()
		close(codes)
		okCount := 0
		for code := range codes {
			if code == 200 {
				okCount++
			} else if code != 401 {
				t.Fatal(code)
			}
		}
		if okCount != 1 {
			t.Fatal(okCount)
		}
		var row model.RefreshToken
		if e := s.DB.Where("token_hash = ?", digest(cookie.Value)).First(&row).Error; e != nil || row.RevokedAt == nil || row.TokenHash == cookie.Value {
			t.Fatal("refresh storage/rotation failed", e)
		}
	})
	t.Run("login_lock_10_failures_persisted", func(t *testing.T) {
		for i := 1; i <= 10; i++ {
			out, w := call("POST", "/auth/login", "", gin.H{"email": "member@example.test", "password": "wrongpassword"}, nil)
			expected := 401
			if i == 10 {
				expected = 429
			}
			if w.Code != expected {
				t.Fatal(i, out)
			}
		}
		out, w := call("POST", "/auth/login", "", gin.H{"email": "member@example.test", "password": "testpassword123"}, nil)
		if w.Code != 429 || out.Code != "LOGIN_LOCKED" {
			t.Fatal(out)
		}
		var attempt model.LoginAttempt
		if s.DB.First(&attempt, "email = ?", "member@example.test").Error != nil || attempt.LockedUntil == nil {
			t.Fatal("lock not persisted")
		}
	})
	t.Run("admin_registration_and_disabled_access", func(t *testing.T) {
		out, w := call("GET", "/admin/users", other.Access, nil, nil)
		if w.Code != 403 || out.Code != "ADMIN_REQUIRED" {
			t.Fatal(out)
		}
		must("PUT", "/admin/settings", token, gin.H{"registration_enabled": false})
		out, w = call("POST", "/auth/register", "", gin.H{"email": "closed@example.test", "display_name": "Closed", "password": "testpassword123"}, nil)
		if w.Code != 403 || out.Code != "REGISTRATION_CLOSED" {
			t.Fatal(out)
		}
		must("PATCH", fmt.Sprintf("/admin/users/%d", other.User.ID), token, gin.H{"disabled": true})
		_, w = call("GET", prefix+"/entries", other.Access, nil, nil)
		if w.Code != 401 {
			t.Fatal(w.Body.String())
		}
		must("PUT", "/admin/settings", token, gin.H{"registration_enabled": true})
	})
	t.Run("reject_foreign_origin", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/api/auth/logout", nil)
		req.Header.Set("Origin", "https://attacker.example")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != 403 {
			t.Fatal(w.Code)
		}
	})
}
