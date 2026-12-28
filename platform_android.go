//go:build android

package main

import (
	"context"
	"log"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"remoon.net/we/internal/appupdate"
	"remoon.net/we/internal/mobileui"
	"remoon.net/we/internal/store"
	"remoon.net/we/internal/userprefs"
	"remoon.net/we/modules/androidbg"
)

func pocketBaseDataDir() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "pb_data"), nil
}

func setupPlatformUI(st *store.Store, settings *appSettings, service *localService) {
	model := mobileui.NewModel(func() ([]mobileui.Entry, error) {
		return loadMobileEntries(st, settings.Port())
	}, mobileui.Settings{
		Version:        appVersion(),
		CheckUpdate:    checkForUpdate,
		GetPort:        settings.Port,
		SetPort:        settings.SetPort,
		ServiceRunning: service.Running,
		StartService:   service.Start,
		StopService:    service.Stop,
		GetAutoStart:   userprefs.AutoStart,
		SetAutoStart:   userprefs.SetAutoStart,
		KeepAliveIgnored: func() bool {
			k, err := keeperForSettings()
			if err != nil {
				return false
			}
			return k.IgnoringBatteryOptimizations()
		},
		OpenBatterySettings: func() bool {
			k, err := keeperForSettings()
			if err != nil {
				return false
			}
			return k.OpenBatterySettings()
		},
		OpenAutoStartSettings: func() bool {
			k, err := keeperForSettings()
			if err != nil {
				return false
			}
			return k.OpenAutoStartSettings()
		},
	})
	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:   "we-local",
			Width:   400,
			Height:  720,
			Content: ui.View(mobileui.View(model)),
		})
		refresh := func() { win.Update(model.Refresh) }
		st.OnEvent(func(store.Event) error {
			refresh()
			return nil
		})
		mygo.App.OnActivate(func(bool) { refresh() })
		mygo.Power.OnResume(refresh)
		// Must start while the app is in front: Android refuses a
		// foreground service started from the background.
		startBackgroundKeeper()
		model.Refresh()
	})
}

// TODO: 开机自启设置（BOOT_COMPLETED 接收器 + 启动前台服务），
// 设置页暂以「TODO：待实现」占位。

// checkForUpdate asks GitHub Releases for the newest version. Android cannot
// replace its own APK, so a newer one offers to open the download page.
func checkForUpdate() {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		latest, err := appupdate.LatestVersion(ctx, nil)
		if err != nil {
			log.Printf("检查更新失败: %v", err)
			_, _ = mygo.Dialog.Message(mygo.MessageOptions{
				Type:    mygo.MessageError,
				Title:   "检查更新",
				Message: "检查更新失败",
				Detail:  err.Error(),
			})
			return
		}
		current := appVersion()
		if !appupdate.Newer(current, latest) {
			_, _ = mygo.Dialog.Message(mygo.MessageOptions{
				Type:    mygo.MessageInfo,
				Title:   "检查更新",
				Message: "已是最新版本",
				Detail:  "当前版本 v" + current,
			})
			return
		}
		res, err := mygo.Dialog.Message(mygo.MessageOptions{
			Type:          mygo.MessageInfo,
			Title:         "检查更新",
			Message:       "发现新版本 v" + latest,
			Detail:        "当前版本 v" + current + "，请前往网站下载安装包。",
			Buttons:       []string{"去下载", "稍后"},
			DefaultButton: 0,
			CancelButton:  1,
		})
		if err != nil {
			log.Printf("显示更新提示失败: %v", err)
			return
		}
		if res.Button != 0 {
			return
		}
		if err := mygo.Shell.OpenExternal(appupdate.DownloadURL); err != nil {
			log.Printf("打开下载页失败: %v", err)
		}
	}()
}

var backgroundKeeper androidbg.Keeper

func keeperForSettings() (androidbg.Keeper, error) {
	if backgroundKeeper != nil {
		return backgroundKeeper, nil
	}
	return androidbg.NewKeeper()
}

func startBackgroundKeeper() {
	k, err := androidbg.NewKeeper()
	if err != nil {
		log.Printf("启动 Android 前台服务失败: %v", err)
		return
	}
	if err := k.Start("we-local", "正在后台运行，保持本地服务与隧道可访问"); err != nil {
		log.Printf("启动 Android 前台服务失败: %v", err)
		return
	}
	backgroundKeeper = k
}
