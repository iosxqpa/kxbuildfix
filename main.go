// kxbuildfix checks and fixes open-source projects so that they build for iOS
// with kxbuild on Windows and Linux. Each tech stack is one command; its
// checks and fixes are subcommands.
package main

import (
	"os"

	"github.com/spf13/cobra"

	"kxbuildfix/appcaps"
)

func main() {
	root := &cobra.Command{
		Use:   "kxbuildfix",
		Short: "检查、修复开源项目，让它能在 Windows、Linux 上用 kxbuild 编译 iOS",
		Long: `检查、修复开源项目，让它能在 Windows、Linux 上用 kxbuild 编译 iOS。

一个技术栈一个命令（flutter），下面的子命令是这个技术栈的检查和修复，都可以重复运行，不会重复改。
和技术栈无关的工具各是一个命令（appcaps）。`,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(flutterCmd(), appcaps.Cmd())
	if err := root.Execute(); err != nil {
		os.Stderr.WriteString(err.Error() + "\n")
		os.Exit(1)
	}
}
