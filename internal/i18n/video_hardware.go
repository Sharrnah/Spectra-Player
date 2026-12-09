package i18n

func init() {
	const toggle = "Hardwarebeschleunigung für Videos"
	const cpu = "Videodekodierung: CPU"
	const gpu = "Videodekodierung: GPU (%s)"
	english[toggle], english[cpu], english[gpu] = "Hardware acceleration for videos", "Video decoding: CPU", "Video decoding: GPU (%s)"
	japanese[toggle], japanese[cpu], japanese[gpu] = "動画のハードウェアアクセラレーション", "動画デコード: CPU", "動画デコード: GPU (%s)"
	korean[toggle], korean[cpu], korean[gpu] = "동영상 하드웨어 가속", "동영상 디코딩: CPU", "동영상 디코딩: GPU (%s)"
	chineseSimplified[toggle], chineseSimplified[cpu], chineseSimplified[gpu] = "视频硬件加速", "视频解码：CPU", "视频解码：GPU (%s)"
	chineseTraditional[toggle], chineseTraditional[cpu], chineseTraditional[gpu] = "影片硬體加速", "影片解碼：CPU", "影片解碼：GPU (%s)"
}
