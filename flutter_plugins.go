package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

// plugin is one iOS plugin of a Flutter project and the ways it can be
// installed into the iOS project.
type plugin struct {
	Name    string
	Version string
	Native  bool // has iOS native code; false means Dart only
	Pods    bool // ships a .podspec
	Spm     bool // ships a Package.swift
}

var errNoPlugins = errors.New("工程没有插件")

func flutterPluginsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "plugins [Flutter 工程目录]",
		Short: "列出 iOS 插件各支持哪种装法，判断能不能全部走 CocoaPods",
		Long: `列出 iOS 插件各支持哪种装法（CocoaPods、Swift Package），判断能不能全部走 CocoaPods。

读的是 flutter pub get 生成的 .flutter-plugins-dependencies，所以要先运行过 kxbuild doctor 或 flutter pub get。
有插件不支持 CocoaPods 时退出码是 1。`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := projectArg(args)
			if err != nil {
				return err
			}
			plugins, spmEnabled, err := readPlugins(root)
			if errors.Is(err, errNoPlugins) {
				fmt.Println("这个工程没有任何插件，不用装，也不用接插件包。")
				return nil
			}
			if err != nil {
				return err
			}
			if !printPlugins(plugins, spmEnabled) {
				os.Exit(1)
			}
			return nil
		},
	}
}

// readPlugins reads the iOS plugins of the project and whether Flutter has
// Swift Package enabled for it.
func readPlugins(root string) ([]plugin, bool, error) {
	file := filepath.Join(root, ".flutter-plugins-dependencies")
	data, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		// Flutter does not write the file for a project without any plugin.
		if dependenciesResolved(root) {
			return nil, false, errNoPlugins
		}
		return nil, false, fmt.Errorf("没有 %s，先运行 kxbuild doctor %s", file, root)
	}
	if err != nil {
		return nil, false, err
	}
	var deps struct {
		Plugins struct {
			Ios []struct {
				Name        string `json:"name"`
				Path        string `json:"path"`
				NativeBuild bool   `json:"native_build"`
			} `json:"ios"`
		} `json:"plugins"`
		SpmEnabled struct {
			Ios bool `json:"ios"`
		} `json:"swift_package_manager_enabled"`
	}
	if err := json.Unmarshal(data, &deps); err != nil {
		return nil, false, fmt.Errorf("%s: %w", file, err)
	}
	var plugins []plugin
	for _, p := range deps.Plugins.Ios {
		pl := plugin{Name: p.Name, Version: pluginVersion(p.Name, p.Path), Native: p.NativeBuild}
		// The iOS code is in ios/, or in darwin/ when shared with macOS.
		for _, dir := range []string{"ios", "darwin"} {
			pl.Pods = pl.Pods || exists(filepath.Join(p.Path, dir, p.Name+".podspec"))
			pl.Spm = pl.Spm || exists(filepath.Join(p.Path, dir, p.Name, "Package.swift"))
		}
		plugins = append(plugins, pl)
	}
	return plugins, deps.SpmEnabled.Ios, nil
}

// dependenciesResolved reports whether `flutter pub get` has run for the
// project. In a pub workspace the package config is in the workspace root, a
// parent directory.
func dependenciesResolved(root string) bool {
	dir, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	for {
		if exists(filepath.Join(dir, ".dart_tool", "package_config.json")) {
			return true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}

// pluginVersion takes the version from a pub cache directory name
// ("name-1.2.3"); plugins from a path or git have none.
func pluginVersion(name, path string) string {
	base := filepath.Base(filepath.Clean(path))
	if v, ok := strings.CutPrefix(base, name+"-"); ok {
		return v
	}
	return "-"
}

// printPlugins prints the table and the conclusion, and reports whether every
// plugin with native code supports CocoaPods.
func printPlugins(plugins []plugin, spmEnabled bool) bool {
	rows := [][]string{{"插件", "版本", "CocoaPods", "Swift Package"}}
	var spmOnly, podsOnly []string
	dartOnly := 0
	for _, p := range plugins {
		if !p.Native {
			dartOnly++
			continue
		}
		rows = append(rows, []string{p.Name, p.Version, mark(p.Pods), mark(p.Spm)})
		if !p.Pods {
			spmOnly = append(spmOnly, p.Name)
		}
		if !p.Spm {
			podsOnly = append(podsOnly, p.Name)
		}
	}
	printTable(rows)

	fmt.Printf("\n带 iOS 原生代码的插件 %d 个", len(rows)-1)
	if dartOnly > 0 {
		fmt.Printf("，另有 %d 个只有 Dart 代码、不用装", dartOnly)
	}
	fmt.Println("。")
	if spmEnabled {
		fmt.Println("这个工程现在：Swift Package 已启用。")
	} else {
		fmt.Println("这个工程现在：Swift Package 没启用。不是自己在 pubspec.yaml 里关的话，是这个版本的 Flutter 没被 kxbuild 改好：先更新 kxbuild（1.0.2026120416 起能改好 3.50.x），再 kxbuild doctor。")
	}
	if len(podsOnly) > 0 {
		fmt.Printf("只支持 CocoaPods（启用 Swift Package 后仍要 pod install）：%s\n", strings.Join(podsOnly, "、"))
	}
	if len(spmOnly) > 0 {
		fmt.Printf("只支持 Swift Package：%s\n", strings.Join(spmOnly, "、"))
		fmt.Println("结论：不能全部走 CocoaPods，要用 Swift Package（kxbuild doctor 会把插件包接进工程）。")
		return false
	}
	fmt.Println("结论：可以全部走 CocoaPods（pubspec.yaml 里关掉 Swift Package 后 pod install）。")
	return true
}

func mark(ok bool) string {
	if ok {
		return "支持"
	}
	return "不支持"
}

// printTable prints rows in aligned columns; CJK characters are two cells wide.
func printTable(rows [][]string) {
	widths := make([]int, len(rows[0]))
	for _, row := range rows {
		for i, cell := range row {
			widths[i] = max(widths[i], cellWidth(cell))
		}
	}
	for _, row := range rows {
		var line strings.Builder
		for i, cell := range row {
			line.WriteString(cell)
			if i < len(row)-1 {
				line.WriteString(strings.Repeat(" ", widths[i]-cellWidth(cell)+2))
			}
		}
		fmt.Println(line.String())
	}
}

func cellWidth(s string) int {
	w := 0
	for _, r := range s {
		if r >= 0x2E80 {
			w += 2
		} else {
			w++
		}
	}
	return w
}
