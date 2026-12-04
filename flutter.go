package main

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

// Name of the Swift package Flutter generates to hold the plugins.
const pluginPackage = "FlutterGeneratedPluginSwiftPackage"

func flutterCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "flutter",
		Short: "Flutter 工程",
		Long: `Flutter 工程的检查和修复，让它能在 Windows、Linux 上用 kxbuild 编译 iOS。

报错和原因见 https://iosxqpa.github.io/blog/flutter-apps-without-mac/`,
	}
	// spm-link、spm-enable 已废弃：kxbuild 1.0.2026120416 起 doctor 自己会做，代码留在 flutter_spm.go，不再注册
	cmd.AddCommand(flutterPluginsCmd(), flutterSdkPathCmd(), flutterShToBashCmd())
	return cmd
}

// projectArg returns the Flutter project root from the optional argument.
func projectArg(args []string) (string, error) {
	root := "."
	if len(args) > 0 {
		root = args[0]
	}
	if !exists(filepath.Join(root, "pubspec.yaml")) {
		return "", errors.New("不是 Flutter 工程目录（没有 pubspec.yaml）：" + root)
	}
	return root, nil
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
