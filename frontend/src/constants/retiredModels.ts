// Discovery and configuration only. Historical usage and saved records keep
// their original identifiers, including models no longer served by the gateway.
const retiredFamilies = new Set([
  'deepseek', 'kimi', 'moonshot', 'moonshotai', 'glm', 'chatglm', 'zhipu', 'zhipuai', 'zai', 'bigmodel', 'thudm',
  'minimax', 'minimaxi', 'abab', 'qwen', 'qwq', 'qvq', 'alibaba', 'alibabacloud', 'dashscope', 'tongyi', 'wan', 'wanx',
  'doubao', 'bytedance', 'volcengine', 'seedance', 'seedream', 'hunyuan', 'tencent', 'baichuan', 'baichuanai',
  'ernie', 'baidu', 'wenxin', 'mimo', 'xiaomi', 'longcat', 'meituan', 'internlm', 'internvl', 'stepfun', 'step',
  'yi', 'ling', 'inclusionai', 'ring', 'bailing', 'sparkdesk', 'iflytek', 'xfyun', 'kling', 'kuaishou', 'kolors',
  'huawei', 'pangu', 'sensenova', 'sensechat', 'hunyuanvideo', 'hunyuanimage', 'maasglm', 'seededit', 'seedtts',
  'qwenlong', 'qwenvl', 'deepseekai', 'cogview', 'cogvideo'
])

const retiredPlatformNames = new Set([
  'kimi', 'zhipu', 'deepseek', 'minimax', 'moonshot', 'moonshotai', 'zhipuai', 'zai', 'bigmodel',
  'qwen', 'dashscope', 'alibaba', 'alibabacloud', 'tongyi', 'doubao', 'bytedance', 'volcengine',
  'seed', 'seedance', 'seedream', 'hunyuan', 'tencent', 'baichuan', 'baichuanai', 'ernie', 'baidu',
  'wenxin', 'mimo', 'xiaomi', 'internlm', 'internvl', 'stepfun', 'iflytek', 'xfyun', 'kling',
  'kuaishou', 'kolors', 'huawei', 'pangu', 'sensenova', 'spark', 'sparkdesk'
])

// Match backend/internal/domain/retired_models.go, including bare Kimi Code IDs.
const retiredAliases = new Set(['k3', 'k3-256k', 'k3.1-pro', 'k3.1-pro-highspeed', 'z.ai', 'z-ai', '01-ai', '01ai'])

// Match complete provider/family names in namespaced IDs, e.g. models/qwen3.
// Keep unrelated aliases such as kimiya, hybrid and gpt-5.3-codex-spark.
export function isRetiredModel(model?: string | null): boolean {
  if (!model) return false
  return model.toLowerCase().split(/[/\\:@]/).some(segment => {
    const part = segment.trim().replace(/^(us|eu|apac|global)\./, '')
    const family = part.match(/^[a-z]+/)?.[0]
    return (family !== undefined && retiredFamilies.has(family)) || retiredAliases.has(part) ||
      /^(?:hy\d|z-image|spark-(?:desk|lite|pro|max|ultra)|seed-[12]\.|零一万物|通义|豆包|智谱|混元|文心|百川)/.test(part)
  })
}

/** Apply the retirement filter with the owning platform in view. Ollama Cloud
 * intentionally hosts some model families whose native providers were removed. */
export function isRetiredModelForPlatform(platform: string | null | undefined, model?: string | null): boolean {
  const normalizedPlatform = platform?.trim().toLowerCase() ?? ''
  if (normalizedPlatform === 'ollama_cloud') return false
  return isRetiredModel(model)
}

export function isRetiredPlatform(platform?: string | null): boolean {
  const normalized = platform?.trim().toLowerCase() ?? ''
  return retiredPlatformNames.has(normalized) || isRetiredModel(normalized)
}

export function isAvailableModel(model: string): boolean {
  return !isRetiredModel(model)
}

// Keep saved mappings readable and editable without silently deleting entries.
// An empty mapping means unrestricted access, so reject new retired entries
// rather than filtering them out of a submitted allowlist.
export function addsRetiredMapping(mapping: unknown, saved?: unknown, legacyWhitelist?: unknown): boolean {
  if (!mapping || typeof mapping !== 'object') return false
  const previous = saved && typeof saved === 'object' ? saved as Record<string, unknown> : {}
  return Object.entries(mapping).some(([from, to]) => {
    if (typeof to !== 'string' || (!isRetiredModel(from) && !isRetiredModel(to))) return false
    if (previous[from] === to) return false
    return !(from === to && Array.isArray(legacyWhitelist) && legacyWhitelist.includes(from))
  })
}
