// Renders docs/demo.html frame by frame and writes docs/demo.gif.
// Needs Node with Playwright (Chromium) and ffmpeg. Run from the repo root:
//   node tools/make_demo_gif.js
const { chromium } = require('playwright');
const { execFileSync } = require('child_process');
const fs = require('fs'), os = require('os'), path = require('path');

(async () => {
  const root = path.resolve(__dirname, '..');
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'demo-'));
  const browser = await chromium.launch();
  const page = await browser.newPage({ viewport: { width: 800, height: 480 } });
  await page.goto('file://' + path.join(root, 'docs', 'demo.html'));
  await page.waitForTimeout(500);
  const fps = 15, seconds = 12.5;
  for (let i = 0; i < Math.round(seconds * fps); i++) {
    await page.evaluate(t => setT(t), i / fps);
    await page.screenshot({ path: path.join(tmp, `f${String(i).padStart(4, '0')}.png`) });
  }
  await browser.close();
  const frames = path.join(tmp, 'f%04d.png'), pal = path.join(tmp, 'pal.png');
  execFileSync('ffmpeg', ['-loglevel', 'error', '-y', '-framerate', String(fps), '-i', frames,
    '-vf', 'palettegen=max_colors=128:stats_mode=diff', pal]);
  execFileSync('ffmpeg', ['-loglevel', 'error', '-y', '-framerate', String(fps), '-i', frames, '-i', pal,
    '-lavfi', 'paletteuse=dither=bayer:bayer_scale=4:diff_mode=rectangle', '-loop', '0',
    path.join(root, 'docs', 'demo.gif')]);
  fs.rmSync(tmp, { recursive: true });
})();
