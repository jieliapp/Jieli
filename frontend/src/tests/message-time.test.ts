import { expect, it } from 'vitest';
import { formatMessageTime } from '../lib/components/thread/message-time';

it('uses Shanghai calendar days at midnight and switches to the date after six days', () => {
  const now = Date.parse('2026-12-21T16:01:00Z'); // Dec 22, 00:01 in Shanghai
  const format = (value: string) => formatMessageTime(Date.parse(value), 'en', now);
  expect(format('2026-12-21T16:00:00Z')?.label).toBe('00:00');
  expect(format('2026-12-21T15:59:59Z')?.label).toMatch(/Mon.*23:59/);
  expect(format('2026-12-15T16:00:00Z')?.label).toMatch(/Wed.*00:00/);
  const older = format('2026-12-15T06:01:46Z');
  expect(older?.label).toMatch(/Dec 15.*14:01/);
  expect(older?.title).toMatch(/Tuesday.*2026.*14:01:46.*GMT\+8/);
});

it('localizes the date, includes the year for earlier years, and omits absent times', () => {
  const now = Date.parse('2026-01-10T04:00:00Z');
  expect(formatMessageTime(Date.parse('2025-12-31T06:01:00Z'), 'zh', now)?.label).toMatch(/2025.*12.*31.*14:01/);
  expect(formatMessageTime(undefined, 'zh', now)).toBeNull();
});
