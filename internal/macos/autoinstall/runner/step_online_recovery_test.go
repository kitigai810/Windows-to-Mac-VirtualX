package runner

import (
	"context"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/Nwflower/reims-go/internal/macos/autoinstall/rules"
	"github.com/Nwflower/reims-go/internal/macos/autoinstall/vision"
)

func TestOnlineRecoveryUsesOCRDiskAndInstallerControls(t *testing.T) {
	eng, err := rules.LoadEngine(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	goodList := `/dev/disk3 (internal, physical):
   #:                       TYPE NAME                    SIZE       IDENTIFIER
   0:      GUID_partition_scheme                        *64.0 GB   disk3`
	mh := &mockHost{
		commandOutputs: map[string]string{
			"ls -ld /Volumes/REIMSHELP/install.sh": "ls: /Volumes/REIMSHELP/install.sh: No such file or directory",
			"diskutil list":                     goodList,
			"diskutil eraseDisk APFS \"Macintosh HD\" GPT disk3": "Started erase on disk3\nFinished erase on disk3\nFormatting Macintosh HD as APFS",
		},
		screens: []mockScreen{
			{rois: map[string]vision.ROIScan{
				"menu_bar": scanText("Terminal Shell Edit", image.Rect(40, 4, 260, 28)),
				"terminal": scanText("-bash-3.2#", image.Rect(100, 100, 900, 300)),
			}},
			{rois: map[string]vision.ROIScan{"body": scanText("macOSを再インストール", image.Rect(400, 250, 800, 310))}},
			{rois: map[string]vision.ROIScan{
				"title_band": scanText("Install macOS", image.Rect(300, 120, 900, 180)),
				"action_bar": scanText("Continue", image.Rect(920, 620, 1080, 660)),
			}},
			{rois: map[string]vision.ROIScan{
				"title_band": scanText("Software License Agreement", image.Rect(300, 120, 900, 180)),
				"action_bar": scanText("Agree", image.Rect(920, 620, 1080, 660)),
			}},
			{rois: map[string]vision.ROIScan{
				"title_band": scanText("Select the disk where you want to install macOS", image.Rect(300, 120, 900, 180)),
				"body":       scanText("Macintosh HD", image.Rect(400, 300, 760, 350)),
				"action_bar": scanText("Continue", image.Rect(920, 620, 1080, 660)),
			}},
			{rois: map[string]vision.ROIScan{
				"title_band": scanText("Select the disk where you want to install macOS", image.Rect(300, 120, 900, 180)),
				"body":       scanText("Macintosh HD", image.Rect(400, 300, 760, 350)),
				"action_bar": scanText("Continue", image.Rect(920, 620, 1080, 660)),
			}},
			{rois: map[string]vision.ROIScan{
				"title_band": scanText("Install macOS", image.Rect(300, 120, 900, 180)),
				"body":       scanText("Macintosh HD", image.Rect(400, 300, 760, 350)),
				"action_bar": scanText("Install", image.Rect(920, 620, 1080, 660)),
			}},
			{appleProg: true},
		},
	}
	cfg := RunConfig{VM: "builtin.guest.macos:online-recovery", Mode: ModeRecoveryOnly, GuestLang: "en-US:0", SLAAccepted: true}
	r, err := New(mh, &mockLocator{host: mh}, eng, t.TempDir(), cfg, Options{DisableSleep: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.stepOfflineTerminal(context.Background(), NewWatchdog(WatchdogConfig{}, time.Now())); err != nil {
		t.Fatal(err)
	}
	if got := r.currentStage(); got != StageInstallWait {
		t.Fatalf("expected installer progress stage, got %q (status=%+v)", got, r.Status())
	}
	wantErase := "diskutil eraseDisk APFS \"Macintosh HD\" GPT disk3\n"
	foundErase, foundOfflineScript := false, false
	for _, text := range mh.typedTexts {
		if text == wantErase {
			foundErase = true
		}
		if strings.Contains(text, "install.sh") && !strings.Contains(text, "ls -ld") {
			foundOfflineScript = true
		}
	}
	if !foundErase || foundOfflineScript {
		t.Fatalf("expected only the OCR-selected disk erase and no offline script, typed=%q", mh.typedTexts)
	}
	if !containsString(mh.keys, "meta_l+q") {
		t.Fatalf("expected Terminal to close before GUI installer, keys=%v", mh.keys)
	}
}

func TestOnlineRecoveryAmbiguousDiskListingPausesWithoutErase(t *testing.T) {
	eng, err := rules.LoadEngine(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ambiguous := `/dev/disk0 (internal, physical):
0: GUID_partition_scheme *64.0 GB disk0
/dev/disk2 (internal, physical):
0: GUID_partition_scheme *80.0 GB disk2`
	mh := &mockHost{
		commandOutputs: map[string]string{
			"ls -ld /Volumes/REIMSHELP/install.sh": "ls: /Volumes/REIMSHELP/install.sh: No such file or directory",
			"diskutil list":                     ambiguous,
		},
		screens: []mockScreen{{rois: map[string]vision.ROIScan{
			"menu_bar": scanText("Terminal Shell Edit", image.Rect(40, 4, 260, 28)),
			"terminal": scanText("-bash-3.2#", image.Rect(100, 100, 900, 300)),
		}}},
	}
	cfg := RunConfig{VM: "builtin.guest.macos:online-ambiguous", Mode: ModeRecoveryOnly, GuestLang: "en-US:0", SLAAccepted: true}
	r, err := New(mh, &mockLocator{host: mh}, eng, t.TempDir(), cfg, Options{DisableSleep: true})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- r.stepOfflineTerminal(ctx, NewWatchdog(WatchdogConfig{}, time.Now())) }()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && r.Status().Status != StatusPausedForUser {
		time.Sleep(time.Millisecond)
	}
	st := r.Status()
	if st.Status != StatusPausedForUser || st.PauseReason != "online_disk_ambiguous" {
		cancel()
		<-done
		t.Fatalf("expected ambiguous disk safety pause, got %+v", st)
	}
	cancel()
	<-done
	for _, text := range mh.typedTexts {
		if strings.Contains(text, "eraseDisk") {
			t.Fatalf("must never erase when diskutil OCR is ambiguous, typed=%q", mh.typedTexts)
		}
	}
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
