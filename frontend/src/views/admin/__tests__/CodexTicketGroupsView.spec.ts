import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import CodexTicketGroupsView from '../CodexTicketGroupsView.vue'

const api = vi.hoisted(() => ({ getAllIncludingInactive: vi.fn(), update: vi.fn() }))
const app = vi.hoisted(() => ({ showSuccess: vi.fn(), showError: vi.fn() }))
vi.mock('@/api/admin/groups', () => api)
vi.mock('@/stores/app', () => ({ useAppStore: () => app }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<main><slot /></main>' } }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

const group = { id: 1, name: 'Alpha', platform: 'openai', status: 'active', codex_ticket_enabled: false }
async function render() {
  const wrapper = mount(CodexTicketGroupsView, { global: { stubs: { RouterLink: true } } })
  await flushPromises()
  return wrapper
}

describe('Codex ticket group preferences', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    api.getAllIncludingInactive.mockResolvedValue([
      { ...group },
      { ...group, id: 2, name: 'Beta', status: 'inactive', codex_ticket_enabled: true },
      { ...group, id: 3, name: 'Gamma', platform: 'anthropic' }
    ])
  })

  it('includes inactive OpenAI groups and combines status and search filters', async () => {
    const wrapper = await render()
    expect(wrapper.findAll('[role=switch]')).toHaveLength(2)
    expect(wrapper.text()).toContain('admin.groups.codexTicket.inactive')
    expect(wrapper.text()).not.toContain('Gamma')
    await wrapper.findAll('[aria-pressed]')[1].trigger('click')
    expect(wrapper.text()).not.toContain('Alpha')
    expect(wrapper.get('[role=switch]').attributes('aria-checked')).toBe('true')
    await wrapper.get('input').setValue('alpha')
    expect(wrapper.text()).toContain('admin.groups.codexTicket.noMatches')
    await wrapper.get('input').setValue('#2')
    expect(wrapper.text()).toContain('Beta')
    wrapper.unmount()
  })

  it('sends only the setting, locks the pending row and waits for confirmation', async () => {
    let confirm!: (value: unknown) => void
    api.update.mockImplementationOnce(() => new Promise(resolve => { confirm = resolve }))
    const wrapper = await render()
    const [first, second] = wrapper.findAll('[role=switch]')
    await first.trigger('click')
    expect(api.update).toHaveBeenCalledWith(1, { codex_ticket_enabled: true })
    expect(first.attributes('aria-checked')).toBe('false')
    expect(first.attributes('disabled')).toBeDefined()
    expect(second.attributes('disabled')).toBeUndefined()
    confirm({ ...group, codex_ticket_enabled: true })
    await flushPromises()
    expect(first.attributes('aria-checked')).toBe('true')
    expect(app.showSuccess).toHaveBeenCalledOnce()
    wrapper.unmount()
  })

  it('retains the last confirmed state on failure or incompatible responses', async () => {
    api.update.mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce({ id: 1 })
    const wrapper = await render()
    const toggle = wrapper.get('[role=switch]')
    for (const message of ['admin.groups.failedToUpdate', 'admin.groups.codexTicket.unsupported']) {
      await toggle.trigger('click')
      await flushPromises()
      expect(app.showError).toHaveBeenLastCalledWith(message)
      expect(toggle.attributes('aria-checked')).toBe('false')
      expect(toggle.attributes('disabled')).toBeUndefined()
    }
    expect(app.showSuccess).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('does not present an older backend as all switches off', async () => {
    api.getAllIncludingInactive.mockResolvedValueOnce([{ ...group, codex_ticket_enabled: undefined }])
    const wrapper = await render()
    expect(wrapper.get('[role=alert]').text()).toContain('admin.groups.codexTicket.unsupported')
    expect(wrapper.find('[role=switch]').exists()).toBe(false)
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(wrapper.findAll('[role=switch]')).toHaveLength(2)
    wrapper.unmount()
  })
})
