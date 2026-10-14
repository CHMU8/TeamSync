package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/CHMU8/TeamSync/backend/internal/app"
	"github.com/CHMU8/TeamSync/backend/internal/clientcli"
	"github.com/CHMU8/TeamSync/backend/internal/config"
)

var version = "development"

func main() {
	if err := run(); err != nil {
		slog.Error(err.Error())
		os.Exit(1)
	}
}
func run() error {
	command := "serve"
	if len(os.Args) > 1 {
		command = os.Args[1]
	}
	if command == "skill" || command == "work" || command == "code" {
		return clientcli.Run(os.Args[1:], os.Stdout)
	}
	if command == "version" {
		fmt.Println("TeamSync Go " + version)
		return nil
	}
	if command == "health" {
		host := config.Env("TEAMSYNC_BIND_ADDRESS", "127.0.0.1")
		if host == "0.0.0.0" {
			host = "127.0.0.1"
		}
		if host == "::" {
			host = "::1"
		}
		client := &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{Proxy: nil}}
		response, err := client.Get("http://" + net.JoinHostPort(host, config.Env("TEAMSYNC_PORT", "8080")) + "/actuator/health")
		if err != nil {
			return fmt.Errorf("后端健康检查失败")
		}
		defer response.Body.Close()
		if response.StatusCode != 200 {
			return fmt.Errorf("后端尚未就绪")
		}
		return nil
	}
	c, err := config.Load()
	if err != nil {
		return err
	}
	switch command {
	case "migrate":
		if config.Env("TEAMSYNC_ALLOW_MIGRATIONS", "no") != "yes" {
			return fmt.Errorf("未执行迁移，请先核对目标并设置 TEAMSYNC_ALLOW_MIGRATIONS=yes")
		}
		if err := app.Migrate(c); err != nil {
			return err
		}
		fmt.Println("数据库迁移及历史校验已完成。")
		return nil
	case "bootstrap":
		if err := app.Bootstrap(c, config.Env("TEAMSYNC_BOOTSTRAP_USERNAME", ""), config.Env("TEAMSYNC_BOOTSTRAP_PASSWORD", ""), config.Env("TEAMSYNC_BOOTSTRAP_DISPLAY_NAME", "平台管理员")); err != nil {
			return err
		}
		fmt.Println("管理员初始化已完成；已有账号保持原样。")
		return nil
	case "dev-accounts":
		reset := len(os.Args) > 2 && os.Args[2] == "--reset"
		if len(os.Args) > 2 && !reset {
			return fmt.Errorf("未知开发账号参数")
		}
		if err := app.DevelopmentAccounts(c, reset); err != nil {
			return err
		}
		fmt.Println("开发账号已准备；常规启动保留已有密码、角色及成员设置。")
		return nil
	case "serve":
	default:
		return fmt.Errorf("支持的命令：serve、migrate、bootstrap、dev-accounts、health、version")
	}
	if config.Env("TEAMSYNC_MIGRATE", "false") == "true" {
		if config.Env("TEAMSYNC_ALLOW_MIGRATIONS", "no") != "yes" {
			return fmt.Errorf("运行迁移须显式设置 TEAMSYNC_ALLOW_MIGRATIONS=yes")
		}
		if err := app.Migrate(c); err != nil {
			return err
		}
	}
	if config.Env("TEAMSYNC_BOOTSTRAP_ENABLED", "false") == "true" {
		if err := app.Bootstrap(c, config.Env("TEAMSYNC_BOOTSTRAP_USERNAME", ""), config.Env("TEAMSYNC_BOOTSTRAP_PASSWORD", ""), config.Env("TEAMSYNC_BOOTSTRAP_DISPLAY_NAME", "平台管理员")); err != nil {
			return err
		}
	}
	store, err := app.Open(c)
	if err != nil {
		return err
	}
	defer store.DB.Close()
	handler := app.New(c, store)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	go handler.RunCodeSync(ctx)
	server := &http.Server{Addr: net.JoinHostPort(c.Bind, c.Port), Handler: handler, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 60 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 1024 * 1024}
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return fmt.Errorf("后端端口无法监听")
	}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	slog.Info("TeamSync Go 后端已启动", "address", server.Addr, "database", c.Vendor, "version", version)
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				cleanup, cancel := context.WithTimeout(ctx, 10*time.Second)
				_, err := store.DB.ExecContext(cleanup, store.SQL("DELETE FROM ts_session WHERE expiry_time<?"), time.Now().UnixMilli())
				cancel()
				if err != nil && !strings.Contains(err.Error(), "context canceled") {
					slog.Warn("过期会话清理暂未完成")
				}
			}
		}
	}()
	select {
	case err := <-done:
		if err != nil && err != http.ErrServerClosed {
			return fmt.Errorf("后端服务意外退出")
		}
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			return fmt.Errorf("后端关闭等待超时")
		}
	}
	return nil
}
