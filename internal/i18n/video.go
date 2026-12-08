package i18n

func init() {
	const fullscreen = "Video läuft im separaten Fenster."
	english[fullscreen] = "Video is playing in the separate window."
	japanese[fullscreen] = "別のウィンドウで動画を再生中です。"
	korean[fullscreen] = "별도의 창에서 동영상을 재생 중입니다."
	chineseSimplified[fullscreen] = "正在单独的窗口中播放视频。"
	chineseTraditional[fullscreen] = "正在獨立的視窗中播放影片。"
	const openWindow = "Video in separatem Fenster öffnen"
	const openFullscreen = "Video im Vollbild öffnen"
	for _, loc := range []struct {
		m                  map[string]string
		window, fullscreen string
	}{
		{english, "Open video in a separate window", "Open video fullscreen"},
		{japanese, "動画を別ウィンドウで開く", "動画を全画面で開く"},
		{korean, "동영상을 별도 창에서 열기", "동영상을 전체 화면으로 열기"},
		{chineseSimplified, "在独立窗口中打开视频", "全屏打开视频"},
		{chineseTraditional, "在獨立視窗中開啟影片", "全螢幕開啟影片"},
	} {
		loc.m[openWindow] = loc.window
		loc.m[openFullscreen] = loc.fullscreen
	}
	for _, loc := range []struct {
		m                                 map[string]string
		maximize, restore, visuals, video string
	}{
		{english, "Maximize window", "Restore window", "Open visuals maximized", "Open video maximized"},
		{japanese, "ウィンドウを最大化", "ウィンドウを元に戻す", "ビジュアライザーを最大化して開く", "動画を最大化して開く"},
		{korean, "창 최대화", "창 복원", "시각화를 최대화하여 열기", "동영상을 최대화하여 열기"},
		{chineseSimplified, "最大化窗口", "还原窗口", "最大化打开可视化窗口", "最大化打开视频窗口"},
		{chineseTraditional, "最大化視窗", "還原視窗", "最大化開啟視覺化視窗", "最大化開啟影片視窗"},
	} {
		loc.m["Fenster maximieren"] = loc.maximize
		loc.m["Fenster wiederherstellen"] = loc.restore
		loc.m["Visuals maximiert öffnen"] = loc.visuals
		loc.m["Video maximiert öffnen"] = loc.video
	}
	const mode = "Videobild anzeigen"
	const opening = "Video wird geladen …"
	const tools = "Video-Werkzeuge fehlen. Entpacke die gesamte Spectra-Player-ZIP inklusive des Ordners video-tools."
	const failed = "Videobild nicht verfügbar. Im Visuals-Menü zum Shader wechseln."
	for _, loc := range []struct {
		m                            map[string]string
		mode, opening, failed, tools string
	}{
		{english, "Show video instead of shader", "Loading video…", "Video unavailable. Switch to shaders in the Visuals menu.", "Video tools are missing. Extract the entire Spectra Player ZIP, including the video-tools folder."},
		{japanese, "シェーダーの代わりに動画を表示", "動画を読み込み中…", "動画を表示できません。ビジュアルメニューでシェーダーに切り替えてください。", "動画ツールが見つかりません。video-tools フォルダーを含め、Spectra Player の ZIP 全体を展開してください。"},
		{korean, "셰이더 대신 동영상 표시", "동영상 불러오는 중…", "동영상을 표시할 수 없습니다. 비주얼 메뉴에서 셰이더로 전환하세요.", "동영상 도구가 없습니다. video-tools 폴더를 포함하여 Spectra Player ZIP 전체를 압축 해제하세요."},
		{chineseSimplified, "显示视频而非着色器", "正在加载视频…", "无法显示视频。请在视觉效果菜单中切换到着色器。", "缺少视频工具。请解压整个 Spectra Player ZIP 文件，包括 video-tools 文件夹。"},
		{chineseTraditional, "顯示影片而非著色器", "正在載入影片…", "無法顯示影片。請在視覺效果選單中切換到著色器。", "缺少影片工具。請解壓縮整個 Spectra Player ZIP 檔案，包括 video-tools 資料夾。"},
	} {
		loc.m[mode] = loc.mode
		loc.m[opening] = loc.opening
		loc.m[failed] = loc.failed
		loc.m[tools] = loc.tools
	}
}
