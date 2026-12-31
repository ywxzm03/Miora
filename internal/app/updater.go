package app

import (
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ywxzm03/Miora/internal/l10n"
)

const (
	autoUpdateCheckInterval = 24 * time.Hour
	autoUpdateInitialDelay  = 5 * time.Second
)

// FormatDisplayVersion 统一将版本号格式化为展示文本（如 v0.1.0，开发态返回 dev）
func FormatDisplayVersion(raw string) string {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "dev"
	}
	if strings.HasPrefix(v, "v") || strings.HasPrefix(v, "V") {
		return "v" + v[1:]
	}
	return "v" + v
}

// AppVersion 返回当前运行版本的展示字符串
func (a *App) AppVersion() string {
	return FormatDisplayVersion(a.appVersion)
}

// CheckForUpdates 向更新源检查是否存在高于当前运行版本的新发布
func (a *App) CheckForUpdates(manual bool) {
	if a.updater == nil {
		if manual {
			a.NotifyStatus(l10n.T("当前构建未启用更新检查"))
		}
		return
	}
	cur := a.UpdateState.Peek()
	if cur.Phase == UpdateChecking || cur.Phase == UpdateDownloading {
		return
	}

	a.UpdateState.Set(UpdateState{Phase: UpdateChecking})
	currentVersion := a.appVersion

	a.ioWG.Add(1)
	go func() {
		defer a.ioWG.Done()
		release, err := a.updater.Check(a.ctx, currentVersion)
		a.post(func() {
			if err != nil {
				slog.Warn("check for updates failed", "err", err)
				a.UpdateState.Set(UpdateState{
					Phase:        UpdateError,
					ErrorMessage: err.Error(),
				})
				if manual {
					a.NotifyStatus(l10n.F("检查更新失败：%s", err.Error()))
				}
				return
			}

			a.recordUpdateCheckTime(time.Now().Unix())
			if release == nil {
				a.pendingRelease = nil
				a.UpdateState.Set(UpdateState{Phase: UpdateUpToDate})
				if manual {
					a.NotifyStatus(l10n.T("当前已是最新版本"))
				}
				return
			}

			a.pendingRelease = release
			a.UpdateState.Set(UpdateState{
				Phase:         UpdateAvailable,
				LatestVersion: release.Version,
				ReleaseURL:    release.ReleaseURL,
				CanSelfApply:  release.CanSelfApply,
			})
			if manual {
				a.NotifyStatus(l10n.F("发现新版本 %s", FormatDisplayVersion(release.Version)))
			}
			if release.CanSelfApply && a.Settings.Peek().Updates.AutoDownload {
				a.InstallAvailableUpdate(manual)
			}
		})
	}()
}

// InstallAvailableUpdate 下载并就地安装当前已检测到的签名更新包
func (a *App) InstallAvailableUpdate(manual bool) {
	if a.updater == nil || a.pendingRelease == nil || !a.pendingRelease.CanSelfApply {
		return
	}
	if a.UpdateState.Peek().Phase == UpdateDownloading {
		return
	}

	release := a.pendingRelease
	a.UpdateState.Set(UpdateState{
		Phase:         UpdateDownloading,
		LatestVersion: release.Version,
		ReleaseURL:    release.ReleaseURL,
		CanSelfApply:  true,
	})

	a.ioWG.Add(1)
	go func() {
		defer a.ioWG.Done()
		var lastReport atomic.Int64
		err := a.updater.Install(a.ctx, release, func(downloaded, total int64) {
			now := time.Now().UnixNano()
			prev := lastReport.Load()
			if downloaded < total && now-prev < int64(150*time.Millisecond) {
				return
			}
			if !lastReport.CompareAndSwap(prev, now) {
				return
			}
			a.post(func() {
				st := a.UpdateState.Peek()
				if st.Phase != UpdateDownloading {
					return
				}
				st.Downloaded = downloaded
				st.Total = total
				a.UpdateState.Set(st)
			})
		})
		a.post(func() {
			if err != nil {
				slog.Warn("install update failed", "version", release.Version, "err", err)
				a.UpdateState.Set(UpdateState{
					Phase:         UpdateAvailable,
					LatestVersion: release.Version,
					ReleaseURL:    release.ReleaseURL,
					CanSelfApply:  true,
					ErrorMessage:  err.Error(),
				})
				if manual {
					a.NotifyStatus(l10n.F("下载更新失败：%s", err.Error()))
				}
				return
			}
			a.UpdateState.Set(UpdateState{
				Phase:         UpdateReadyToRestart,
				LatestVersion: release.Version,
				ReleaseURL:    release.ReleaseURL,
				CanSelfApply:  true,
			})
			a.NotifyStatus(l10n.F("已下载 %s，重启应用即可完成更新", FormatDisplayVersion(release.Version)))
		})
	}()
}

// RelaunchForUpdate 重启应用以切换到已就绪的新版本
func (a *App) RelaunchForUpdate() {
	if a.updater == nil {
		return
	}
	a.updater.Relaunch()
}

func (a *App) recordUpdateCheckTime(unixSec int64) {
	next := a.Settings.Peek().Clone()
	next.Updates.LastCheckUnix = unixSec
	a.applySettings(next, false)
	a.rescheduleAutoUpdateCheck()
}

func (a *App) startAutoUpdateCheck() {
	if a.autoUpdateStarted || a.updater == nil {
		return
	}
	a.autoUpdateStarted = true
	a.rescheduleAutoUpdateCheck()
}

func (a *App) stopAutoUpdateTimer() {
	if a.autoUpdateTimer != nil {
		a.autoUpdateTimer.Stop()
		a.autoUpdateTimer = nil
	}
}

func (a *App) rescheduleAutoUpdateCheck() {
	a.stopAutoUpdateTimer()
	if a.updater == nil || !a.Settings.Peek().Updates.AutoCheck || a.ctx.Err() != nil {
		return
	}
	delay := autoUpdateInitialDelay
	if last := a.Settings.Peek().Updates.LastCheckUnix; last > 0 {
		nextAt := time.Unix(last, 0).Add(autoUpdateCheckInterval)
		if rem := time.Until(nextAt); rem > delay {
			delay = rem
		}
	}
	a.autoUpdateTimer = time.AfterFunc(delay, func() {
		a.post(func() {
			if !a.Settings.Peek().Updates.AutoCheck {
				return
			}
			a.CheckForUpdates(false)
		})
	})
}
