// gaus-api: GAUS backend. Subcommands: serve (default), migrate up, seed, admin create|reset-password, healthcheck.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // Asia/Bishkek in the admin even in a scratch image

	"golang.org/x/term"

	"gaus/api/internal/app"
	"gaus/api/internal/auth"
	"gaus/api/internal/config"
	"gaus/api/internal/db"
	"gaus/api/internal/media"
	"gaus/api/internal/seed"
	"gaus/api/internal/store"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	args := os.Args[1:]
	cmd := "serve"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	var err error
	switch cmd {
	case "serve":
		err = serve(log)
	case "migrate":
		err = migrate(log, args)
	case "seed":
		err = seedCmd(log, args)
	case "admin":
		err = adminCmd(log, args)
	case "healthcheck":
		err = healthcheck()
	default:
		fmt.Fprintf(os.Stderr, "Неизвестная команда %q. Доступно: serve, migrate up, seed, admin create|reset-password, healthcheck\n", cmd)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Ошибка:", err)
		os.Exit(1)
	}
}

func open(ctx context.Context, strict bool) (*config.Config, *store.Store, func(), error) {
	cfg, err := config.Load(strict)
	if err != nil {
		return nil, nil, nil, err
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("база данных: %w", err)
	}
	st := store.New(pool, store.Env{SiteURL: cfg.SiteURL, Mode: cfg.SiteMode, Indexable: cfg.Indexable(), PreviewSecret: cfg.PreviewSecret},
		&media.Processor{Dir: cfg.MediaDir})
	return cfg, st, pool.Close, nil
}

func serve(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	cfg, st, closeDB, err := open(ctx, true)
	if err != nil {
		return err
	}
	defer closeDB()
	if err := os.MkdirAll(cfg.MediaDir, 0o755); err != nil {
		return fmt.Errorf("MEDIA_DIR: %w", err)
	}
	if cfg.MigrateOnStart {
		applied, err := db.Migrate(ctx, st.Pool)
		if err != nil {
			return err
		}
		log.Info("migrations", "applied", applied)
	}
	a := app.New(cfg, st, log)
	srv := &http.Server{
		Addr: cfg.ListenAddr, Handler: a.Handler,
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 90 * time.Second,
		WriteTimeout: 240 * time.Second, // image processing in the admin can take a while
		IdleTimeout:  120 * time.Second, MaxHeaderBytes: 32 << 10,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Info("listening", "addr", cfg.ListenAddr, "mode", cfg.SiteMode, "indexable", cfg.Indexable())
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	sctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return srv.Shutdown(sctx)
}

func migrate(log *slog.Logger, args []string) error {
	if len(args) == 0 || args[0] != "up" {
		return errors.New("использование: gaus-api migrate up")
	}
	ctx := context.Background()
	_, st, closeDB, err := open(ctx, false)
	if err != nil {
		return err
	}
	defer closeDB()
	applied, err := db.Migrate(ctx, st.Pool)
	if err != nil {
		return err
	}
	log.Info("migrations", "applied", applied)
	return nil
}

func seedCmd(log *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("seed", flag.ContinueOnError)
	base := fs.String("base", "", "путь к seed/base.json")
	demo := fs.String("demo", "", "путь к demo/seed.json")
	demoMedia := fs.String("demo-media", "", "каталог с демо-фото")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *base == "" && *demo == "" {
		return errors.New("укажите --base и/или --demo")
	}
	if *demo != "" && *demoMedia == "" {
		return errors.New("для --demo нужен --demo-media")
	}
	ctx := context.Background()
	cfg, st, closeDB, err := open(ctx, false)
	if err != nil {
		return err
	}
	defer closeDB()
	if err := os.MkdirAll(cfg.MediaDir, 0o755); err != nil {
		return err
	}
	if *base != "" {
		if err := seed.Base(ctx, st, *base, log); err != nil {
			return err
		}
	}
	if *demo != "" {
		if err := seed.Demo(ctx, st, *demo, *demoMedia, log); err != nil {
			return err
		}
	}
	return nil
}

func readPassword(fromStdin bool) (string, error) {
	if fromStdin {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && !(errors.Is(err, io.EOF) && line != "") {
			return "", errors.New("не удалось прочитать пароль из stdin")
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return "", errors.New("stdin не терминал: используйте --password-stdin")
	}
	fmt.Fprint(os.Stderr, "Пароль (не короче 12 символов): ")
	p1, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	fmt.Fprint(os.Stderr, "Повторите пароль: ")
	p2, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	if string(p1) != string(p2) {
		return "", errors.New("пароли не совпадают")
	}
	return string(p1), nil
}

func adminCmd(log *slog.Logger, args []string) error {
	if len(args) == 0 || (args[0] != "create" && args[0] != "reset-password") {
		return errors.New("использование: gaus-api admin create|reset-password --email E [--password-stdin]")
	}
	sub := args[0]
	fs := flag.NewFlagSet("admin", flag.ContinueOnError)
	email := fs.String("email", "", "email администратора")
	stdin := fs.Bool("password-stdin", false, "прочитать пароль из stdin")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if !strings.Contains(*email, "@") {
		return errors.New("укажите --email")
	}
	pw, err := readPassword(*stdin)
	if err != nil {
		return err
	}
	hash, err := auth.Hash(pw)
	if err != nil {
		return err
	}
	ctx := context.Background()
	_, st, closeDB, err := open(ctx, false)
	if err != nil {
		return err
	}
	defer closeDB()
	if sub == "create" {
		if err := st.CreateAdmin(ctx, *email, hash); err != nil {
			return err
		}
		log.Info("admin created", "email", strings.ToLower(*email))
		return nil
	}
	if err := st.SetAdminPassword(ctx, *email, hash); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return errors.New("администратор не найден")
		}
		return err
	}
	log.Info("admin password reset", "email", strings.ToLower(*email))
	return nil
}

func healthcheck() error {
	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = ":8081"
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	c := http.Client{Timeout: 3 * time.Second}
	res, err := c.Get("http://" + net.JoinHostPort(host, port) + "/api/v1/health")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("health %d", res.StatusCode)
	}
	return nil
}
