package main

import (
	"context"
	"fmt"
	"net/http"
	_ "net/http/pprof"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"
	"go.uber.org/zap"

	"github.com/vincentchyu/sonic-lens/api"
	"github.com/vincentchyu/sonic-lens/cmd"
	"github.com/vincentchyu/sonic-lens/config"
	"github.com/vincentchyu/sonic-lens/core/bonjour"
	"github.com/vincentchyu/sonic-lens/core/log"
	"github.com/vincentchyu/sonic-lens/core/lyrics"
	"github.com/vincentchyu/sonic-lens/core/musicbrainz"
	"github.com/vincentchyu/sonic-lens/core/objectstorage"
	"github.com/vincentchyu/sonic-lens/core/redis"
	"github.com/vincentchyu/sonic-lens/core/telemetry"
	"github.com/vincentchyu/sonic-lens/internal/cache"
	"github.com/vincentchyu/sonic-lens/internal/model"
	"github.com/vincentchyu/sonic-lens/internal/scrobbler"
	d1sync "github.com/vincentchyu/sonic-lens/internal/sync"
)

var (
	configFile = new(string)
	isMobile   = new(bool)
)

func main() {
	initPprof()
	rootCmd := NewCommand("sonic-lens", "", "")
	// command.SetHelpTemplate("使用-c 设置配置文件路径\n使用-m 设置true/false")
	rootCmd.Version = "1.0.1"
	rootCmd.Args = cobra.NoArgs
	rootCmd.PersistentPreRun = func(cmd *cobra.Command, args []string) {
		config.InitConfig(*configFile)
	}
	rootCmd.RunE = func(cmd *cobra.Command, args []string) error { return initServer() }

	pflags := rootCmd.PersistentFlags()
	pflags.SortFlags = false
	pflags.StringVarP(configFile, "config", "c", "config/config.yaml", "config file")
	flags := rootCmd.Flags()
	flags.SortFlags = false
	flags.BoolVarP(isMobile, "mobile", "m", false, "it a mobile")

	// 注册子命令扩展入口（具体命令接入规范见 cmd/commands.go）
	cmd.RegisterCommands(rootCmd)

	cobra.CheckErr(rootCmd.Execute())
}

func initServer() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	c := make(chan struct{})
	dbLogger, redisLogger := log.LogInit(config.ConfigObj.Log.Path, config.ConfigObj.Log.Level, c)

	// Initialize telemetry
	if err := telemetry.Init(config.ConfigObj.Telemetry); err != nil {
		return fmt.Errorf("failed to initialize telemetry: %w", err)
	}

	// Initialize Redis
	redis.InitRedis(config.ConfigObj.Redis, redisLogger)
	// Initialize Musicbrainz
	musicbrainz.InitClient()
	// Initialize database
	if err := model.InitDB(dbLogger); err != nil {
		return fmt.Errorf("failed to initialize database: %w", err)
	}
	lyrics.InitMxmClient(config.ConfigObj.Musixmatch.ApiKey)
	if err := objectstorage.Init(config.ConfigObj.ObjectStorage); err != nil {
		log.Warn(ctx, "对象存储初始化失败，将回退内存封面存储", zap.Error(err))
	}
	// Initialize genre cache with refresh timer
	cancelFuncCacheInitializeGenreCache := cache.InitializeGenreCache(ctx)
	// Initialize artist alias cache with built-in seed sync and refresh timer
	cancelFuncArtistAliasCache := cache.InitializeArtistAliasCache(ctx)
	// Initialize album alias cache for localized album title mapping
	cancelFuncAlbumAliasCache := cache.InitializeAlbumAliasCache(ctx)

	// Start D1 sync scheduler
	telemetry.GoOnlySafe(
		ctx, func(asyncCtx context.Context) {
			d1sync.StartD1SyncScheduler(asyncCtx)
		},
	)
	// Start dashboard stat scheduler
	telemetry.GoOnlySafe(
		ctx, func(asyncCtx context.Context) {
			d1sync.StartDashboardStatScheduler(asyncCtx)
		},
	)

	// Start scrobblerRun goroutine
	telemetry.GoOnlySafe(
		ctx, func(asyncCtx context.Context) {
			api.StartHTTPServer(asyncCtx, config.ConfigObj.Telemetry.Name)
		},
	)

	// 启动 Bonjour 广播用于局域网发现
	stopBonjour := bonjour.Start(ctx, config.ConfigObj.Bonjour, config.ConfigObj.HTTP.Port)

	// Start HTTP server in a separate goroutine
	_ = scrobblerRun(c)

	<-ctx.Done()

	fmt.Println("system exiting")
	defer func() {
		ctx := context.Background()
		stopBonjour()
		cancelFuncArtistAliasCache()
		cancelFuncAlbumAliasCache()
		cancelFuncCacheInitializeGenreCache()
		musicbrainz.Close(ctx)
		err := telemetry.Shutdown(ctx)
		if err != nil {
			panic(err)
		}
		close(c)
	}()
	return nil
}

func scrobblerRun(c <-chan struct{}) error {
	scrobbler.Init(
		context.Background(),
		config.ConfigObj.Lastfm.ApiKey,
		config.ConfigObj.Lastfm.SharedSecret,
		config.ConfigObj.Lastfm.UserLoginToken,
		*isMobile,
		config.ConfigObj.Lastfm.UserUsername,
		config.ConfigObj.Lastfm.UserPassword,
		config.ConfigObj.Scrobblers,
		c,
	)

	// musixmatch.InitMxmClient(config.ConfigObj.Musixmatch.ApiKey)
	return nil
}

func initPprof() {
	/*go func() {
		err := http.ListenAndServe("127.0.0.1:6060", nil)
		if err != nil {
			panic(err)
		}
	}()*/
}

func init() {
	http.DefaultClient = &http.Client{
		Transport: http.DefaultTransport,
	}
}
