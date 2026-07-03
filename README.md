# KeywordsBot

论坛关键词订阅推送机器人，监控 LinuxDO、NodeSeek 等论坛新帖，自动匹配关键词并推送到 Telegram。

## 功能

- 📡 RSS 轮询监控多个论坛（通过环境变量或命令动态添加）
- 🔑 用户自定义关键词订阅
- 🔔 自动匹配推送，支持中英文关键词精准匹配
- 🔗 附带原文链接，一键跳转
- 🐳 Docker 一键部署
- 💾 SQLite 存储，零外部依赖
- 🔌 支持动态添加任意 RSS 源

## 快速开始

### 1. 创建 Bot

通过 [@BotFather](https://t.me/BotFather) 创建一个新 Bot，获取 Token。

### 2. 配置环境

```bash
cp .env.example .env
```

编辑 `.env` 文件：

```env
BOT_TOKEN=your_bot_token_here
ADMIN_USER_IDS=your_telegram_user_id
```

> 💡 不知道你的 User ID？给 [@userinfobot](https://t.me/userinfobot) 发任意消息即可获取。

### 3. Docker 部署

```bash
docker compose up -d
```

### 4. 使用

1. 私聊 Bot，发送 `/start`
2. 使用 `/subscribe VPS` 订阅单个关键词，或使用 `/batchsubscribe` 批量订阅
3. 当你添加的 RSS 源出现匹配帖子时，Bot 会自动推送通知

## 命令列表

| 命令 | 说明 | 权限 |
|------|------|------|
| `/start` | 欢迎信息 | 所有用户 |
| `/help` | 帮助信息 | 所有用户 |
| `/subscribe <关键词>` | 订阅关键词 | 所有用户 |
| `/batchsubscribe <关键词列表>` | 批量订阅关键词，支持换行、逗号、分号分隔 | 所有用户 |
| `/unsubscribe <关键词>` | 取消订阅 | 所有用户 |
| `/batchunsubscribe <关键词列表>` | 批量取消订阅 | 所有用户 |
| `/list` | 查看订阅列表 | 所有用户 |
| `/sub` / `/unsub` | 单个订阅/取消订阅快捷命令 | 所有用户 |
| `/batchsub` / `/batchunsub` | 批量订阅/取消订阅快捷命令 | 所有用户 |
| `/addsource <URL>` | 添加 RSS 源 | 管理员 |
| `/removesource <ID>` | 移除 RSS 源 | 管理员 |
| `/sources` | 查看 RSS 源列表 | 管理员 |

批量订阅示例：

```text
/batchsubscribe dmit, netcup, corona
```

也可以发送命令后按提示粘贴多行关键词。

## 关键词匹配规则

- **中文关键词**：子串匹配（例如订阅 `科技` 会匹配含 `科技` 的任何帖子）
- **英文关键词**：词边界匹配（例如订阅 `go` 不会匹配 `google`，但会匹配 `Go is great`）
- 大小写不敏感
- 同时匹配帖子标题和描述内容

## 配置项

| 环境变量 | 说明 | 默认值 |
|---------|------|--------|
| `BOT_TOKEN` | Telegram Bot Token | 必填 |
| `ADMIN_USER_IDS` | 管理员 ID（逗号分隔） | 必填 |
| `POLL_INTERVAL` | 轮询间隔（秒） | `60` |
| `RSS_SOURCES` | 启动时预置 RSS 源（逗号分隔） | 空 |
| `DB_PATH` | 数据库路径 | `data/bot.db` |

## 本地开发

```bash
go mod download
export BOT_TOKEN=your_token
export ADMIN_USER_IDS=your_id
go run ./cmd/bot
```

## 项目结构

```
├── cmd/bot/main.go            # 入口
├── internal/
│   ├── config/config.go       # 配置
│   ├── store/store.go         # 数据库
│   ├── matcher/matcher.go     # 关键词匹配
│   ├── poller/poller.go       # RSS 轮询
│   └── bot/
│       ├── bot.go             # Bot 核心
│       └── handlers.go        # 命令处理
├── Dockerfile
├── docker-compose.yml
└── .env.example
```

## License

MIT
