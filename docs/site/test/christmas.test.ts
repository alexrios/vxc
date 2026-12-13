import { expect, test } from 'bun:test';
import { readFileSync } from 'node:fs';
import { platformScript } from '../src/platform';
import { runInNewContext } from 'node:vm';

const script = readFileSync(new URL('../public/platform.js', import.meta.url), 'utf8');

function flagsAt(date: string, search = '', mode?: string) {
  const dataset: Record<string, string> = {};
  runInNewContext(platformScript(script, mode), {
    document: {
      documentElement: {
        dataset,
        toggleAttribute(name: string, enabled: boolean) {
          expect(name).toBe('data-christmas');
          if (enabled) dataset.christmas = '';
          else delete dataset.christmas;
        },
      },
    },
    navigator: { platform: 'MacIntel' },
    location: { search },
    URLSearchParams,
    Date: class extends Date {
      constructor() { super(date); }
    },
  });
  return dataset;
}

test('the landing page uses Christmas only in local December', () => {
  expect(flagsAt('2026-11-30T23:59:59')).not.toHaveProperty('christmas');
  expect(flagsAt('2026-12-01T00:00:00')).toHaveProperty('christmas');
  expect(flagsAt('2026-12-31T23:59:59')).toHaveProperty('christmas');
  expect(flagsAt('2027-01-01T00:00:00')).not.toHaveProperty('christmas');
});

test('the preview can show either version without changing platform or query detection', () => {
  expect(flagsAt('2027-01-05', '?christmas=1')).toEqual({ platform: 'mac', query: '', christmas: '' });
  expect(flagsAt('2026-12-25', '?christmas=0')).toEqual({ platform: 'mac', query: '' });
  expect(flagsAt('2026-12-25', '?christmas=invalid')).toHaveProperty('christmas');
});

test('the server switch wins over both the calendar and the preview URL', () => {
  expect(flagsAt('2026-12-25', '?christmas=1', 'off')).toEqual({ platform: 'mac', query: '' });
  expect(flagsAt('2027-01-05', '?christmas=0', 'on')).toHaveProperty('christmas');
  expect(flagsAt('2026-12-25', '', 'auto')).toHaveProperty('christmas');
  expect(flagsAt('2027-01-05', '', 'auto')).not.toHaveProperty('christmas');
});

test('prerender reserves space without shipping the animated scene in the initial HTML', async () => {
  const { createElement } = await import('react');
  const { renderToStaticMarkup } = await import('react-dom/server');
  const { ChristmasSlot } = await import('../app/components/christmas-slot');
  const slot = (part: 'train' | 'ornaments') => renderToStaticMarkup(createElement(ChristmasSlot, { part, lang: 'en' }));
  expect(slot('train')).toBe('<div class="christmas-rail" aria-hidden="true"></div>');
  expect(slot('ornaments')).toBe('');
});
