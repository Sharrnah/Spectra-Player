package i18n

func init() {
	for _, loc := range []struct {
		m                                map[string]string
		title, off, sidecar, unsupported string
	}{
		{english, "Subtitles", "Subtitles off", "External subtitles: %s", "%s (unsupported)"},
		{japanese, "字幕", "字幕をオフ", "外部字幕: %s", "%s（非対応）"},
		{korean, "자막", "자막 끄기", "외부 자막: %s", "%s (미지원)"},
		{chineseSimplified, "字幕", "关闭字幕", "外部字幕：%s", "%s（不支持）"},
		{chineseTraditional, "字幕", "關閉字幕", "外部字幕：%s", "%s（不支援）"},
	} {
		loc.m["Untertitel"] = loc.title
		loc.m["Untertitel aus"] = loc.off
		loc.m["Externe Untertitel: %s"] = loc.sidecar
		loc.m["%s (nicht unterstützt)"] = loc.unsupported
	}
}
