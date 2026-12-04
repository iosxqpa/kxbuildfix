# kxbuildfix

检查、修复开源项目，让它能在 Windows、Linux 上用 kxbuild 编译 iOS。

- 一个技术栈一个命令（现在有 `flutter`），下面的子命令是这个技术栈的检查和修复，都可以重复运行，不会重复改。
- 和技术栈无关的工具各是一个命令、一个子包（现在有 `appcaps`）。

## 编译

需要 Go 1.27.4。

```bash
go build -o kxbuildfix .
```

kxbuild 的位置先取环境变量 `$KXBUILD`，没设就在 `PATH` 里找。

## 命令

| 命令 | 做什么 |
|---|---|
| `kxbuildfix flutter plugins [工程目录]` | 列出 iOS 插件各支持哪种装法（CocoaPods、Swift Package），判断能不能全部走 CocoaPods |
| `kxbuildfix flutter spm-link [工程目录]` | 把 Flutter 生成的插件 Swift 包接进 iOS 工程（kxbuild 1.0.2026120416 起 doctor 自己会做） |
| `kxbuildfix flutter spm-enable [Flutter SDK 目录]` | 改 Flutter SDK，让它在 Windows、Linux 上也把插件放进 Swift 包（kxbuild 1.0.2026120416 起 doctor 自己会做） |
| `kxbuildfix flutter sdk-path [工程目录]` | 让工程里记的 Flutter SDK 路径跟上当前的 flutter |
| `kxbuildfix flutter sh-to-bash [工程目录]` | 把插件里用 sh 运行 bash 脚本的地方改成用 bash（带 Rust 的插件常见） |
| `kxbuildfix appcaps ls <ipa\|app\|工程>` | 列出 App 和扩展：Bundle ID、扩展类型、签名里的能力、描述文件允许的能力；工程则列出每个 target 的 entitlements 文件和里面的能力。`-a` 显示基础项，`--json` 输出 JSON，`-c` 选工程配置（默认 Release） |
| `kxbuildfix appcaps rm-ext <ipa> <扩展>...` | 从 ipa 里删掉扩展，写到 `<原名>-noext.ipa`（`-o` 指定）。扩展写目录名或 Bundle ID，删完用 `kxsign sign` 重新签 |
| `kxbuildfix appcaps rm-cap <工程> <能力>...` | 从工程的 entitlements 文件里删掉能力，所有配置用到的文件都改。可用简称 `app-groups`、`push`、`associated-domains`、`icloud`、`siri`；`--all` 全删，`-t` 只改某个 target，`-n` 只看不改 |

Flutter 工程目录不写就是当前目录。每个命令的详细说明用 `--help` 看。

下面每个命令写的是解决什么报错、做了什么、怎么用；报错的原因写在博客的两篇文章里：[Flutter 特有的报错](https://iosxqpa.github.io/blog/flutter-apps-without-mac/)、[和技术栈无关的报错](https://iosxqpa.github.io/blog/ios-build-without-mac-errors/)。

### flutter plugins

读 `flutter pub get` 生成的 `.flutter-plugins-dependencies`，所以要先运行过 `kxbuild doctor` 或 `flutter pub get`。插件目录里有 `<插件名>.podspec` 算支持 CocoaPods，有 `<插件名>/Package.swift` 算支持 Swift Package。

有插件不支持 CocoaPods 时退出码是 1。

```
$ kxbuildfix flutter plugins op/flutter-tetris
插件                      版本   CocoaPods  Swift Package
audioplayers_darwin       6.3.0  支持       支持
path_provider_foundation  2.4.2  支持       支持

带 iOS 原生代码的插件 2 个。
这个工程现在：Swift Package 已启用。
结论：可以全部走 CocoaPods（pubspec.yaml 里关掉 Swift Package 后 pod install）。
```

### flutter spm-link

> [!NOTE]
> kxbuild 1.0.2026120416 起，`kxbuild doctor` 自己会做这两处（输出 `Added the Flutter plugins' Swift package to the Xcode project`），用新版 kxbuild 就不需要这个命令。

解决 `module 'xxx' not found`（引号里是插件名），以及接上包之后的 `unable to resolve module dependency: 'Flutter'`。

改两处：

1. Runner 工程引用 `ios/Flutter/ephemeral/Packages/FlutterGeneratedPluginSwiftPackage`（通过 `kxbuild project add-package`）。
2. Runner 的 scheme 里，Build 的前置动作（Pre-actions）加一段 Run Script「Run Prepare Flutter Framework Script」，编译前先准备 Flutter.framework。

用旧版 Flutter 建的工程才需要，新版 Flutter 新建的工程本来就有这两样，运行了也不会重复加。先 `kxbuild doctor <工程>`（它运行的 `flutter pub get` 生成插件包），再运行 `kxbuildfix flutter spm-link <工程>`。

为什么要这样改见博客的[插件没有接进 iOS 工程](https://iosxqpa.github.io/blog/flutter-apps-without-mac/#插件没有接进-ios-工程)。

### flutter spm-enable

> [!NOTE]
> kxbuild 1.0.2026120416 起，`kxbuild doctor` 在 Flutter 3.50.x 上也能改好这一处，用新版 kxbuild 就不需要这个命令。遇到 kxbuild 改过的 SDK，这个命令会提示「kxbuild 已经改过」并跳过。

解决 Flutter 3.50 上运行过 `spm-link` 还是报 `module 'xxx' not found`（生成的插件包里没有插件）。

这个命令改 Flutter SDK 里 `packages/flutter_tools/lib/src/xcode_project.dart` 的一处判断，并删掉工具的缓存，下次运行 `flutter` 时会重新编译一次。为什么要这样改见博客的[Flutter 3.50 的插件包是空的](https://iosxqpa.github.io/blog/flutter-apps-without-mac/#flutter-350-的插件包是空的)。

- 不写目录就用当前 `flutter` 命令所在的 SDK；每个 Flutter 版本只用运行一次。
- 改完后重新 `kxbuild doctor <工程>`，再运行 `kxbuildfix flutter spm-link`。
- 找不到那处代码（如 3.47.x，kxbuild 一直能改好）会报「这个版本可能不需要改」，不改任何东西。
- 还原：在 SDK 目录里 `git checkout packages/flutter_tools/lib/src/xcode_project.dart`。

### flutter sdk-path

换了 Flutter 版本后，编译还在用旧版本：编译用的是工程 `ios/Flutter/Generated.xcconfig` 里记的 `FLUTTER_ROOT`，而重新 `flutter pub get` 不一定会重写它。

这个命令比较「工程里记的」和「当前 `flutter` 所在的 SDK」，不一样就删掉 `Generated.xcconfig` 再运行 `flutter pub get`，三个记着路径的文件会一起重新生成。`-n` 只看不改，不一样时退出码是 1。

为什么见博客的[换了 Flutter 版本，编译还在用旧的](https://iosxqpa.github.io/blog/flutter-apps-without-mac/#换了-flutter-版本编译还在用旧的)。

### flutter sh-to-bash

解决 `cargokit/build_pod.sh: 40: Syntax error: "(" unexpected`。

在工程的每个 iOS 插件里找 podspec 和 `cargokit/build_pod.sh`，把 `sh "$变量/xxx.sh"` 改成 `bash "$变量/xxx.sh"`。插件在 pub 缓存里的，改的是缓存里那一份。改完重新 `pod install`。

用不着这个命令的办法：让这台电脑的 `sh` 指向 bash（`sudo ln -sf bash /usr/bin/sh`，换回来是 `sudo ln -sf dash /usr/bin/sh`），项目不用改。为什么见博客的[Ubuntu 上的 sh 不是 bash](https://iosxqpa.github.io/blog/ios-build-without-mac-errors/#ubuntu-上的-sh-不是-bash)。

### appcaps

查看、移除 iOS App 的扩展（小组件、分享扩展、Watch App 等）和能力（entitlements）。

工程可以给 `.xcodeproj`、`.xcworkspace`，或含 `ios/` 的 Flutter 目录。工程设置通过 `kxbuild project settings dump` 读取。

`rm-cap` 解决签名时的 `Provisioning profile "dev" doesn't include the App Groups capability.`：

```bash
kxbuildfix appcaps rm-cap <工程> --all
```

为什么要去掉见博客的[能力要去掉](https://iosxqpa.github.io/blog/ios-build-without-mac-errors/#能力要去掉)。

ipa 的能力由签名时的描述文件决定，`kxsign sign` 会按描述文件重写，所以 `rm-cap` 只改工程；要去掉 ipa 的某项能力，换一个没有这项能力的描述文件重新签。

#### 删掉之后 App 还能不能用

看作者怎么写，不看能力本身。系统只决定缺了能力时 API 怎么失败（返回 nil、返回错误、抛异常），缺了扩展时那个入口不出现；App 是照常用、少一个功能、用到时崩，还是一打开就崩，取决于作者有没有把它当可选功能处理。

pixez-flutter 是处理得当的例子：App Group 只给桌面小组件和主 App 共享数据，代码里拿不到共享目录就跳过。签名丢掉 App Group 后主 App 一切正常，小组件是黑的；把小组件扩展删掉，App 照常用，只是没有小组件。

LocalSend 是「少一个功能」的例子，三项能力全去掉后的实测见博客的[能力要去掉](https://iosxqpa.github.io/blog/ios-build-without-mac-errors/#能力要去掉)。

反过来，数据库放在 App Group 目录里、启动时就打开，或者用 `!`、`fatalError` 处理拿不到的情况，去掉后就会崩。删之前先 `ls` 看清楚有什么，删之后装上把功能点一遍。

#### 例：不要小组件，签名、安装

```bash
kxbuildfix appcaps ls ios/build/app-release.ipa
kxbuildfix appcaps rm-ext ios/build/app-release.ipa TinkerExtension
kxsign sign ios/build/app-release-noext.ipa
```

## 加一个命令

- 技术栈：新建 `<技术栈>.go`，写一个返回 `*cobra.Command` 的函数，在 `main.go` 里 `root.AddCommand(...)`。
- 独立的工具：新建子包，导出 `Cmd() *cobra.Command`，同样加进 `main.go`。
- 找 kxbuild 用 `internal/kx`。
