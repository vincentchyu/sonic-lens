package api

import (
	"bytes"
	"encoding/json"
	"html/template"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/internal/logic/admin"
	"github.com/vincentchyu/sonic-lens/internal/model"
	"github.com/vincentchyu/sonic-lens/internal/testutil"
)

func TestAdminRoutesWhitelistAndOverview(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testutil.NewMemoryDB(t, `
		CREATE TABLE top_album_stat (
			period_days INTEGER NOT NULL,
			album TEXT NOT NULL,
			album_subtitle TEXT DEFAULT '',
			artist TEXT NOT NULL,
			play_count INTEGER DEFAULT 0,
			rank INTEGER NOT NULL,
			album_id INTEGER DEFAULT 0,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE library_change_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			entity_type TEXT NOT NULL,
			entity_id INTEGER NOT NULL,
			operation TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
	`)
	testutil.SetupTestGlobalMySQL(t, db)

	router := gin.New()
	adminService := admin.NewService(admin.Dependencies{})
	registerAdminRoutes(router, adminService, nil)

	// 1. 非白名单快照表名必须返回 400
	reqBad := httptest.NewRequest(http.MethodGet, "/api/admin/stats-tables/not_allowed_table", nil)
	recBad := httptest.NewRecorder()
	router.ServeHTTP(recBad, reqBad)
	assert.Equal(t, http.StatusBadRequest, recBad.Code)

	// 2. 白名单快照表正常返回 200
	reqOK := httptest.NewRequest(http.MethodGet, "/api/admin/stats-tables/top_album_stat", nil)
	recOK := httptest.NewRecorder()
	router.ServeHTTP(recOK, reqOK)
	assert.Equal(t, http.StatusOK, recOK.Code)

	// 3. 总览接口返回全部 28 张表元信息
	reqOv := httptest.NewRequest(http.MethodGet, "/api/admin/overview", nil)
	recOv := httptest.NewRecorder()
	router.ServeHTTP(recOv, reqOv)
	assert.Equal(t, http.StatusOK, recOv.Code)
	var ov admin.OverviewResponse
	require.NoError(t, json.Unmarshal(recOv.Body.Bytes(), &ov))
	assert.Equal(t, 28, ov.TotalTables)
	assert.Len(t, ov.Tables, 28)

	// 确认 Tier 1 核心表未注册任何 DELETE 路由
	var hasDeleteCore bool
	for _, ri := range router.Routes() {
		if ri.Method == http.MethodDelete {
			switch ri.Path {
			case "/api/admin/albums/:id", "/api/admin/tracks/:id", "/api/admin/play-records/:id", "/api/admin/favorite-events/:id":
				hasDeleteCore = true
			}
		}
	}
	assert.False(t, hasDeleteCore, "Tier 1 核心事实表严禁注册物理 DELETE 路由")
	_ = model.ErrInvalidStatTable
}

func TestAdminTemplateParseAndRender(t *testing.T) {
	tmplPath := filepath.Join("..", "templates", "admin.html")
	partialPaths, err := filepath.Glob(filepath.Join("..", "templates", "admin", "*.html"))
	require.NoError(t, err)
	require.NotEmpty(t, partialPaths)

	allPaths := append([]string{tmplPath}, partialPaths...)
	tmpl, err := template.New("admin.html").ParseFiles(allPaths...)
	require.NoError(t, err)

	var buf bytes.Buffer
	require.NoError(t, tmpl.Execute(&buf, nil))
	html := buf.String()
	assert.Contains(t, html, "/static/admin/app.js")
	assert.Contains(t, html, "/static/admin/css/console.css")
	assert.Contains(t, html, "nowPlayingStrip")
}
