package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/spf13/cobra"
)

func flutterShToBashCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "sh-to-bash [Flutter 工程目录]",
		Short: "把插件里用 sh 运行 bash 脚本的地方改成用 bash",
		Long: `把插件里用 sh 运行 bash 脚本的地方改成用 bash，解决 build_pod.sh: Syntax error: "(" unexpected。

带 Rust 的插件多半用 cargokit 编译，它的脚本是写给 bash 的，调用时写的是 sh "xxx.sh"。
Mac 上 /bin/sh 运行的就是 bash，不是项目写错了；Ubuntu 上 /usr/bin/sh 指向 dash，不认 bash 的写法。
更简单的办法是让 sh 指向 bash（sudo ln -sf bash /usr/bin/sh），就不用这个命令了。

本命令在工程的每个 iOS 插件里找 podspec 和 cargokit/build_pod.sh，把 sh "$变量/xxx.sh" 改成 bash "$变量/xxx.sh"。
插件在 pub 缓存里的也会改，改的是缓存里那一份。改完重新 pod install。`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := projectArg(args)
			if err != nil {
				return err
			}
			return shToBash(root)
		},
	}
}

// Matches `sh "$VAR/.../x.sh"` where sh is a whole word.
var shRunsScript = regexp.MustCompile(`(^|[^A-Za-z0-9_])sh ("\$[A-Za-z_{][^"\n]*\.sh")`)

func shToBash(root string) error {
	paths, err := pluginPaths(root)
	if err != nil {
		return err
	}
	changed := 0
	for _, dir := range paths {
		files, _ := filepath.Glob(filepath.Join(dir, "ios", "*.podspec"))
		more, _ := filepath.Glob(filepath.Join(dir, "darwin", "*.podspec"))
		files = append(files, more...)
		files = append(files, filepath.Join(dir, "cargokit", "build_pod.sh"))
		for _, file := range files {
			data, err := os.ReadFile(file)
			if err != nil {
				continue
			}
			fixed := shRunsScript.ReplaceAll(data, []byte("${1}bash ${2}"))
			if string(fixed) == string(data) {
				continue
			}
			if err := os.WriteFile(file, fixed, 0o755); err != nil {
				return err
			}
			fmt.Println("已修改：" + file)
			changed++
		}
	}
	if changed == 0 {
		fmt.Println("没有要改的地方")
	} else {
		fmt.Println("改完重新 pod install")
	}
	return nil
}

// pluginPaths returns the directories of the project's iOS plugins.
func pluginPaths(root string) ([]string, error) {
	file := filepath.Join(root, ".flutter-plugins-dependencies")
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("读不了 %s，先运行 kxbuild doctor %s", file, root)
	}
	var deps struct {
		Plugins struct {
			Ios []struct {
				Path string `json:"path"`
			} `json:"ios"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal(data, &deps); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	var paths []string
	for _, p := range deps.Plugins.Ios {
		paths = append(paths, p.Path)
	}
	return paths, nil
}
