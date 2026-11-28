package main

import (
	"context"
	"runtime"

	"fyne.io/systray"
)

func runTray(ctx context.Context, p *piano, stop context.CancelFunc) {
	systray.Run(func() {
		icon := iconPNG
		if runtime.GOOS == "windows" {
			icon = append([]byte{
				0, 0, 1, 0, 1, 0, 16, 16, 0, 0, 1, 0, 32, 0,
				byte(len(iconPNG)), byte(len(iconPNG) >> 8), 0, 0, 22, 0, 0, 0,
			}, iconPNG...)
		}
		systray.SetIcon(icon)
		systray.SetTitle("ZakoPiano")
		systray.SetTooltip("ZakoPiano")
		status := systray.AddMenuItem("等待 VRChat OSC", "琴键抓取状态")
		status.Disable()
		closePiano := systray.AddMenuItem("收起钢琴", "关闭 VRChat 钢琴并归还键盘")
		closePiano.Disable()
		systray.AddSeparator()
		quit := systray.AddMenuItem("退出 ZakoPiano", "关闭钢琴和后台服务")

		go func() {
			render := func() {
				p.Lock()
				enabled, capturing, lastError, oscStatus := p.enabled, p.capturing, p.lastError, p.oscStatus
				p.Unlock()
				switch {
				case lastError != "":
					status.SetTitle("键盘不可用 · " + lastError)
				case capturing:
					status.SetTitle("演奏中 · Esc 收琴")
				case enabled:
					status.SetTitle("正在连接全局键盘")
				case oscStatus != "":
					status.SetTitle(oscStatus)
				default:
					status.SetTitle("等待 VRChat OSC · 请确认游戏已启用 OSC")
				}
				if enabled {
					closePiano.Enable()
				} else {
					closePiano.Disable()
				}
			}

			render()
			for {
				select {
				case <-p.state:
					render()
				case <-closePiano.ClickedCh:
					p.Lock()
					p.setEnabled(false, true)
					p.Unlock()
				case <-quit.ClickedCh:
					stop()
				case <-ctx.Done():
					systray.Quit()
					return
				}
			}
		}()
	}, stop)
}
