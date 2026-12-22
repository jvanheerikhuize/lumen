// Buttons that moved to the design system's ui-button must not drift back to a native <button>.
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';

// Each file's migrated buttons, told apart by their handler or label.
const migrated: Record<string, string[]> = {
  LiveChannelsGrid: ['chooseCountry(ALL)', 'setShowOffline('],
  MediaCarousel: ['scroll(-1)', 'scroll(1)'],
  MediaDetailModal: ['setShowAllSources('],
  Navbar: ['onOpenProfileManager();'],
  VideoPlayerModal: [
    "tryNextSource('Skipped.'", "'Next channel'", '>Back</span>', '>Play now</span>',
    'adjustSubtitleDelay(-0.5)', 'setSubtitleDelay(0)', 'adjustSubtitleDelay(0.5)',
  ],
};

for (const [file, markers] of Object.entries(migrated)) {
  test(`${file} uses the design system button`, () => {
    const source = readFileSync(new URL(`../src/components/${file}.tsx`, import.meta.url), 'utf8');
    const native = source.match(/<button\b[\s\S]*?<\/button>/g) ?? [];
    const atoms = source.match(/<Button\b[\s\S]*?<\/Button>/g) ?? [];
    for (const marker of markers) {
      assert.ok(atoms.some((b) => b.includes(marker)), `no <Button> with ${marker}`);
      assert.ok(!native.some((b) => b.includes(marker)), `a native <button> with ${marker}`);
    }
  });
}
