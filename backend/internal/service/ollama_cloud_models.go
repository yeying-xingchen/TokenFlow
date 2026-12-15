package service

// DefaultOllamaCloudModelIDs 是 Ollama Cloud 实测目录中仍可用的模型。供分组默认模型列表、
// composite 候选与 /v1/models 末尾兜底使用；条目均可被计费价目命中
// （见 ollama_cloud_pricing_test.go 的逐名钉测）。
//
// 前端同源静态表：frontend/src/composables/useModelWhitelist.ts 的
// getModelsByPlatform 'ollama_cloud' case 必须与这里保持同一集合，
// 两侧各有测试钉住（ollama_cloud_models_test.go / useModelWhitelist.spec.ts），
// 改动任一侧须同步另一侧。
func DefaultOllamaCloudModelIDs() []string {
	return []string{
		"nemotron-3-super",
		"gpt-oss:120b",
		"mistral-large-3:675b",
		"gpt-oss:20b",
		"nemotron-3-nano:30b",
		"gemma4:31b",
		"nemotron-3-ultra",
	}
}
