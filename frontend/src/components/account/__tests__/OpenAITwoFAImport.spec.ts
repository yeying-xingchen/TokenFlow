import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import OpenAITwoFAImport from '../OpenAITwoFAImport.vue'
import { deleteTwoFALogin, getCredentialEncryption, getReloginConfig, getTwoFALogin, saveReloginConfig, startTwoFALogin } from '@/api/admin/openaiRelogin'

vi.mock('vue-i18n', async original => ({ ...await original<typeof import('vue-i18n')>(), useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/api/admin/openaiRelogin', async original => ({
  ...await original<typeof import('@/api/admin/openaiRelogin')>(),
  getReloginConfig: vi.fn(), saveReloginConfig: vi.fn(), getCredentialEncryption: vi.fn(),
  startTwoFALogin: vi.fn(), getTwoFALogin: vi.fn(), deleteTwoFALogin: vi.fn(),
}))
enableAutoUnmount(afterEach)

beforeEach(() => {
  vi.resetAllMocks()
  vi.mocked(getReloginConfig).mockResolvedValue({ relogin_endpoint: 'https://relogin.example/api/v1/relogin', relogin_headers: { 'X-Test': '1' } })
  vi.mocked(getCredentialEncryption).mockResolvedValue({ configured: true, source: 'server_config' })
  vi.mocked(saveReloginConfig).mockImplementation(async config => config)
  vi.mocked(startTwoFALogin).mockImplementation(async entry => ({ id: entry.email, status: 'running' }))
  vi.mocked(getTwoFALogin).mockImplementation(async id => ({ id, status: 'succeeded', credential: { access_token: `access-${id}` } }))
  vi.mocked(deleteTwoFALogin).mockResolvedValue()
})

async function begin(wrapper: ReturnType<typeof mount>, input: string) {
  await flushPromises()
  await wrapper.get('textarea').setValue(input)
  await wrapper.get('[data-testid="two-fa-start"]').trigger('click')
  await flushPromises()
}

describe('OpenAI 2FA batch import', () => {
  it('imports every account and retries creation without another login', async () => {
    const importCredential = vi.fn().mockResolvedValueOnce('created').mockRejectedValueOnce(new Error('hidden'))
    const wrapper = mount(OpenAITwoFAImport, { props: { importCredential } })
    await begin(wrapper, 'a@example.com----p1----s1\nb@example.com----p2----s2')
    expect(importCredential).toHaveBeenCalledTimes(2)
    expect(startTwoFALogin).toHaveBeenCalledTimes(2)
    expect(wrapper.text()).toContain('openaiRelogin.twoFA.states.created')
    expect(wrapper.text()).toContain('openaiRelogin.twoFA.states.importFailed')
    expect(wrapper.text()).not.toContain('hidden')
    importCredential.mockResolvedValueOnce('created')
    await wrapper.get('[data-testid="two-fa-start"]').trigger('click')
    await flushPromises()
    expect(importCredential).toHaveBeenCalledTimes(3)
    expect(startTwoFALogin).toHaveBeenCalledTimes(2)
    expect(wrapper.emitted('busy')).toEqual([[true], [false], [true], [false]])
  })

  it('rejects malformed and duplicate rows before any request', async () => {
    const importCredential = vi.fn()
    const wrapper = mount(OpenAITwoFAImport, { props: { importCredential } })
    await begin(wrapper, 'A@example.com----p----s\na@example.com----other----secret')
    expect(wrapper.get('[role="alert"]').text()).toContain('invalid')
    expect(startTwoFALogin).not.toHaveBeenCalled()
    expect(importCredential).not.toHaveBeenCalled()
  })

  it('resumes a job after a polling failure instead of starting another login', async () => {
    const importCredential = vi.fn().mockResolvedValue('created')
    vi.mocked(getTwoFALogin).mockRejectedValueOnce(new Error('network'))
    const wrapper = mount(OpenAITwoFAImport, { props: { importCredential } })
    await begin(wrapper, 'a@example.com----p----s')
    await wrapper.get('[data-testid="two-fa-start"]').trigger('click')
    await flushPromises()
    expect(startTwoFALogin).toHaveBeenCalledTimes(1)
    expect(importCredential).toHaveBeenCalledTimes(1)
  })

  it('stops active logins without importing queued rows', async () => {
    vi.useFakeTimers()
    try {
      vi.mocked(getTwoFALogin).mockImplementation(async id => ({ id, status: 'running' }))
      const importCredential = vi.fn()
      const wrapper = mount(OpenAITwoFAImport, { props: { importCredential } })
      await begin(wrapper, 'a@example.com----p----s\nb@example.com----p----s\nc@example.com----p----s\nd@example.com----p----s')
      await wrapper.get('[data-testid="two-fa-stop"]').trigger('click')
      await vi.advanceTimersByTimeAsync(1500)
      await flushPromises()
      expect(deleteTwoFALogin).toHaveBeenCalledTimes(3)
      expect(importCredential).not.toHaveBeenCalled()
      expect(startTwoFALogin).toHaveBeenCalledTimes(3)
    } finally {
      vi.useRealTimers()
    }
  })

  it('saves the administrator-owned relogin endpoint', async () => {
    const wrapper = mount(OpenAITwoFAImport, { props: { importCredential: vi.fn() } })
    await flushPromises()
    await wrapper.get('summary').trigger('click')
    await wrapper.get('#two-fa-relogin-endpoint').setValue('https://owned.example/api/v1/relogin')
    expect(wrapper.get('[data-testid="two-fa-start"]').attributes('disabled')).toBeDefined()
    await wrapper.get('details button').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="two-fa-start"]').attributes('disabled')).toBeUndefined()
    expect(saveReloginConfig).toHaveBeenCalledWith({
      relogin_endpoint: 'https://owned.example/api/v1/relogin',
      relogin_headers: { 'X-Test': '1' }
    })
  })
})
