// api-doc-mygo is a runnable verification client for api-doc-go, built with
// MyGo's native UI (package github.com/egoist/mygo/ui). It reads the same
// collection YAML as the desktop client and sends real HTTP requests.
//
//	cd api-doc-mygo && go run .
//	go run . -collection /path/to/collection -env dev
//	go test ./...
package main

import (
	"flag"
	"log"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	collectionsFlag := flag.String("collection", "", "集合目录，多个用逗号分隔；留空用内置示例集合")
	envFlag := flag.String("env", "", "启动时选中的环境名")
	noMockFlag := flag.Bool("no-mock", false, "不自动启动内置 Mock 服务")
	mdEditorFlag := flag.Bool("md-editor", false, "启动 MD 富文本编辑器可行性实验窗口（富文本/源码/预览三模式）")
	mdModeFlag := flag.String("md-mode", "rich", "实验窗口初始模式：rich / source / preview")
	urlHighlightFlag := flag.Bool("url-highlight", true, "请求地址栏使用可编辑的 {{var}} 行内高亮实验组件")
	themeFlag := flag.String("theme", "", "外观：dark / light / system（留空跟随系统）")
	flag.Parse()

	// MD 编辑器实验是独立窗口，不加载集合、不启动 Mock 服务。
	if *mdEditorFlag {
		mode := map[string]int{"rich": modeRich, "source": modeSource, "preview": modePreview}[*mdModeFlag]
		runMDEditor(mode)
		return
	}

	var collections []*collection
	for _, dir := range strings.Split(*collectionsFlag, ",") {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		c, err := loadCollection(dir)
		if err != nil {
			log.Fatal(err)
		}
		collections = append(collections, c)
	}
	if len(collections) == 0 {
		collections = []*collection{demoCollection()}
	}

	a := newApp(collections)
	a.urlHighlight = *urlHighlightFlag
	switch *themeFlag {
	case "dark":
		a.themeSource = mygo.ThemeDark
	case "light":
		a.themeSource = mygo.ThemeLight
	case "system":
		a.themeSource = mygo.ThemeSystem
	}
	if *themeFlag != "" {
		mygo.Theme.SetSource(a.themeSource)
	}
	if *envFlag != "" {
		for _, c := range collections {
			if _, ok := c.Envs[*envFlag]; ok {
				a.envNames[c.Name] = *envFlag
			}
		}
	}
	if len(collections) > 0 && len(collections[0].Requests) > 0 {
		a.openRequest(collections[0].Requests[0])
	}

	mygo.App.WhenReady(func() {
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			{Role: mygo.RoleAppMenu},
			{Role: mygo.RoleFileMenu},
			{Role: mygo.RoleEditMenu},
			{Role: mygo.RoleWindowMenu},
		}))
		if !*noMockFlag {
			a.toggleMock()
		}
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "api-doc-mygo",
			Width:     1120,
			Height:    760,
			MinWidth:  800,
			MinHeight: 520,
			StateKey:  "api-doc-mygo-main",
			Content:   ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
	a.shutdown()
}
