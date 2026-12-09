package i18n

func init() {
	keys := []string{"Zum Videobild wechseln", "Zum Shader wechseln", "Tonspur", "Spur %d", "Untertitel konnten nicht geladen werden"}
	for _, loc := range []struct {
		dict map[string]string
		text []string
	}{
		{english, []string{"Switch to video", "Switch to shaders", "Audio track", "Track %d", "Could not load subtitles"}},
		{japanese, []string{"動画に切り替え", "シェーダーに切り替え", "音声トラック", "トラック %d", "字幕を読み込めませんでした"}},
		{korean, []string{"동영상으로 전환", "셰이더로 전환", "오디오 트랙", "트랙 %d", "자막을 불러올 수 없습니다"}},
		{chineseSimplified, []string{"切换到视频", "切换到着色器", "音轨", "轨道 %d", "无法加载字幕"}},
		{chineseTraditional, []string{"切換到影片", "切換到著色器", "音軌", "軌道 %d", "無法載入字幕"}},
	} {
		for i, key := range keys {
			loc.dict[key] = loc.text[i]
		}
	}
}
