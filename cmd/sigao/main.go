// Command sigao runs the Sigao AI web service and maintenance CLI.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"syscall"
	"time"

	"github.com/7310C7310C/sigao-ai/internal/ai"
	"github.com/7310C7310C/sigao-ai/internal/config"
	"github.com/7310C7310C/sigao-ai/internal/db"
	"github.com/7310C7310C/sigao-ai/internal/importer"
	"github.com/7310C7310C/sigao-ai/internal/render"
	"github.com/7310C7310C/sigao-ai/internal/server"
	"github.com/7310C7310C/sigao-ai/internal/site"
	"github.com/7310C7310C/sigao-ai/internal/store"
)

// BuildCommit and BuildTree may be injected with -ldflags "-X main.BuildCommit=... -X main.BuildTree=...".
var (
	BuildCommit = "unknown"
	BuildTree   = "unknown"
)

func main() {
	log.SetFlags(log.LstdFlags | log.LUTC)
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd := os.Args[1]
	var err error
	switch cmd {
	case "serve":
		err = runServe(os.Args[2:])
	case "build":
		err = runBuild(os.Args[2:])
	case "import":
		err = runImport(os.Args[2:])
	case "migrate":
		err = runMigrate(os.Args[2:])
	case "check":
		err = runCheck(os.Args[2:])
	case "backup":
		err = runBackup(os.Args[2:])
	case "version":
		fmt.Printf("sigao commit=%s tree=%s\n", BuildCommit, BuildTree)
	case "help", "-h", "--help":
		usage()
	default:
		usage()
		err = fmt.Errorf("unknown command %q", cmd)
	}
	if err != nil {
		log.Printf("error: %v", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `sigao — 思高小助手

用法:
  sigao serve                 启动 HTTP 服务
  sigao build                 生成静态站并切换 current
  sigao import --file F [--build]  导入圣经 Excel/CSV（会替换全部经文并清空 AI 缓存）
  sigao migrate               初始化/升级数据库与默认提示词
  sigao check                 查看数据库统计
  sigao backup [--out FILE]   在线备份 SQLite 数据库
  sigao version               输出构建版本信息

配置: 环境变量（或 SIGAO_ENV_FILE / /etc/sigao/sigao.env）
`)
}

func openAll() (*config.Config, *store.Store, *render.Renderer, func(), error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, nil, nil, nil, err
	}
	sqlDB, err := db.Open(cfg.DBPath)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := db.Migrate(ctx, sqlDB); err != nil {
		sqlDB.Close()
		return nil, nil, nil, nil, err
	}
	st := store.New(sqlDB)
	r, err := render.New()
	if err != nil {
		sqlDB.Close()
		return nil, nil, nil, nil, err
	}
	cleanup := func() { _ = sqlDB.Close() }
	return cfg, st, r, cleanup, nil
}

func runMigrate(args []string) error {
	cfg, _, _, cleanup, err := openAll()
	if err != nil {
		return err
	}
	defer cleanup()
	log.Printf("migrate ok: %s", cfg.DBPath)
	return nil
}

func runCheck(args []string) error {
	_, st, _, cleanup, err := openAll()
	if err != nil {
		return err
	}
	defer cleanup()
	ctx := context.Background()
	books, err := st.Books(ctx)
	if err != nil {
		return err
	}
	var verses, notes int
	_ = st.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM verses WHERE type='verse'`).Scan(&verses)
	_ = st.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM verses WHERE type='note'`).Scan(&notes)
	prompts, _ := st.AllPrompts(ctx)
	fmt.Printf("books=%d verses=%d notes=%d prompts=%d\n", len(books), verses, notes, len(prompts))
	return nil
}

func runBuild(args []string) error {
	cfg, st, r, cleanup, err := openAll()
	if err != nil {
		return err
	}
	defer cleanup()
	b := site.NewBuilder(st, cfg, r)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	res, err := b.Build(ctx)
	if err != nil {
		return err
	}
	fmt.Printf("built release=%s pages=%d dir=%s\n", res.Release, res.Pages, res.Dir)
	return nil
}

func runImport(args []string) error {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	file := fs.String("file", "", "Excel (.xlsx) or CSV file")
	build := fs.Bool("build", false, "rebuild static site after import")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *file == "" {
		return errors.New("--file is required")
	}
	cfg, st, r, cleanup, err := openAll()
	if err != nil {
		return err
	}
	defer cleanup()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	backupName := "pre-import-" + time.Now().Format("20060102-150405") + ".db"
	backupPath := filepath.Join(cfg.BackupDir, backupName)
	if err := st.BackupTo(ctx, backupPath); err != nil {
		return fmt.Errorf("pre-import backup failed: %w", err)
	}
	pruneBackups(cfg.BackupDir, "pre-import-*.db", 20)
	fmt.Printf("backup=%s\n", backupPath)
	report, err := importer.ImportFileCanon(ctx, st.DB(), *file)
	if err != nil {
		return err
	}
	fmt.Printf("rows=%d books=%d chapters=%d verses=%d notes=%d\n", report.Rows, report.Books, report.Chapters, report.Verses, report.Notes)
	for _, w := range report.Warnings {
		fmt.Println("warning:", w)
	}
	if len(report.Errors) > 0 {
		for _, e := range report.Errors {
			fmt.Println("error:", e)
		}
		return fmt.Errorf("import validation failed (%d errors); database unchanged", len(report.Errors))
	}
	if *build {
		b := site.NewBuilder(st, cfg, r)
		res, err := b.Build(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("built release=%s pages=%d\n", res.Release, res.Pages)
	}
	return nil
}

func runBackup(args []string) error {
	fs := flag.NewFlagSet("backup", flag.ContinueOnError)
	out := fs.String("out", "", "destination file (default: BACKUP_DIR/sigao-YYYYMMDD-HHMMSS.db)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, st, _, cleanup, err := openAll()
	if err != nil {
		return err
	}
	defer cleanup()
	dest := *out
	if dest == "" {
		dest = filepath.Join(cfg.BackupDir, "sigao-"+time.Now().Format("20060102-150405")+".db")
	}
	if sameFile(dest, cfg.DBPath) {
		return errors.New("backup destination must not be the live DB_PATH")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := st.BackupTo(ctx, dest); err != nil {
		return err
	}
	fmt.Printf("backup=%s\n", dest)
	return nil
}

func sameFile(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	sa, erra := os.Stat(a)
	sb, errb := os.Stat(b)
	return erra == nil && errb == nil && os.SameFile(sa, sb)
}

func pruneBackups(dir, pattern string, keep int) {
	matches, _ := filepath.Glob(filepath.Join(dir, pattern))
	if len(matches) <= keep {
		return
	}
	sort.Strings(matches)
	for _, old := range matches[:len(matches)-keep] {
		_ = os.Remove(old)
	}
}

func runServe(args []string) error {
	cfg, st, r, cleanup, err := openAll()
	if err != nil {
		return err
	}
	defer cleanup()
	builder := site.NewBuilder(st, cfg, r)
	aiSvc := ai.NewService(cfg, st)
	srv, err := server.New(cfg, st, r, builder, aiSvc)
	if err != nil {
		return err
	}
	httpSrv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       120 * time.Second,
		WriteTimeout:      0,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	errCh := make(chan error, 1)
	go func() {
		log.Printf("sigao listening on %s (db=%s static=%s)", cfg.ListenAddr, cfg.DBPath, cfg.StaticRoot)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	select {
	case <-ctx.Done():
		log.Printf("shutting down...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := httpSrv.Shutdown(shutdownCtx); err != nil {
			log.Printf("shutdown error: %v", err)
		}
		return nil
	case err := <-errCh:
		return err
	}
}
