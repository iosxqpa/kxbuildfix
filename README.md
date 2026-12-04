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
| `kxbuildfix flutter spm-link [工程目录]` | 把 Flutter 生成的插件 Swift 包接进 iOS 工程 |
| `kxbuildfix flutter spm-enable [Flutter SDK 目录]` | 改 Flutter SDK，让它在 Windows、Linux 上也把插件放进 Swift 包 |
| `kxbuildfix flutter sdk-path [工程目录]` | 让工程里记的 Flutter SDK 路径跟上当前的 flutter |
| `kxbuildfix flutter sh-to-bash [工程目录]` | 把插件里用 sh 运行 bash 脚本的地方改成用 bash（带 Rust 的插件常见） |
| `kxbuildfix appcaps ls <ipa\|app\|工程>` | 列出 App 和扩展：Bundle ID、扩展类型、签名里的能力、描述文件允许的能力；工程则列出每个 target 的 entitlements 文件和里面的能力。`-a` 显示基础项，`--json` 输出 JSON，`-c` 选工程配置（默认 Release） |
| `kxbuildfix appcaps rm-ext <ipa> <扩展>...` | 从 ipa 里删掉扩展，写到 `<原名>-noext.ipa`（`-o` 指定）。扩展写目录名或 Bundle ID，删完用 `kxsign sign` 重新签 |
| `kxbuildfix appcaps rm-cap <工程> <能力>...` | 从工程的 entitlements 文件里删掉能力，所有配置用到的文件都改。可用简称 `app-groups`、`push`、`associated-domains`、`icloud`、`siri`；`--all` 全删，`-t` 只改某个 target，`-n` 只看不改 |

Flutter 工程目录不写就是当前目录。每个命令的详细说明用 `--help` 看。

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

解决 `module 'xxx' not found`。先 `kxbuild doctor <工程>` 生成插件包，再运行。改两处，Mac 上 `flutter build ios` 会自动做：

1. Runner 工程引用 `ios/Flutter/ephemeral/Packages/FlutterGeneratedPluginSwiftPackage`（通过 `kxbuild project add-package`）。
2. Runner 的 scheme 在编译前先准备 Flutter.framework。

### flutter spm-enable

Flutter 3.50.0 发现没装 Xcode 就不启用 Swift Package，生成的插件包里没有插件。这个命令改 `packages/flutter_tools/lib/src/xcode_project.dart` 里的那一处判断，并删掉工具的缓存，下次运行 `flutter` 时会重新编译一次。

- 不写目录就用当前 `flutter` 命令所在的 SDK；每个 Flutter 版本只用运行一次。
- 改完后重新 `kxbuild doctor <工程>`，再运行 `kxbuildfix flutter spm-link`。
- 找不到那处代码（如 3.47.x）会报「这个版本可能不需要改」，不改任何东西。
- 还原：在 SDK 目录里 `git checkout packages/flutter_tools/lib/src/xcode_project.dart`。

### flutter sdk-path

工程的 `ios/Flutter/Generated.xcconfig` 等三个生成文件里记着 `FLUTTER_ROOT`，编译时实际用的是它指的那个 SDK。换了 Flutter 版本后重新 `flutter pub get`（`kxbuild doctor` 也是它）不一定会改：Flutter 只比时间，这些文件比当前 Flutter 工具的编译时间新就不重写，不看里面的路径对不对。

这个命令比较「工程里记的」和「当前 `flutter` 所在的 SDK」，不一样就删掉 `Generated.xcconfig` 再运行 `flutter pub get`，三个文件会一起重新生成。`-n` 只看不改，不一样时退出码是 1。

### flutter sh-to-bash

解决 `cargokit/build_pod.sh: 40: Syntax error: "(" unexpected`。带 Rust 的插件多半用 cargokit 编译，它的脚本是写给 bash 的，调用时写的是 `sh "xxx.sh"`。Mac 上 `/bin/sh` 运行的就是 bash，所以这不是项目写错了；Ubuntu 上 `/usr/bin/sh` 指向 dash，不认 bash 的写法。

更简单的办法是让这台电脑的 `sh` 也指向 bash，项目不用改，这个命令也就用不着了：

```bash
sudo ln -sf bash /usr/bin/sh     # 换回来：sudo ln -sf dash /usr/bin/sh
```

不想动系统时用这个命令：在工程的每个 iOS 插件里找 podspec 和 `cargokit/build_pod.sh`，把 `sh "$变量/xxx.sh"` 改成 `bash "$变量/xxx.sh"`。插件在 pub 缓存里的，改的是缓存里那一份。改完重新 `pod install`。

### appcaps

查看、移除 iOS App 的扩展（小组件、分享扩展、Watch App 等）和能力（entitlements）。

工程可以给 `.xcodeproj`、`.xcworkspace`，或含 `ios/` 的 Flutter 目录。工程设置通过 `kxbuild project settings dump` 读取。

ipa 的能力由签名时的描述文件决定，`kxsign sign` 会按描述文件重写，所以 `rm-cap` 只改工程；要去掉 ipa 的某项能力，换一个没有这项能力的描述文件重新签。

#### 删掉之后 App 还能不能用

看作者怎么写，不看能力本身。系统只决定缺了能力时 API 怎么失败（返回 nil、返回错误、抛异常），缺了扩展时那个入口不出现；App 是照常用、少一个功能、用到时崩，还是一打开就崩，取决于作者有没有把它当可选功能处理。

pixez-flutter 是处理得当的例子：App Group 只给桌面小组件和主 App 共享数据，代码里拿不到共享目录就跳过。签名丢掉 App Group 后主 App 一切正常，小组件是黑的；把小组件扩展删掉，App 照常用，只是没有小组件。

LocalSend 是「少一个功能」的例子：它声明了 App Group、推送、组播三项，全部去掉后（`kxbuildfix appcaps rm-cap <工程> --all`）实测：

| 去掉的能力 | 它管什么 | 实测 |
|---|---|---|
| 组播 | 自动发现附近设备 | 照样能发现设备、能发送：作者另写了一条不靠组播的路（按 IP 逐个探测） |
| 推送 | 声明了，代码里没找到在用 | 没影响 |
| App Group | 分享扩展把文件交给主 App | 在相册里选图「分享到 LocalSend」不能用了；在 App 里直接选文件发送正常 |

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
