import assert from 'node:assert/strict';
import test from 'node:test';
import {observe} from './observation.mjs';

function fixture(onEvaluate) {
  const controller = new AbortController();
  const trace = {closed: 0, blocked: 0, attempts: 0, options: null};
  let route;
  const page = {
    async goto(url) {
      assert.equal(url, 'https://tulai.invalid/observation');
      await route({
        request: () => ({url: () => 'https://other.invalid/'}),
        abort: () => { trace.blocked++; },
      });
      await route({
        request: () => ({url: () => url, headers: () => ({
          cookie: 'private', authorization: 'private', 'accept-language': 'zh-CN,zh;q=0.9',
          'sec-ch-ua-platform': '"Windows"', 'sec-ch-ua-mobile': '?0',
        })}),
        fulfill: ({status, body}) => {
          assert.equal(status, 200);
          assert.match(body, /<body><\/body>/);
        },
      });
    },
    async evaluate() { return onEvaluate?.(controller) ?? {language: 'zh-CN'}; },
  };
  const browser = {
    async newContext(options) {
      trace.attempts++;
      trace.options = options;
      return {
        async route(pattern, handler) { assert.equal(pattern, '**/*'); route = handler; },
        async newPage() { return page; },
        async close() { trace.closed++; },
      };
    },
  };
  const run = () => observe(browser, {locale: 'zh-CN', proxy: {password: 'private'}}, controller.signal);
  return {controller, trace, run};
}

test('observation is offline, bypasses provider state and only retains selected request fields', async () => {
  const {run, trace} = fixture();
  assert.deepEqual(await run(), {language: 'zh-CN', request: {language: 'zh-CN', platform: 'Windows', mobile: '?0'}});
  assert.deepEqual(trace.options, {locale: 'zh-CN', offline: true, serviceWorkers: 'block'});
  assert.equal(trace.blocked, 1);
  assert.equal(trace.closed, 1);
});

test('failed and canceled inspections always release their isolated context', async () => {
  const canceled = fixture();
  canceled.controller.abort();
  await assert.rejects(canceled.run(), {name: 'AbortError'});
  assert.equal(canceled.trace.attempts, 0);
  for (const abort of [false, true]) {
    const {run, trace} = fixture(controller => {
      if (abort) controller.abort();
      throw new Error('page closed');
    });
    await assert.rejects(run(), /page closed/);
    assert.equal(trace.closed, 1);
  }
});
