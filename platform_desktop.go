//go:build !android

package main

import (
	_ "embed"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"

	"remoon.net/we/internal/mobileui"
	"remoon.net/we/internal/store"
	"remoon.net/we/internal/userprefs"
)

//go:embed assets/tray.png
var trayIcon []byte

var tray *mygo.Tray

func pocketBaseDataDir() (string, error) {
	if dir := strings.TrimSpace(os.Getenv("WE_DATA_DIR")); dir != "" {
		return dir, nil
	}
	// 源码目录运行（go run .）使用本目录 pb_data，避免与安装版共用用户数据目录。
	if isSourceTree() {
		return filepath.Abs("pb_data")
	}
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "pb_data"), nil
}

func isSourceTree() bool {
	data, err := os.ReadFile("go.mod")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == "module remoon.net/we" {
			return true
		}
	}
	return false
}

func setupPlatformUI(st *store.Store, settings *appSettings, service *localService) {
	mygo.Use(updater.Plugin)
	model := mobileui.NewModel(func() ([]mobileui.Entry, error) {
		return loadMobileEntries(st, settings.Port())
	}, mobileui.Settings{
		Version:        appVersion(),
		CheckUpdate:    updater.CheckForUpdates,
		GetPort:        settings.Port,
		SetPort:        settings.SetPort,
		ServiceRunning: service.Running,
		StartService:   service.Start,
		StopService:    service.Stop,
		GetAutoStart:   userprefs.AutoStart,
		SetAutoStart:   userprefs.SetAutoStart,
		GetOpenAtLogin: mygo.App.OpenAtLogin,
		SetOpenAtLogin: mygo.App.SetOpenAtLogin,
	})
	mygo.App.WhenReady(func() {
		settingsWin := mygo.NewWindow(mygo.WindowOptions{
			Title:   "we-local",
			Width:   400,
			Height:  640,
			Hidden:  true,
			Content: ui.View(mobileui.View(model)),
		})
		settingsWin.OnClose(func(e *mygo.CloseEvent) {
			if e.Quitting {
				return
			}
			e.PreventDefault()
			settingsWin.Hide()
		})
		st.OnEvent(func(store.Event) error {
			settingsWin.Update(model.Refresh)
			return nil
		})

		openAdmin := func() {
			go func() {
				if err := mygo.Shell.OpenExternal(adminLaunchURL(st.App(), settings.Port())); err != nil {
					log.Printf("打开管理页失败: %v", err)
				}
			}()
		}
		showWindow := func() {
			settingsWin.Update(model.Refresh)
			settingsWin.Show()
			settingsWin.Focus()
		}
		showHome := func() {
			model.OpenHome()
			showWindow()
		}
		showSettings := func() {
			model.OpenSettings()
			showWindow()
		}
		var adminItem, serviceItem *mygo.MenuItem
		syncMenu := func() {
			running := service.Running()
			adminItem.SetEnabled(running)
			if running {
				serviceItem.SetLabel("关闭服务")
			} else {
				serviceItem.SetLabel("启动服务")
			}
		}
		adminItem = &mygo.MenuItem{Label: "打开管理页", Click: func(*mygo.MenuItem, *mygo.Window) { openAdmin() }}
		serviceItem = &mygo.MenuItem{Label: "启动服务", Click: func(*mygo.MenuItem, *mygo.Window) {
			if service.Running() {
				if err := service.Stop(); err != nil {
					log.Printf("关闭服务失败: %v", err)
				}
			} else if err := service.Start(); err != nil {
				log.Printf("启动服务失败: %v", err)
			}
			syncMenu()
		}}
		menu := mygo.NewMenu([]*mygo.MenuItem{
			adminItem,
			mygo.Separator(),
			{Label: "设置", Click: func(*mygo.MenuItem, *mygo.Window) { showSettings() }},
			mygo.Separator(),
			serviceItem,
			mygo.Separator(),
			{Label: "版本 v" + appVersion(), Click: func(*mygo.MenuItem, *mygo.Window) { updater.CheckForUpdates() }},
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		})
		trayOpts := mygo.TrayOptions{
			Icon:    trayIcon,
			ToolTip: "we-local v" + appVersion(),
		}
		if runtime.GOOS == "linux" {
			trayOpts.Menu = menu
		}
		t, err := mygo.NewTray(trayOpts)
		if err != nil {
			log.Printf("托盘初始化失败: %v", err)
			return
		}
		tray = t
		t.OnClick(func() {
			if settingsWin.IsVisible() && settingsWin.IsFocused() {
				settingsWin.Hide()
				return
			}
			showWindow()
		})
		if runtime.GOOS != "linux" {
			t.OnRightClick(func() {
				t.SetMenu(menu)
				defer t.SetMenu(nil)
				t.PopUpMenu()
			})
		}
		mygo.App.OnSecondInstance(func([]string, string) {
			showWindow()
		})
		service.SetOnChange(func() { mygo.RunOnMain(syncMenu) })
		syncMenu()
		showHome()
	})
}
