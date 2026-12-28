package config

import (
	"fmt"
	"strings"

	"github.com/spf13/viper"

	"github.com/vincentchyu/sonic-lens/common"
)

var ConfigObj = &Config{}

type Config struct {
	Lastfm            ScrobblerConfig         `yaml:"lastfm"`
	ListenBrainz      ListenBrainzConfig      `yaml:"listenbrainz"`
	ScrobbleProviders ScrobbleProvidersConfig `yaml:"scrobbleProviders"`
	Musixmatch        MusixmatchConfig        `yaml:"musixmatch"`
	Log           LogConfig           `yaml:"log"`
	Database      DatabaseConfig      `yaml:"database"`
	Dashboard     DashboardConfig     `yaml:"dashboard"`
	HTTP          HTTPConfig          `yaml:"http"`
	Bonjour       BonjourConfig       `yaml:"bonjour"`
	Telemetry     TelemetryConfig     `yaml:"telemetry"`
	Redis         RedisConfig         `yaml:"redis"`
	Cloudflare    CloudflareConfig    `yaml:"cloudflare"`
	ObjectStorage ObjectStorageConfig `yaml:"objectStorage"`
	AI            AIConfig            `yaml:"ai"`
	NeoDB         NeoDBConfig         `yaml:"neodb"`
	ArtistAvatar  ArtistAvatarConfig  `yaml:"artistAvatar"`
	Scrobblers    []string            `yaml:"scrobblers"`
	IsDev         bool                `yaml:"isDev"`
	Dev           DevConfig           `yaml:"dev"`
	Lyrics        LyricsConfig        `yaml:"lyrics"`
}

// DevConfig 控制开发与首次体验阶段的数据库自动建表与演示数据初始化行为。
type DevConfig struct {
	AutoMigrate  bool `yaml:"autoMigrate"`
	SeedDemoData bool `yaml:"seedDemoData"`
}

// ShouldAutoMigrate 返回启动时是否应执行 GORM AutoMigrate（兼容顶层 isDev 与 dev.autoMigrate）。
func (c Config) ShouldAutoMigrate() bool {
	return c.IsDev || c.Dev.AutoMigrate
}

// ShouldSeedDemoData 返回启动时是否应在空库场景下导入开发者 Top 10 演示数据。
func (c Config) ShouldSeedDemoData() bool {
	return c.Dev.SeedDemoData
}

type ScrobblerConfig struct {
	ApplicationName string `yaml:"applicationName"`
	ApiKey          string `yaml:"apiKey"`
	SharedSecret    string `yaml:"sharedSecret"`
	RegisteredTo    string `yaml:"registeredTo"`
	UserLoginToken  string `yaml:"userLoginToken"`
	UserUsername    string `yaml:"userUsername"`
	UserPassword    string `yaml:"userPassword"`
}

type LogConfig struct {
	Path  string `yaml:"path"`
	Level string `yaml:"level"`
}

type MusixmatchConfig struct {
	ApiKey string `yaml:"apiKey"`
}

type LyricsConfig struct {
	LrcAPI LrcAPIConfig `yaml:"lrcApi"`
}

type LrcAPIConfig struct {
	BaseURL string `yaml:"baseUrl"`
	Token   string `yaml:"token"`
}

type DatabaseConfig struct {
	Mysql MysqlConfig `yaml:"mysql"`
}

type HTTPConfig struct {
	Port string `yaml:"port"`
}

type BonjourConfig struct {
	Enabled     bool   `yaml:"enabled"`
	Name        string `yaml:"name"`
	ServiceType string `yaml:"serviceType"`
}

type DashboardConfig struct {
	StatRefreshEnabled              bool `yaml:"statRefreshEnabled"`
	StatRefreshIntervalMinutes      int  `yaml:"statRefreshIntervalMinutes"`
	HeavyStatRefreshIntervalMinutes int  `yaml:"heavyStatRefreshIntervalMinutes"`
	HeavyStatOnlyOnNewPlay          bool `yaml:"heavyStatOnlyOnNewPlay"`
	TopN                            int  `yaml:"topN"`
	TrendDays                       int  `yaml:"trendDays"`
	HourlyTrendDays                 int  `yaml:"hourlyTrendDays"`
}

type MysqlConfig struct {
	Host                   string `yaml:"host"`
	Port                   int    `yaml:"port"`
	User                   string `yaml:"user"`
	Password               string `yaml:"password"`
	Database               string `yaml:"database"`
	MaxOpenConns           int    `yaml:"maxOpenConns"`
	MaxIdleConns           int    `yaml:"maxIdleConns"`
	ConnMaxLifetimeMinutes int    `yaml:"connMaxLifetimeMinutes"`
	ConnMaxIdleTimeMinutes int    `yaml:"connMaxIdleTimeMinutes"`
}

func (m MysqlConfig) GetMysqlDSN() string {
	return fmt.Sprintf(
		"%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		m.User, m.Password, m.Host, m.Port, m.Database,
	)
}

type TelemetryConfig struct {
	Name                  string            `yaml:"name"`
	Endpoint              string            `yaml:"endpoint"`
	Sampler               float64           `yaml:"sampler"`
	Insecure              bool              `yaml:"insecure"`
	MetricIntervalSeconds int               `yaml:"metricIntervalSeconds"`
	RuntimeMetricsEnabled bool              `yaml:"runtimeMetricsEnabled"`
	DBStatsMetricsEnabled bool              `yaml:"dbStatsMetricsEnabled"`
	Environment           string            `yaml:"environment"`
	Batcher               string            `yaml:"batcher"` // 兼容旧配置；仅保留 stdout 调试语义
	OtlpHeaders           map[string]string `yaml:"otlpHeaders"`
	OtlpHttpPath          string            `yaml:"otlpHttpPath"`   // 兼容旧配置，当前 gRPC exporter 不使用
	OtlpHttpSecure        bool              `yaml:"otlpHttpSecure"` // 兼容旧配置，当前 gRPC exporter 不使用
	Disabled              bool              `yaml:"disabled"`
}

type RedisConfig struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	Username string `yaml:"username"`
	Password string `yaml:"password"`
	DB       int    `yaml:"db"`
}

type CloudflareConfig struct {
	AccountID    string `yaml:"accountId"`
	APIToken     string `yaml:"apiToken"`
	D1DatabaseID string `yaml:"d1DatabaseId"`
	SyncEnabled  bool   `yaml:"syncEnabled"`  // 是否启用 D1 同步
	SyncInterval int    `yaml:"syncInterval"` // 同步间隔(小时)
}

// ObjectStorageConfig 对象存储配置（MinIO/S3/R2/cloudflare 兼容）。
type ObjectStorageConfig struct {
	Enabled  bool   `yaml:"enabled"`
	Provider string `yaml:"provider"`
	Endpoint string `yaml:"endpoint"`
	// Buckets 声明当前启用的独立物理 bucket 列表（如 ["album", "artist"]），
	// 所有业务域平权使用 <bucket>/<object_path> 逻辑键寻址。
	Buckets         []string `yaml:"buckets"`
	Region          string   `yaml:"region"`
	AccessKeyID     string   `yaml:"accessKeyId"`
	SecretAccessKey string   `yaml:"secretAccessKey"`
	CDNURL          string   `yaml:"cdnUrl"`
	BasePrefix      string   `yaml:"basePrefix"`
	OriginalPrefix  string   `yaml:"originalPrefix"`
	ThumbnailPrefix string   `yaml:"thumbnailPrefix"`
	ForcePathStyle  bool     `yaml:"forcePathStyle"`
	UseSSL          bool     `yaml:"useSSL"`
}

// NormalizedBuckets 返回清洗、保序去重后的独立物理 bucket 列表。
func (c ObjectStorageConfig) NormalizedBuckets() []string {
	if len(c.Buckets) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(c.Buckets))
	result := make([]string, 0, len(c.Buckets))
	for _, raw := range c.Buckets {
		b := strings.Trim(strings.TrimSpace(raw), "/")
		if b == "" {
			continue
		}
		if _, ok := seen[b]; ok {
			continue
		}
		seen[b] = struct{}{}
		result = append(result, b)
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

// AIConfig 大模型相关配置
// provider 用于选择具体实现，例如：gemini、ollama、doubao、omlx 等
type AIConfig struct {
	Provider  string       `yaml:"provider"`
	MultiStep bool         `yaml:"multiStep"`
	Gemini    GeminiConfig `yaml:"gemini"`
	Ollama    OllamaConfig `yaml:"ollama"`
	Doubao    DoubaoConfig `yaml:"doubao"`
	OMLX      OMLXConfig   `yaml:"omlx"`
}

// GetAvailableProviders 返回当前配置中所有已配置的 AI 提供商
func (c AIConfig) GetAvailableProviders() []string {
	var providers []string
	if c.Gemini.APIKey != "" {
		providers = append(providers, "gemini")
	}
	if c.Ollama.Host != "" {
		providers = append(providers, "ollama")
	}
	if c.Doubao.APIKey != "" {
		providers = append(providers, "doubao")
	}
	if c.OMLX.APIKey != "" {
		providers = append(providers, "omlx")
	}
	return providers
}

// GetAvailablePlatforms 返回当前配置中可用的 AI 平台。
func (c AIConfig) GetAvailablePlatforms() []common.AIModelPlatform {
	var platforms []common.AIModelPlatform
	for _, provider := range c.GetAvailableProviders() {
		platform := common.ParseAIModelPlatform(provider)
		if platform.IsValid() {
			platforms = append(platforms, platform)
		}
	}
	return platforms
}

// OMLX 配置
type OMLXConfig struct {
	APIKey  string `yaml:"apiKey"`
	BaseURL string `yaml:"baseUrl"`
	Model   string `yaml:"model"`
}

// GeminiConfig Gemini 配置
type GeminiConfig struct {
	APIKey  string `yaml:"apiKey"`
	BaseURL string `yaml:"baseUrl"`
	Model   string `yaml:"model"`
}

// OllamaConfig 本地 Ollama 配置
type OllamaConfig struct {
	Host  string `yaml:"host"`  // 例如 http://127.0.0.1:11434
	Model string `yaml:"model"` // 例如 qwen:latest
}

// DoubaoConfig 豆包/字节系模型配置
type DoubaoConfig struct {
	APIKey              string `yaml:"apiKey"`
	BaseURL             string `yaml:"baseUrl"`
	Model               string `yaml:"model"`
	ManagementAccessKey string `yaml:"managementAccessKey"`
	ManagementSecretKey string `yaml:"managementSecretKey"`
	ManagementRegion    string `yaml:"managementRegion"`
	ProjectName         string `yaml:"projectName"`
}

// ListenBrainzConfig 描述 ListenBrainz API 接入配置。
type ListenBrainzConfig struct {
	Enabled        bool   `yaml:"enabled"`
	BaseURL        string `yaml:"baseUrl"`
	UserToken      string `yaml:"userToken"`
	Username       string `yaml:"username"`
	TimeoutSeconds int    `yaml:"timeoutSeconds"`
}

// ScrobbleProvidersConfig 控制多端听歌上报与收藏路由目标（支持 lastfm / listenbrainz）。
type ScrobbleProvidersConfig struct {
	ScrobbleTargets   []string `yaml:"scrobbleTargets"`
	NowPlayingTargets []string `yaml:"nowPlayingTargets"`
	FavoriteTargets   []string `yaml:"favoriteTargets"`
}

// NeoDBConfig NeoDB 公开检索与个人接入配置。
type NeoDBConfig struct {
	BaseURL        string   `yaml:"baseUrl"`
	APIToken       string   `yaml:"apiToken"`
	TimeoutSeconds int      `yaml:"timeoutSeconds"`
	ExcludeHandles []string `yaml:"excludeHandles"`
}

// ArtistAvatarConfig 控制艺术家头像自动补齐的可插拔数据源与优先级顺序。
// Providers 支持 fanarttv / deezer / lastfm，留空时默认 ["fanarttv", "deezer"]。
type ArtistAvatarConfig struct {
	Providers []string       `yaml:"providers"`
	FanartTV  FanartTVConfig `yaml:"fanartTv"`
	Deezer    DeezerConfig   `yaml:"deezer"`
}

// FanartTVConfig 描述 Fanart.tv API 接入配置（按 MusicBrainz Artist MBID 精确获取高清头像）。
type FanartTVConfig struct {
	APIKey         string `yaml:"apiKey"`
	BaseURL        string `yaml:"baseUrl"`
	TimeoutSeconds int    `yaml:"timeoutSeconds"`
}

// DeezerConfig 描述 Deezer 公开艺术家检索 API 配置（免 API Key）。
type DeezerConfig struct {
	Enabled        *bool  `yaml:"enabled"`
	BaseURL        string `yaml:"baseUrl"`
	TimeoutSeconds int    `yaml:"timeoutSeconds"`
}

// IsEnabled 返回 Deezer 源是否启用；未显式配置时默认开启（免 Key 开箱可用）。
func (c DeezerConfig) IsEnabled() bool {
	if c.Enabled == nil {
		return true
	}
	return *c.Enabled
}

// ResolvedProviders 返回归一化后的头像源优先级列表。
func (c ArtistAvatarConfig) ResolvedProviders() []common.ArtistAvatarSource {
	raw := c.Providers
	if len(raw) == 0 {
		raw = []string{
			string(common.ArtistAvatarSourceFanartTV),
			string(common.ArtistAvatarSourceDeezer),
		}
	}
	seen := make(map[common.ArtistAvatarSource]struct{}, len(raw))
	out := make([]common.ArtistAvatarSource, 0, len(raw))
	for _, item := range raw {
		source := common.ParseArtistAvatarSource(item)
		if !source.IsAutoProvider() {
			continue
		}
		if _, ok := seen[source]; ok {
			continue
		}
		seen[source] = struct{}{}
		out = append(out, source)
	}
	return out
}

func InitConfig(filePath string) {
	viper.SetConfigFile(filePath)
	viper.SetConfigType("yaml")
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	viper.AutomaticEnv()
	_ = viper.BindEnv("objectStorage.enabled", "OBJECT_STORAGE_ENABLED")
	_ = viper.BindEnv("objectStorage.provider", "OBJECT_STORAGE_PROVIDER")
	_ = viper.BindEnv("objectStorage.endpoint", "ENDPOINT", "OBJECT_STORAGE_ENDPOINT")
	_ = viper.BindEnv("objectStorage.bucket", "BUCKET", "OBJECT_STORAGE_BUCKET")
	_ = viper.BindEnv("objectStorage.region", "REGION", "OBJECT_STORAGE_REGION")
	_ = viper.BindEnv("objectStorage.accessKeyId", "ACCESS_KEY_ID", "OBJECT_STORAGE_ACCESS_KEY_ID")
	_ = viper.BindEnv("objectStorage.secretAccessKey", "SECRET_ACCESS_KEY", "OBJECT_STORAGE_SECRET_ACCESS_KEY")
	_ = viper.BindEnv("objectStorage.cdnUrl", "CDN_URL", "OBJECT_STORAGE_CDN_URL")
	_ = viper.BindEnv("objectStorage.basePrefix", "BASE_PREFIX", "OBJECT_STORAGE_BASE_PREFIX")
	_ = viper.BindEnv("objectStorage.originalPrefix", "ORIGINAL_PREFIX", "OBJECT_STORAGE_ORIGINAL_PREFIX")
	_ = viper.BindEnv("objectStorage.thumbnailPrefix", "THUMBNAIL_PREFIX", "OBJECT_STORAGE_THUMBNAIL_PREFIX")
	_ = viper.BindEnv("neodb.baseUrl", "NEODB_BASE_URL")
	_ = viper.BindEnv("neodb.apiToken", "NEODB_API_TOKEN")
	_ = viper.BindEnv("neodb.timeoutSeconds", "NEODB_TIMEOUT_SECONDS")
	_ = viper.BindEnv("artistAvatar.fanartTv.apiKey", "FANART_TV_API_KEY")
	_ = viper.BindEnv("artistAvatar.fanartTv.baseUrl", "FANART_TV_BASE_URL")
	_ = viper.BindEnv("artistAvatar.deezer.baseUrl", "DEEZER_BASE_URL")
	_ = viper.BindEnv("listenbrainz.enabled", "LISTENBRAINZ_ENABLED")
	_ = viper.BindEnv("listenbrainz.baseUrl", "LISTENBRAINZ_BASE_URL")
	_ = viper.BindEnv("listenbrainz.userToken", "LISTENBRAINZ_USER_TOKEN")
	_ = viper.BindEnv("listenbrainz.username", "LISTENBRAINZ_USERNAME")
	_ = viper.BindEnv("telemetry.disabled", "TELEMETRY_DISABLED")
	_ = viper.BindEnv("telemetry.endpoint", "TELEMETRY_ENDPOINT")
	_ = viper.BindEnv("telemetry.sampler", "TELEMETRY_SAMPLER")

	if err := viper.ReadInConfig(); err != nil {
		panic(err)
	}
	if err := viper.Unmarshal(ConfigObj); err != nil {
		panic(err)
	}
}
