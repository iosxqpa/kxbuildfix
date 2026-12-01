package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/spf13/cobra"
)

// Name of the Swift package Flutter generates to hold the plugins.
const pluginPackage = "FlutterGeneratedPluginSwiftPackage"

func flutterCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "flutter",
		Short: "Flutter 工程",
		Long: `Flutter 工程的检查和修复。

Flutter 插件的 iOS 代码有两种装法：Swift Package（新，默认）和 CocoaPods（老）。
Mac 上 flutter build ios 会自动把工程改好，Windows、Linux 上没有这一步，这里的命令补上。`,
	}
	cmd.AddCommand(flutterPluginsCmd(), flutterSpmLinkCmd(), flutterSpmEnableCmd())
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

// kxbuild locates the kxbuild executable: $KXBUILD, PATH, then the default
// install location.
func kxbuild() string {
	if p := os.Getenv("KXBUILD"); p != "" {
		return p
	}
	if p, err := exec.LookPath("kxbuild"); err == nil {
		return p
	}
	return "/opt/u/kxbuild/bin/kxbuild"
}
