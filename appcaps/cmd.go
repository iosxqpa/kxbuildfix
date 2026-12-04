// Package appcaps lists the app extensions and capabilities (entitlements) of an iOS
// app — an .ipa, an .app or an Xcode project — and removes them.
package appcaps

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

// Entitlements every signed app has; they are not capabilities.
var baseKeys = map[string]bool{
	"application-identifier":              true,
	"com.apple.developer.team-identifier": true,
	"get-task-allow":                      true,
	"keychain-access-groups":              true,
}

// Short names accepted by rm-cap.
var keyAliases = map[string]string{
	"app-groups":         "com.apple.security.application-groups",
	"push":               "aps-environment",
	"associated-domains": "com.apple.developer.associated-domains",
	"icloud":             "com.apple.developer.icloud-container-identifiers",
	"siri":               "com.apple.developer.siri",
}

// Cmd returns the appcaps command with its subcommands.
func Cmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "appcaps",
		Short: "查看、移除 iOS App 的扩展和能力（entitlements）",
		Long: `查看、移除 iOS App 的扩展和能力（entitlements）。

路径可以是 .ipa、.app，或 Xcode 工程（.xcodeproj、.xcworkspace、含 ios/ 的 Flutter 目录）。
工程的设置通过 kxbuild 读取，kxbuild 的位置先取 $KXBUILD，没设就在 PATH 里找。`,
	}
	cmd.AddCommand(lsCmd(), rmExtCmd(), rmCapCmd())
	return cmd
}

func lsCmd() *cobra.Command {
	var config string
	var asJSON, all bool
	cmd := &cobra.Command{
		Use:   "ls <ipa|app|工程>",
		Short: "列出 App 和它的扩展，以及各自的能力",
		Long: `列出 App 和它的扩展，以及各自的能力。

.ipa / .app：读每个 bundle 签名里的 entitlements 和 embedded.mobileprovision 允许的能力；
没签名的包（CODE_SIGNING_ALLOWED=NO 编出来的）只能看到扩展，没有能力。
工程：读每个 target 的 CODE_SIGN_ENTITLEMENTS 指向的文件。

默认不显示每个签名都有的 application-identifier、team-identifier、get-task-allow、
keychain-access-groups，加 --all 显示。`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if isProjectPath(args[0]) {
				proj, err := findXcodeproj(args[0])
				if err != nil {
					return err
				}
				targets, err := listTargets(proj, config)
				if err != nil {
					return err
				}
				if asJSON {
					return printJSON(targets)
				}
				fmt.Printf("%s（%s）\n\n", proj, orDefault(config, "Release"))
				for _, t := range targets {
					fmt.Printf("%s  %s  %s\n", padKind(t.Kind()), t.Name, t.BundleID)
					fmt.Printf("      %s\n", t.ProductType)
					if t.EntitlementsFile == "" {
						fmt.Println("      能力：（没有 entitlements 文件）")
					} else {
						fmt.Printf("      entitlements 文件：%s\n", t.EntitlementsFile)
						printEntitlements("      能力：", t.Entitlements, all)
					}
					if t.Error != "" {
						fmt.Printf("      出错：%s\n", t.Error)
					}
					fmt.Println()
				}
				return nil
			}
			fsys, closeFn, err := openBundleFS(args[0])
			if err != nil {
				return err
			}
			defer closeFn()
			bundles, err := listBundles(fsys)
			if err != nil {
				return err
			}
			if asJSON {
				return printJSON(bundles)
			}
			for _, b := range bundles {
				line := fmt.Sprintf("%s  %s  %s", padKind(b.Kind()), b.Dir, b.BundleID)
				if b.ExtensionPoint != "" {
					line += "  [" + b.ExtensionPoint + "]"
				}
				fmt.Println(line)
				if !b.Signed {
					fmt.Println("      签名：没有签名")
				} else {
					printEntitlements("      签名里的能力：", b.Entitlements, all)
				}
				if b.Profile != nil {
					fmt.Printf("      描述文件：%s（%s）\n", b.Profile.Name, b.Profile.AppID)
					printEntitlements("      描述文件允许的能力：", b.Profile.Entitlements, all)
				}
				if b.Error != "" {
					fmt.Printf("      出错：%s\n", b.Error)
				}
				fmt.Println()
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&config, "config", "c", "", "工程用哪个配置的设置（默认 Release）")
	cmd.Flags().BoolVar(&asJSON, "json", false, "输出 JSON")
	cmd.Flags().BoolVarP(&all, "all", "a", false, "也显示每个签名都有的基础项")
	return cmd
}

func rmExtCmd() *cobra.Command {
	var out string
	cmd := &cobra.Command{
		Use:   "rm-ext <ipa> <扩展>...",
		Short: "从 ipa 里删掉扩展（小组件、分享扩展、Watch App 等）",
		Long: `从 ipa 里删掉扩展（小组件、分享扩展、Watch App 等），写成一个新的 ipa。

扩展可以写目录名（TinkerExtension 或 TinkerExtension.appex）或 Bundle ID，名字用 ls 查。
删掉后原来的签名就失效了，要用 kxsign sign 重新签。
默认输出到 <原名>-noext.ipa，-o 可以指定，也可以就写原文件名覆盖。`,
		Args: cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			src := args[0]
			if !strings.HasSuffix(src, ".ipa") {
				return fmt.Errorf("rm-ext 只处理 .ipa：%s", src)
			}
			fsys, closeFn, err := openBundleFS(src)
			if err != nil {
				return err
			}
			bundles, err := listBundles(fsys)
			closeFn()
			if err != nil {
				return err
			}
			var dirs []string
			for _, name := range args[1:] {
				var hit *Bundle
				for i := range bundles {
					if matchBundle(bundles[i], name) {
						hit = &bundles[i]
						break
					}
				}
				if hit == nil {
					return fmt.Errorf("没有找到 %s，ipa 里有：%s", name, bundleNames(bundles))
				}
				if hit.Dir == bundles[0].Dir {
					return fmt.Errorf("%s 是主 App，不能删", name)
				}
				dirs = append(dirs, hit.Dir)
			}
			if out == "" {
				out = strings.TrimSuffix(src, ".ipa") + "-noext.ipa"
			}
			n, err := removeFromIPA(src, out, dirs)
			if err != nil {
				return err
			}
			for _, d := range dirs {
				fmt.Printf("删掉 %s\n", d)
			}
			fmt.Printf("共 %d 个文件，写到 %s\n", n, out)
			fmt.Printf("重新签名：kxsign sign %s\n", out)
			return nil
		},
	}
	cmd.Flags().StringVarP(&out, "output", "o", "", "输出的 ipa（默认 <原名>-noext.ipa）")
	return cmd
}

func rmCapCmd() *cobra.Command {
	var targetNames []string
	var all, dryRun bool
	cmd := &cobra.Command{
		Use:   "rm-cap <工程> [能力]...",
		Short: "从工程的 entitlements 文件里删掉能力",
		Long: `从工程的 entitlements 文件里删掉能力，所有配置用到的文件都会改。

能力写 entitlements 的键名，也可以用简称：
  app-groups          com.apple.security.application-groups
  push                aps-environment
  associated-domains  com.apple.developer.associated-domains
  icloud              com.apple.developer.icloud-container-identifiers
  siri                com.apple.developer.siri
--all 删掉全部能力。默认改所有 target，--target 只改指定的（可以写多次）。

只改工程；要去掉 ipa 的能力，换一个没有这项能力的描述文件重新签。

见 https://iosxqpa.github.io/blog/ios-build-without-mac-errors/#能力要去掉`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !isProjectPath(args[0]) {
				return fmt.Errorf("rm-cap 只改工程；ipa 的能力由描述文件决定，换描述文件重新签名即可")
			}
			if !all && len(args) < 2 {
				return fmt.Errorf("要写删哪些能力，或者加 --all")
			}
			var keys []string
			for _, k := range args[1:] {
				if full, ok := keyAliases[k]; ok {
					k = full
				}
				keys = append(keys, k)
			}
			proj, err := findXcodeproj(args[0])
			if err != nil {
				return err
			}
			targets, err := listTargets(proj, "")
			if err != nil {
				return err
			}
			for _, name := range targetNames {
				found := false
				for _, t := range targets {
					found = found || t.Name == name
				}
				if !found {
					return fmt.Errorf("工程里没有 target %s", name)
				}
			}
			done := map[string]bool{}
			changed := 0
			for _, t := range targets {
				if len(targetNames) > 0 && !contains(targetNames, t.Name) {
					continue
				}
				for _, f := range t.AllEntitlementsFiles {
					if done[f] {
						continue
					}
					done[f] = true
					want := keys
					if all {
						m, err := readPlistFile(f)
						if err != nil {
							return err
						}
						want = sortedKeys(m)
					}
					hit, err := removeKeys(f, want, dryRun)
					if err != nil {
						return err
					}
					if len(hit) == 0 {
						continue
					}
					changed++
					verb := "删掉"
					if dryRun {
						verb = "会删掉"
					}
					fmt.Printf("%s  %s：%s\n", t.Name, f, verb)
					for _, k := range hit {
						fmt.Printf("    %s\n", k)
					}
				}
			}
			if changed == 0 {
				fmt.Println("没有要删的能力")
			}
			return nil
		},
	}
	cmd.Flags().StringArrayVarP(&targetNames, "target", "t", nil, "只改这个 target（可以写多次）")
	cmd.Flags().BoolVar(&all, "all", false, "删掉全部能力")
	cmd.Flags().BoolVarP(&dryRun, "dry-run", "n", false, "只显示会删什么，不改文件")
	return cmd
}

func printEntitlements(label string, m map[string]any, all bool) {
	var lines []string
	for _, k := range sortedKeys(m) {
		if !all && baseKeys[k] {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s = %s", k, formatValue(m[k])))
	}
	if len(lines) == 0 {
		fmt.Println(label + "无")
		return
	}
	fmt.Println(label)
	for _, l := range lines {
		fmt.Println("        " + l)
	}
}

func formatValue(v any) string {
	switch x := v.(type) {
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = formatValue(e)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case map[string]any:
		b, _ := json.Marshal(x)
		return string(b)
	default:
		return fmt.Sprint(x)
	}
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func bundleNames(bs []Bundle) string {
	var names []string
	for _, b := range bs[1:] {
		names = append(names, strings.TrimSuffix(path.Base(b.Dir), path.Ext(b.Dir))+"（"+b.BundleID+"）")
	}
	if len(names) == 0 {
		return "（没有扩展）"
	}
	return strings.Join(names, "、")
}

func padKind(k string) string {
	switch k {
	case "App":
		return "[App]  "
	case "扩展":
		return "[扩展] "
	default:
		return "[" + k + "]"
	}
}

func orDefault(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
