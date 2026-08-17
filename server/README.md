# Techmino 多人服务器

这是兼容 Techmino 当前 `parts/net.lua` 协议的独立服务器。它提供多人 WebSocket 对战、公开或密码房间、房间创建/删除、房主转移、踢出玩家、聊天、准备和实时玩家流数据转发。

## 一键部署

在服务器安装 Docker 后，在本目录执行：

```sh
docker compose up -d --build
```

默认监听 `8081`。反向代理到 HTTPS 时，WebSocket 地址为 `/techmino/ws/v1`，认证检查地址为 `/techmino/api/v1/auth/check`。生产环境建议在 Nginx/Caddy 中启用 TLS，并限制来源域名；服务本身为便于自托管默认允许 WebSocket Origin。

也可以不使用 Docker：

```sh
go run .
```

通过 `TECHMINO_ADDR=0.0.0.0:8081` 修改监听地址。

## 客户端配置

客户端可以直接通过环境变量连接自建服务，避免修改源码。服务器为 `game.example.com:8081` 时启动客户端前设置 `TECHMINO_SERVER=game.example.com:8081`。也可以将客户端 `main.lua` 末尾的地址改为自己的域名：

```lua
AUTHURL="https://game.example.com/oauth?product=techmino"
AUTHHOST="game.example.com:443"
WS.switchHost('game.example.com','443','/techmino/ws/v1')
HTTP.setHost("game.example.com:443")
```

当前客户端的 WebSocket 实现是明文 TCP WebSocket，不支持 `wss://`；公网 TLS 终止后还需要使用支持 TCP 转发的方式，或为客户端增加 TLS WebSocket 实现。最简单的部署方式是直接开放 `8081` 并配合防火墙限制访问。

认证接口接受客户端登录页提交的任意非空 ticket，并使用 token 的 SHA-256 摘要生成稳定玩家 ID。这是自托管的匿名认证方案，不会连接官方账号系统；若需要真实账号，应在 `authCheck` 中接入自己的 OAuth/JWT 验证。当前登录页面的 OAuth 链接仍需替换为自有认证页面，或直接使用任意 128 位字符串作为 ticket。

## 协议和限制

- 房间状态保存在内存中，服务重启后房间消失；未引入数据库，适合直接部署和临时对战。
- 密码只保存 SHA-256 摘要，不在房间列表或房间状态中返回。
- 空房间自动删除；房主离开后第一位剩余玩家自动成为房主。
- 服务端不模拟游戏规则，只负责匹配、准备、种子下发和玩家录制流广播；每个客户端仍运行自己的 Techmino 游戏模拟。
- 应在公网部署前增加 HTTPS/WSS、反向代理限流和账号认证。
