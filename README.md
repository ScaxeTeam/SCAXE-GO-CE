# SCAXE-GO

基于 Go 编写的 Minecraft PE 0.14.x（协议 70）服务端核心，支持主世界地形生成、Lua 插件系统，适用于 Windows 与 Linux。

## 构建与运行

```bash
go build -o scaxe-go ./cmd/server
```

也可直接运行仓库根目录的 `Compile-Windows.cmd` 或 `Compile-Linux.sh`。首次启动需确认 `eula.txt` 中的协议条款。

## 生成式 AI 使用披露

本项目开发与测试过程中大量使用了 `gemini-3.1-pro`、`gemini-3.6-flash`、`gemini-4-carbon` 与 `claude-opus-4-6` 辅助生成代码。软件按现状提供，部署前请自行测试。

## 协议与说明

- 开源协议：[AGPL-3.0](LICENSE)
- 非官方再分发说明：[docs/UNOFFICIAL_REDISTRIBUTIONS.md](docs/UNOFFICIAL_REDISTRIBUTIONS.md)
