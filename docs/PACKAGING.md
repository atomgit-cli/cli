# 本地打包和发布指南

> 项目概述和功能介绍请参阅 [README.md](../README.md)，命令使用请参阅 [COMMANDS.md](./COMMANDS.md)，开发与规范入口请参阅 [spec/README.md](../spec/README.md)。

本文档说明如何在本地构建验证 DEB/RPM/PyPI 包，以及如何通过标准 workflow 发布并同步 Release。

---

## 目录

- [快速开始](#快速开始)
- [前置要求](#前置要求)
- [发布 Release](#发布-release)
- [安装指南](#安装指南)
- [常见问题](#常见问题)
- [附录：手动构建步骤](#附录手动构建步骤)

---

## 重要流程

**每次打包发布后，必须同步更新以下文档中的版本信息：**

| 文档 | 需要更新的内容 |
|------|---------------|
| `README.md` | Release badge、下载链接、版本号 |
| `docs/AI-GUIDE.md` | 安装命令中的版本号 |

> **注意**：使用 `package.sh` 脚本会自动同步版本号，无需手动更新。

---

## 快速开始

### 方式一：使用打包脚本（推荐）

使用 `scripts/package.sh` 一键完成版本同步、构建和打包：

```bash
# 发布前全量打包验证（构建 DEB + RPM + PyPI，推荐）
./scripts/package.sh v0.19.0 release

# 构建所有包（DEB + RPM + PyPI）
./scripts/package.sh v0.19.0

# 仅构建 Linux 包（DEB + RPM）
./scripts/package.sh v0.19.0 linux

# 仅构建 DEB 包
./scripts/package.sh v0.19.0 deb

# 仅构建 PyPI 包
./scripts/package.sh v0.19.0 pypi
```

### 构建目标

| 目标 | 说明 | 输出文件 |
|------|------|----------|
| `release` | DEB + RPM + PyPI（发布前全量验证，推荐） | 全部包 |
| `all` | 构建所有包（默认） | 全部包 |
| `linux` | DEB + RPM 包 | `gc_*.deb`, `gc-*.rpm` |
| `deb` | 仅 DEB 包 | `gc_*.deb` |
| `rpm` | 仅 RPM 包 | `gc-*.rpm` |
| `pypi` | 仅 PyPI 包 | `gitcode_cli-*.whl` |

### 脚本功能

`package.sh` 自动完成：

| 步骤 | 说明 |
|------|------|
| 1. 版本同步 | 通过 `VERSION` + `scripts/sync-package-version.sh` 对齐 nFPM、Python 与 npm metadata，再同步版本化文档 |
| 2. 构建 Linux 二进制 | amd64 + arm64 |
| 3. 构建 DEB 包 | amd64 + arm64 |
| 4. 构建 RPM 包 | x86_64 + aarch64 |
| 5. 构建 PyPI 包 | 多平台二进制 + wheel + sdist |

### 构建产物

```bash
dist/
├── gc_0.19.0_amd64.deb              # DEB amd64
├── gc_0.19.0_arm64.deb              # DEB arm64
├── gc-0.19.0-1.x86_64.rpm           # RPM x86_64
├── gc-0.19.0-1.aarch64.rpm          # RPM aarch64
├── gc_linux_amd64                  # Linux 二进制 amd64
├── gc_linux_arm64                  # Linux 二进制 arm64
├── gitcode_cli-0.19.0-py3-none-any.whl  # PyPI wheel
├── gitcode_cli-0.19.0.tar.gz        # PyPI sdist
├── gitcode-cli-cli-0.19.0.tgz       # npm tarball @gitcode-cli/cli（正式 release workflow）
├── atomgit-cli-cli-0.19.0.tgz       # npm tarball @atomgit-cli/cli
└── atomgit-cli-0.19.0.tgz           # npm tarball atomgit-cli（推荐坐标）
```

---

## 前置要求

### 安装 nfpm

[nfpm](https://github.com/goreleaser/nfpm) 是 DEB/RPM 包构建工具。

```bash
go install github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.41.3
```

> **注意**：`go install` 安装到 `~/go/bin/`，`package.sh` 会自动查找此路径。

### 安装 Python build 工具（PyPI 包需要）

```bash
pip install --upgrade build wheel setuptools
```

### 设置认证

```bash
export GC_TOKEN="your_gitcode_token"
```

---

## 发布 Release

### 完整发布流程

```bash
# 1. 本地验证所有包；这些制品不得用于正式发布
./scripts/package.sh v0.19.0 release

# 2. 发布准备 PR 合入两个远端 main 后，触发正式 workflow
gh workflow run release.yml -R atomgit-cli/cli -f version=v0.19.0
gh run watch <run-id> -R atomgit-cli/cli

# 3. workflow 全部成功后，同步同一 tag 到 GitCode（SSH）
git fetch github tag v0.19.0
git push origin refs/tags/v0.19.0

# 4. 下载 GitHub workflow 生成的正式制品
mkdir -p dist/github-release
gh release download v0.19.0 -R atomgit-cli/cli --dir dist/github-release

# 5. 验证覆盖全部正式资产的 SHA-256 清单
cd dist/github-release
sha256sum -c gc_0.19.0_checksums.txt
cd ../..

# 6. 使用受跟踪的同一份说明创建 GitCode Release
gc release create v0.19.0 -R atomgit-cli/cli \
  --title "AtomGit CLI v0.19.0" \
  --notes-file docs/releases/v0.19.0.md \
  --target main \
  --json

# 7. 将同一批正式制品上传到 GitCode，不得重新构建
gc release upload v0.19.0 dist/github-release/* -R atomgit-cli/cli --json
```

> **注意**：将示例中的版本号（如 `0.19.0`）替换为实际版本号。正式制品必须携带准确 commit SHA；本地验证包不得上传。

### Release Notes 要求

**重要**：所有下载链接必须使用完整路径：

```
https://gitcode.com/atomgit-cli/cli/releases/download/v{VERSION}/{FILENAME}
```

**禁止**只写 `pip install xxx.whl` 不提供下载地址！

**代码块格式警告**：

GitCode 会错误渲染代码块内的 `#` 开头行为标题！

错误格式（会导致格式混乱）：

    ```bash
    # 创建虚拟环境
    python3 -m venv .venv
    ```

正确格式（注释放在代码块外）：

    创建虚拟环境：

    ```bash
    python3 -m venv .venv
    ```

正确格式（使用其他注释符号）：

    ```bash
    :: 创建虚拟环境
    python3 -m venv .venv
    ```

#### Release Notes 模板

```markdown
## 更新内容

### 新功能
- 功能描述

### Bug 修复
- 修复描述

### 修复的 Issue
- Fixes Issue XX

## 安装方式

### Wheel 包（跨平台、隔离安装）

内置全平台二进制（Linux x64/ARM、macOS Intel/Apple Silicon、Windows x64），创建虚拟环境并安装：

    python3 -m venv .venv
    source .venv/bin/activate
    pip install https://gitcode.com/atomgit-cli/cli/releases/download/v0.19.0/gitcode_cli-0.19.0-py3-none-any.whl

Windows 用户激活虚拟环境：

    .\.venv\Scripts\Activate.ps1

Windows PowerShell 用户建议运行：

    gitcode version

说明：wheel 会同时安装 `gc` 和 `gitcode` 两个命令入口，功能相同。Windows 使用 `py -m pip install --user ...` 时，脚本会安装到 Python user scheme 的 `Scripts` 目录；请运行 `py -c "import os, sysconfig; print(sysconfig.get_path('scripts', os.name + '_user'))"` 获取准确路径，将其加入用户 `PATH` 后重新打开终端，配置前可直接运行 `py -m gc_cli version`。PowerShell 预置 `gc` 作为 `Get-Content` 别名；如果 `gc version` 被解析为读取文件，请改用 `gitcode version`、`gc.exe version` 或 `py -m gc_cli version`。

### DEB (Debian/Ubuntu)

    wget https://gitcode.com/atomgit-cli/cli/releases/download/v0.19.0/gc_0.19.0_amd64.deb
    sudo dpkg -i gc_0.19.0_amd64.deb

ARM64 设备：

    wget https://gitcode.com/atomgit-cli/cli/releases/download/v0.19.0/gc_0.19.0_arm64.deb
    sudo dpkg -i gc_0.19.0_arm64.deb

### RPM (RHEL/CentOS/Fedora)

    wget https://gitcode.com/atomgit-cli/cli/releases/download/v0.19.0/gc-0.19.0-1.x86_64.rpm
    sudo rpm -i gc-0.19.0-1.x86_64.rpm

ARM64 设备：

    wget https://gitcode.com/atomgit-cli/cli/releases/download/v0.19.0/gc-0.19.0-1.aarch64.rpm
    sudo rpm -i gc-0.19.0-1.aarch64.rpm

### Linux 二进制

AMD64：

    wget https://gitcode.com/atomgit-cli/cli/releases/download/v0.19.0/gc_linux_amd64
    chmod +x gc_linux_amd64
    sudo mv gc_linux_amd64 /usr/local/bin/gc

ARM64：

    wget https://gitcode.com/atomgit-cli/cli/releases/download/v0.19.0/gc_linux_arm64
    chmod +x gc_linux_arm64
    sudo mv gc_linux_arm64 /usr/local/bin/gc

### Homebrew (macOS/Linux)

    brew install atomgit-cli/homebrew-tap/gc

更新到最新版本：

    brew upgrade gc

shell 补全（bash/zsh/fish）随安装自动配置。formula 由 GoReleaser 在发布流程中生成并推送到 [atomgit-cli/homebrew-tap](https://github.com/atomgit-cli/homebrew-tap)（见 `.goreleaser.yaml` `brews:` 与 release workflow `brew` job）。渠道检测先解析软链再匹配 Homebrew 布局（Apple Silicon `/opt/homebrew`、Intel Mac `/usr/local`、Linuxbrew `/home/linuxbrew/.linuxbrew`），bin 目录软链与 Cellar 实路径均可识别。

### npm (跨平台)

首选 bootstrap 安装二进制（推荐坐标 `atomgit-cli`；`@gitcode-cli/cli` / `@atomgit-cli/cli` 为并行等价坐标）；Linux/macOS 同时配置补全，Windows 跳过补全：

    npx -y atomgit-cli@latest install

CI、审计、不可信项目目录或自定义 npm registry 环境使用完整加固命令：

    npx --yes --ignore-scripts --registry=https://registry.npmjs.org atomgit-cli@latest install

备选方式由 npm global prefix 管理入口：

    npm install -g --ignore-scripts --registry=https://registry.npmjs.org atomgit-cli@latest

`npm i` / `npm install` 只添加当前项目依赖，不会更新 PATH 中已有的 CLI，不得作为用户安装命令或 Release note 的推荐入口。

npm 包 `@gitcode-cli/cli` 内置 Linux/macOS/Windows 多平台二进制（`npm/bin/platforms/`），Node wrapper 按平台选择并 exec。Windows bootstrap 同时安装 `gc.exe` 与 `gitcode.exe`，并在显式 `install` 后默认把目标目录置于持久 User PATH 前面；`--no-modify-path` 可退出。它不修改 Machine PATH、不删除或重写其他 PATH 条目，也不调用其他包管理器卸载软件。显式 `--target-dir` 会替换该目录内同名常规文件（识别为外来渠道入口的目标——如 pip console script——会被拒绝替换并给出卸载指引），因此不得指向 Python Scripts、npm prefix 等其他包管理器目录。当前 PowerShell 无法由 npx 子进程刷新，安装器会使用中文输出可复制的 `$env:Path` 命令、完全重开终端的替代方式和 `gitcode version` 验证步骤；若合并 PATH（System 在前）中存在先于安装目录的其他 `gc`/`gitcode` 提供者，会进一步区分"重开窗口可解决（提供者在用户 PATH）"与"重开窗口无法解决（提供者在系统 PATH 或 shell 配置，需卸载旧提供者或调整系统 PATH 顺序）"两种情形。Linux/macOS bootstrap 会自动把历史安装遗留的同目录 `gitcode -> gc` 别名安全迁移为当前二进制，无需用户先删除链接；指向其他位置的链接仍拒绝覆盖，pnpm 全局布局的软链（链接文本或解析路径含 `pnpm` 路径段）同样拒绝并给出 `pnpm remove -g <坐标>` 指引。

正式 npm tarball 不再独立编译二进制：release workflow 的 `artifacts` job 调用 `scripts/prepare-npm-package.sh`，从同一批 GoReleaser 归档/裸二进制组装 npm 包，并将 `.tgz` 纳入 Release SHA-256 清单。`npm` job 只下载已验证的 Release artifact 并执行 OIDC Trusted Publishing；目标版本已存在时，必须下载 registry tarball 与 Release tarball 比对 SHA-256，内容一致才允许幂等跳过。

npm global 与 bootstrap 默认 `notify` stable 新版本并提示显式运行 `gitcode update`；`auto` 仅在用户主动配置后自动应用，另提供 `off`。三种模式共享同一调度节奏（成功后 24 小时 TTL；失败后 1 小时起步指数退避、上限 24 小时，同一错误指纹的摘要只展示一次，manifest/npm 运行时类永久错误暂停后台检查并附修复动作），应用更新时使用跨进程锁、健康检查和回滚。npm-global 与 npm-bootstrap 渠道（及并行 npm 坐标）各自维护独立的状态文件（`<state>/gitcode-cli/<坐标>/<渠道>/update-state.json`），检查节奏与摘要互不干扰；显式设置 `GC_STATE_DIR` 时保留旧的共享单文件布局（**该覆盖仅限单渠道场景**——多渠道并存时状态会混写同一文件，如需并行渠道请使用默认分目录布局）。安装/升级验证必须覆盖：

npm 发布标签必须与版本类型一致：stable 发布到 `latest`，prerelease 发布到 `next`。发布重跑必须同时校验既有 tarball 内容与对应 dist-tag，不得让 prerelease 污染 stable 更新通道。

    gitcode doctor install --json
    gitcode update --check --json
    gitcode config set update.mode off

## 验证安装

    gc version
```

#### 注意事项

1. **版本号替换**：将模板中的版本号（如 `0.19.0`）替换为实际版本号
2. **避免 `#` 字符问题**：GitCode 会错误渲染代码块内的 `#`
   - Issue 引用使用 `Issue XX` 格式，不使用 `#XX`
   - PR 引用使用 `PR XX` 格式，不使用 `#XX`
   - 代码块注释单独成行，避免行内注释
3. **完整下载路径**：所有安装命令必须包含完整下载 URL

### npm 三坐标并行发布与更新策略

三坐标（`atomgit-cli` 推荐 / `@atomgit-cli/cli` / `@gitcode-cli/cli`）为**长期并行承诺，不设弃用时间表**：每次正式发布必须以同一版本号发布全部坐标（内容一致，由 `scripts/prepare-npm-package.sh` 按坐标 allowlist 组装三份 tarball，各坐标副本以自身包名跑 wrapper 单测），发布流水线校验三坐标 dist-tag 版本一致后才能判定发布成功。

更新器只允许从官方 npm registry 操作**用户所安装坐标**（坐标取自 package.json，不跨坐标安装），以 `--ignore-scripts` 安装并使用最小子进程环境；不得继承用户 registry/auth 配置，不得自动卸载 pip/Homebrew/DEB/RPM，不得提权或重写 PATH。

发布鉴权使用 **OIDC Trusted Publishing**（`id-token: write`，无 `NPM_TOKEN`，三坐标逐一绑定 Trusted Publisher）；`npm/package.json` 的 `repository.url` 须保持为 `https://github.com/atomgit-cli/cli.git`（仓库 rename 后的规范路径，旧 `gitcode-cli` 路径仅靠重定向兼容，不得新引入）。

npm 恢复清单 schema v2（`packages` 映射，每坐标一项 file + sha256，须列全量三坐标，已发布坐标幂等跳过）见 [release-process.md](../spec/delivery/release-process.md)。

### npm 全局前缀解析与自更新校验（Issue 691）

npm global 安装的前缀只可能来自两处：安装记录文件 `.gitcode-install.json` 的 `prefix` 字段，或进程环境变量 `npm_config_prefix`（大小写不敏感，`NPM_CONFIG_PREFIX` 等价）。二者都缺失时才回退到 npm 自身探测。**“前缀仅来自环境变量”的安装最容易在自更新后出错**：更新器以 `--ignore-scripts` 重装会清掉记录值，若健康检查子进程又拿不到环境变量，就只能按当前目录推断，把 global 安装误判为 `npm-local`，并把这个错误结论写入 24 小时发现缓存（`discovery-cache.json`），后续启动持续误报。

解析优先级（实现见 `npm/lib/install-metadata.js#resolveNpmPrefix`）：

1. `metadata.prefix`（`trim()` 后非空，记录值优先，避免环境变量临时改动覆盖真实安装位置）；
2. 环境变量 `npm_config_prefix` / `NPM_CONFIG_PREFIX`（取值同样 `trim()`，任一拼写命中即可）；
3. 两者都没有时不强行注入，交由 `npm prefix -g` / `npm root -g` 探测。

安全边界：只有前缀会被注入健康检查子进程；registry、`//registry:_authToken`、代理凭据等仍由 `updaterEnvironment` 白名单剔除。`npm_config_prefix` 是本地路径而非凭据，因此允许单独转发。

故障排查（症状：`gitcode doctor install --json` 显示 `distribution=npm-local`、`prefix` 为空，或全局入口被判定成项目内安装）：

1. 确认环境变量确实存在于**运行 gitcode 的那个 shell**：

    ```bash
    # POSIX
    printenv npm_config_prefix

    # PowerShell
    $env:npm_config_prefix
    ```

2. 检查安装记录文件，`prefix` 应等于实际前缀；文件缺失说明上一次 `--ignore-scripts` 重装清掉了记录，需要靠环境变量恢复：

    ```bash
    # Windows（把 <prefix> 换成 npm prefix -g 的输出）
    type "<prefix>\node_modules\@gitcode-cli\cli\.gitcode-install.json"

    # Linux/macOS
    cat "<prefix>/lib/node_modules/@gitcode-cli/cli/.gitcode-install.json"
    ```

3. 清理发现缓存后重跑诊断，强制重新发现渠道与包根：

    ```bash
    # Windows
    del "%LOCALAPPDATA%\gitcode-cli\discovery-cache.json"

    # Linux/macOS
    rm -f "${XDG_STATE_HOME:-$HOME/.local/state}/gitcode-cli/discovery-cache.json"
    ```

    设置了 `GC_STATE_DIR` 时缓存位于 `$GC_STATE_DIR/discovery-cache.json`，删除对应文件即可。

4. 重新触发一次更新检查（`gitcode update --check --json` 或 `gitcode update`），成功后会写回记录文件并主动清除发现缓存；随后重新执行 `gitcode doctor install --json`，确认 `prefix` 与环境变量一致。

5. 若记录文件写回失败（目标是目录、只读或被占用），更新本身仍会完成且回滚保护保留，日志记为 `status=metadata-write-failed`；处理异常目标文件后重跑更新，或执行 `npm install -g --prefix <dir> <坐标>@latest` 重建记录。

自更新后校验步骤（Issue 691 回归清单）：

1. 版本一致：`gitcode version --json` 输出的 `version` 与目标版本相同，`gc version --json` 结果应一致；
2. 渠道正确：`gitcode doctor install --json` 返回 `distribution=npm`、`global=true`、`prefix` 为预期前缀，且 `packageRoot` 指向 `<prefix>\node_modules\<包名>`（Windows）或 `<prefix>/lib/node_modules/<包名>`（Linux/macOS）；
3. 记录完整：`.gitcode-install.json` 含 `schema`（值为 1）、`distribution`、`global`、`version`、`prefix`、`npm` 六个字段，且 `version` 已推进到新版本；
4. 日志正常：`<state>/gitcode-cli/update.log` 最后一条为 `status=updated`；出现 `metadata-write-failed` 或 `state-write-failed` 时先处理目标路径/权限，再重跑更新；
5. 缓存已清：更新成功后 `discovery-cache.json` 不再存在（下一次启动重新发现），若仍存在说明更新未走到验证后清理步骤。

状态目录位置：Windows 为 `%LOCALAPPDATA%\gitcode-cli`，Linux/macOS 为 `${XDG_STATE_HOME:-~/.local/state}/gitcode-cli`，设置 `GC_STATE_DIR` 时直接使用该目录（该覆盖仅适合单渠道场景）。

### 发布命令参考

```bash
# 查看 Release
gc release view v0.19.0 -R atomgit-cli/cli

# 列出所有 Releases
gc release list -R atomgit-cli/cli

# 下载资产
gc release download v0.19.0 -R atomgit-cli/cli
```

---

## 安装指南

### Wheel 包（跨平台、隔离安装）

内置全平台二进制（Linux x64/ARM、macOS Intel/Apple Silicon、Windows x64）：

```bash
python3 -m venv .venv
source .venv/bin/activate

pip install https://gitcode.com/atomgit-cli/cli/releases/download/v0.19.0/gitcode_cli-0.19.0-py3-none-any.whl

# Windows PowerShell 中推荐使用 gitcode
gitcode version
```

说明：wheel 会同时安装 `gc` 和 `gitcode` 两个命令入口，功能相同。Windows 使用 `py -m pip install --user ...` 时，脚本会安装到 Python user scheme 的 `Scripts` 目录；请运行 `py -c "import os, sysconfig; print(sysconfig.get_path('scripts', os.name + '_user'))"` 获取准确路径，将其加入用户 `PATH` 后重新打开终端，配置前可直接运行 `py -m gc_cli version`。PowerShell 预置 `gc` 作为 `Get-Content` 别名；如果 `gc version` 被解析为读取文件，请改用 `gitcode version`、`gc.exe version` 或 `py -m gc_cli version`。

### DEB (Debian/Ubuntu)

```bash
wget https://gitcode.com/atomgit-cli/cli/releases/download/v0.19.0/gc_0.19.0_amd64.deb
sudo dpkg -i gc_0.19.0_amd64.deb
```

DEB/RPM packages install both `gc` and `gitcode`; on Linux they are equivalent.

### RPM (RHEL/CentOS/Fedora)

```bash
wget https://gitcode.com/atomgit-cli/cli/releases/download/v0.19.0/gc-0.19.0-1.x86_64.rpm
sudo rpm -i gc-0.19.0-1.x86_64.rpm
```

DEB/RPM packages install both `gc` and `gitcode`; on Linux they are equivalent.

### 多渠道 PATH 冲突

pip、npm、Homebrew、DEB/RPM 和手工 archive 都可能提供同名命令。`doctor install` 只诊断、不替用户卸载其他渠道或修改 PATH。对被中断安装的残留文件，常规文件建议重跑 bootstrap 清扫（24 小时以上）或手动删除，符号链接残留明确提示只能手动删除（安装器出于并发安全永不自动清除符号链接）。唯一的自动 PATH 注册是用户显式运行 Windows npm bootstrap `install` 后修改当前 User PATH；可用 `--no-modify-path` 退出，且绝不修改 Machine PATH：

```bash
gitcode doctor install
gitcode doctor install --json
```

先根据 `selected`、`candidates`、`distribution` 和 `recommendations` 确认实际命令，再由用户选择升级原渠道或显式卸载旧渠道。Bash 更改 PATH 后运行 `hash -r`，Zsh 运行 `rehash`。Windows bootstrap 完成后按中文提示刷新当前 `$env:Path`，或关闭全部 PowerShell/Windows Terminal 后重新打开；Windows 不应全局删除内置 `gc`/`Get-Content` alias，使用 `gitcode`。

### Linux 二进制

```bash
wget https://gitcode.com/atomgit-cli/cli/releases/download/v0.19.0/gc_linux_amd64
chmod +x gc_linux_amd64
sudo mv gc_linux_amd64 /usr/local/bin/gc
```

### 验证安装

```bash
gc version
gitcode version  # DEB/RPM packages
gitcode doctor install
```

---

## 常见问题

### Q: 创建 Release 时返回 400 错误

确保包含 `--notes` 参数：

```bash
gc release create vX.Y.Z -R atomgit-cli/cli --title "vX.Y.Z" --notes "Release notes"
```

### Q: nfpm 找不到命令

`package.sh` 会自动查找 `~/go/bin/nfpm`。如果提示找不到：

```bash
# 确认已安装
ls ~/go/bin/nfpm

# 如果没有，安装
go install github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.41.3
```

### Q: 上传失败

1. 检查 Token：`gc auth status`
2. 检查仓库权限
3. 确认 Release 已创建

### Q: 版本号已存在

每个 tag 只能创建一个 Release，使用新版本号。

---

## 附录：手动构建步骤

> **注意**：推荐使用 `package.sh` 脚本，以下手动步骤仅供参考。

### 手动构建 DEB/RPM 包

```bash
# 1. 构建二进制
mkdir -p dist
GOOS=linux GOARCH=amd64 go build -o dist/gc_linux_amd64 ./cmd/gc
GOOS=linux GOARCH=arm64 go build -o dist/gc_linux_arm64 ./cmd/gc

# 2. 更新版本号
VERSION="0.19.0"
bash scripts/sync-package-version.sh "$VERSION"

# 3. 构建 DEB
~/go/bin/nfpm package -f nfpm-amd64.yaml -p deb -t dist/
~/go/bin/nfpm package -f nfpm-arm64.yaml -p deb -t dist/

# 4. 构建 RPM
~/go/bin/nfpm package -f nfpm-amd64.yaml -p rpm -t dist/
~/go/bin/nfpm package -f nfpm-arm64.yaml -p rpm -t dist/
```

### 手动构建 PyPI 包

```bash
# 1. 构建多平台二进制
mkdir -p gc_cli/bin
GOOS=linux GOARCH=amd64 go build -o gc_cli/bin/gc-linux-amd64 ./cmd/gc
GOOS=linux GOARCH=arm64 go build -o gc_cli/bin/gc-linux-arm64 ./cmd/gc
GOOS=darwin GOARCH=amd64 go build -o gc_cli/bin/gc-darwin-amd64 ./cmd/gc
GOOS=darwin GOARCH=arm64 go build -o gc_cli/bin/gc-darwin-arm64 ./cmd/gc
GOOS=windows GOARCH=amd64 go build -o gc_cli/bin/gc-windows-amd64.exe ./cmd/gc

# 2. 更新版本号
VERSION="0.19.0"
bash scripts/sync-package-version.sh "$VERSION"

# 3. 构建 wheel
python3 -m build --wheel --sdist --outdir dist/
```

### nfpm 配置示例

项目包含两个 nfpm 配置文件：

- `nfpm-amd64.yaml` - amd64/x86_64 架构
- `nfpm-arm64.yaml` - arm64/aarch64 架构

配置文件结构：

```yaml
name: "gc"
arch: "amd64"
platform: "linux"
version: "0.19.0"
maintainer: "atomgit-cli contributors"
description: "GitCode CLI - Command line tool for GitCode"
homepage: "https://gitcode.com/atomgit-cli/cli"
license: "MIT"
scripts:
  postinstall: ./build/scripts/postinstall.sh
contents:
  - src: ./dist/gc_linux_amd64
    dst: /usr/bin/gc
  - src: /usr/bin/gc
    dst: /usr/bin/gitcode
    type: symlink
  - src: ./completions/gc.bash
    dst: /usr/share/bash-completion/completions/gc
  - src: ./build/completions/gitcode.bash
    dst: /usr/share/bash-completion/completions/gitcode
```

---

## Release 说明编写规范

### GitCode Markdown 渲染问题

**已知问题**：GitCode 的 Markdown 渲染器会错误地将代码块内的 `#` 渲染成标题。

**错误示例**：

```bash
source .venv/bin/activate  # Linux/macOS
# .\.venv\Scripts\Activate.ps1  # Windows PowerShell
```

渲染后 `# Windows` 会显示为一级标题，导致格式混乱。

**正确做法**：

1. 使用普通代码块，不指定语法高亮
2. 注释单独成行
3. 避免行内注释

**推荐格式**：

```
# 创建虚拟环境
python3 -m venv .venv
source .venv/bin/activate

# Windows 用户使用
.\.venv\Scripts\Activate.ps1
```

---

**最后更新**: 2026-03-27
