import type { Locale } from '$lib/i18n';

const timeZone = 'Asia/Shanghai';
const calendar = new Intl.DateTimeFormat('sv-SE', { timeZone, dateStyle: 'short' });
const dayMs = 86_400_000;

function formatters(locale: string) {
  const clock = { timeZone, hour: '2-digit', minute: '2-digit', hourCycle: 'h23' } as const;
  return {
    today: new Intl.DateTimeFormat(locale, clock),
    weekday: new Intl.DateTimeFormat(locale, { ...clock, weekday: 'short' }),
    date: new Intl.DateTimeFormat(locale, { ...clock, month: 'short', day: 'numeric' }),
    year: new Intl.DateTimeFormat(locale, { ...clock, year: 'numeric', month: 'short', day: 'numeric' }),
    full: new Intl.DateTimeFormat(locale, {
      ...clock, weekday: 'long', year: 'numeric', month: 'long', day: 'numeric',
      second: '2-digit', timeZoneName: 'shortOffset'
    })
  };
}

const formats = { en: formatters('en-US'), zh: formatters('zh-CN') };

export function formatMessageTime(timestamp: unknown, locale: Locale, now = Date.now()) {
  if (typeof timestamp !== 'number' || timestamp <= 0) return null;
  const date = new Date(timestamp);
  if (!Number.isFinite(date.getTime())) return null;

  const messageDay = calendar.format(date);
  const today = calendar.format(now);
  const age = (Date.parse(today) - Date.parse(messageDay)) / dayMs;
  const format = formats[locale];
  const label = age === 0 ? format.today
    : age > 0 && age < 7 ? format.weekday
    : messageDay.slice(0, 4) === today.slice(0, 4) ? format.date : format.year;
  return { label: label.format(date), title: format.full.format(date), iso: date.toISOString() };
}
