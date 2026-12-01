# buildfix

检查、修复开源项目，让它能在 Windows、Linux 上用 kxbuild 编译 iOS。一个技术栈一个命令，下面的子命令是这个技术栈的检查和修复。修复都可以重复运行，不会重复改。

## 编译

需要 Go 1.27.4。

```bash
go build -o buildfix .
```

## 命令

| 命令 | 做什么 |
|---|---|
| `buildfix flutter plugins [工程目录]` | 列出 iOS 插件各支持哪种装法（CocoaPods、Swift Package），判断能不能全部走 CocoaPods |
| `buildfix flutter spm-link [工程目录]` | 把 Flutter 生成的插件 Swift 包接进 iOS 工程 |
| `buildfix flutter spm-enable [Flutter SDK 目录]` | 改 Flutter SDK，让它在 Windows、Linux 上也把插件放进 Swift 包 |

工程目录不写就是当前目录。每个命令的详细说明用 `--help` 看。

### flutter plugins

读 `flutter pub get` 生成的 `.flutter-plugins-dependencies`，所以要先运行过 `kxbuild doctor` 或 `flutter pub get`。插件目录里有 `<插件名>.podspec` 算支持 CocoaPods，有 `<插件名>/Package.swift` 算支持 Swift Package。

有插件不支持 CocoaPods 时退出码是 1。

```
$ buildfix flutter plugins op/flutter-tetris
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

kxbuild 的位置取 `$KXBUILD`、PATH，再取 `/opt/u/kxbuild/bin/kxbuild`。

### flutter spm-enable

Flutter 3.50.0 发现没装 Xcode 就不启用 Swift Package，生成的插件包里没有插件。这个命令改 `packages/flutter_tools/lib/src/xcode_project.dart` 里的那一处判断，并删掉工具的缓存，下次运行 `flutter` 时会重新编译一次。

- 不写目录就用当前 `flutter` 命令所在的 SDK；每个 Flutter 版本只用运行一次。
- 改完后重新 `kxbuild doctor <工程>`，再运行 `buildfix flutter spm-link`。
- 找不到那处代码（如 3.47.x）会报「这个版本可能不需要改」，不改任何东西。
- 还原：在 SDK 目录里 `git checkout packages/flutter_tools/lib/src/xcode_project.dart`。

## 加一个技术栈

新建 `<技术栈>.go`，写一个返回 `*cobra.Command` 的函数，在 `main.go` 里 `root.AddCommand(...)`。
