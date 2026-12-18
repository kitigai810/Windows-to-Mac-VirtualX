package runner

import (
	"context"
	"image"
	"strings"

	"github.com/Nwflower/reims-go/internal/macos/autoinstall/rules"
	"github.com/Nwflower/reims-go/internal/macos/autoinstall/vision"
)

var (
	recoveryReinstallLabels = []string{"Reinstall macOS", "重新安装 macOS", "重新安裝 macOS", "macOSを再インストール"}
	onlineContinueLabels    = []string{"Continue", "继续", "繼續", "続ける"}
	onlineAgreeLabels       = []string{"Agree", "同意", "同意する", "同意します"}
	onlineInstallLabels     = []string{"Install", "安装", "安裝", "インストール"}
	macintoshHDLabels       = []string{"Macintosh HD"}
)

// stepOnlineRecoveryInstaller handles the no-REIMSHELP Recovery path. Commands
// are entered only after a confirmed shell prompt, and destructive disk input
// is derived exclusively from an unambiguous, blank diskutil list OCR result.
func (r *Runner) stepOnlineRecoveryInstaller(ctx context.Context) error {
	if !r.cfg.SLAAccepted {
		return r.pauseAndWaitResume(ctx, "sla_not_accepted", "Apple使用許諾への明示的な同意が未確認のため、インストーラを進めません", "")
	}
	if err := r.waitIfPaused(ctx); err != nil {
		return err
	}
	r.setState(ctx, StageOfflineTerminal, StatusRunning, "オンラインRecoveryの仮想ディスク一覧を確認しています", "")
	if _, err := r.host.TypeText(ctx, r.cfg.VM, "diskutil list\n"); err != nil {
		return err
	}
	listText, err := r.waitTerminalUntil(ctx, 5, func(text string) bool {
		_, ok := rules.ParseBlankInternalPhysicalDisk(text)
		return ok || looksLikeDiskutilListing(text)
	})
	if err != nil {
		return err
	}
	disk, ok := rules.ParseBlankInternalPhysicalDisk(listText)
	if !ok {
		return r.pauseAndWaitResume(ctx, "online_disk_ambiguous", "diskutil listのOCRから、唯一の30GB以上の空の内部物理ディスクを確認できません。画面を確認してください", listText)
	}
	if err := r.waitIfPaused(ctx); err != nil {
		return err
	}
	command := "diskutil eraseDisk APFS \"Macintosh HD\" GPT " + disk + "\n"
	r.recordRule("recovery.online_disk_identified")
	r.setState(ctx, StageOfflineTerminal, StatusRunning, "確認済みの空ディスクをAPFSとして初期化しています", "")
	if _, err := r.host.TypeText(ctx, r.cfg.VM, command); err != nil {
		return err
	}
	finishedText, err := r.waitTerminalUntil(ctx, 8, func(text string) bool {
		return rules.MatchPhrase(text, "Finished erase on "+disk, true)
	})
	if err != nil {
		return err
	}
	if !rules.MatchPhrase(finishedText, "Finished erase on "+disk, true) ||
		!rules.MatchPhrase(finishedText, "Macintosh HD", true) {
		return r.pauseAndWaitResume(ctx, "online_disk_erase_unconfirmed", "ディスク初期化の完了をOCRで確認できません。Terminalを確認してください", finishedText)
	}
	r.recordRule("recovery.online_disk_erased")
	if err := r.waitIfPaused(ctx); err != nil {
		return err
	}
	if err := r.host.KeyPress(ctx, r.cfg.VM, "q", "meta_l"); err != nil {
		return err
	}
	return r.driveOnlineInstaller(ctx)
}

func looksLikeDiskutilListing(text string) bool {
	return strings.Contains(strings.ToLower(text), "/dev/disk") && strings.Contains(text, "#:")
}

// waitTerminalUntil waits for visible Terminal OCR to match a predicate while
// retaining the last OCR text for a safe pause diagnostic.
func (r *Runner) waitTerminalUntil(ctx context.Context, checks int, done func(string) bool) (string, error) {
	var last string
	for i := 0; i < checks; i++ {
		if err := r.waitIfPaused(ctx); err != nil {
			return last, err
		}
		if err := r.sleep(ctx, r.opts.PostActionWait); err != nil {
			return last, err
		}
		img, meta, err := r.captureFull(ctx)
		if err != nil {
			return last, err
		}
		if meta.Blank || img == nil {
			continue
		}
		scan, err := r.locator.ScanROI(ctx, img, "terminal", nil)
		if err != nil {
			return last, err
		}
		last = scan.Text
		if done(last) && terminalLooksReady(last) {
			return last, nil
		}
	}
	return last, nil
}

// driveOnlineInstaller recognizes only known Recovery/installer screens. Any
// unrecognized page pauses for a person instead of guessing a click target.
func (r *Runner) driveOnlineInstaller(ctx context.Context) error {
	targetSelected := false
	for i := 0; i < 16; i++ {
		if err := r.waitIfPaused(ctx); err != nil {
			return err
		}
		img, meta, err := r.captureFull(ctx)
		if err != nil {
			if strings.Contains(err.Error(), "vm_not_running") {
				r.setState(ctx, StageInstallWait, StatusRunning, "Installer rebooting into macOS install stage", "")
				return nil
			}
			return err
		}
		if meta.Blank || vision.DetectAppleProgress(img) {
			r.setState(ctx, StageInstallWait, StatusRunning, "macOS installation started", "")
			return nil
		}
		menuScan, _ := r.locator.ScanROI(ctx, img, "menu_bar", nil)
		bodyScan, _ := r.locator.ScanROI(ctx, img, "body", nil)
		titleScan, _ := r.locator.ScanROI(ctx, img, "title_band", nil)
		actionScan, _ := r.locator.ScanROI(ctx, img, "action_bar", nil)
		modalScan, _ := r.locator.ScanROI(ctx, img, "modal", nil)
		fullText := strings.Join([]string{menuScan.Text, titleScan.Text, bodyScan.Text, actionScan.Text, modalScan.Text}, "\n")
		if kw, danger := rules.DetectHighRiskKeyword(fullText); danger {
			return r.pauseAndWaitResume(ctx, "online_installer_safety_stop:"+kw, "オンラインインストーラの安全確認で停止しました（"+kw+"）", fullText)
		}

		// The Recovery home screen is the only page where the main reinstall
		// label is clicked; other installer controls must be OCR-confirmed below.
		if _, pt, found := rules.FindHit(bodyScan.Lines, recoveryReinstallLabels, true); found {
			if err := r.clickOnImage(ctx, img, pt); err != nil {
				return err
			}
			r.recordRule("recovery.online_reinstall_selected")
			if err := r.sleep(ctx, r.opts.PostActionWait); err != nil {
				return err
			}
			continue
		}

		knownInstaller := isOnlineInstallerPage(fullText)
		if !knownInstaller {
			return r.pauseAndWaitResume(ctx, "online_installer_unknown_page", "オンラインmacOSインストーラの既知画面をOCRで確認できません。画面を確認してください", fullText)
		}

		if _, pt, found := findOCRHit(actionScan, modalScan, onlineAgreeLabels); found {
			if !r.cfg.SLAAccepted {
				return r.pauseAndWaitResume(ctx, "sla_not_accepted", "Apple使用許諾への同意が未確認のためAgreeを実行しません", fullText)
			}
			if err := r.clickOnImage(ctx, img, pt); err != nil {
				return err
			}
			r.recordRule("recovery.online_sla_agreed")
			if err := r.sleep(ctx, r.opts.PostActionWait); err != nil {
				return err
			}
			continue
		}

		if _, pt, found := findOCRHit(actionScan, vision.ROIScan{}, onlineInstallLabels); found && strings.Contains(strings.ToLower(fullText), "macintosh hd") {
			if err := r.clickOnImage(ctx, img, pt); err != nil {
				return err
			}
			r.recordRule("recovery.online_install_confirmed")
			if err := r.sleep(ctx, r.opts.PostActionWait); err != nil {
				return err
			}
			continue
		}

		if !targetSelected && hasMacintoshHDTarget(bodyScan.Text) && isDiskSelectionPage(fullText) {
			_, pt, _ := rules.FindHit(bodyScan.Lines, macintoshHDLabels, true)
			if err := r.clickOnImage(ctx, img, pt); err != nil {
				return err
			}
			targetSelected = true
			r.recordRule("recovery.online_target_selected")
			if err := r.sleep(ctx, r.opts.PostActionWait); err != nil {
				return err
			}
			continue
		}

		if _, pt, found := findOCRHit(actionScan, modalScan, onlineContinueLabels); found {
			if err := r.clickOnImage(ctx, img, pt); err != nil {
				return err
			}
			r.recordRule("recovery.online_continue")
			if err := r.sleep(ctx, r.opts.PostActionWait); err != nil {
				return err
			}
			continue
		}
		return r.pauseAndWaitResume(ctx, "online_installer_control_missing", "既知のインストーラ画面でContinue/Agree/InstallをOCR認識できません。画面を確認してください", fullText)
	}
	return r.pauseAndWaitResume(ctx, "online_installer_step_limit", "オンラインインストーラの画面遷移上限に達しました。画面を確認してください", "")
}

func findOCRHit(a, b vision.ROIScan, labels []string) (string, image.Point, bool) {
	if label, pt, ok := rules.FindHit(a.Lines, labels, true); ok {
		return label.Text, pt, true
	}
	label, pt, ok := rules.FindHit(b.Lines, labels, true)
	return label.Text, pt, ok
}

func hasMacintoshHDTarget(text string) bool {
	return rules.MatchPhrase(text, "Macintosh HD", true)
}

func isDiskSelectionPage(text string) bool {
	lower := strings.ToLower(text)
	for _, phrase := range []string{"select the disk", "select a disk", "destination", "where do you want to install", "インストール先", "ディスクを選択", "インストールするディスク"} {
		if strings.Contains(lower, strings.ToLower(phrase)) {
			return true
		}
	}
	return false
}

func isOnlineInstallerPage(text string) bool {
	lower := strings.ToLower(text)
	for _, phrase := range []string{
		"install macos", "reinstall macos", "macosをインストール", "macosを再インストール",
		"software license agreement", "terms and conditions", "使用許諾契約", "ソフトウェア使用許諾",
		"select the disk", "select a disk", "destination", "where do you want to install", "インストール先", "ディスクを選択", "インストールするディスク",
		"macintosh hd",
	} {
		if strings.Contains(lower, strings.ToLower(phrase)) {
			return true
		}
	}
	return false
}
