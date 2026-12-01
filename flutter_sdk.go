package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"

	"github.com/spf13/cobra"
)

func flutterSdkPathCmd() *cobra.Command {
	var checkOnly bool
	cmd := &cobra.Command{
		Use:   "sdk-path [Flutter 工程目录]",
		Short: "让工程里记的 Flutter SDK 路径跟上当前的 flutter",
		Long: `让工程里记的 Flutter SDK 路径（FLUTTER_ROOT）跟上当前的 flutter。

工程的 ios/Flutter/Generated.xcconfig 等三个生成文件里记着 FLUTTER_ROOT，编译时实际用的是它指的那个 SDK。
换了 Flutter 版本后重新 flutter pub get（kxbuild doctor 也是它）不一定会改：Flutter 只比时间，
这些文件比当前 Flutter 工具的编译时间新就不重写，不看里面的路径对不对。

本命令比较两者，不一样就删掉 Generated.xcconfig 再运行 flutter pub get，三个文件会一起重新生成。`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := projectArg(args)
			if err != nil {
				return err
			}
			return syncSdkPath(root, checkOnly)
		},
	}
	cmd.Flags().BoolVarP(&checkOnly, "check", "n", false, "只看不改；不一样时退出码是 1")
	return cmd
}

var flutterRootLine = regexp.MustCompile(`(?m)^FLUTTER_ROOT=(.+)$`)

// recordedSdk returns the FLUTTER_ROOT written in the project's
// Generated.xcconfig, or "" when the file does not exist yet.
func recordedSdk(xcconfig string) (string, error) {
	data, err := os.ReadFile(xcconfig)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if m := flutterRootLine.FindSubmatch(data); m != nil {
		return string(m[1]), nil
	}
	return "", nil
}

func syncSdkPath(root string, checkOnly bool) error {
	xcconfig := filepath.Join(root, "ios", "Flutter", "Generated.xcconfig")
	recorded, err := recordedSdk(xcconfig)
	if err != nil {
		return err
	}
	current, err := flutterRoot()
	if err != nil {
		return err
	}
	fmt.Println("工程里记的：" + orNone(recorded))
	fmt.Println("当前 flutter：" + current)
	if recorded == current {
		fmt.Println("一致，不用改")
		return nil
	}
	if checkOnly {
		os.Exit(1)
	}
	if err := os.Remove(xcconfig); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	pubGet := exec.Command("flutter", "pub", "get")
	pubGet.Dir = root
	if out, err := pubGet.CombinedOutput(); err != nil {
		return fmt.Errorf("flutter pub get 失败：%w\n%s", err, out)
	}
	if recorded, err = recordedSdk(xcconfig); err != nil {
		return err
	}
	if recorded != current {
		return errors.New("重新生成后还是不一样，工程里记的：" + orNone(recorded))
	}
	fmt.Println("已重新生成，现在一致")
	return nil
}

func orNone(s string) string {
	if s == "" {
		return "（还没有，先运行 kxbuild doctor）"
	}
	return s
}
