import { describe, expect, it } from 'vitest'
import { isAvailableModel, isRetiredModel, isRetiredModelForPlatform, isRetiredPlatform } from '../retiredModels'

describe('retired model discovery', () => {
  it.each([
    'openrouter/moonshotai/kimi-k2:free', 'models/Qwen3-Coder', 'us.deepseek.r1-v1:0',
    'opencode/GLM-5.3', 'vendor@hy4', 'vendor\\MiniMax-M3', '01-ai/alias', 'z.ai/alias',
    'k3', 'K3-256K', ' K3.1-Pro ', 'vendor/k3.1-pro-highspeed', 'cogview-3', 'cogvideo',
    'spark-desk-v4.0', 'spark-lite', 'spark-pro', 'spark-max', 'spark-ultra',
    'seed-1.6', 'seed-2.0-pro', 'seedance-1.0', 'seedream-4', '通义千问', '混元',
  ])('excludes %s from recommendations', model => {
    expect(isRetiredModel(model)).toBe(true)
    expect(isAvailableModel(model)).toBe(false)
  })

  it.each([
    'gpt-5.3-codex-spark', 'muse-spark-1.3-contributor', 'gpt-oss:120b', 'hybrid',
    'kimiya', 'global.anthropic.claude-sonnet-5', 'k3-preview', 'k3.1-pro-preview',
    'seed-10.0', 'seed', 'spark', 'vendor/alias', 'gemma4:31b',
  ])('keeps unrelated model %s', model => {
    expect(isAvailableModel(model)).toBe(true)
  })

  it('recognizes the retired Spark platform independently of model aliases', () => {
    expect(isRetiredPlatform(' Spark ')).toBe(true)
    expect(isRetiredPlatform('opencode_go')).toBe(false)
  })

  it('keeps aggregator-hosted domestic family names available', () => {
    expect(isRetiredModelForPlatform('ollama_cloud', 'qwen3.5:397b')).toBe(false)
    expect(isRetiredModelForPlatform('opencode_go', 'qwen3.8-max')).toBe(true)
    expect(isRetiredModelForPlatform('openai', 'qwen3.5:397b')).toBe(true)
  })
})
