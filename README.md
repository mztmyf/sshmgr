# sshmgr

TUI SSH 连接管理工具，支持服务器列表管理、自动配置免密登录。

## 安装

```bash
make install
```

默认安装到 `/usr/local/bin/sshmgr`，自定义路径：

```bash
make install PREFIX=~/.local
```

## 使用

```bash
sshmgr
```

配置文件：`~/.config/sshmgr/config.yaml`

### 快捷键

| 按键 | 操作 |
|------|------|
| `Enter` | 连接选中服务器 |
| `a` | 添加服务器 |
| `e` | 编辑选中服务器 |
| `d` | 删除选中服务器 |
| `q` | 退出 |

### 配置文件格式

```yaml
servers:
  - name: prod-api-01
    host: 10.0.0.11
    user: root
    port: 22        # 可选，默认 22

  - name: hk-edge-01
    host: 172.16.1.10
    user: admin
    # port 不填默认 22
```

## 依赖

- Go 1.24+
- SSH 客户端
- macOS Terminal.app
