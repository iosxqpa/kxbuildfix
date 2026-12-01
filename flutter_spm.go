package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
)

func flutterSpmLinkCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "spm-link [Flutter 工程目录]",
		Short: "把 Flutter 生成的插件 Swift 包接进 iOS 工程",
		Long: `把 Flutter 生成的插件 Swift 包接进 iOS 工程，解决 module 'xxx' not found。

做两处改动（Mac 上 flutter build ios 会自动做）：
  1. Runner 工程引用 ios/Flutter/ephemeral/Packages/` + pluginPackage + `
  2. Runner 的 scheme 在编译前先准备 Flutter.framework（插件的 Swift 包要 import Flutter）

先运行 kxbuild doctor 生成这个包，再运行本命令。`,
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
		out, err := exec.Command(kxbuild(), "project", "add-package", "-P", proj, "-t", "Runner", "--path", pkg).CombinedOutput()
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

// The build pre-action `flutter build ios` adds to the scheme; %s is the
// blueprint identifier of the Runner target.
const prepareAction = `      <PreActions>
         <ExecutionAction
            ActionType = "Xcode.IDEStandardExecutionActionsCore.ExecutionActionType.ShellScriptAction">
            <ActionContent
               title = "Run Prepare Flutter Framework Script"
               scriptText = "/bin/sh &quot;$FLUTTER_ROOT/packages/flutter_tools/bin/xcode_backend.sh&quot; prepare&#10;">
               <EnvironmentBuildable>
                  <BuildableReference
                     BuildableIdentifier = "primary"
                     BlueprintIdentifier = "%s"
                     BuildableName = "Runner.app"
                     BlueprintName = "Runner"
                     ReferencedContainer = "container:Runner.xcodeproj">
                  </BuildableReference>
               </EnvironmentBuildable>
            </ActionContent>
         </ExecutionAction>
      </PreActions>
`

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
	text = text[:lineStart] + fmt.Sprintf(prepareAction, id[1]) + text[lineStart:]
	return true, os.WriteFile(scheme, []byte(text), 0o644)
}

func flutterSpmEnableCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "spm-enable [Flutter SDK 目录]",
		Short: "改 Flutter SDK，让它在 Windows、Linux 上也把插件放进 Swift 包",
		Long: `改 Flutter SDK，让它在 Windows、Linux 上也把插件放进 Swift 包。

Flutter 3.50.0 发现没装 Xcode 就不启用 Swift Package，生成的 ` + pluginPackage + ` 里没有插件，
接上包后还是报 module 'xxx' not found。本命令改 Flutter 工具里的那一处判断，并让工具下次运行时重新编译。

不写目录就用当前 flutter 命令所在的 SDK。每个 Flutter 版本只用运行一次。
改完后重新 kxbuild doctor，再运行 buildfix flutter spm-link。
还原：在 SDK 目录里 git checkout ` + xcodeProjectDart,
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
