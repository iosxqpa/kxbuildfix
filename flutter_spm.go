package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"kxbuildfix/internal/kx"

	"github.com/spf13/cobra"
)

// 已废弃：kxbuild 1.0.2026120416 起，kxbuild doctor 自己会把插件包接进工程（spm-link 做的事），
// 在 Flutter 3.50.x 上也能改好 xcode_project.dart（spm-enable 做的事）。
// 这两个命令不再注册到 flutter 下，代码留着备查。

func flutterSpmLinkCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "spm-link [Flutter 工程目录]",
		Short: "把 Flutter 生成的插件 Swift 包接进 iOS 工程",
		Long: `把 Flutter 生成的插件 Swift 包接进 iOS 工程，解决 module 'xxx' not found。

做两处改动：
  1. Runner 工程引用 ios/Flutter/ephemeral/Packages/` + pluginPackage + `
  2. Runner 的 scheme 里 Build 的前置动作（Pre-actions）加一段 Run Script，编译前先准备 Flutter.framework

用旧版 Flutter 建的工程才需要。kxbuild 1.0.2026120416 起 doctor 自己会做这两处，用新版 kxbuild 就不需要这个命令；已经有的不会重复加。
用较早的 kxbuild 时：先运行 kxbuild doctor（它运行的 flutter pub get 生成这个包），再运行本命令。

见 https://iosxqpa.github.io/blog/flutter-apps-without-mac/#插件没有接进-ios-工程`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := projectArg(args)
			if err != nil {
				return err
			}
			return spmLink(root)
		},
	}
}

func spmLink(root string) error {
	proj := filepath.Join(root, "ios", "Runner.xcodeproj")
	pkg := filepath.Join(root, "ios", "Flutter", "ephemeral", "Packages", pluginPackage)
	if !exists(pkg) {
		return fmt.Errorf("没有 %s，先运行 kxbuild doctor %s", pkg, root)
	}

	pbxproj, err := os.ReadFile(filepath.Join(proj, "project.pbxproj"))
	if err != nil {
		return err
	}
	if strings.Contains(string(pbxproj), pluginPackage) {
		fmt.Println("工程已经引用了插件包")
	} else {
		out, err := exec.Command(kx.Build(), "project", "add-package", "-P", proj, "-t", "Runner", "--path", pkg).CombinedOutput()
		if err != nil {
			return fmt.Errorf("kxbuild project add-package 失败：%w\n%s", err, out)
		}
		fmt.Println("已把插件包加进 Runner")
	}

	scheme := filepath.Join(proj, "xcshareddata", "xcschemes", "Runner.xcscheme")
	changed, err := addPrepareAction(scheme)
	if err != nil {
		return err
	}
	if changed {
		fmt.Println("已在 scheme 里加上准备 Flutter 框架的动作")
	} else {
		fmt.Println("scheme 已经有准备 Flutter 框架的动作")
	}
	return nil
}

var runnerBlueprint = regexp.MustCompile(`BlueprintIdentifier = "([0-9A-F]+)"\s+BuildableName = "Runner\.app"`)

// The build pre-action `flutter build ios` adds to the scheme;
// RUNNER_BLUEPRINT_ID stands for the blueprint identifier of the Runner target.
//
//go:embed flutter_prepare_action.xml
var prepareAction string

// addPrepareAction adds the pre-action to the scheme's build action unless it
// is already there, and reports whether the file changed.
func addPrepareAction(scheme string) (bool, error) {
	data, err := os.ReadFile(scheme)
	if err != nil {
		return false, err
	}
	text := string(data)
	if strings.Contains(text, `xcode_backend.sh&quot; prepare`) {
		return false, nil
	}
	id := runnerBlueprint.FindStringSubmatch(text)
	if id == nil {
		return false, fmt.Errorf("在 %s 里找不到 Runner.app", scheme)
	}
	entries := strings.Index(text, "<BuildActionEntries>")
	if entries < 0 {
		return false, fmt.Errorf("在 %s 里找不到 <BuildActionEntries>", scheme)
	}
	lineStart := strings.LastIndex(text[:entries], "\n") + 1
	text = text[:lineStart] + strings.Replace(prepareAction, "RUNNER_BLUEPRINT_ID", id[1], 1) + text[lineStart:]
	return true, os.WriteFile(scheme, []byte(text), 0o644)
}

func flutterSpmEnableCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "spm-enable [Flutter SDK 目录]",
		Short: "改 Flutter SDK，让它在 Windows、Linux 上也把插件放进 Swift 包",
		Long: `改 Flutter SDK，让它在 Windows、Linux 上也把插件放进 Swift 包，解决 Flutter 3.50 上 spm-link 之后还报 module 'xxx' not found。

改 Flutter 工具里的一处判断，并让工具下次运行时重新编译。
kxbuild 1.0.2026120416 起 doctor 自己会改这一处，用新版 kxbuild 就不需要这个命令；遇到 kxbuild 改过的会直接跳过。
不写目录就用当前 flutter 命令所在的 SDK。每个 Flutter 版本只用运行一次。
改完后重新 kxbuild doctor，再运行 kxbuildfix flutter spm-link。
还原：在 SDK 目录里 git checkout ` + xcodeProjectDart + `

见 https://iosxqpa.github.io/blog/flutter-apps-without-mac/#flutter-350-的插件包是空的`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			sdk := ""
			if len(args) > 0 {
				sdk = args[0]
			} else {
				var err error
				if sdk, err = flutterRoot(); err != nil {
					return err
				}
			}
			return spmEnable(sdk)
		},
	}
}

const (
	xcodeProjectDart = "packages/flutter_tools/lib/src/xcode_project.dart"
	spmEnabledReturn = "return globals.platform.isWindows || globals.platform.isLinux;"
	kxbuildMarker    = "Swift packages without Xcode"
)

var spmDisabledReturn = regexp.MustCompile(`(if \(xcode == null \|\| !xcode\.isInstalled\) \{\s*)return false;`)

func spmEnable(sdk string) error {
	file := filepath.Join(sdk, filepath.FromSlash(xcodeProjectDart))
	data, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return errors.New("不是 Flutter SDK 目录：" + sdk)
	}
	if err != nil {
		return err
	}
	text := string(data)
	if strings.Contains(text, spmEnabledReturn) {
		fmt.Println("已经改过：" + sdk)
		return nil
	}
	// kxbuild 1.0.2026120416 起，doctor 自己会改这一处（把判断改成 if (false /* Swift packages without Xcode */)）
	if strings.Contains(text, kxbuildMarker) {
		fmt.Println("kxbuild 已经改过，不用再改：" + sdk)
		return nil
	}
	loc := spmDisabledReturn.FindStringSubmatchIndex(text)
	if loc == nil {
		return errors.New("没找到要改的那一处，这个版本可能不需要改：" + sdk)
	}
	text = text[:loc[3]] + spmEnabledReturn + text[loc[1]:]
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		return err
	}
	// Without these the tool keeps running its old compiled snapshot.
	for _, name := range []string{"flutter_tools.stamp", "flutter_tools.snapshot"} {
		if err := os.Remove(filepath.Join(sdk, "bin", "cache", name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	fmt.Println("已修改：" + file)
	fmt.Println("下次运行 flutter 时工具会重新编译一次")
	return nil
}

// flutterRoot asks the flutter command on PATH where its SDK is. The command
// may be a version manager's shim, so its own path does not tell.
func flutterRoot() (string, error) {
	out, err := exec.Command("flutter", "--version", "--machine").Output()
	if err != nil {
		return "", fmt.Errorf("运行 flutter 失败，请把 Flutter SDK 目录写在命令后面：%w", err)
	}
	var version struct {
		FlutterRoot string `json:"flutterRoot"`
	}
	if err := json.Unmarshal(out, &version); err != nil || version.FlutterRoot == "" {
		return "", errors.New("没能从 flutter --version --machine 读到 SDK 目录，请把它写在命令后面")
	}
	return version.FlutterRoot, nil
}
