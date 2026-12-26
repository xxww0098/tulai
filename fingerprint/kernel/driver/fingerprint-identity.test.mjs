import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import {
  HOST_DISPLAY_FILE,
  buildFingerprintArgs,
  deviceContext,
  emulatedMedia,
  ignoredDefaultArgs,
  readHostDisplay,
  validateFingerprintIdentity,
  validateHostDisplay,
  writeHostDisplay,
} from './fingerprint-identity.mjs';

test('macOS keeps Playwright mock keychain only for temporary profiles', t => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'tulai-keychain-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const temp = path.join(root, 'tmp');
  const fixture = path.join(temp, 'profile');
  const persistent = path.join(root, 'tmp-other', 'account');
  for (const dir of [fixture, persistent]) fs.mkdirSync(dir, {recursive: true});
  const usesSystem = dir => ignoredDefaultArgs(dir, 'darwin', temp).includes('--use-mock-keychain');
  assert.equal(usesSystem(fixture), false);
  assert.equal(usesSystem(temp), true);
  assert.equal(usesSystem(persistent), true);
  if (process.platform !== 'win32') {
    const alias = path.join(temp, 'alias');
    fs.symlinkSync(persistent, alias);
    assert.equal(usesSystem(alias), true);
  }
});

test('buildFingerprintArgs emits desktop window-size, headless screen-info, native hardware, and proxy WebRTC protection', () => {
  const id = validateFingerprintIdentity({
    seed: 123457,
    hardwareConcurrency: 10,
    deviceMemory: 8,
    screen: {width: 1512, height: 982, availTop: 37, availBottom: 70, dpr: 2, windowWidth: 1440, windowHeight: 860, windowX: 36, windowY: 45},
  });

  const common = [
    '--moltskin-brand=chrome',
    '--moltskin-hide-webdriver',
    '--moltskin-canvas-noise=123457',
    '--moltskin-hardware-seed=123457',
    '--moltskin-hardware-concurrency=10',
    '--moltskin-device-memory=8',
    '--window-size=1440,860',
  ];
  assert.deepEqual(
    buildFingerprintArgs(id, {headless: true, directNetwork: true, lang: 'zh-CN'}),
    [
      ...common,
      '--window-position=36,45',
      '--moltskin-screen-metrics=1512x982x24@2|1512x875',
      '--screen-info={3024x1964 workAreaTop=74 workAreaBottom=140 devicePixelRatio=2}',
      '--lang=zh-CN',
      '--moltskin-locale=zh-CN',
      '--accept-lang=zh-CN,zh',
      '--no-proxy-server',
    ],
  );
  assert.deepEqual(
    buildFingerprintArgs(id, {headless: false, proxy: 'http://127.0.0.1:7890'}),
    [...common, '--force-webrtc-ip-handling-policy=disable_non_proxied_udp', '--webrtc-ip-handling-policy=disable_non_proxied_udp'],
  );
  assert.deepEqual(buildFingerprintArgs(id, {headless: false, proxy: '   '}), common);
});

test('host displays are local to each account and reject unusable values', t => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'tulai-fp-host-'));
  t.after(() => fs.rmSync(root, {recursive: true, force: true}));
  const profile = path.join(root, 'Fingerprint', 'account-1');
  fs.mkdirSync(profile, {recursive: true});

  assert.equal(readHostDisplay(profile), null, 'no record yet');
  const display = {
    width: 1728, height: 1117, availLeft: 0, availTop: 37, availRight: 0, availBottom: 70,
    dpr: 2, colorDepth: 30, p3: true, hdr: false, extended: false,
  };
  assert.equal(writeHostDisplay(profile, display), true);
  assert.equal(fs.existsSync(path.join(profile, HOST_DISPLAY_FILE)), true);
  assert.deepEqual(readHostDisplay(profile), display);
  const sibling = path.join(root, 'Fingerprint', 'account-2');
  fs.mkdirSync(sibling);
  fs.writeFileSync(path.join(root, 'Fingerprint', HOST_DISPLAY_FILE), JSON.stringify(display));
  assert.equal(readHostDisplay(sibling), null, 'parent and sibling records must not leak');
  assert.equal(writeHostDisplay(sibling, {...display, width: 1920}), true);
  assert.equal(readHostDisplay(sibling).width, 1920);
  assert.deepEqual(readHostDisplay(profile), display, 'a sibling cannot overwrite the first display');

  for (const broken of [
    null,
    {...display, width: 100},
    {...display, availTop: display.height},
    {...display, dpr: 0},
    {...display, dpr: '2'},
    {...display, colorDepth: 0},
    {...display, colorDepth: 24.5},
    {...display, availLeft: -1},
  ]) {
    assert.equal(validateHostDisplay(broken), null, `accepted unusable display: ${JSON.stringify(broken)}`);
  }
  assert.deepEqual(validateHostDisplay({...display, p3: 'yes', extended: 1}), {...display, p3: false, extended: false});
  assert.equal(writeHostDisplay(profile, {...display, width: 0}), false, 'an unusable display is never written');

  fs.writeFileSync(path.join(profile, HOST_DISPLAY_FILE), '{broken');
  assert.equal(readHostDisplay(profile), null, 'a damaged record falls back to the account preset');
});

test('buildFingerprintArgs replays the recorded host display and keeps the window on its work area', () => {
  const id = validateFingerprintIdentity({
    seed: 123458,
    hardwareConcurrency: 10,
    deviceMemory: 8,
    screen: {width: 2560, height: 1440, availTop: 25, availBottom: 70, dpr: 2, windowWidth: 1680, windowHeight: 1020, windowX: 700, windowY: 300},
  });
  const display = {
    width: 1440, height: 900, availLeft: 0, availTop: 25, availRight: 0, availBottom: 60,
    dpr: 2, colorDepth: 30, p3: true, hdr: true, extended: true,
  };
  // The host display is smaller than the account preset: the window shrinks to fit.
  const headless = buildFingerprintArgs(id, {headless: true, display});
  assert.ok(headless.includes('--window-size=1440,815'), `window not clamped to the work area: ${headless}`);
  assert.ok(headless.includes('--window-position=0,25'), `window position not clamped: ${headless}`);
  assert.ok(headless.includes('--screen-info={2880x1800 workAreaTop=50 workAreaBottom=120 devicePixelRatio=2 colorDepth=30}{1920x1080 isInternal=false}'), `missing host display: ${headless}`);
  assert.ok(headless.includes('--force-color-profile=hdr10'), `missing HDR profile: ${headless}`);

  const headed = buildFingerprintArgs(id, {headless: false, display});
  assert.ok(headed.includes('--window-size=1440,815'), `headed window not clamped: ${headed}`);
  assert.ok(headed.includes('--window-position=0,25'), `headed window position not clamped: ${headed}`);
  assert.equal(headed.some(a => a.startsWith('--screen-info')), false);
  assert.equal(headed.some(a => a.startsWith('--force-color-profile')), false);

  // Without a record the account preset is replayed with the defaults of a plain panel.
  const preset = buildFingerprintArgs(id, {headless: true});
  assert.ok(preset.includes('--window-size=1680,1020'), `preset window: ${preset}`);
  assert.ok(preset.includes('--window-position=700,300'), `preset position: ${preset}`);
  assert.ok(preset.includes('--screen-info={5120x2880 workAreaTop=50 workAreaBottom=140 devicePixelRatio=2}'), `preset display: ${preset}`);
  assert.equal(preset.some(a => a.startsWith('--force-color-profile')), false);

  // An unusable record is ignored rather than trusted.
  assert.deepEqual(buildFingerprintArgs(id, {headless: true, display: {width: -1}}), preset);
  // Only an HDR display gets a forced profile: the P3 one recolors screenshots.
  const p3Only = buildFingerprintArgs(id, {headless: true, display: {...display, hdr: false}}).filter(a => !a.includes('--screen-info'));
  const plain = buildFingerprintArgs(id, {headless: true, display: {...display, hdr: false, p3: false}}).filter(a => !a.includes('--screen-info'));
  assert.equal(p3Only.some(a => a.startsWith('--force-color-profile')), false);
  assert.deepEqual(p3Only, plain);
});

test('emulatedMedia answers the P3 query for a wide-gamut host that is not HDR, in headless pages only', () => {
  const hdr = {width: 1512, height: 982, availLeft: 0, availTop: 37, availRight: 0, availBottom: 70, dpr: 2, colorDepth: 30, p3: true, hdr: true};
  const p3 = {...hdr, hdr: false};
  const srgb = {...hdr, p3: false};
  // An HDR host is covered by its hdr10 profile; a plain display needs nothing.
  assert.deepEqual(emulatedMedia(p3, true), [{name: 'color-gamut', value: 'p3'}]);
  assert.deepEqual(emulatedMedia(hdr, true), []);
  assert.deepEqual(emulatedMedia(srgb, true), []);
  // A headed window shows the real display, and an unusable record is no record.
  assert.deepEqual(emulatedMedia(p3, false), []);
  assert.deepEqual(emulatedMedia(null, true), []);
  assert.deepEqual(emulatedMedia({p3: true}, true), []);
});

test('the Go launch snapshot carries one desktop and separate display preferences', () => {
  const identity = {
    seed: 42001, hardwareConcurrency: 8, deviceMemory: 4,
    screen: {
      width: 1920, height: 1080, availTop: 0, availBottom: 48, dpr: 1.25,
      windowWidth: 1440, windowHeight: 900, windowX: 0, windowY: 0,
    },
  };
  const args = buildFingerprintArgs(identity, {
    headless: true, directNetwork: true, windowWidth: 3200, windowHeight: 1400, lang: 'zh-CN',
  });
  for (const arg of ['--window-size=1920,1032', '--window-position=0,0', '--accept-lang=zh-CN,zh',
    '--lang=zh-CN', '--moltskin-hardware-concurrency=8', '--moltskin-device-memory=4', '--no-proxy-server']) {
    assert.ok(args.includes(arg), arg);
  }
  for (const bad of [
    { seed: 0 }, { seed: 2147483648 }, { deviceMemory: 99 }, { hardwareConcurrency: 0 },
    { hardwareConcurrency: undefined, hardware_concurrency: 8 }, { screen: undefined },
    { screen: { ...identity.screen, windowX: 1280 } },
    { screen: { ...identity.screen, windowY: undefined } },
  ]) {
    assert.throws(() => buildFingerprintArgs({ ...identity, ...bad }), /指纹/);
  }
});

const desktop = {
  seed: 45672, hardwareConcurrency: 8, deviceMemory: 8,
  screen: {width: 1920, height: 1080, dpr: 1.25, availTop: 0, availBottom: 48,
    windowWidth: 1440, windowHeight: 900, windowX: 15, windowY: 5},
};

test('native privacy policies stay separate, stable, and respect available capabilities', () => {
  const capabilities = ['audio-noise', 'client-rects-noise', 'webgl-info', 'webgl-gpu-families', 'webgpu'];
  const args = opts => buildFingerprintArgs(desktop, {capabilities, ...opts});
  const noises = list => list.filter(arg => arg.includes('-noise='));
  const values = noises(args());
  assert.equal(values.length, 3);
  assert.equal(new Set(values.map(s => s.split('=')[1])).size, 3);
  assert.deepEqual(values, noises(args({audio: 'noise', clientRects: 'noise', canvas: 'noise'})));
  assert.deepEqual(noises(args({canvas: 'block'})), values.slice(1));
  assert.deepEqual(noises(args({audio: 'native', canvas: 'native', clientRects: 'native'})), []);
  assert.deepEqual(noises(args({capabilities: []})), values.slice(0, 1));
  const other = noises(buildFingerprintArgs({...desktop, seed: desktop.seed + 1}, {capabilities}));
  assert.ok(values.every(s => !other.includes(s)));
  const settings = args({canvas: 'block', webgl: 'block', lang: 'en-GB', speech: 'locale',
    fonts: 'restrict', family: 'windows', mediaCapture: 'block', geolocation: 'block',
    platform: 'windows:15.0.0:x86_64', graphics: {name: 'adapter', vendor: 'vendor', renderer: 'renderer',
      family: 'windows-nvidia', gpuVendor: 'nvidia', architecture: 'ada-lovelace'}});
  for (const flag of [
    'platform=windows:15.0.0:x86_64', 'webgl-vendor=vendor', 'webgl-renderer=renderer',
    'webgl-profile=windows-nvidia', 'webgpu-vendor=nvidia', 'webgpu-architecture=ada-lovelace',
    'block-canvas-readback', 'block-webgl-debug-info', 'disable-local-font-access', 'font-filter=windows',
    'speech-voices=en-GB', 'block-media-capture', 'block-geolocation',
  ]) assert.ok(settings.includes('--moltskin-' + flag), flag);
  const custom = args({geolocation: 'custom', longitude: -43.123, accuracy: 300, speech: 'factory'});
  assert.ok(custom.includes('--moltskin-geolocation=0.000000,-43.123000,300'));
  assert.ok(custom.includes('--moltskin-speech-factory-only'));
  assert.ok(!custom.includes('--moltskin-block-geolocation'));
  assert.ok(!args({graphics: {name: 'adapter'}, capabilities: ['webgl-info']}).some(s => s.includes('webgl-')));
});

test('fixed screens ignore host caches and touch devices have matching viewport, DPR and bounds', () => {
  const identity = {...desktop, screen: {width: 412, height: 915, dpr: 2.625, windowWidth: 412,
    windowHeight: 915, windowX: 0, windowY: 0, availTop: 0, availBottom: 0}};
  const display = {...desktop.screen, availLeft: 0, availRight: 0, colorDepth: 30, hdr: true, extended: true};
  const opts = {fixedScreen: true, mobile: true, headless: true, identity};
  assert.deepEqual(deviceContext(opts), {
    viewport: {width: 412, height: 915}, screen: {width: 412, height: 915},
    deviceScaleFactor: 2.625, isMobile: true, hasTouch: true,
  });
  const args = buildFingerprintArgs(identity, opts);
  assert.deepEqual(buildFingerprintArgs(identity, {...opts, display}), args);
  assert.ok(args.includes('--moltskin-screen-metrics=412x915x24@2.625|412x915'));
  assert.ok(args.includes('--window-size=412,915'));
  assert.ok(args.includes('--touch-events=enabled'));
  assert.deepEqual(deviceContext({identity: desktop}), {viewport: null});
  assert.deepEqual(deviceContext({identity: desktop, fixedScreen: true, windowWidth: 1200, windowHeight: 800}),
    {viewport: {width: 1200, height: 800}, screen: {width: 1920, height: 1080}, deviceScaleFactor: 1.25});
  for (const bad of [{windowWidth: 411}, {windowX: 1}, {availBottom: 1}, {dpr: 1.25}, {height: 2000}]) {
    assert.throws(() => validateFingerprintIdentity({...identity, screen: {...identity.screen, ...bad}}, true), /触控/);
  }
  assert.throws(() => validateFingerprintIdentity(identity, false));
});

test('a proxy always enforces the stricter WebRTC policy', () => {
  const rtc = opts => buildFingerprintArgs(desktop, opts).filter(s => s.includes('webrtc-ip-handling-policy'));
  assert.deepEqual(rtc({}), []);
  assert.equal(rtc({webRtc: 'public'}).length, 2);
  assert.ok(rtc({webRtc: 'public'}).every(s => s.endsWith('=default_public_interface_only')));
  const strict = rtc({webRtc: 'proxy'});
  assert.equal(strict.length, 2);
  assert.ok(strict.every(s => s.endsWith('=disable_non_proxied_udp')));
  for (const webRtc of ['', 'public', 'proxy']) assert.deepEqual(rtc({webRtc, proxy: true}), strict);
});
