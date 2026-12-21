# macOS 菜单栏后端管理

- macOS Bridge 使用 `MenuBarExtra` 展示本机后端状态与启动、停止、刷新操作。
- `MacBackendManager` 异步查询当前用户的 launchd 任务，操作后重新查询。停止卸载任务并保留 LaunchAgent 配置，启动复用现有配置。
- 未安装时提示执行 `make init`，操作期间禁用重复操作，错误在面板中显示。
- iPhone 和 iPad 不编译此管理器。测试使用模拟命令结果，避免操作真实服务。
- 菜单栏由嵌入主应用的独立 `SoniclensMenuAgent` 承载。主应用启动时打开菜单进程，设置中可通过 `SMAppService` 选择登录启动。菜单支持快速打开主应用和退出菜单进程。
- 登录项注册会立即启动菜单进程。菜单进程持有实例文件锁，重复启动时直接退出，避免出现两个菜单栏图标。
