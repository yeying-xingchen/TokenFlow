import { describe, expect, it } from 'vitest'
import { parseTwoFALoginText } from '../openaiRelogin'

describe('parseTwoFALoginText', () => {
  it('parses dash and comma rows and normalizes email case', () => {
    expect(parseTwoFALoginText('User@Example.com----p1----s1\nother@example.com,p2,s2')).toEqual([
      { email: 'user@example.com', password: 'p1', mfa_secret: 's1' },
      { email: 'other@example.com', password: 'p2', mfa_secret: 's2' }
    ])
  })

  it.each([
    '',
    'invalid',
    'a@example.com----password',
    'a@example.com----p----s\nA@example.com----other----secret',
    Array.from({ length: 101 }, (_, i) => `user${i}@example.com----p----s`).join('\n')
  ])('rejects invalid batches atomically', input => {
    expect(() => parseTwoFALoginText(input)).toThrow('invalid_batch')
  })
})
