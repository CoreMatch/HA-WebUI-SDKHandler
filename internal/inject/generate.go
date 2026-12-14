package inject

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// writeGenerated 写入一个生成文件。
func writeGenerated(dir, filename, content string) error {
	target := filepath.Join(dir, filename)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	return os.WriteFile(target, []byte(content), 0o644)
}

// jsString 生成合法的双引号 TS/JS 字符串字面量（转义 \ 与 "）。
func jsString(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}

// moduleRef 生成包内 module 的相对引用路径：
// 生成目录 src/generated/sdk-*.tsx 位于 src/generated/ 下，
// 而包解包在 src/generated/services/<name>/<module>，
// 因此相对路径为 ./services/<name>/<module 路径>。
// module 无扩展名，靠 Vite resolve.extensions / TS bundler 解析。
func moduleRef(pkgName, module string) string {
	module = strings.TrimPrefix(module, "./")
	return "./services/" + pkgName + "/" + module
}

func componentIdent(prefix, pkgName, suffix string) string {
	var b strings.Builder
	b.WriteString(prefix)
	upperNext := true
	for _, r := range pkgName {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if upperNext {
				r = unicode.ToUpper(r)
			}
			b.WriteRune(r)
			upperNext = false
		default:
			upperNext = true
		}
	}
	b.WriteString(suffix)
	return b.String()
}

// writeSDKManifest 生成 sdk-manifest.ts：
// `export const sdkManifest: SdkManifestEntry[] = [...]`，
// 类型来自 src/types/generated-sdk.ts（模板已有，人工维护）。
func writeSDKManifest(dir string, sdks []*Sdk) error {
	var b strings.Builder
	b.WriteString("// 本文件由 Armorial WebUI SDK Handler 自动生成，请勿手工修改。\n")
	b.WriteString("// 类型契约见 src/types/generated-sdk.ts 与 HRPAuth/knowledge/0012-sdk-package-contract.md（原 HA-Contract docs/dev/HRPAuth/sdk-package.md）。\n")
	b.WriteString("import type { SdkManifestEntry } from '../types/generated-sdk';\n\n")
	b.WriteString("export const sdkManifest: SdkManifestEntry[] = [\n")
	for _, sdk := range sdks {
		m := sdk.Manifest
		b.WriteString("  {\n")
		b.WriteString("    name: " + jsString(m.Name) + ",\n")
		b.WriteString("    version: " + jsString(m.Version) + ",\n")
		b.WriteString("    routes: [\n")
		for _, r := range m.Routes {
			b.WriteString("      { path: " + jsString(r.Path) + ", module: " + jsString(r.Module))
			if r.Title != "" {
				b.WriteString(", title: " + jsString(r.Title))
			}
			b.WriteString(" },\n")
		}
		b.WriteString("    ],\n")
		if len(m.Menu) > 0 {
			b.WriteString("    menu: [\n")
			for _, me := range m.Menu {
				b.WriteString("      { label: " + jsString(me.Label) + ", path: " + jsString(me.Path) + " },\n")
			}
			b.WriteString("    ],\n")
		}
		if len(m.Dashboard) > 0 {
			b.WriteString("    dashboard: [\n")
			for _, de := range m.Dashboard {
				b.WriteString("      { label: " + jsString(de.Label) + ", path: " + jsString(de.Path) + " },\n")
			}
			b.WriteString("    ],\n")
		}
		if len(m.ProfileCards) > 0 {
			b.WriteString("    profileCards: [\n")
			for _, pc := range m.ProfileCards {
				b.WriteString("      { title: " + jsString(pc.Title) + ", module: " + jsString(pc.Module))
				if pc.Priority != nil {
					b.WriteString(", priority: " + fmt.Sprintf("%d", *pc.Priority))
				}
				b.WriteString(" },\n")
			}
			b.WriteString("    ],\n")
		}
		if len(m.Contributions) > 0 {
			b.WriteString("    contributions: [\n")
			for _, contribution := range m.Contributions {
				b.WriteString("      { id: " + jsString(contribution.ID) + ", surface: " + jsString(contribution.Surface) + ", module: " + jsString(contribution.Module))
				if contribution.Label != "" {
					b.WriteString(", label: " + jsString(contribution.Label))
				}
				if contribution.Priority != nil {
					b.WriteString(", priority: " + fmt.Sprintf("%d", *contribution.Priority))
				}
				b.WriteString(" },\n")
			}
			b.WriteString("    ],\n")
		}
		b.WriteString("    runScripts: " + boolLit(sdkManifestRunScripts(m)) + ",\n")
		b.WriteString("    sha256: " + jsString(sdk.SHA256) + ",\n")
		b.WriteString("  },\n")
	}
	b.WriteString("];\n")
	return writeGenerated(dir, "sdk-manifest.ts", b.String())
}

// sdkManifestRunScripts 返回 manifest 中 run_scripts 的值（默认为 false）。
func sdkManifestRunScripts(m *Manifest) bool { return m.RunScripts }

func boolLit(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// writeSDKRoutes 生成 sdk-routes.tsx：
//   - 每个 route 用 React.lazy 懒加载（module 默认导出 React 组件）。
//   - 导出 sdkRouteElements: React.ReactNode[]（每个为 Suspense 包裹的 <Route>），
//     以及 sdkRoutes: RouteObject[]。
//
// 遵守模板 TS 严格模式：import type、无未使用变量。
func writeSDKRoutes(dir string, sdks []*Sdk) error {
	var b strings.Builder
	b.WriteString("// 本文件由 Armorial WebUI SDK Handler 自动生成，请勿手工修改。\n")
	b.WriteString("// 路由采用 React.lazy 按需加载，Suspense 包裹。<Route> 直接使用绝对路径，\n")
	b.WriteString("// 可挂载在任意层级；sdkRoutes 为 React Router 的 RouteObject 形态。\n")

	hasRoutes := false
	for _, sdk := range sdks {
		if len(sdk.Manifest.Routes) > 0 {
			hasRoutes = true
			break
		}
	}

	if hasRoutes {
		b.WriteString("import { lazy, Suspense } from 'react';\n")
		b.WriteString("import type { ReactNode } from 'react';\n")
		b.WriteString("import type { RouteObject } from 'react-router-dom';\n")
		b.WriteString("import { Route } from 'react-router-dom';\n\n")
		b.WriteString("function SdkRouteFallback() {\n")
		b.WriteString("  return <span>Loading...</span>;\n")
		b.WriteString("}\n\n")

		for _, sdk := range sdks {
			for i, r := range sdk.Manifest.Routes {
				// 组件名：服务名+序号，保证唯一且为合法标识符。
				ident := componentIdent("SdkRoute", sdk.Name, fmt.Sprintf("%d", i))
				b.WriteString("const " + ident + " = lazy(() => import(" + jsString(moduleRef(sdk.Name, r.Module)) + "));\n")
			}
		}
		b.WriteString("\n")
	} else {
		b.WriteString("import type { ReactNode } from 'react';\n")
		b.WriteString("import type { RouteObject } from 'react-router-dom';\n\n")
	}

	// sdkRouteElements：ReactNode 数组，供模板直接插入 <Routes>。
	// React Router 要求 <Routes> 的直接子节点必须是 <Route> 或 Fragment，
	// 因此 Suspense 必须放进 route.element，不能包在 <Route> 外层。
	b.WriteString("export const sdkRouteElements: ReactNode[] = [\n")
	if hasRoutes {
		for _, sdk := range sdks {
			for i, r := range sdk.Manifest.Routes {
				ident := componentIdent("SdkRoute", sdk.Name, fmt.Sprintf("%d", i))
				b.WriteString("  <Route\n")
				b.WriteString("    key=" + jsString(sdk.Name+"-"+r.Path) + "\n")
				b.WriteString("    path=" + jsString(r.Path) + "\n")
				b.WriteString("    element={\n")
				b.WriteString("      <Suspense fallback={<SdkRouteFallback />}>\n")
				b.WriteString("        <" + ident + " />\n")
				b.WriteString("      </Suspense>\n")
				b.WriteString("    }\n")
				b.WriteString("  />,\n")
			}
		}
	}
	b.WriteString("];\n\n")

	// sdkRoutes：RouteObject 数组。
	b.WriteString("export const sdkRoutes: RouteObject[] = [\n")
	if hasRoutes {
		for _, sdk := range sdks {
			for i, r := range sdk.Manifest.Routes {
				ident := componentIdent("SdkRoute", sdk.Name, fmt.Sprintf("%d", i))
				b.WriteString("  {\n")
				b.WriteString("    path: " + jsString(r.Path) + ",\n")
				b.WriteString("    element: (\n")
				b.WriteString("      <Suspense fallback={<SdkRouteFallback />}>\n")
				b.WriteString("        <" + ident + " />\n")
				b.WriteString("      </Suspense>\n")
				b.WriteString("    ),\n")
				b.WriteString("  },\n")
			}
		}
	}
	b.WriteString("];\n")
	return writeGenerated(dir, "sdk-routes.tsx", b.String())
}

// writeSDKNavbar 生成 sdk-navbar.tsx：
// `export const sdkNavbarItems: SdkNavbarItem[]`（key/label/path）。
func writeSDKNavbar(dir string, sdks []*Sdk) error {
	var b strings.Builder
	b.WriteString("// 本文件由 Armorial WebUI SDK Handler 自动生成，请勿手工修改。\n")
	b.WriteString("import type { SdkNavbarItem } from '../types/generated-sdk';\n\n")
	b.WriteString("export const sdkNavbarItems: SdkNavbarItem[] = [\n")
	for _, sdk := range sdks {
		m := sdk.Manifest
		for i, me := range m.Menu {
			b.WriteString("  {\n")
			key := m.Name
			if len(m.Menu) > 1 {
				key = fmt.Sprintf("%s-%d", m.Name, i)
			}
			b.WriteString("    key: " + jsString(key) + ",\n")
			b.WriteString("    label: " + jsString(me.Label) + ",\n")
			b.WriteString("    path: " + jsString(me.Path) + ",\n")
			b.WriteString("  },\n")
		}
	}
	b.WriteString("];\n")
	return writeGenerated(dir, "sdk-navbar.tsx", b.String())
}

// writeSDKDashboard 生成 sdk-dashboard.tsx：
// `export const sdkDashboardItems: SdkDashboardItem[]`（key/label/element，
// element 是懒加载组件实例）。模块引用基于包内 module 路径，惰性求值。
func writeSDKDashboard(dir string, sdks []*Sdk) error {
	var b strings.Builder
	b.WriteString("// 本文件由 Armorial WebUI SDK Handler 自动生成，请勿手工修改。\n")

	hasDashboard := false
	for _, sdk := range sdks {
		if len(sdk.Manifest.Dashboard) > 0 {
			hasDashboard = true
			break
		}
	}

	if hasDashboard {
		b.WriteString("import { lazy } from 'react';\n")
	}
	b.WriteString("import type { SdkDashboardItem } from '../types/generated-sdk';\n\n")

	if hasDashboard {
		// 先为需要 dashboard 的 SDK 生成 lazy 组件，避免 IIFE。
		b.WriteString("// 懒加载的 dashboard 路由组件（按服务声明）。\n")
		for _, sdk := range sdks {
			m := sdk.Manifest
			for i, de := range m.Dashboard {
				mod := moduleForPath(m, de.Path)
				if mod == "" {
					// dashboard.path 已校验引用本包 routes ；防御性兜底。
					continue
				}
				ident := componentIdent("SdkDash", sdk.Name, fmt.Sprintf("%d", i))
				b.WriteString("const " + ident + " = lazy(() => import(" + jsString(moduleRef(m.Name, mod)) + "));\n")
			}
		}
		b.WriteString("\n")
	}

	b.WriteString("export const sdkDashboardItems: SdkDashboardItem[] = [\n")
	if hasDashboard {
		for _, sdk := range sdks {
			m := sdk.Manifest
			for i, de := range m.Dashboard {
				mod := moduleForPath(m, de.Path)
				if mod == "" {
					continue
				}
				ident := componentIdent("SdkDash", sdk.Name, fmt.Sprintf("%d", i))
				b.WriteString("  {\n")
				key := m.Name
				if len(m.Dashboard) > 1 {
					key = fmt.Sprintf("%s-%d", m.Name, i)
				}
				b.WriteString("    key: " + jsString(key) + ",\n")
				b.WriteString("    label: " + jsString(de.Label) + ",\n")
				b.WriteString("    path: " + jsString(de.Path) + ",\n")
				b.WriteString("    element: <" + ident + " />,\n")
				b.WriteString("  },\n")
			}
		}
	}
	b.WriteString("];\n")
	return writeGenerated(dir, "sdk-dashboard.tsx", b.String())
}

// writeSDKCriticalOperations generates route links for the host's
// Critical Operations section.
func writeSDKCriticalOperations(dir string, sdks []*Sdk) error {
	var b strings.Builder
	b.WriteString("// 本文件由 Armorial WebUI SDK Handler 自动生成，请勿手工修改。\n")
	b.WriteString("import type { SdkCriticalOperationItem } from '../types/generated-sdk';\n\n")
	b.WriteString("export const sdkCriticalOperations: SdkCriticalOperationItem[] = [\n")
	for _, sdk := range sdks {
		for i, operation := range sdk.Manifest.CriticalOperations {
			b.WriteString("  {\n")
			b.WriteString("    key: " + jsString(fmt.Sprintf("%s-critical-operation-%d", sdk.Name, i)) + ",\n")
			b.WriteString("    label: " + jsString(operation.Label) + ",\n")
			b.WriteString("    path: " + jsString(operation.Path) + ",\n")
			b.WriteString("  },\n")
		}
	}
	b.WriteString("];\n")
	return writeGenerated(dir, "sdk-critical-operations.ts", b.String())
}

// writeSDKProfileCards 生成 sdk-profile-cards.tsx：
// `export const sdkProfileCards: SdkProfileCardItem[]`，按 SDK 聚合顺序写入
// loadOrder，供 Profile 页在 priority 相同或缺省时稳定排序。
func writeSDKProfileCards(dir string, sdks []*Sdk) error {
	var b strings.Builder
	b.WriteString("// 本文件由 Armorial WebUI SDK Handler 自动生成，请勿手工修改。\n")

	hasProfileCards := false
	for _, sdk := range sdks {
		if len(sdk.Manifest.ProfileCards) > 0 {
			hasProfileCards = true
			break
		}
	}

	if hasProfileCards {
		b.WriteString("import { lazy } from 'react';\n")
	}
	b.WriteString("import type { SdkProfileCardItem } from '../types/generated-sdk';\n\n")

	if hasProfileCards {
		b.WriteString("// 懒加载的 Profile 卡片组件（按服务声明）。\n")
		for _, sdk := range sdks {
			for i, pc := range sdk.Manifest.ProfileCards {
				ident := componentIdent("SdkProfileCard", sdk.Name, fmt.Sprintf("%d", i))
				b.WriteString("const " + ident + " = lazy(() => import(" + jsString(moduleRef(sdk.Name, pc.Module)) + "));\n")
			}
		}
		b.WriteString("\n")
	}

	b.WriteString("export const sdkProfileCards: SdkProfileCardItem[] = [\n")
	loadOrder := 0
	if hasProfileCards {
		for _, sdk := range sdks {
			for i, pc := range sdk.Manifest.ProfileCards {
				ident := componentIdent("SdkProfileCard", sdk.Name, fmt.Sprintf("%d", i))
				key := sdk.Name
				if len(sdk.Manifest.ProfileCards) > 1 {
					key = fmt.Sprintf("%s-%d", sdk.Name, i)
				}
				b.WriteString("  {\n")
				b.WriteString("    key: " + jsString(key) + ",\n")
				b.WriteString("    title: " + jsString(pc.Title) + ",\n")
				if pc.Priority != nil {
					b.WriteString("    priority: " + fmt.Sprintf("%d", *pc.Priority) + ",\n")
				}
				b.WriteString("    loadOrder: " + fmt.Sprintf("%d", loadOrder) + ",\n")
				b.WriteString("    element: <" + ident + " />,\n")
				b.WriteString("  },\n")
				loadOrder++
			}
		}
	}
	b.WriteString("];\n")
	return writeGenerated(dir, "sdk-profile-cards.tsx", b.String())
}

// writeSDKContributions 生成 sdk-contributions.tsx：
// 所有 manifest.contributions 的统一注册表，宿主按 surface 查询并渲染。
func writeSDKContributions(dir string, sdks []*Sdk) error {
	var b strings.Builder
	b.WriteString("// 本文件由 Armorial WebUI SDK Handler 自动生成，请勿手工修改。\n")

	hasContributions := false
	for _, sdk := range sdks {
		if len(sdk.Manifest.Contributions) > 0 {
			hasContributions = true
			break
		}
	}
	if hasContributions {
		b.WriteString("import { lazy } from 'react';\n")
	}
	b.WriteString("import type { SdkContributionItem } from '../types/generated-sdk';\n\n")

	if hasContributions {
		for _, sdk := range sdks {
			for i, contribution := range sdk.Manifest.Contributions {
				ident := componentIdent("SdkContribution", sdk.Name, fmt.Sprintf("%d", i))
				b.WriteString("const " + ident + " = lazy(() => import(" + jsString(moduleRef(sdk.Name, contribution.Module)) + "));\n")
			}
		}
		b.WriteString("\n")
	}

	b.WriteString("export const sdkContributions: SdkContributionItem[] = [\n")
	loadOrder := 0
	if hasContributions {
		for _, sdk := range sdks {
			for i, contribution := range sdk.Manifest.Contributions {
				ident := componentIdent("SdkContribution", sdk.Name, fmt.Sprintf("%d", i))
				b.WriteString("  {\n")
				b.WriteString("    key: " + jsString(sdk.Name+":"+contribution.ID) + ",\n")
				b.WriteString("    service: " + jsString(sdk.Name) + ",\n")
				b.WriteString("    id: " + jsString(contribution.ID) + ",\n")
				b.WriteString("    surface: " + jsString(contribution.Surface) + ",\n")
				if contribution.Label != "" {
					b.WriteString("    label: " + jsString(contribution.Label) + ",\n")
				}
				if contribution.Priority != nil {
					b.WriteString("    priority: " + fmt.Sprintf("%d", *contribution.Priority) + ",\n")
				}
				b.WriteString("    loadOrder: " + fmt.Sprintf("%d", loadOrder) + ",\n")
				b.WriteString("    element: <" + ident + " />,\n")
				b.WriteString("  },\n")
				loadOrder++
			}
		}
	}
	b.WriteString("];\n\n")
	b.WriteString("export function sdkContributionsForSurface(surface: string): SdkContributionItem[] {\n")
	b.WriteString("  return sdkContributions\n")
	b.WriteString("    .filter((contribution) => contribution.surface === surface)\n")
	b.WriteString("    .sort((a, b) => {\n")
	b.WriteString("      const aHasPriority = typeof a.priority === 'number';\n")
	b.WriteString("      const bHasPriority = typeof b.priority === 'number';\n")
	b.WriteString("      if (aHasPriority && bHasPriority && a.priority !== b.priority) {\n")
	b.WriteString("        return (b.priority as number) - (a.priority as number);\n")
	b.WriteString("      }\n")
	b.WriteString("      if (aHasPriority !== bHasPriority) {\n")
	b.WriteString("        return aHasPriority ? -1 : 1;\n")
	b.WriteString("      }\n")
	b.WriteString("      return a.loadOrder - b.loadOrder;\n")
	b.WriteString("    });\n")
	b.WriteString("}\n")
	return writeGenerated(dir, "sdk-contributions.tsx", b.String())
}

// moduleForPath 返回 manifest 中匹配指定路由 path 的 module 路径。
func moduleForPath(m *Manifest, path string) string {
	for _, r := range m.Routes {
		if r.Path == path {
			return r.Module
		}
	}
	return ""
}
