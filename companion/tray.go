package main

import (
	"context"
	"errors"
	"log"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"fyne.io/systray"
	"github.com/ncruces/zenity"
)

type midiImportResult struct {
	name   string
	events []midiEvent
	err    error
}

func chooseMIDIFile(ctx context.Context) (string, error) {
	if runtime.GOOS == "linux" {
		if dialog, err := exec.LookPath("kdialog"); err == nil {
			output, err := exec.CommandContext(ctx, dialog, "--title", "导入 MIDI",
				"--getopenfilename", ".", "MIDI (*.mid *.midi *.MID *.MIDI)").Output()
			var exit *exec.ExitError
			if errors.As(err, &exit) && exit.ExitCode() == 1 && ctx.Err() == nil {
				return "", zenity.ErrCanceled
			}
			if err != nil {
				return "", err
			}
			return strings.TrimRight(string(output), "\r\n"), nil
		}
	}
	return zenity.SelectFile(zenity.Context(ctx), zenity.Title("导入 MIDI"),
		zenity.FileFilter{Name: "MIDI", Patterns: []string{"*.mid", "*.midi"}, CaseFold: true})
}

func importMIDI(ctx context.Context) midiImportResult {
	path, err := chooseMIDIFile(ctx)
	if err != nil {
		return midiImportResult{err: err}
	}
	events, err := loadMIDI(path)
	return midiImportResult{name: filepath.Base(path), events: events, err: err}
}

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
		midiStatus := systray.AddMenuItem("MIDI · 未导入", "当前曲目及播放状态")
		midiStatus.Disable()
		midiImport := systray.AddMenuItem("导入 MIDI…", "选择 .mid 或 .midi 文件")
		midiPlay := systray.AddMenuItem("播放 MIDI", "从头播放已导入的曲目")
		midiStop := systray.AddMenuItem("停止 MIDI", "立即停止并清空琴键")
		systray.AddSeparator()
		quit := systray.AddMenuItem("退出 ZakoPiano", "关闭钢琴和后台服务")

		go func() {
			var song midiImportResult
			imports := make(chan midiImportResult, 1)
			importing := false
			render := func() {
				p.Lock()
				enabled, capturing, lastError, oscStatus := p.enabled, p.capturing, p.lastError, p.oscStatus
				midiActive, midiError := p.midi != nil, p.midiError
				midiStarted := midiActive && p.midi.begun
				p.Unlock()
				switch {
				case lastError != "":
					status.SetTitle("键盘不可用 · " + lastError)
				case midiStarted:
					status.SetTitle("MIDI 演奏中 · Esc 收琴")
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
				switch {
				case importing:
					midiStatus.SetTitle("MIDI · 正在导入")
				case midiStarted:
					midiStatus.SetTitle("MIDI · 播放中 · " + song.name)
				case midiActive:
					midiStatus.SetTitle("MIDI · 等待 VRChat 开琴")
				case midiError != "":
					midiStatus.SetTitle("MIDI · " + midiError)
				case song.name != "":
					midiStatus.SetTitle("MIDI · " + song.name)
				default:
					midiStatus.SetTitle("MIDI · 未导入")
				}
				if midiActive || importing {
					midiImport.Disable()
				} else {
					midiImport.Enable()
				}
				if len(song.events) == 0 || midiActive || importing {
					midiPlay.Disable()
				} else {
					midiPlay.Enable()
				}
				if midiActive {
					midiStop.Enable()
				} else {
					midiStop.Disable()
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
				case <-midiImport.ClickedCh:
					if importing {
						continue
					}
					importing = true
					render()
					go func() { imports <- importMIDI(ctx) }()
				case result := <-imports:
					importing = false
					p.Lock()
					switch {
					case result.err == nil:
						song = result
						p.midiError = ""
					case !errors.Is(result.err, zenity.ErrCanceled) && !errors.Is(result.err, context.Canceled):
						p.midiError = "导入失败，请查看终端"
						log.Printf("MIDI 导入失败: %v", result.err)
					}
					p.Unlock()
					render()
				case <-midiPlay.ClickedCh:
					p.Lock()
					if !importing {
						p.startMIDI(ctx, song.events)
					}
					p.Unlock()
					render()
				case <-midiStop.ClickedCh:
					p.Lock()
					p.stopMIDI()
					p.Unlock()
					render()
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
