<p align="center">
  <strong>日本語</strong> · <a href="./README.en.md">English</a> · <a href="./README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  <img src="./build/assets/logo.svg" width="180" alt="VirtualX ロゴ" />
</p>

<h1 align="center">Windows to Mac VirtualX</h1>

<p align="center"><strong>ウィンドウズで マックを バーチャルで動かそう！</strong></p>

<p align="center">
  Windows上でmacOS仮想マシンを作成・管理する、Reims-Goを基にしたコミュニティフォークです。
</p>

## 概要

VirtualXは、Windows上でmacOSを仮想マシンとして動かすためのデスクトップアプリです。上流の[Reims-Go](https://github.com/Nwflower/Reims-Go)を基に、日本語の案内とVirtualXのブランドを加えています。

Windows Hypervisor Platform（WHPX）を使って仮想マシンを実行します。GPU描画にはVulkan対応のグラフィックス環境と、対応するReims vGPUランタイムが必要です。動作確認の中心はNVIDIA RTXです。

## 動作条件

- 64ビット版Windows 10またはWindows 11
- BIOS/UEFIで有効にしたCPU仮想化と、WindowsのWHPX
- Vulkan対応の独立GPU。NVIDIA RTXを推奨
- メモリ16 GB以上
- システムドライブ以外に空き容量150 GB以上

想定対象はmacOS Tahoe 26とNVIDIA RTXです。ただし、このフォークでの実VM導入とGPUアクセラレーションは未検証です。AMD GPUや内蔵GPUなど、ほかの構成も動作を確認していません。WHPXの有効化にはWindowsの管理者確認が必要です。

## macOSをインストールする

1. VirtualXを起動し、仮想マシン用データフォルダーを選びます。初回起動時はホスト環境を確認し、必要なランタイムを用意します。
2. サイドバーの「＋」から新しい仮想マシンを作成し、インストール元に「オフラインインストーラー」を選びます。
3. 仮想マシンを起動します。Recovery Terminalのキーボードアイコンを押すと、Recovery内でインストールが始まります。
4. Setup Assistantが表示されたらRecoveryモードを終了し、macOSの初期設定を完了します。
5. 仮想マシン画面のGuest Toolsからインストール項目を開き、表示されたコマンドをmacOSのターミナルで実行します。

インストーラーはアプリからAppleの配布元へ接続して取得します。Appleのソフトウェアをこのリポジトリでは配布しません。

## 対応範囲と制限

本フォークは上流Reims-Goのコードと対応ランタイムに依存します。Windows上のWHPX構成を対象とし、すべてのGPU、Windows環境、macOSバージョンでの動作を保証するものではありません。Reims vGPUランタイムは別コンポーネントで、ランタイムの配布・パッケージングも上流プロジェクトが管理します。

ソースは上流に存在するWindows以外の実験的機能も含む場合がありますが、このフォークの主な対象はWindowsです。実機で検証していない構成や機能は未確認として扱ってください。

## ソースからビルドする

Go 1.26以降、Node.js 22、pnpm 10、Wails CLI v2.17.1が必要です。リポジトリのルートで依存関係を用意し、アプリをビルドします。

```powershell
cd frontend
pnpm install
pnpm test
pnpm build
cd ..
wails build
```

フロントエンドの型検査とビルドには`pnpm build`を使います。CI向けのテスト一式はリポジトリルートで次を実行します。

```powershell
node scripts/test.mjs ci
```

Reims vGPUランタイムはこのクライアントとは別にビルド・配布されます。WHPXやGPUドライバーの変更、仮想化機能の有効化、Windowsの再起動を伴う操作は、内容を確認してから実行してください。

## ライセンスと法的注意

macOSのライセンスは、macOSをApple製ハードウェア上で使用する場合に限って認めています。Apple以外のPCでmacOSを仮想化する用途には使用しないでください。macOS、インストーラー、ファームウェアなどAppleの権利物は本プロジェクトで配布しません。利用者自身が各ソフトウェアのライセンスと適用法令を確認してください。

本フォークのライセンスは[Apache-2.0](./LICENSE)です。実行時コンポーネントのライセンス情報は[NOTICE.md](./NOTICE.md)を参照してください。

## 上流への帰属

VirtualXは[ Nwflower/Reims-Go ](https://github.com/Nwflower/Reims-Go)を基にした非公式フォークです。Reims-Goの作者と貢献者、および[reims-vgpu](https://github.com/steelbrain/reims-vgpu)、[Reims vGPU runtime fork](https://github.com/reims-go/reims-vgpu)、[QEMU](https://www.qemu.org/)、[OpenCore](https://github.com/acidanthera/OpenCorePkg)、[Wails](https://wails.io/)の開発者に感謝します。

VirtualXはApple Inc.、Reims-Goの上流作者、またはReims vGPUプロジェクトの公式製品ではありません。macOSはApple Inc.の商標です。
