package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/7310C7310C/sigao-ai/internal/importer"
	"github.com/7310C7310C/sigao-ai/internal/model"
	"github.com/7310C7310C/sigao-ai/internal/render"
	"github.com/7310C7310C/sigao-ai/internal/store"
)

const maxImportBytes int64 = 30 << 20

var errUploadTooLarge = errors.New("upload too large")

func copyUploadLimited(dst io.Writer, src io.Reader, max int64) (int64, error) {
	n, err := io.Copy(dst, io.LimitReader(src, max+1))
	if err != nil {
		return n, err
	}
	if n > max {
		return n, errUploadTooLarge
	}
	return n, nil
}

// rebuildAll refreshes the in-memory search index and regenerates static pages
// using a detached context so a client disconnect cannot abort a cutover.
func (s *Server) rebuildAll() error {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	if err := s.RebuildIndex(ctx); err != nil {
		return fmt.Errorf("重建搜索索引失败: %w", err)
	}
	if _, err := s.builder.Build(ctx); err != nil {
		return fmt.Errorf("重建静态站失败: %w", err)
	}
	return nil
}

func (s *Server) backupBeforeImport() (string, error) {
	name := "pre-import-" + time.Now().Format("20060102-150405") + ".db"
	dest := filepath.Join(s.cfg.BackupDir, name)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := s.st.BackupTo(ctx, dest); err != nil {
		return "", err
	}
	// Keep the 20 most recent pre-import backups.
	matches, _ := filepath.Glob(filepath.Join(s.cfg.BackupDir, "pre-import-*.db"))
	if len(matches) > 20 {
		sort.Strings(matches)
		for _, old := range matches[:len(matches)-20] {
			_ = os.Remove(old)
		}
	}
	return dest, nil
}

func (s *Server) renderAdmin(w http.ResponseWriter, r *http.Request, status int, tmpl string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := s.renderer.Render(w, tmpl, data); err != nil {
		log.Printf("[error] render admin %s: %v", tmpl, err)
		_, _ = w.Write([]byte("页面渲染失败"))
	}
}

func (s *Server) handleLoginGet(w http.ResponseWriter, r *http.Request) {
	if s.loggedIn(r) {
		http.Redirect(w, r, "/admin/", http.StatusSeeOther)
		return
	}
	data := render.AdminLoginPage{
		Site:     s.renderer.Site(s.cfg),
		Title:    "管理后台登录",
		CSRF:     s.loginCSRF(),
		Username: "",
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := s.renderer.Render(w, "admin_login.html", data); err != nil {
		log.Printf("[error] render login: %v", err)
		http.Error(w, "页面渲染失败", http.StatusInternalServerError)
	}
}

func (s *Server) handleLoginPost(w http.ResponseWriter, r *http.Request) {
	ip := requestIP(r)
	if wait := s.login.blockedFor(ip); wait > 0 {
		http.Error(w, "尝试次数过多，请稍后再试", http.StatusTooManyRequests)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "请求格式错误", http.StatusBadRequest)
		return
	}
	if !constTimeEqual(strings.TrimSpace(r.PostFormValue("csrf")), s.loginCSRF()) {
		http.Error(w, "CSRF 校验失败", http.StatusForbidden)
		return
	}
	user := strings.TrimSpace(r.FormValue("username"))
	pass := r.FormValue("password")
	if !constTimeEqual(user, s.cfg.AdminUser) || !constTimeEqual(pass, s.cfg.AdminPass) {
		s.login.fail(ip)
		s.st.Audit(r.Context(), "login_failed", user, ip)
		time.Sleep(250 * time.Millisecond)
		data := render.AdminLoginPage{
			Site:     s.renderer.Site(s.cfg),
			Title:    "管理后台登录",
			Error:    "用户名或密码错误",
			Username: user,
			CSRF:     s.loginCSRF(),
		}
		s.renderAdmin(w, r, http.StatusUnauthorized, "admin_login.html", data)
		return
	}
	s.login.success(ip)
	s.issueSession(w, r)
	s.st.Audit(r.Context(), "login", "", ip)
	http.Redirect(w, r, "/admin/", http.StatusSeeOther)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if !s.checkCSRF(r) {
		http.Error(w, "CSRF 校验失败", http.StatusForbidden)
		return
	}
	s.st.Audit(r.Context(), "logout", "", requestIP(r))
	s.clearSession(w, r)
	http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
}

func (s *Server) handleAdminDashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	stats, err := s.st.AIStats(ctx)
	if err != nil {
		log.Printf("[error] dashboard stats: %v", err)
	}
	usage, _ := s.st.TodayUsage(ctx)
	var books, verses, prompts, cache int
	_ = s.st.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM books`).Scan(&books)
	_ = s.st.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM verses`).Scan(&verses)
	_ = s.st.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM ai_prompts`).Scan(&prompts)
	_ = s.st.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM ai_responses`).Scan(&cache)
	data := render.AdminDashboardPage{
		AdminBase:   s.adminBase(r, "", w),
		Title:       "管理后台",
		Stats:       stats,
		Usage:       usage,
		BookCount:   books,
		VerseCount:  verses,
		PromptCount: prompts,
		CacheCount:  cache,
		BuildLabel:  s.latestBuildLabel(),
	}
	s.renderAdmin(w, r, http.StatusOK, "admin_dashboard.html", data)
}

func (s *Server) latestBuildLabel() string {
	target, err := os.Readlink(filepath.Join(s.cfg.StaticRoot, "current"))
	if err != nil {
		return "尚未构建"
	}
	name := filepath.Base(target)
	if t, err := time.ParseInLocation("20060102-150405", name, time.Local); err == nil {
		return t.Format("2006-01-02 15:04:05")
	}
	return name
}

func (s *Server) handleAdminRebuild(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil || !s.checkCSRF(r) {
		http.Error(w, "CSRF 校验失败", http.StatusForbidden)
		return
	}
	if err := s.rebuildAll(); err != nil {
		log.Printf("[error] rebuild site: %v", err)
		s.setFlash(w, r, "重建失败："+err.Error(), "error")
	} else {
		s.st.Audit(r.Context(), "rebuild", "", requestIP(r))
		s.setFlash(w, r, "搜索索引与静态站已重建完成", "success")
	}
	http.Redirect(w, r, "/admin/", http.StatusSeeOther)
}

func (s *Server) handleAdminImportGet(w http.ResponseWriter, r *http.Request) {
	data := render.AdminImportPage{
		AdminBase: s.adminBase(r, "import", w),
		Title:     "圣经导入",
	}
	s.renderAdmin(w, r, http.StatusOK, "admin_import.html", data)
}

func (s *Server) handleAdminImportPost(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 40<<20)
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		data := render.AdminImportPage{
			AdminBase: s.adminBase(r, "import", w),
			Title:     "圣经导入",
			HasReport: true,
			Message:   "上传失败：文件过大或表单格式错误（最大 30MB）",
		}
		data.Errors = []string{"无法解析上传内容"}
		s.renderAdmin(w, r, http.StatusBadRequest, "admin_import.html", data)
		return
	}
	if !s.checkCSRF(r) {
		http.Error(w, "CSRF 校验失败", http.StatusForbidden)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		data := render.AdminImportPage{
			AdminBase: s.adminBase(r, "import", w),
			Title:     "圣经导入",
			HasReport: true,
			Message:   "请选择要上传的 Excel 文件",
			Errors:    []string{"未收到文件"},
		}
		s.renderAdmin(w, r, http.StatusBadRequest, "admin_import.html", data)
		return
	}
	defer file.Close()
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if header.Size > maxImportBytes {
		data := render.AdminImportPage{
			AdminBase: s.adminBase(r, "import", w),
			Title:     "圣经导入",
			HasReport: true,
			Message:   "文件超过 30MB 上限，未执行导入",
			Errors:    []string{"上传文件过大"},
		}
		s.renderAdmin(w, r, http.StatusRequestEntityTooLarge, "admin_import.html", data)
		return
	}
	if ext != ".xlsx" && ext != ".csv" {
		data := render.AdminImportPage{
			AdminBase: s.adminBase(r, "import", w),
			Title:     "圣经导入",
			HasReport: true,
			Message:   "仅支持 .xlsx 或 .csv 文件",
			Errors:    []string{"文件类型不支持：" + ext},
		}
		s.renderAdmin(w, r, http.StatusBadRequest, "admin_import.html", data)
		return
	}
	tmp, err := os.CreateTemp("", "sigao-import-*"+ext)
	if err != nil {
		http.Error(w, "服务器内部错误", http.StatusInternalServerError)
		return
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := copyUploadLimited(tmp, file, maxImportBytes); err != nil {
		tmp.Close()
		if errors.Is(err, errUploadTooLarge) {
			data := render.AdminImportPage{
				AdminBase: s.adminBase(r, "import", w),
				Title:     "圣经导入",
				HasReport: true,
				Message:   "文件超过 30MB 上限，未执行导入",
				Errors:    []string{"上传文件过大"},
			}
			s.renderAdmin(w, r, http.StatusRequestEntityTooLarge, "admin_import.html", data)
			return
		}
		http.Error(w, "保存上传文件失败", http.StatusInternalServerError)
		return
	}
	if err := tmp.Close(); err != nil {
		http.Error(w, "保存上传文件失败", http.StatusInternalServerError)
		return
	}

	backupPath, err := s.backupBeforeImport()
	if err != nil {
		log.Printf("[error] pre-import backup: %v", err)
		s.setFlash(w, r, "导入前数据库备份失败，未执行导入（请检查备份目录权限）", "error")
		http.Redirect(w, r, "/admin/import", http.StatusSeeOther)
		return
	}
	report, err := importer.ImportFileCanon(r.Context(), s.st.DB(), tmpPath)
	base := s.adminBase(r, "import", w)
	if err != nil {
		log.Printf("[error] import: %v", err)
		s.setFlash(w, r, "导入失败：系统错误，请查看服务日志", "error")
		http.Redirect(w, r, "/admin/import", http.StatusSeeOther)
		return
	}
	if len(report.Errors) > 0 {
		data := render.AdminImportPage{
			AdminBase: base,
			Title:     "圣经导入",
			HasReport: true,
			Success:   false,
			Message:   "导入未执行：文件校验发现错误，原数据保持不变。",
			Rows:      report.Rows,
			Books:     report.Books,
			Chapters:  report.Chapters,
			Verses:    report.Verses,
			Notes:     report.Notes,
			Errors:    report.Errors,
			Warnings:  report.Warnings,
		}
		s.renderAdmin(w, r, http.StatusUnprocessableEntity, "admin_import.html", data)
		return
	}
	msg := "成功导入 " + strconv.Itoa(report.Books) + " 卷、" + strconv.Itoa(report.Chapters) + " 章、" +
		strconv.Itoa(report.Verses) + " 节"
	if report.Notes > 0 {
		msg += "（另有 " + strconv.Itoa(report.Notes) + " 条注释）"
	}
	s.st.Audit(r.Context(), "import", msg+" backup="+filepath.Base(backupPath), requestIP(r))
	if err := s.rebuildAll(); err != nil {
		log.Printf("[error] rebuild after import: %v", err)
		s.setFlash(w, r, msg+"；导入前备份 "+filepath.Base(backupPath)+"；但搜索/静态站重建失败，当前静态页仍为旧版本，请在管理后台点击「重建静态站」重试", "error")
		http.Redirect(w, r, "/admin/import", http.StatusSeeOther)
		return
	}
	s.setFlash(w, r, msg+"（导入前已备份为 "+filepath.Base(backupPath)+"）", "success")
	http.Redirect(w, r, "/admin/import", http.StatusSeeOther)
}

func (s *Server) handleAdminPrompts(w http.ResponseWriter, r *http.Request) {
	prompts, err := s.st.AllPrompts(r.Context())
	if err != nil {
		log.Printf("[error] list prompts: %v", err)
		http.Error(w, "读取提示词失败", http.StatusInternalServerError)
		return
	}
	var sys, fn []model.Prompt
	activeSystem := ""
	activeFn := map[string]string{}
	for _, p := range prompts {
		if p.Type == "system" {
			sys = append(sys, p)
			if p.IsActive {
				activeSystem = normalizePromptText(p.Template)
			}
		} else {
			fn = append(fn, p)
			if p.IsActive {
				activeFn[p.FunctionType] = normalizePromptText(p.Template)
			}
		}
	}
	sets, err := s.st.PromptSets(r.Context())
	if err != nil {
		log.Printf("[error] list prompt sets: %v", err)
		sets = nil
	}
	for i := range sets {
		sets[i].Active = normalizePromptText(sets[i].SystemTemplate) == activeSystem &&
			normalizePromptText(sets[i].SummaryTemplate) == activeFn["summary"] &&
			normalizePromptText(sets[i].HistoryTemplate) == activeFn["history"] &&
			normalizePromptText(sets[i].SaintsTemplate) == activeFn["saints"] &&
			normalizePromptText(sets[i].PrayerTemplate) == activeFn["prayer"]
	}
	groups := []render.AdminPromptGroup{
		{Key: "summary", Name: model.FunctionName("summary")},
		{Key: "history", Name: model.FunctionName("history")},
		{Key: "saints", Name: model.FunctionName("saints")},
		{Key: "prayer", Name: model.FunctionName("prayer")},
	}
	groupIdx := map[string]int{}
	for i, g := range groups {
		groupIdx[g.Key] = i
	}
	for _, p := range fn {
		i, ok := groupIdx[p.FunctionType]
		if !ok {
			continue
		}
		groups[i].Prompts = append(groups[i].Prompts, p)
		if p.IsActive {
			groups[i].ActiveName = p.Name
		}
	}
	data := render.AdminPromptsPage{
		AdminBase:       s.adminBase(r, "prompts", w),
		Title:           "提示词管理",
		PromptSets:      sets,
		SystemPrompts:   sys,
		FunctionPrompts: fn,
		FunctionGroups:  groups,
	}
	s.renderAdmin(w, r, http.StatusOK, "admin_prompts.html", data)
}

func parsePathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("id")), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func validAIFunctionType(fn string) bool {
	switch fn {
	case "summary", "history", "saints", "prayer":
		return true
	}
	return false
}

func promptValidationError(promptType, name, template string) string {
	if strings.TrimSpace(name) == "" || strings.TrimSpace(template) == "" {
		return "名称和提示词内容不能为空"
	}
	if len(name) > 128 || len(template) > 20000 {
		return "名称或模板过长"
	}
	if promptType == "function" && !strings.Contains(template, "{verses}") {
		return "功能提示词模板必须包含 {verses} 占位符"
	}
	return ""
}

func (s *Server) renderPromptEdit(w http.ResponseWriter, r *http.Request, status int, prompt *model.Prompt, isNew bool, msg string) {
	title := "编辑提示词"
	if isNew {
		title = "新增提示词"
	}
	data := render.AdminPromptEditPage{
		AdminBase: s.adminBase(r, "prompts", w),
		Title:     title,
		Prompt:    prompt,
		Error:     msg,
		IsNew:     isNew,
	}
	s.renderAdmin(w, r, status, "admin_prompt_edit.html", data)
}

func (s *Server) handleAdminPromptNewGet(w http.ResponseWriter, r *http.Request) {
	fn := strings.TrimSpace(r.URL.Query().Get("function"))
	if !validAIFunctionType(fn) {
		fn = "summary"
	}
	prompt := &model.Prompt{
		Type:         "function",
		FunctionType: fn,
		Lang:         "zh",
		IsActive:     true,
	}
	s.renderPromptEdit(w, r, http.StatusOK, prompt, true, "")
}

func (s *Server) handleAdminPromptNewPost(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 512<<10)
	if err := r.ParseForm(); err != nil || !s.checkCSRF(r) {
		http.Error(w, "CSRF 校验失败", http.StatusForbidden)
		return
	}
	fn := strings.TrimSpace(r.FormValue("function_type"))
	name := strings.TrimSpace(r.FormValue("prompt_name"))
	template := r.FormValue("prompt_template")
	active := r.FormValue("is_active") == "1"
	prompt := &model.Prompt{Type: "function", FunctionType: fn, Lang: "zh", Name: name, Template: template, IsActive: active}
	if !validAIFunctionType(fn) {
		s.renderPromptEdit(w, r, http.StatusBadRequest, prompt, true, "功能类型无效")
		return
	}
	if msg := promptValidationError("function", name, template); msg != "" {
		s.renderPromptEdit(w, r, http.StatusBadRequest, prompt, true, msg)
		return
	}
	id, err := s.st.CreateFunctionPrompt(r.Context(), fn, name, template, active)
	if err != nil {
		log.Printf("[error] create prompt: %v", err)
		s.renderPromptEdit(w, r, http.StatusInternalServerError, prompt, true, "创建失败，请重试")
		return
	}
	s.st.Audit(r.Context(), "prompt_create", "id="+strconv.FormatInt(id, 10)+" fn="+fn, requestIP(r))
	s.setFlash(w, r, "提示词已创建，新的生成请求立即生效", "success")
	http.Redirect(w, r, "/admin/prompts", http.StatusSeeOther)
}

func (s *Server) handleAdminPromptEditGet(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	prompt, err := s.st.PromptByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Printf("[error] get prompt: %v", err)
		http.Error(w, "读取提示词失败", http.StatusInternalServerError)
		return
	}
	s.renderPromptEdit(w, r, http.StatusOK, prompt, false, "")
}

func (s *Server) handleAdminPromptEditPost(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 512<<10)
	if err := r.ParseForm(); err != nil || !s.checkCSRF(r) {
		http.Error(w, "CSRF 校验失败", http.StatusForbidden)
		return
	}
	prompt, err := s.st.PromptByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Printf("[error] get prompt: %v", err)
		http.Error(w, "读取提示词失败", http.StatusInternalServerError)
		return
	}
	name := strings.TrimSpace(r.FormValue("prompt_name"))
	template := r.FormValue("prompt_template")
	active := r.FormValue("is_active") == "1"
	updated := *prompt
	updated.Name = name
	updated.Template = template
	updated.IsActive = active
	if prompt.IsActive && !active {
		s.renderPromptEdit(w, r, http.StatusBadRequest, &updated, false, "当前使用的提示词不能直接停用，请先在列表中选用其他提示词")
		return
	}
	if msg := promptValidationError(prompt.Type, name, template); msg != "" {
		s.renderPromptEdit(w, r, http.StatusBadRequest, &updated, false, msg)
		return
	}
	if err := s.st.UpdatePrompt(r.Context(), id, name, template, active); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		log.Printf("[error] update prompt: %v", err)
		s.renderPromptEdit(w, r, http.StatusInternalServerError, &updated, false, "保存失败，请重试")
		return
	}
	s.st.Audit(r.Context(), "prompt_update", "id="+strconv.FormatInt(id, 10), requestIP(r))
	s.setFlash(w, r, "提示词已保存，新的生成请求立即生效", "success")
	http.Redirect(w, r, "/admin/prompts", http.StatusSeeOther)
}

func (s *Server) handleAdminPromptToggle(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil || !s.checkCSRF(r) {
		http.Error(w, "CSRF 校验失败", http.StatusForbidden)
		return
	}
	if err := s.st.TogglePrompt(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		if errors.Is(err, store.ErrLastPrompt) {
			s.setFlash(w, r, "至少保留一个启用的提示词", "error")
			http.Redirect(w, r, "/admin/prompts", http.StatusSeeOther)
			return
		}
		log.Printf("[error] toggle prompt: %v", err)
		http.Error(w, "操作失败", http.StatusInternalServerError)
		return
	}
	s.st.Audit(r.Context(), "prompt_toggle", "id="+strconv.FormatInt(id, 10), requestIP(r))
	s.setFlash(w, r, "提示词状态已更新", "success")
	http.Redirect(w, r, "/admin/prompts", http.StatusSeeOther)
}

func (s *Server) handleAdminPromptActivate(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil || !s.checkCSRF(r) {
		http.Error(w, "CSRF 校验失败", http.StatusForbidden)
		return
	}
	if err := s.st.SetPromptActive(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		log.Printf("[error] activate prompt: %v", err)
		http.Error(w, "操作失败", http.StatusInternalServerError)
		return
	}
	s.st.Audit(r.Context(), "prompt_activate", "id="+strconv.FormatInt(id, 10), requestIP(r))
	s.setFlash(w, r, "已选用该提示词，新的生成请求立即生效", "success")
	http.Redirect(w, r, "/admin/prompts", http.StatusSeeOther)
}

func (s *Server) handleAdminPromptDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil || !s.checkCSRF(r) {
		http.Error(w, "CSRF 校验失败", http.StatusForbidden)
		return
	}
	if err := s.st.DeletePrompt(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		if errors.Is(err, store.ErrLastPrompt) {
			s.setFlash(w, r, "每个功能至少保留一个提示词，无法删除最后一个", "error")
			http.Redirect(w, r, "/admin/prompts", http.StatusSeeOther)
			return
		}
		log.Printf("[error] delete prompt: %v", err)
		http.Error(w, "删除失败", http.StatusInternalServerError)
		return
	}
	s.st.Audit(r.Context(), "prompt_delete", "id="+strconv.FormatInt(id, 10), requestIP(r))
	s.setFlash(w, r, "提示词已删除", "success")
	http.Redirect(w, r, "/admin/prompts", http.StatusSeeOther)
}

func normalizePromptText(s string) string {
	return strings.ReplaceAll(s, "\r\n", "\n")
}

func (s *Server) handleAdminPromptSetActivate(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.PathValue("key"))
	if key == "" {
		http.NotFound(w, r)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil || !s.checkCSRF(r) {
		http.Error(w, "CSRF 校验失败", http.StatusForbidden)
		return
	}
	set, err := s.st.ApplyPromptSet(r.Context(), key)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Printf("[error] apply prompt set %s: %v", key, err)
		http.Error(w, "套用失败", http.StatusInternalServerError)
		return
	}
	s.st.Audit(r.Context(), "prompt_set_activate", "key="+key, requestIP(r))
	s.setFlash(w, r, "已整套选用提示词："+set.Name, "success")
	http.Redirect(w, r, "/admin/prompts", http.StatusSeeOther)
}

func (s *Server) handleAdminResults(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	fn := strings.TrimSpace(r.URL.Query().Get("fn"))
	if !validFunctionType(fn) {
		fn = ""
	}
	page := 1
	if p, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && p > 1 {
		page = p
	}
	results, total, err := s.st.ListAIResponses(ctx, fn, page, 50)
	if err != nil {
		log.Printf("[error] list ai results: %v", err)
		http.Error(w, "读取 AI 结果失败", http.StatusInternalServerError)
		return
	}
	totalPages := 1
	if total > 0 {
		totalPages = (total + 49) / 50
	}
	if page > totalPages {
		page = totalPages
		if results, _, err = s.st.ListAIResponses(ctx, fn, page, 50); err != nil {
			log.Printf("[error] list ai results (clamped): %v", err)
			http.Error(w, "读取 AI 结果失败", http.StatusInternalServerError)
			return
		}
	}
	stats, _ := s.st.AIStats(ctx)
	usage, _ := s.st.TodayUsage(ctx)
	data := render.AdminResultsPage{
		AdminBase:  s.adminBase(r, "ai-results", w),
		Title:      "AI 结果管理",
		Results:    results,
		Stats:      stats,
		Usage:      usage,
		Total:      total,
		Page:       page,
		TotalPages: totalPages,
		Filter:     fn,
		HasPrev:    page > 1,
		HasNext:    page < totalPages,
	}
	if data.HasPrev {
		data.PrevURL = resultsURL(fn, page-1)
	}
	if data.HasNext {
		data.NextURL = resultsURL(fn, page+1)
	}
	s.renderAdmin(w, r, http.StatusOK, "admin_results.html", data)
}

func resultsURL(fn string, page int) string {
	v := url.Values{}
	if fn != "" {
		v.Set("fn", fn)
	}
	if page > 1 {
		v.Set("page", strconv.Itoa(page))
	}
	if len(v) == 0 {
		return "/admin/ai-results"
	}
	return "/admin/ai-results?" + v.Encode()
}

func (s *Server) handleAdminResultDetail(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	res, err := s.st.AIResponseByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Printf("[error] get ai result: %v", err)
		http.Error(w, "读取 AI 结果失败", http.StatusInternalServerError)
		return
	}
	data := render.AdminResultPage{
		AdminBase:      s.adminBase(r, "ai-results", w),
		Title:          "AI 结果详情",
		Result:         res,
		ContentHTML:    template.HTML(res.ContentHTML),
		Citations:      store.ParseCitations(res.CitationsJSON),
		RequestPretty:  prettyJSON(res.APIRequestJSON),
		ResponsePretty: prettyJSON(res.APIResponseJSON),
	}
	s.renderAdmin(w, r, http.StatusOK, "admin_result.html", data)
}

func (s *Server) handleAdminResultRaw(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	res, err := s.st.AIResponseByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "读取失败", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":            res.ID,
		"book_id":       res.BookID,
		"chapter":       res.Chapter,
		"function_type": res.FunctionType,
		"created_at":    res.CreatedAt.Format(time.RFC3339),
		"request":       rawOrString(res.APIRequestJSON),
		"response":      rawOrString(res.APIResponseJSON),
	})
}

func rawOrString(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var v any
	if json.Unmarshal([]byte(s), &v) == nil {
		return v
	}
	return s
}

func prettyJSON(s string) string {
	if strings.TrimSpace(s) == "" {
		return ""
	}
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return s
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return s
	}
	return string(b)
}

func (s *Server) handleAdminResultDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil || !s.checkCSRF(r) {
		http.Error(w, "CSRF 校验失败", http.StatusForbidden)
		return
	}
	n, err := s.st.DeleteAIResponse(r.Context(), id)
	if err != nil {
		log.Printf("[error] delete ai result: %v", err)
		s.setFlash(w, r, "删除失败", "error")
	} else if n == 0 {
		s.setFlash(w, r, "记录不存在", "warning")
	} else {
		s.st.Audit(r.Context(), "ai_delete", "id="+strconv.FormatInt(id, 10), requestIP(r))
		s.setFlash(w, r, "已删除该 AI 记录", "success")
	}
	http.Redirect(w, r, "/admin/ai-results", http.StatusSeeOther)
}

func (s *Server) handleAdminResultsClear(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil || !s.checkCSRF(r) {
		http.Error(w, "CSRF 校验失败", http.StatusForbidden)
		return
	}
	n, err := s.st.ClearAIResponses(r.Context())
	if err != nil {
		log.Printf("[error] clear ai results: %v", err)
		s.setFlash(w, r, "清空失败", "error")
	} else {
		s.st.Audit(r.Context(), "ai_clear", "deleted="+strconv.FormatInt(n, 10), requestIP(r))
		s.setFlash(w, r, "已清空全部 AI 缓存记录（"+strconv.FormatInt(n, 10)+" 条）", "success")
	}
	http.Redirect(w, r, "/admin/ai-results", http.StatusSeeOther)
}
