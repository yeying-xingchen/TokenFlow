package domain

import "strings"

// retiredPlatformNames contains provider/platform identifiers that must no
// longer be created or used for routing. Keep this separate from the model
// matcher: an aggregator may legitimately expose a model whose name contains
// a retired provider family, while the retired provider itself must remain
// blocked.
var retiredPlatformNames = map[string]struct{}{
	PlatformKimi: {}, PlatformZhipu: {}, PlatformDeepseek: {}, PlatformMiniMax: {},
	"moonshot": {}, "moonshotai": {}, "zhipuai": {}, "zai": {}, "bigmodel": {},
	"qwen": {}, "dashscope": {}, "alibaba": {}, "alibabacloud": {}, "tongyi": {},
	"doubao": {}, "bytedance": {}, "volcengine": {}, "seed": {}, "seedance": {},
	"seedream": {}, "hunyuan": {}, "tencent": {}, "baichuan": {}, "baichuanai": {},
	"ernie": {}, "baidu": {}, "wenxin": {}, "mimo": {}, "xiaomi": {},
	"internlm": {}, "internvl": {}, "stepfun": {}, "iflytek": {}, "xfyun": {},
	"kling": {}, "kuaishou": {}, "kolors": {}, "huawei": {}, "pangu": {},
	"sensenova": {}, "spark": {}, "sparkdesk": {},
}

// IsRetiredPlatform reports whether an identifier belongs to a retired
// domestic-model provider. It intentionally recognizes aliases that may have
// been stored before the provider catalog was removed.
func IsRetiredPlatform(platform string) bool {
	platform = strings.ToLower(strings.TrimSpace(platform))
	if platform == "" {
		return false
	}
	if _, ok := retiredPlatformNames[platform]; ok {
		return true
	}
	return IsRetiredModel(platform)
}

// IsRetiredModelForPlatform applies the retired-model policy with the owning
// platform in view. Ollama Cloud is the one catalog that intentionally hosts
// models from retired provider families (for example qwen3.5); native provider
// platforms and every other gateway still reject those model IDs.
func IsRetiredModelForPlatform(platform, model string) bool {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case PlatformOllamaCloud:
		return false
	default:
		return IsRetiredModel(model)
	}
}

// IsRetiredModel matches model families and provider namespaces on ordinary
// gateways. Match complete names or versioned prefixes, so aliases such as
// "kimiya" and "hybrid" stay available. Check each segment for nested IDs
// like openrouter/moonshotai/kimi-k2:free and models/qwen3-coder.
func IsRetiredModel(model string) bool {
	model = strings.ToLower(strings.TrimSpace(model))
	for part := range strings.FieldsFuncSeq(model, func(r rune) bool {
		return r == '/' || r == ':' || r == '@' || r == '\\'
	}) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		// Bedrock region prefixes (e.g. us.deepseek.r1-v1:0).
		if region, rest, ok := strings.Cut(part, "."); ok {
			switch region {
			case "us", "eu", "apac", "global":
				part = rest
			}
		}
		end := 0
		for end < len(part) && part[end] >= 'a' && part[end] <= 'z' {
			end++
		}
		switch part[:end] {
		case "deepseek", "kimi", "moonshot", "moonshotai", "glm", "chatglm", "zhipu", "zhipuai", "zai", "bigmodel", "thudm",
			"minimax", "minimaxi", "abab", "qwen", "qwq", "qvq", "alibaba", "alibabacloud", "dashscope", "tongyi", "wan", "wanx",
			"doubao", "bytedance", "volcengine", "seedance", "seedream", "hunyuan", "tencent", "baichuan", "baichuanai",
			"ernie", "baidu", "wenxin", "mimo", "xiaomi", "longcat", "meituan", "internlm", "internvl", "stepfun", "step",
			"yi", "ling", "inclusionai", "ring", "bailing", "sparkdesk", "iflytek", "xfyun", "kling", "kuaishou", "kolors",
			"huawei", "pangu", "sensenova", "sensechat", "hunyuanvideo", "hunyuanimage", "maasglm", "seededit", "seedtts", "qwenlong", "qwenvl", "deepseekai", "cogview", "cogvideo":
			return true
		case "k":
			switch part {
			case "k3", "k3-256k", "k3.1-pro", "k3.1-pro-highspeed":
				return true
			}
		case "seed":
			if strings.HasPrefix(part, "seed-1.") || strings.HasPrefix(part, "seed-2.") {
				return true
			}
		case "spark":
			for _, prefix := range []string{"spark-desk", "spark-lite", "spark-pro", "spark-max", "spark-ultra"} {
				if strings.HasPrefix(part, prefix) {
					return true
				}
			}
		case "hy":
			if end < len(part) && part[end] >= '0' && part[end] <= '9' {
				return true
			}
		case "z":
			if part == "z.ai" || part == "z-ai" || strings.HasPrefix(part, "z-image") {
				return true
			}
		case "":
			if part == "01-ai" || part == "01ai" || strings.HasPrefix(part, "零一万物") || strings.HasPrefix(part, "通义") || strings.HasPrefix(part, "豆包") || strings.HasPrefix(part, "智谱") || strings.HasPrefix(part, "混元") || strings.HasPrefix(part, "文心") || strings.HasPrefix(part, "百川") {
				return true
			}
		}
	}
	return false
}
